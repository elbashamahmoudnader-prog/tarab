package main

import (
	"os"
	"path/filepath"
	"strings"

	"organ/engine"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

// userRhythmChoice asks which of his own rhythms to use. Returns its index in engine.Rhythms or -1.
func userRhythmChoice(title, okText string, extra func(dlg *walk.Dialog) func() int) (int, int) {
	var names []string
	var idxs []int
	cur := getst().Rhy
	sel := 0
	for i, r := range engine.Rhythms {
		if r.User {
			if i == cur {
				sel = len(names)
			}
			names = append(names, r.Name)
			idxs = append(idxs, i)
		}
	}
	if len(names) == 0 {
		eng.Say("مفيش إيقاعات من تسجيلك أو استيرادك.")
		return -1, 0
	}
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return -1, 0
	}
	dlg.SetTitle(title)
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 400, Height: 200}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("اختار الإيقاع")
	cb, _ := walk.NewComboBox(dlg)
	cb.SetModel(names)
	cb.SetCurrentIndex(sel)
	var getExtra func() int
	if extra != nil {
		getExtra = extra(dlg)
	}
	ok, _ := walk.NewPushButton(dlg)
	ok.SetText(okText)
	cancel, _ := walk.NewPushButton(dlg)
	cancel.SetText("إلغاء")
	go1 := false
	ok.Clicked().Attach(func() { go1 = true; dlg.Accept() })
	cancel.Clicked().Attach(func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cancel)
	cb.SetFocus()
	runDlg(dlg)
	if !go1 || cb.CurrentIndex() < 0 {
		return -1, 0
	}
	x := 0
	if getExtra != nil {
		x = getExtra()
	}
	return idxs[cb.CurrentIndex()], x
}

func refreshRhythmList() {
	if rhyCombo != nil {
		updating = true
		rhyCombo.SetModel(rhythmNames())
		updating = false
	}
}

const stepHelp = "تعديل ضربات. يمين وشمال: خانة بخانة. فوق وتحت: نبضة بنبضة. Home وEnd: أول وآخر الإيقاع. أي حرف صوت (Z دم، X تك، C تك خفيف، V كا، A كيك، S سنير، D ريم، F تُم، G كراش، H هاي هات، J هاي هات مفتوح، K تصفيقة، L صاجات) بيضيف الصوت، ولو موجود بيمسحه. Shift أقوى. Delete يمسح الخانة. قوس مربع شمال بيقدّم الضربة 10 مللي، وقوس يمين بيأخّرها. Space سماع أو إيقاف. F8 قراءة كل الضربات. Enter حفظ. Escape إلغاء التعديل."

// stepEditDialog edits single hits of a saved rhythm.
func stepEditDialog() {
	var parts []string
	idx, pi := userRhythmChoice("تعديل ضربات إيقاع محفوظ", "افتح", func(dlg *walk.Dialog) func() int {
		l, _ := walk.NewLabel(dlg)
		l.SetText("الجزء")
		pc, _ := walk.NewComboBox(dlg)
		pc.SetModel([]string{"أ", "ب", "ج", "د"})
		pc.SetCurrentIndex(0)
		return func() int { return pc.CurrentIndex() }
	})
	if idx < 0 {
		return
	}
	parts = eng.SEParts(idx)
	want := string(rune('A' + pi))
	found := false
	for _, p := range parts {
		if p == want {
			found = true
		}
	}
	if !found {
		eng.Say("الجزء ده مش مسجل في الإيقاع. المسجل: " + strings.Join(parts, " "))
		return
	}
	if m := eng.SEStart(idx, want); m != "" {
		eng.Say(m)
		return
	}
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		eng.SECancel()
		return
	}
	dlg.SetTitle("تعديل ضربات")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 420, Height: 160}, walk.Size{})
	pad, _ := walk.NewPushButton(dlg)
	pad.SetText("منطقة تعديل الضربات. Enter حفظ، Escape إلغاء، F1 شرح المفاتيح.")
	closeDlg := func() { win.PostMessage(dlg.Handle(), win.WM_CLOSE, 0, 0) }
	say := func(s string) {
		if s != "" {
			eng.Say(s)
			setStatus(s)
		}
	}
	padCtrlFn = func(code string, shift bool) bool { return false }
	down := map[string]bool{}
	subclassPad(pad.Handle(), func(code string, shift, repeat bool) bool {
		if k, ok := edKeys[code]; ok {
			if repeat || down[code] {
				return true
			}
			down[code] = true
			say(eng.SEHit(k, shift))
			return true
		}
		switch code {
		case "ArrowRight":
			say(eng.SEMove(1))
		case "ArrowLeft":
			say(eng.SEMove(-1))
		case "ArrowDown":
			say(eng.SEBeat(1))
		case "ArrowUp":
			say(eng.SEBeat(-1))
		case "Home":
			say(eng.SEJump(false))
		case "End":
			say(eng.SEJump(true))
		case "Delete":
			say(eng.SEClear())
		case "BracketLeft":
			say(eng.SENudge(-10))
		case "BracketRight":
			say(eng.SENudge(10))
		case "Space":
			locked(func() {})
			say(eng.SEPlay())
		case "F8":
			say(eng.SEList())
		case "F1":
			eng.Say(stepHelp)
		case "Enter":
			m := eng.SESave()
			saveUserRhythms()
			say(m)
			closeDlg()
		}
		return true
	}, func(code string) { delete(down, code) },
		func() {
			if walk.MsgBox(dlg, "إلغاء", "تلغي التعديل من غير حفظ؟", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes {
				eng.SECancel()
				say("اتلغى التعديل.")
				closeDlg()
			}
		}, func() { down = map[string]bool{} })
	eng.Say("تعديل ضربات. " + stepHelp)
	pad.SetFocus()
	runDlg(dlg)
	padCtrlFn = padCtrl
	if eng.SEActive() {
		eng.SECancel()
	}
}

func safeFileName(s string) string {
	r := strings.NewReplacer("\\", "_", "/", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	s = strings.TrimSpace(r.Replace(s))
	if s == "" {
		s = "إيقاع"
	}
	return s
}

// exportDialog saves a rhythm to Documents\Organa as a shareable file or a WAV.
func exportDialog() {
	idx, fm := userRhythmChoice("تصدير إيقاع", "صدّر", func(dlg *walk.Dialog) func() int {
		l, _ := walk.NewLabel(dlg)
		l.SetText("نوع الملف")
		fc, _ := walk.NewComboBox(dlg)
		fc.SetModel([]string{"ملف إيقاع طرب (للمشاركة مع شخص عنده طرب)", "صوت WAV (4 لفات، يتبعت في واتساب)"})
		fc.SetCurrentIndex(0)
		return func() int { return fc.CurrentIndex() }
	})
	if idx < 0 {
		return
	}
	name := engine.Rhythms[idx].Name
	dir := recDir()
	var path string
	var data []byte
	var err error
	if fm == 0 {
		data, err = engine.ExportRhythmJSON(idx)
		path = filepath.Join(dir, "Organa-rhythm-"+safeFileName(name)+".json")
	} else {
		data, err = engine.RenderRhythmWAV(idx, 4)
		path = filepath.Join(dir, "Organa-"+safeFileName(name)+".wav")
	}
	if err == nil {
		err = os.WriteFile(path, data, 0o644)
	}
	if err != nil {
		eng.Say("التصدير فشل: " + err.Error())
		setStatus("التصدير فشل: " + err.Error())
		return
	}
	m := "اتصدّر الملف. مكانه في مجلد المستندات، جوه Organa: " + filepath.Base(path)
	eng.Say(m)
	setStatus(m + " | " + path)
}

// importDialog loads a shared rhythm file (.json) or a Yamaha style (.sty).
func importDialog() {
	dlg := &walk.FileDialog{Title: "استيراد إيقاع أو ستايل", Filter: "إيقاع طرب أو ستايل ياماها (*.json;*.sty)|*.json;*.sty|كل الملفات (*.*)|*.*", InitialDirPath: recDir()}
	ok, err := dlg.ShowOpen(mw)
	if err != nil || !ok || dlg.FilePath == "" {
		return
	}
	b, err := os.ReadFile(dlg.FilePath)
	if err != nil {
		eng.Say("ما قدرتش أقرا الملف.")
		return
	}
	var msg string
	idx := -1
	if isKorgSTY(b) {
		eng.Say(korgMsg)
		setStatus(korgMsg)
		return
	}
	if len(b) > 4 && string(b[:4]) == "MThd" {
		base := strings.TrimSuffix(filepath.Base(dlg.FilePath), filepath.Ext(dlg.FilePath))
		n, _ := askName()
		if strings.TrimSpace(n) != "" {
			base = n
		}
		i, rep, lg, e2 := engine.ImportSTYDiag(b, base)
		logPath := filepath.Join(recDir(), "Organa-sty-log.txt")
		_ = os.WriteFile(logPath, []byte("ملف: "+dlg.FilePath+"\r\n"+strings.ReplaceAll(lg, "\n", "\r\n")), 0o644)
		if e2 != nil {
			eng.Say("الاستيراد فشل: " + e2.Error() + ". التفاصيل في Organa-sty-log في المستندات.")
			setStatus("الاستيراد فشل: " + e2.Error() + " | " + logPath)
			return
		}
		idx, msg = i, rep
	} else {
		names := engine.ImportRhythms(b)
		if len(names) == 0 {
			eng.Say("الملف ده مش إيقاع من مقام، أو فيه مشكلة.")
			return
		}
		idx = len(engine.Rhythms) - 1
		msg = "استوردت " + strings.Join(names, "، ") + "."
	}
	saveUserRhythms()
	refreshRhythmList()
	locked(func() { eng.SetRhythm(idx) })
	refreshAll()
	eng.Say(msg + " اتختار. F5 تشغّله.")
	setStatus(msg)
}

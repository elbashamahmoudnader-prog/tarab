package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/lxn/walk"
	"github.com/lxn/win"

	"organ/engine"
)

func userRhythmsPath() string {
	if settingsDir == "" {
		return ""
	}
	return filepath.Join(settingsDir, "rhythms_user.json")
}

func loadUserRhythms() {
	settingsDir = pickSettingsDir()
	p := userRhythmsPath()
	if p == "" {
		return
	}
	if b, err := os.ReadFile(p); err == nil {
		engine.LoadUserRhythms(b)
	}
}

func saveUserRhythms() {
	p := userRhythmsPath()
	if p == "" {
		return
	}
	b := engine.UserRhythmsJSON()
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, p)
	}
}

func rhythmNames() []string {
	var rn []string
	rhyVis = engine.VisibleRhythms()
	for _, i := range rhyVis {
		r := engine.Rhythms[i]
		rn = append(rn, r.Name+" ("+r.Meter+")")
	}
	return rn
}

var edKeys = map[string]string{
	"KeyZ": "D", "KeyX": "T", "KeyC": "t", "KeyV": "k",
	"KeyA": "kick", "KeyS": "snare", "KeyD": "rim", "KeyF": "tom", "KeyG": "crash",
	"KeyH": "hat", "KeyJ": "hato", "KeyK": "clap", "KeyL": "sag", "Semicolon": "tamb", "Quote": "daff",
}

const edHelpOld = "محرر الإيقاع. Z دم، X تك، C تك خفيف، V كا. A كيك، S سنير، D ريم، F تُم، G كراش، H هاي هات، J هاي هات مفتوح، K تصفيقة، L صاجات، فاصلة منقوطة تمبورين، علامة تنصيص دف. Shift مع الضربة يخليها أقوى. Backspace تراجع. Delete مسح الجزء. Space حالة الجزء. Ctrl+M ميترونوم. Enter إنهاء وحفظ. Escape إلغاء."

const edHelpText = "محرر الإيقاع. اعزف حر من غير ميترونوم: أول ضربة هي النبضة 1، والبرنامج بيستنتج السرعة من عزفك. المفاتيح: Z دم، X تك، C تك خفيف، V كا. A كيك، S سنير، D ريم، F تُم، G كراش، H هاي هات، J هاي هات مفتوح، K تصفيقة، L صاجات، فاصلة منقوطة تمبورين، علامة تنصيص دف. Shift أقوى. وأنت بتسجل: Enter (أو Space) إيقاف التسجيل وسماع اللي عزفته، Backspace تراجع عن آخر ضربة، Delete مسح الكل، Escape إلغاء. بعد السماع: Enter حفظ، Space سماع تاني، Backspace أو Escape إعادة التسجيل، Delete إلغاء من غير حفظ. F8 يقولك اللي اتسجل بالظبط: اسم كل صوت ومكانه. F9 يقولك كل ضربة كانت بدري أو متأخر قد إيه. Ctrl+سهم فوق بيضاعف السرعة المستنتجة، Ctrl+سهم تحت بينصفها (لو استنتجها غلط). اللي بتسمعه في السماع هو ضرباتك بس، من غير باص ولا كوردات ولا فيل."

// openEditor shows the setup dialog, then the live recording pad.
func openEditor() {
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return
	}
	dlg.SetTitle("محرر الإيقاع المباشر: الإعدادات")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 460, Height: 400}, walk.Size{})
	mk := func(label string, items []string, def int) *walk.ComboBox {
		c := row(dlg, label)
		cb, _ := walk.NewComboBox(c)
		cb.SetModel(items)
		cb.SetCurrentIndex(def)
		return cb
	}
	exist := []string{"(إيقاع جديد)"}
	var exIdx []int
	for i, r := range engine.Rhythms {
		if r.User {
			exist = append(exist, "إضافة أو تعديل جزء في: "+r.Name)
			exIdx = append(exIdx, i)
		}
	}
	exCb := mk("إيقاع جديد، أو جزء جديد في إيقاع من إيقاعاتك", exist, 0)
	beatsCb := mk("عدد النبضات في الميزان", []string{"2", "3", "4", "5", "6", "7", "8"}, 2)
	gridCb := mk("الشبكة (الخانات في النبضة الواحدة)", []string{"2 (ثُمن)", "3 (ثلاثي)", "4 (سُدس عشر)", "6 (ثلاثي سريع)", "8 (دقيق)"}, 0)
	barsCb := mk("طول الحلقة بالموازين (للإيقاع الجديد بيتحدد لوحده من اللي عزفته)", []string{"1", "2", "4"}, 0)
	partCb := mk("الجزء اللي هتسجله", []string{"أ", "ب", "ج", "د"}, 0)
	var tol *walk.NumberEdit
	{
		c := row(dlg, "السماحية بالمللي: ضربة بتبعد عن الخانة بأقل من القد ده تتحط على الخانة بالظبط، وأكتر من كده بيتحفظ توقيتك الحقيقي")
		tol, _ = walk.NewNumberEdit(c)
		tol.SetDecimals(0)
		tol.SetRange(0, 150)
		tol.SetValue(20)
	}
	ann, _ := walk.NewCheckBox(dlg)
	ann.SetText("انطق اسم كل ضربة (مقفول افتراضيًا عشان ما يتأخرش)")
	ok, _ := walk.NewPushButton(dlg)
	ok.SetText("ابدأ")
	cancel, _ := walk.NewPushButton(dlg)
	cancel.SetText("إلغاء")
	start := false
	ok.Clicked().Attach(func() { start = true; dlg.Accept() })
	cancel.Clicked().Attach(func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cancel)
	exCb.SetFocus()
	runDlg(dlg)
	if !start {
		ui(playMode)
		return
	}
	grids := []int{2, 3, 4, 6, 8}
	bars := []int{1, 2, 4}
	cfg := engine.EdCfg{
		Beats: beatsCb.CurrentIndex() + 2, Spb: grids[gridCb.CurrentIndex()], Bars: bars[barsCb.CurrentIndex()],
		Part:     string(rune('A' + partCb.CurrentIndex())),
		Existing: -1, Announce: ann.Checked(), SilenceSec: 0, TolMs: int(tol.Value()),
	}
	if i := exCb.CurrentIndex(); i > 0 {
		cfg.Existing = exIdx[i-1]
	}
	if m := eng.EdStart(cfg); m != "" {
		eng.Say(m)
		ui(playMode)
		return
	}
	runEditorPad()
	ui(func() { refreshAll(); playMode() })
}

func askName() (string, bool) {
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return "", false
	}
	dlg.SetTitle("اسم الإيقاع")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 380, Height: 160}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("اكتب اسم الإيقاع واضغط Enter")
	le, _ := walk.NewLineEdit(dlg)
	le.Accessibility().SetName("اسم الإيقاع")
	ok, _ := walk.NewPushButton(dlg)
	ok.SetText("حفظ")
	cancel, _ := walk.NewPushButton(dlg)
	cancel.SetText("حفظ باسم تلقائي")
	got := false
	ok.Clicked().Attach(func() { got = true; dlg.Accept() })
	cancel.Clicked().Attach(func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cancel)
	le.SetFocus()
	runDlg(dlg)
	return le.Text(), got
}

func runEditorPad() {
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		eng.EdCancel()
		return
	}
	dlg.SetTitle("محرر الإيقاع المباشر")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 420, Height: 160}, walk.Size{})
	pad, _ := walk.NewPushButton(dlg)
	pad.SetText("منطقة تسجيل الإيقاع. اعزف حر، أول ضربة هي النبضة 1، والسرعة بتتحدد لوحدها من عزفك. Enter لما تخلص وهتسمعه. F1 لشرح المفاتيح.")
	closeDlg := func() { win.PostMessage(dlg.Handle(), win.WM_CLOSE, 0, 0) }
	finish := func() {
		empty, existing, part := eng.EdFinish()
		if empty {
			eng.EdCancel()
			eng.Say("ما سجلتش أي ضربة، فاتلغى.")
			closeDlg()
			return
		}
		name := ""
		if !existing {
			n, _ := askName()
			name = n
		}
		idx, msg := eng.EdSave(name)
		saveUserRhythms()
		_ = part
		if rhyCombo != nil {
			updating = true
			rhyCombo.SetModel(rhythmNames())
			updating = false
		}
		if idx >= 0 {
			locked(func() { eng.SetRhythm(idx) })
		}
		eng.Say(msg + " اختارته دلوقتي. F5 تشغّله.")
		setStatus(msg)
		closeDlg()
	}
	padCtrlFn = func(code string, shift bool) bool {
		switch code {
		case "ArrowUp":
			eng.EdTempoScale(2)
		case "ArrowDown":
			eng.EdTempoScale(0.5)
		default:
			return false
		}
		return true
	}
	down := map[string]bool{}
	subclassPad(pad.Handle(), func(code string, shift, repeat bool) bool {
		if repeat {
			return true
		}
		if k, ok := edKeys[code]; ok {
			if down[code] { // one hit per physical press, whatever the repeat flag says
				return true
			}
			down[code] = true
			eng.EdHit(k, shift)
			return true
		}
		ph := eng.EdPhase()
		review := ph == "review" || ph == "preview"
		switch code {
		case "Enter":
			if review {
				finish()
			} else {
				eng.EdStop()
			}
		case "Space":
			if review {
				eng.EdReplay()
			} else {
				eng.EdStop()
			}
		case "Backspace":
			if review {
				eng.EdRetry()
			} else {
				eng.EdUndo()
			}
		case "Delete":
			if review {
				if walk.MsgBox(dlg, "إلغاء", "تلغي اللي سجلته من غير حفظ؟", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes {
					eng.EdCancel()
					eng.Say("اتلغى من غير حفظ.")
					closeDlg()
				}
			} else {
				eng.EdClear()
			}
		case "F8":
			t := eng.EdList()
			eng.Say(t)
			setStatus(t)
		case "F9":
			t := eng.EdTiming()
			eng.Say(t)
			setStatus(t)
		case "F1":
			eng.Say(edHelpText)
		}
		return true
	}, func(code string) { delete(down, code) },
		func() {
			if ph := eng.EdPhase(); ph == "review" || ph == "preview" {
				eng.EdRetry()
				return
			}
			if walk.MsgBox(dlg, "إلغاء", "تلغي التسجيل من غير حفظ؟", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) == walk.DlgCmdYes {
				eng.EdCancel()
				eng.Say("اتلغى من غير حفظ.")
				closeDlg()
			}
		}, func() { down = map[string]bool{} })
	eng.Say("المحرر شغال. " + edHelpText)
	pad.SetFocus()
	runDlg(dlg)
	padCtrlFn = padCtrl
	if eng.EdActive() { // closed some other way
		eng.EdCancel()
	}
	_ = fmt.Sprint
}

// deleteRhythmDialog lets the user delete one of his own rhythms (with confirmation).
func deleteRhythmDialog() {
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
		eng.Say("مفيش إيقاعات من تسجيلك عشان تتمسح.")
		return
	}
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return
	}
	dlg.SetTitle("مسح إيقاع من إيقاعاتك")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 400, Height: 200}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("اختار الإيقاع اللي عايز تمسحه")
	cb, _ := walk.NewComboBox(dlg)
	cb.SetModel(names)
	cb.SetCurrentIndex(sel)
	ok, _ := walk.NewPushButton(dlg)
	ok.SetText("امسح")
	cancel, _ := walk.NewPushButton(dlg)
	cancel.SetText("إلغاء")
	go1 := false
	ok.Clicked().Attach(func() { go1 = true; dlg.Accept() })
	cancel.Clicked().Attach(func() { dlg.Cancel() })
	dlg.SetCancelButton(cancel)
	dlg.SetDefaultButton(cancel)
	cb.SetFocus()
	runDlg(dlg)
	if !go1 || cb.CurrentIndex() < 0 {
		return
	}
	i := cb.CurrentIndex()
	if walk.MsgBox(mw, "تأكيد المسح", "تمسح الإيقاع \""+names[i]+"\" نهائيًا بكل أجزائه؟ مش هيرجع.", walk.MsgBoxYesNo|walk.MsgBoxIconWarning) != walk.DlgCmdYes {
		eng.Say("اتلغى المسح.")
		return
	}
	idx := idxs[i]
	if n := eng.DeleteUserRhythm(idx); n != "" {
		memMu.Lock()
		engine.FixMemoryAfterDelete(&memories, idx)
		memMu.Unlock()
		saveUserRhythms()
		saveSettings()
		if rhyCombo != nil {
			updating = true
			rhyCombo.SetModel(rhythmNames())
			updating = false
		}
		refreshAll()
		eng.Say("اتمسح الإيقاع " + n + ".")
		setStatus("اتمسح الإيقاع " + n + ".")
	}
}

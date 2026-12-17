package main

import (
	"embed"
	"strings"

	"organ/engine"

	"github.com/lxn/walk"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

//go:embed freesounds/*
var freeSoundsFS embed.FS

// installFreeSounds copies the bundled CC0 samples into the Sounds folder once.
// Files the user already has are never overwritten, and a deleted file is not brought back.
func installFreeSounds(dir string) int {
	marker := filepath.Join(dir, "Organa-free-installed.txt")
	if _, err := os.Stat(marker); err == nil {
		return 0
	}
	es, err := freeSoundsFS.ReadDir("freesounds")
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range es {
		dst := filepath.Join(dir, e.Name())
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		b, err := freeSoundsFS.ReadFile("freesounds/" + e.Name())
		if err != nil {
			continue
		}
		if os.WriteFile(dst, b, 0o644) == nil && filepath.Ext(e.Name()) == ".wav" {
			n++
		}
	}
	_ = os.WriteFile(marker, []byte("Free CC0 samples were installed once. Delete any file you do not want; it will not come back.\r\n"), 0o644)
	return n
}

func openSFFolder() {
	d := filepath.Join(recDir(), "SoundFonts")
	os.MkdirAll(d, 0o755)
	_ = exec.Command("explorer.exe", d).Start()
	eng.Say("فتحت مجلد SoundFonts. انسخ ملف SF2 جواه وافتح البرنامج تاني.")
}

// ---------- welcome ----------

const tourText = "أهلا بيك في طرب. حروف الكيبورد بتعزف نغمات. Ctrl وسهم فوق أو تحت بيغير الآلة، وCtrl وسهم يمين أو شمال بيغير المقام. F1 بيشغل الإيقاع، وF2 لـ F4 إنترو، وF5 لـ F8 فارييشن، وF9 بريك، وF10 وF11 وF12 ختام. F2 من برّه وضع العزف بيدخلك العزف. Ctrl+Shift+W بيقولك الشغال دلوقتي. Ctrl+Shift+F بيدور على آلة بالاسم. F1 فيها الشرح كله وShift+F1 قايمة الاختصارات."

func firstRun() bool {
	m := filepath.Join(dataDir(), "welcome-done.txt")
	if _, err := os.Stat(m); err == nil {
		return false
	}
	_ = os.WriteFile(m, []byte("The welcome tour was spoken once. Help menu > quick tour repeats it.\r\n"), 0o644)
	return true
}

func startupMessage() string {
	if firstRun() {
		return tourText
	}
	st := eng.St
	m := "طرب جاهز. الآلة " + engine.Insts[st.Inst].Name + "، المقام " + engine.Maqams[st.Maqam].Name + ". إنت على تبويب المقام والآلة. F2 وضع العزف. F1 مساعدة."
	if loadNote != "" {
		m += " " + loadNote
	}
	return m
}

// ---------- instrument finder ----------

func instFinder() {
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return
	}
	dlg.SetTitle("دوّر على آلة")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 440, Height: 380}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("اكتب جزء من الاسم، وبعدين سهم لتحت للقايمة، وEnter يختار الآلة.")
	le, _ := walk.NewLineEdit(dlg)
	le.Accessibility().SetName("اسم الآلة")
	lb, _ := walk.NewListBox(dlg)
	lb.Accessibility().SetName("نتايج البحث")
	var idx []int
	refresh := func() {
		q := strings.ToLower(strings.TrimSpace(le.Text()))
		idx = idx[:0]
		var rows []string
		for i, x := range engine.Insts {
			if q == "" || strings.Contains(strings.ToLower(x.Name), q) {
				idx = append(idx, i)
				rows = append(rows, itoa(i+1)+". "+x.Name)
				if len(rows) >= 200 {
					break
				}
			}
		}
		lb.SetModel(rows)
		if len(rows) > 0 {
			lb.SetCurrentIndex(0)
		}
		if q != "" {
			if len(rows) == 0 {
				eng.Say("مفيش نتيجة. جرّب كلمة أقصر أو جزء من الاسم.")
			} else {
				eng.Say(itoa(len(rows)) + " نتيجة")
			}
		}
	}
	refresh()
	le.TextChanged().Attach(refresh)
	pick := func() {
		i := lb.CurrentIndex()
		if i < 0 || i >= len(idx) {
			return
		}
		n := idx[i]
		with(func(st *engine.State) { st.Inst = n })
		dlg.Accept()
		ui(func() { refreshAll() })
		eng.Say("الآلة " + engine.Insts[n].Name)
	}
	ok, _ := walk.NewPushButton(dlg)
	ok.SetText("اختار الآلة")
	ok.Clicked().Attach(pick)
	cb, _ := walk.NewPushButton(dlg)
	cb.SetText("إلغاء")
	cb.Clicked().Attach(func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cb)
	le.SetFocus()
	runDlg(dlg)
}

// ---------- Korg detection and folder import ----------

func isKorgSTY(b []byte) bool {
	if len(b) < 40 {
		return false
	}
	return string(b[24:28]) == "KORF" || (len(b) > 64 && strings.Contains(string(b[:64]), "KORF"))
}

const korgMsg = "ده ستايل كورج (Korg Pa). داخله مضغوط بصيغة كورج الخاصة اللي مفيهاش مواصفات منشورة، فطرب مش قادر يقراه."

func importFolderDialog() {
	dlg := &walk.FileDialog{Title: "اختار مجلد فيه ستايلات (مثلا مجلد STYLE من SET متفكك)", InitialDirPath: recDir()}
	ok, err := dlg.ShowBrowseFolder(mw)
	if err != nil || !ok || dlg.FilePath == "" {
		return
	}
	root := dlg.FilePath
	var files []string
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() && strings.EqualFold(filepath.Ext(p), ".sty") {
			files = append(files, p)
		}
		return nil
	})
	if len(files) == 0 {
		eng.Say("مفيش ملفات STY في المجلد ده.")
		return
	}
	const maxN = 60
	eng.Say("لقيت " + itoa(len(files)) + " ملف. باستورد، لحظة.")
	var lg strings.Builder
	okN, korg, bad, skipped := 0, 0, 0, 0
	first := -1
	for _, p := range files {
		b, err := os.ReadFile(p)
		name := filepath.Base(p)
		if err != nil {
			bad++
			lg.WriteString(name + ": ما اتقراش\r\n")
			continue
		}
		if isKorgSTY(b) {
			korg++
			lg.WriteString(name + ": ستايل كورج مضغوط، مش مدعوم\r\n")
			continue
		}
		if len(b) < 4 || string(b[:4]) != "MThd" {
			bad++
			lg.WriteString(name + ": مش بصيغة ياماها STY\r\n")
			continue
		}
		if okN >= maxN {
			skipped++
			continue
		}
		base := strings.TrimSuffix(name, filepath.Ext(name))
		i, _, _, e2 := engine.ImportSTYDiag(b, base)
		if e2 != nil {
			bad++
			lg.WriteString(name + ": فشل: " + e2.Error() + "\r\n")
			continue
		}
		if first < 0 {
			first = i
		}
		okN++
		lg.WriteString(name + ": اتستورد\r\n")
	}
	_ = os.WriteFile(filepath.Join(recDir(), "Organa-folder-import-log.txt"), []byte("مجلد: "+root+"\r\n"+lg.String()), 0o644)
	if okN > 0 {
		saveUserRhythms()
		refreshRhythmList()
		locked(func() { eng.SetRhythm(first) })
		refreshAll()
	}
	m := "استوردت " + itoa(okN) + " ستايل ياماها"
	if korg > 0 {
		m += "، و" + itoa(korg) + " كورج مش مدعوم"
	}
	if bad > 0 {
		m += "، و" + itoa(bad) + " فشلوا"
	}
	if skipped > 0 {
		m += "، وسبت " + itoa(skipped) + " زيادة عن الحد (" + itoa(maxN) + ")"
	}
	eng.Say(m + ". التفاصيل في Organa-folder-import-log.")
	setStatus(m)
}

func toggleDrone() {
	var on bool
	with(func(st *engine.State) {
		if st.Drone > 0 {
			st.Drone = 0
		} else {
			st.Drone = 6
		}
		on = st.Drone > 0
	})
	ui(func() { refreshAll() })
	if on {
		eng.Say("الدرون شغال على القرار والخامسة.")
	} else {
		eng.Say("الدرون اتقفل.")
	}
}

// ---------- hiding the built-in instruments ----------

var visIdx []int

func visPos(i int) int {
	for k, v := range visIdx {
		if v == i {
			return k
		}
	}
	return -1
}

func hiddenPath() string { return filepath.Join(dataDir(), "hidden-instruments.txt") }

func hideBuiltinDecide(sfCount int) { visIdx = engine.VisibleInsts() }

var lastInstOf = [2]int{-1, -1}

func allIdx() []int {
	v := make([]int, len(engine.Insts))
	for i := range v {
		v[i] = i
	}
	return v
}

func allPos(i int) int {
	if i >= 0 && i < len(engine.Insts) {
		return i
	}
	return -1
}

func allNames() []string {
	var o []string
	for i := range engine.Insts {
		o = append(o, fmt.Sprintf("%d. %s", i+1, engine.Insts[i].Name))
	}
	return o
}

func groupName(g int) string {
	if g == 1 {
		return "مجموعة SF2 وملفاتك"
	}
	return "الآلات الأصلية"
}

// fixHiddenInst puts the group in line with the current instrument (memory recall, songs, startup).
func fixHiddenInst() {
	with(func(st *engine.State) {
		if st.Inst >= 0 && st.Inst < len(engine.Insts) {
			if engine.InstIsMine(st.Inst) {
				engine.InstGroup = 1
			} else {
				engine.InstGroup = 0
			}
		}
	})
	visIdx = engine.VisibleInsts()
}

func hasMine() bool { return len(engine.Insts) > engine.BuiltinCount }

// switchGroup toggles between the built-in group and the user's own group, remembering the last instrument of each.
func switchGroup() {
	if !hasMine() {
		eng.Say("مفيش آلات SF2 متحمّلة. " + engine.SFSummary)
		return
	}
	var name string
	locked(func() {
		cur := eng.St.Inst
		g := engine.InstGroup
		lastInstOf[g] = cur
		ng := 1 - g
		engine.InstGroup = ng
		t := lastInstOf[ng]
		if t < 0 || t >= len(engine.Insts) || engine.InstIsMine(t) != (ng == 1) {
			t = engine.StepVisible(-1, 1)
		}
		eng.St.Inst = t
		name = groupName(ng) + "، " + engine.Insts[t].Name
	})
	visIdx = engine.VisibleInsts()
	ui(func() {
		updating = true
		instList.SetModel(instNames())
		updating = false
		refreshAll()
	})
	eng.Say(name)
}

func rhyGroupName(g int) string {
	if g == 1 {
		return "لوبات وستايلات WAV"
	}
	return "إيقاعات مدمجة"
}

var lastRhyOf = [2]int{-1, -1}
var lastRhyG = -1

// switchRhyGroup toggles between built-in rhythms and WAV loops/styles, remembering the last rhythm of each.
func switchRhyGroup() {
	var msg string
	locked(func() {
		if !engine.HasLoopRhythms() {
			msg = "مفيش لوبات أو ستايلات WAV متحمّلة. حطها في Documents\\Organa\\Loops وافتح البرنامج."
			return
		}
		g := engine.RhyGroup
		lastRhyOf[g] = eng.St.Rhy
		ng := 1 - g
		t := lastRhyOf[ng]
		engine.RhyGroup = ng
		if t < 0 || t >= len(engine.Rhythms) || !engine.RhyVisible(t) {
			t = engine.FirstInGroup(ng)
		}
		if t < 0 {
			engine.RhyGroup = g
			msg = "مفيش إيقاعات ظاهرة في المجموعة دي."
			return
		}
		eng.SetRhythm(t)
		r := eng.Rhythm()
		msg = rhyGroupName(ng) + "، " + r.Name + " " + r.Meter + "، " + itoa2(eng.St.Bpm) + " نبضة."
	})
	refreshRhythmList()
	ui(func() { refreshAll() })
	eng.Say(msg)
}

func itoa2(n int) string { return fmt.Sprint(n) }

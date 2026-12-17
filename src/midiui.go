package main

import (
	"fmt"
	"time"

	"github.com/lxn/walk"

	"organ/engine"
)

var (
	midiStatusTE *walk.TextEdit
	midiLogTE    *walk.TextEdit
	midiCombo    *walk.ComboBox
	recBtn       *walk.PushButton
	recCombo     *walk.ComboBox
)

func fillRecCombo() {
	var items []string
	for _, f := range recFiles() {
		items = append(items, recLabel(f))
	}
	if len(items) == 0 {
		items = []string{"(مفيش تسجيلات)"}
	}
	recCombo.SetModel(items)
	recCombo.SetCurrentIndex(0)
}

func midiRefresh() {
	if midiStatusTE == nil {
		return
	}
	if t := midiStatusText(); midiStatusTE.Text() != t {
		midiStatusTE.SetText(t)
	}
	if t := midiLogText(); midiLogTE.Text() != t {
		midiLogTE.SetText(t)
	}
	t := "ابدأ تسجيل الأداء (WAV)"
	if isRecording() {
		t = "وقّف التسجيل وحفظ الملف"
	}
	if recBtn.Text() != t {
		recBtn.SetText(t)
	}
}

func fillMidiCombo() {
	items := []string{"(اختار جهاز)"}
	items = append(items, midiDevices()...)
	midiCombo.SetModel(items)
	midiCombo.SetCurrentIndex(0)
	if len(items) > 1 {
		midiCombo.SetCurrentIndex(1)
	}
}

func openSelectedMidi() {
	i := midiCombo.CurrentIndex() - 1
	if i < 0 {
		eng.Say("اختار جهاز الأول من القايمة.")
		return
	}
	if e := midiOpen(i); e != "" {
		eng.Say(e)
		setStatus(e)
		return
	}
	with(func(st *engine.State) { st.MidiDev = midiName })
	m := "MIDI اتوصّل على " + midiName + ". اضغط نغمة على الكيبورد."
	eng.Say(m)
	setStatus(m)
}

func midiAutoOpen() {
	var want string
	locked(func() { want = eng.St.MidiDev })
	if want == "" {
		return
	}
	for i, n := range midiDevices() {
		if n == want {
			if e := midiOpen(i); e == "" {
				eng.Say("MIDI اتوصّل تلقائي على " + want)
				ui(func() { setStatus("MIDI اتوصّل تلقائي على " + want) })
			}
			return
		}
	}
}

func buildMidiPage(p walk.Container) {
	l, _ := walk.NewLabel(p)
	l.SetText("حالة MIDI")
	midiStatusTE, _ = walk.NewTextEdit(p)
	midiStatusTE.SetReadOnly(true)
	midiStatusTE.SetMinMaxSize(walk.Size{Height: 50}, walk.Size{Height: 80})
	midiStatusTE.SetText(midiStatusText())
	l2, _ := walk.NewLabel(p)
	l2.SetText("جهاز MIDI (كيبورد ياماها بالـ USB)")
	midiCombo, _ = walk.NewComboBox(p)
	nameAcc(midiCombo, "جهاز MIDI")
	hookEsc(midiCombo)
	fillMidiCombo()
	button(p, "حدّث قايمة الأجهزة", func() {
		fillMidiCombo()
		midiRefresh()
		eng.Say(fmt.Sprintf("لقيت %d جهاز MIDI.", len(midiDevices())))
	})
	button(p, "افتح الجهاز المختار", openSelectedMidi)
	button(p, "اقفل MIDI", func() {
		midiClose()
		with(func(st *engine.State) { st.MidiDev = "" })
		eng.Say("MIDI اتقفل.")
	})
	check(p, "اعرض الرسائل المستلمة (للتشخيص)", func(s *engine.State) bool { midiMu.Lock(); defer midiMu.Unlock(); return midiShow }, func(s *engine.State, v bool) { midiMu.Lock(); midiShow = v; midiMu.Unlock() })
	l3, _ := walk.NewLabel(p)
	l3.SetText("آخر رسائل MIDI")
	midiLogTE, _ = walk.NewTextEdit(p)
	midiLogTE.SetReadOnly(true)
	midiLogTE.SetMinMaxSize(walk.Size{Height: 80}, walk.Size{Height: 160})
	midiLogTE.SetText(midiLogText())
	check(p, "نغمات الكيبورد تتظبط على درجات المقام الحالي (بدل الأصوات العادية)", func(s *engine.State) bool { return s.MidiSnap }, func(s *engine.State, v bool) { s.MidiSnap = v })
	check(p, "عجلة البيتش بند تتحرك بربع تون (بدل انزلاق ناعم)", func(s *engine.State) bool { return s.MidiQuant }, func(s *engine.State, v bool) { s.MidiQuant = v })
	slider(p, "مدى عجلة البيتش بند بالتون (1 إلى 12 نصف تون)", 1, 12, func(s *engine.State) int { return s.MidiRange }, func(s *engine.State, v int) { s.MidiRange = v })
	slider(p, "ترانسبوز لنغمات العزف بنصف تون (من -12 إلى 12). Ctrl+[ و Ctrl+]", -12, 12, func(s *engine.State) int { return s.Trans }, func(s *engine.State, v int) { s.Trans = v })
	slider(p, "تقسيم الكيبورد MIDI: نغمات تحت الرقم دي (60 = دو الوسطى) تختار كورد المرافقة بدل ما تعزف. 0 = مقفول", 0, 108, func(s *engine.State) int { return s.MidiSplit }, func(s *engine.State, v int) {
		if v > 0 && v < 24 {
			v = 24
		}
		s.MidiSplit = v
	})
	combo(p, "الشمال (تحت نقطة التقسيم): بيعمل إيه", []string{"كورد مرافقة", "آلة بتعزف نغمات (زي كمانجا)", "الاتنين مع بعض"}, func(s *engine.State) int { return s.SplitMode }, func(s *engine.State, i int) { s.SplitMode = i })
	button(p, "اختار آلة الشمال (الافتراضي كمانجا)", pickSplitInst)
	slider(p, "أوكتاف نغمات الشمال (من -3 إلى 3)", -3, 3, func(s *engine.State) int { return s.SplitOct }, func(s *engine.State, v int) { s.SplitOct = v })
	wl := []string{"الافتراضي", "مقفول"}
	for _, c := range engine.WheelCodes {
		wl = append(wl, wheelLabel(c))
	}
	combo(p, "مفتاح البيتش بند لفوق (امسكه وانت بتعزف: الافتراضي Space)", wl, func(s *engine.State) int { return s.KeyBU }, func(s *engine.State, i int) { s.KeyBU = i })
	combo(p, "مفتاح البيتش بند لتحت (الافتراضي Shift اليمين)", wl, func(s *engine.State) int { return s.KeyBD }, func(s *engine.State, i int) { s.KeyBD = i })
	combo(p, "مفتاح المودوليشن، الفيبراتو (الافتراضي Tab)", wl, func(s *engine.State) int { return s.KeyMD }, func(s *engine.State, i int) { s.KeyMD = i })
	combo(p, "مفتاح السستين (امسكه فالنغمات اللي بتسيبها تفضل ترنّ) (الافتراضي F12)", wl, func(s *engine.State) int { return s.KeySU }, func(s *engine.State, i int) { s.KeySU = i })
	check(p, "بيدالات وأوامر MIDI تتحكم في المرافقة (64 فيل إن، 66 تشغيل وإيقاف، 67 الجزء اللي بعده، Start وStop)", func(s *engine.State) bool { return s.MidiCtl }, func(s *engine.State, v bool) { s.MidiCtl = v })
	check(p, "مع إيقاعاتي اللي سجلتها: شغّل الباص والكوردات التلقائية كمان (مقفول = الإيقاع بس زي ما عزفته)", func(s *engine.State) bool { return s.UserAcc }, func(s *engine.State, v bool) { s.UserAcc = v })
	button(p, "ميترونوم (Ctrl+Shift+M)", func() { locked(func() { eng.ToggleMetro() }) })
	button(p, "اضبط السرعة بالنقر (اضغط كذا مرة على النبضة، Ctrl+Shift+Space)", func() { locked(func() { eng.TapTempo(float64(time.Now().UnixNano()) / 1e9) }); refreshAll() })
	button(p, "محرر الإيقاع المباشر (Ctrl+E)", openEditor)
	button(p, "تعديل ضربات إيقاع محفوظ", stepEditDialog)
	button(p, "تصدير إيقاع (ملف أو WAV)", exportDialog)
	button(p, "استيراد إيقاع أو ستايل ياماها (STY)", importDialog)
	button(p, "مسح إيقاع من إيقاعاتك", deleteRhythmDialog)
	l5, _ := walk.NewLabel(p)
	l5.SetText("تسجيلاتك المحفوظة")
	recCombo, _ = walk.NewComboBox(p)
	fillRecCombo()
	button(p, "حدّث قايمة التسجيلات", func() { fillRecCombo() })
	button(p, "شغّل التسجيل المختار", func() {
		fs := recFiles()
		if i := recCombo.CurrentIndex(); i >= 0 && i < len(fs) {
			playFile(fs[i])
		}
	})
	button(p, "وقّف تشغيل التسجيل", func() { stopPlay(); eng.Say("وقفت التشغيل.") })
	recBtn = button(p, "ابدأ تسجيل الأداء (WAV)", toggleRecord)
	l4, _ := walk.NewLabel(p)
	l4.SetText("الذاكرات: Ctrl+F1 إلى F9 تفتح، وCtrl+Shift+F1 إلى F9 تحفظ. التسجيل: Ctrl+Shift+R.")
}

func wheelLabel(c string) string {
	switch c {
	case "ShiftRight":
		return "Shift اليمين"
	case "Numpad0", "Numpad1", "Numpad2":
		return "رقم " + c[6:] + " في لوحة الأرقام"
	}
	return c
}

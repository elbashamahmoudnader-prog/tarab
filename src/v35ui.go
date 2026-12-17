package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"organ/engine"

	"github.com/lxn/walk"
)

var fontSizes = []int{10, 12, 14, 16, 20, 24}
var fontNames = []string{"صغير (10)", "عادي (12)", "كبير (14)", "كبير جدا (16)", "ضخم (20)", "ضخم جدا (24)"}

func fontPath() string { return filepath.Join(dataDir(), "font-size.txt") }

func curFontSize() int {
	if b, err := os.ReadFile(fontPath()); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && v >= 8 && v <= 40 {
			return v
		}
	}
	return 0
}

func applyFontSize(n int) {
	if n <= 0 || mw == nil {
		return
	}
	f, err := walk.NewFont("Segoe UI", n, 0)
	if err != nil {
		return
	}
	mw.SetFont(f)
	if tw != nil {
		tw.SetFont(f)
	}
}

func settingsDialog() {
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return
	}
	dlg.SetTitle("الإعدادات الشاملة")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 520, Height: 420}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("كل البنود هنا بتشتغل فورا. مستوى الصوت والإيقاع في أول تبويب في الشاشة الرئيسية.")
	c, _ := walk.NewComposite(dlg)
	c.SetLayout(walk.NewHBoxLayout())
	lb, _ := walk.NewLabel(c)
	lb.SetText("حجم الخط")
	fc, _ := walk.NewComboBox(c)
	fc.SetModel(fontNames)
	cur := curFontSize()
	idx := 1
	for i, v := range fontSizes {
		if v == cur {
			idx = i
		}
	}
	fc.SetCurrentIndex(idx)
	fc.Accessibility().SetName("حجم الخط")
	fc.CurrentIndexChanged().Attach(func() {
		i := fc.CurrentIndex()
		if i >= 0 && i < len(fontSizes) {
			_ = os.WriteFile(fontPath(), []byte(strconv.Itoa(fontSizes[i])), 0o644)
			applyFontSize(fontSizes[i])
		}
	})
	button(dlg, "إخفاء الإيقاعات التقليدية أو إظهارها (يفضل المهرجانات واللوب)", func() { toggleHideRhy() })
	button(dlg, "بدّل بين الآلات الأصلية ومجموعة SF2", func() { switchGroup() })
	button(dlg, "حفظ نبرة إيقاعات الويف عند تغيير السرعة (تشغيل أو إيقاف)", func() { toggleStretch() })
	button(dlg, "ذيل أصوات SF2 (عادي، قصير، قصير جدا، أصلي)", func() { cycleTail() })
	button(dlg, "مستوى الصوت والإيقاع: رجّع للأصل", func() { balReset() })
	button(dlg, "رجّع كل الإعدادات للأصل (الذاكرات والأغاني بتفضل زي ما هي)", func() {
		locked(func() {
			d := engine.NewState()
			keep := eng.St
			d.MidiDev = keep.MidiDev
			eng.St = d
			eng.Say("رجّعت كل الإعدادات للأصل.")
		})
		ui(func() { refreshAll() })
	})
	closeBtn := button(dlg, "قفل", func() { dlg.Accept() })
	dlg.SetCancelButton(closeBtn)
	dlg.SetDefaultButton(closeBtn)
	fc.SetFocus()
	runDlg(dlg)
}

func stretchPath() string { return filepath.Join(dataDir(), "wav-stretch-off.txt") }

func loadStretch() {
	_, err := os.Stat(stretchPath())
	engine.Stretch = err != nil
}

// toggleStretch turns the pitch-preserving tempo change of WAV loops and styles on or off.
func toggleStretch() {
	engine.Stretch = !engine.Stretch
	if engine.Stretch {
		_ = os.Remove(stretchPath())
		eng.Say("تغيير السرعة من غير ما النبرة تتغير في إيقاعات الويف: شغال.")
	} else {
		_ = os.WriteFile(stretchPath(), []byte("off"), 0o644)
		eng.Say("تغيير السرعة من غير ما النبرة تتغير في إيقاعات الويف: مقفول. السرعة هتغيّر النبرة زي الأول.")
	}
}

package main

import (
	"strings"

	"github.com/lxn/walk"

	"organ/engine"
)

// maqFinder: search the maqam list by name (Ctrl+Shift+H), same pattern as the instrument finder.
func maqFinder() {
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return
	}
	dlg.SetTitle("دوّر على مقام")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 440, Height: 380}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("اكتب جزء من اسم المقام، وبعدين سهم لتحت للقايمة، وEnter يختار المقام.")
	le, _ := walk.NewLineEdit(dlg)
	le.Accessibility().SetName("اسم المقام")
	lb, _ := walk.NewListBox(dlg)
	lb.Accessibility().SetName("نتايج البحث")
	var idx []int
	refresh := func() {
		q := strings.TrimSpace(le.Text())
		idx = idx[:0]
		var rows []string
		for i, x := range engine.Maqams {
			if q == "" || strings.Contains(x.Name, q) {
				idx = append(idx, i)
				rows = append(rows, itoa(i+1)+". "+x.Name)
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
		with(func(st *engine.State) { st.Maqam = n })
		dlg.Accept()
		ui(func() { refreshAll() })
		eng.Say("المقام " + engine.Maqams[n].Name)
	}
	ok, _ := walk.NewPushButton(dlg)
	ok.SetText("اختار المقام")
	ok.Clicked().Attach(pick)
	cb, _ := walk.NewPushButton(dlg)
	cb.SetText("إلغاء")
	cb.Clicked().Attach(func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cb)
	le.SetFocus()
	runDlg(dlg)
}

const soundsHowTo = `إزاي تضيف مكتبة أصوات:

1) مكتبة SF2 (الأحسن): هات ملف SoundFont بصيغة sf2، وانسخه جوه مجلد SoundFonts. المجلد بيتفتح من قايمة ملف: "فتح مجلد SoundFonts (SF2)". افتح البرنامج تاني. كل صوت في الملف بيظهر كآلة باسم "SF2 اسم الملف: الاسم". غيّر المجموعة بـ Ctrl+Shift+B، ودوّر على آلة بالاسم بـ Ctrl+Shift+F. لو الملف ما اشتغلش، الأسباب في قايمة ملف: "حالة ملفات SF2".

2) أصوات WAV: انسخ ملفات WAV جوه مجلد Sounds. المجلد بيتفتح من قايمة ملف: "فتح مجلد الأصوات (WAV)". سمّي الملف زي oud_A3.wav عشان البرنامج يعرف النغمة. افتح البرنامج تاني، والأصوات بتظهر باسم "ملف: الاسم".

المجلدين جوه Documents\Organa. ملاحظة: استخدم بس ملفات أصوات مسموح تستخدمها وتوزعها.`

// soundsGuide: spoken short version plus a readable box with the steps, and opens the SoundFonts folder on request.
func soundsGuide() {
	eng.Say("شرح إضافة الأصوات. ملف SF2 في مجلد SoundFonts، وملفات WAV في مجلد Sounds، وبعدين افتح البرنامج تاني.")
	walk.MsgBox(mw, "إضافة مكتبة أصوات", soundsHowTo, walk.MsgBoxIconInformation)
}

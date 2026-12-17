package main

import (
	"fmt"

	"organ/engine"

	"github.com/lxn/walk"
)

func memItemText(i int) string {
	memMu.Lock()
	m := memories[i]
	memMu.Unlock()
	if !m.Used {
		if m.Name != "" {
			return fmt.Sprintf("%d. %s: فاضية", i+1, m.Name)
		}
		return fmt.Sprintf("%d. فاضية", i+1)
	}
	var d string
	locked(func() {
		s := m.S
		if s.Inst >= 0 && s.Inst < len(engine.Insts) && s.Rhy >= 0 && s.Rhy < len(engine.Rhythms) {
			d = eng.MemDesc(&s)
		}
	})
	if m.Name != "" {
		return fmt.Sprintf("%d. %s: %s", i+1, m.Name, d)
	}
	return fmt.Sprintf("%d. %s", i+1, d)
}

func memItems() []string {
	var r []string
	for i := 0; i < engine.NMem; i++ {
		r = append(r, memItemText(i))
	}
	return r
}

// memoryDialog: all 16 registrations in one list. Enter opens the one you are on.
func memoryDialog() {
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return
	}
	dlg.SetTitle("الذاكرات")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 640, Height: 520}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("اختار ذاكرة من القايمة. Enter يفتحها. الذاكرة بتحفظ الآلة والإيقاع والسرعة والمقام ومستوى الصوت والإيقاع والريفرب والكورس والهارموني والباقي. للحفظ السريع: Ctrl+Shift+F1 لـ F9، وللفتح Ctrl+F1 لـ F9.")
	lb, _ := walk.NewListBox(dlg)
	lb.Accessibility().SetName("الذاكرات")
	lb.SetModel(memItems())
	start := memCur
	if start < 0 || start >= engine.NMem {
		start = 0
	}
	lb.SetCurrentIndex(start)
	refresh := func() {
		cur := lb.CurrentIndex()
		lb.SetModel(memItems())
		lb.SetCurrentIndex(cur)
	}
	cur := func() int {
		i := lb.CurrentIndex()
		if i < 0 {
			i = 0
		}
		return i
	}
	open := button(dlg, "افتح الذاكرة دي", func() {
		i := cur()
		dlg.Accept()
		memRecall(i)
	})
	button(dlg, "احفظ الإعداد الحالي في الذاكرة دي", func() {
		i := cur()
		memSave(i)
		refresh()
		lb.SetFocus()
	})
	button(dlg, "غيّر اسم الذاكرة", func() {
		i := cur()
		memMu.Lock()
		old := memories[i].Name
		memMu.Unlock()
		if nm, ok := askMemName(dlg, "اسم الذاكرة "+itoa(i+1), old); ok {
			memMu.Lock()
			eng.MemRename(i, nm, &memories)
			memMu.Unlock()
			saveSettings()
			refresh()
		}
		lb.SetFocus()
	})
	button(dlg, "رجّع الذاكرة دي للأصل (تفضى وتتمسح)", func() {
		i := cur()
		memMu.Lock()
		eng.MemClear(i, &memories)
		memMu.Unlock()
		saveSettings()
		refresh()
		lb.SetFocus()
	})
	cb := button(dlg, "قفل", func() { dlg.Cancel() })
	lb.ItemActivated().Attach(func() {
		i := cur()
		dlg.Accept()
		memRecall(i)
	})
	dlg.SetDefaultButton(open)
	dlg.SetCancelButton(cb)
	lb.SetFocus()
	runDlg(dlg)
}


// askName: a small modal text box. Returns the text and whether it was confirmed.
func askMemName(parent walk.Form, title, cur string) (string, bool) {
	d, err := walk.NewDialog(parent)
	if err != nil {
		return "", false
	}
	d.SetTitle(title)
	d.SetLayout(walk.NewVBoxLayout())
	d.SetMinMaxSize(walk.Size{Width: 420, Height: 150}, walk.Size{})
	l, _ := walk.NewLabel(d)
	l.SetText("اكتب الاسم ثم Enter. لو سبته فاضي الاسم بيتمسح.")
	le, _ := walk.NewLineEdit(d)
	le.Accessibility().SetName("الاسم")
	le.SetText(cur)
	out, ok := "", false
	okb, _ := walk.NewPushButton(d)
	okb.SetText("احفظ الاسم")
	okb.Clicked().Attach(func() { out, ok = le.Text(), true; d.Accept() })
	cb, _ := walk.NewPushButton(d)
	cb.SetText("إلغاء")
	cb.Clicked().Attach(func() { d.Cancel() })
	d.SetDefaultButton(okb)
	d.SetCancelButton(cb)
	le.SetFocus()
	runDlg(d)
	return out, ok
}

// pickSplitInst: choose the instrument the left hand plays (all instruments, any group).
func pickSplitInst() {
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return
	}
	dlg.SetTitle("آلة الشمال")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 520, Height: 480}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("اختار الآلة اللي هتعزف بيها نغمات الشمال، وEnter للتأكيد. أول بند: تلقائي (كمانجا).")
	items := []string{"تلقائي (كمانجا)"}
	for i := range engine.Insts {
		items = append(items, fmt.Sprintf("%d. %s", i+1, engine.Insts[i].Name))
	}
	lb, _ := walk.NewListBox(dlg)
	lb.Accessibility().SetName("آلة الشمال")
	lb.SetModel(items)
	s := getst()
	lb.SetCurrentIndex(s.SplitInst)
	done := func() {
		i := lb.CurrentIndex()
		if i < 0 {
			return
		}
		with(func(st *engine.State) { st.SplitInst = i })
		dlg.Accept()
		eng.Say("آلة الشمال: " + items[i])
	}
	ok := button(dlg, "تأكيد", done)
	cb := button(dlg, "إلغاء", func() { dlg.Cancel() })
	lb.ItemActivated().Attach(done)
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cb)
	lb.SetFocus()
	runDlg(dlg)
}

// padDialog: the multi pad phrases in one list. Enter plays the one you are on.
func padDialog() {
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return
	}
	dlg.SetTitle("جمل المالتي باد")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 560, Height: 420}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("اختار جملة وEnter يشغلها. الجمل متولدة على المقام والقرار والسرعة الحاليين.")
	var items []string
	for i := 0; i < engine.NPad; i++ {
		items = append(items, fmt.Sprintf("%d. %s", i+1, engine.PadName(i)))
	}
	lb, _ := walk.NewListBox(dlg)
	lb.Accessibility().SetName("الجمل")
	lb.SetModel(items)
	lb.SetCurrentIndex(0)
	play := func() {
		if i := lb.CurrentIndex(); i >= 0 {
			locked(func() { eng.PadPlay(i) })
		}
		lb.SetFocus()
	}
	pb := button(dlg, "شغّل", play)
	button(dlg, "أوقف", func() { locked(func() { eng.PadStop() }); lb.SetFocus() })
	check(dlg, "الجمل تعزف بالآلة الحالية (مقفول = كل جملة بآلتها: ناي وعود وقانون)", func(s *engine.State) bool { return s.PadCur }, func(s *engine.State, v bool) { s.PadCur = v })
	cb := button(dlg, "قفل", func() { dlg.Cancel() })
	lb.ItemActivated().Attach(play)
	dlg.SetDefaultButton(pb)
	dlg.SetCancelButton(cb)
	lb.SetFocus()
	runDlg(dlg)
}

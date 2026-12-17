package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"organ/engine"

	"github.com/lxn/walk"
)

func kitMapPath() string { return filepath.Join(dataDir(), "sf2kits.json") }
func tailPath() string   { return filepath.Join(dataDir(), "sf2-tail.txt") }

func loadKitMap() {
	if b, err := os.ReadFile(kitMapPath()); err == nil {
		var m map[string]map[string]int
		if json.Unmarshal(b, &m) == nil {
			engine.SetSFKitSaved(m)
		}
	}
	if b, err := os.ReadFile(tailPath()); err == nil {
		if v, err := strconv.ParseFloat(strings.TrimSpace(string(b)), 64); err == nil && v >= 0 && v < 10 {
			engine.SFTail = v
		}
	}
}

func saveKitMap() {
	b, _ := json.MarshalIndent(engine.SFKitRoles(), "", " ")
	tmp := kitMapPath() + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, kitMapPath())
	}
}

func cycleTail() {
	var name string
	locked(func() { name = eng.CycleSFTail() })
	_ = os.WriteFile(tailPath(), []byte(strconv.FormatFloat(engine.SFTail, 'f', -1, 64)), 0o644)
	eng.Say("ذيل أصوات SF2: " + name + ". اضرب نغمة تاني بعد ما الصوت يتحمّل.")
}

func sfKitDialog() {
	if len(engine.SFKits) == 0 {
		eng.Say("مفيش كيتات إيقاع في ملفات SF2 المتحمّلة. لازم SF2 فيه بريسيت درامز.")
		return
	}
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return
	}
	dlg.SetTitle("كيت إيقاع من SF2")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 520, Height: 560}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("اختار الكيت، وبعدين الدور (دم، تك، تك خفيف، كا)، وبعدين الصوت من القايمة التالتة (بيتسمع لما تتحرك عليه)، واضغط اربط. الكيت بيشتغل مع كل الإيقاعات الشرقية.")
	var names []string
	for i := range engine.SFKits {
		names = append(names, engine.SFKits[i].Name)
	}
	kits, _ := walk.NewListBox(dlg)
	kits.Accessibility().SetName("الكيتات")
	kits.SetModel(names)
	kits.SetCurrentIndex(0)
	roles, _ := walk.NewListBox(dlg)
	roles.Accessibility().SetName("الأدوار")
	keys, _ := walk.NewListBox(dlg)
	keys.Accessibility().SetName("الأصوات في الكيت")
	filling := false
	curKit := func() int {
		if i := kits.CurrentIndex(); i >= 0 {
			return i
		}
		return 0
	}
	fillRoles := func() {
		n := curKit()
		labels := engine.SFKitLabels(n)
		var rows []string
		for i, r := range []string{"D", "T", "t", "k"} {
			k := engine.SFKitRoleIndex(n, r)
			cur := "مفيش"
			if k >= 0 && k < len(labels) {
				cur = labels[k]
			}
			rows = append(rows, engine.KitRoleNames[i]+": "+cur)
		}
		c := roles.CurrentIndex()
		filling = true
		roles.SetModel(rows)
		if c < 0 {
			c = 0
		}
		roles.SetCurrentIndex(c)
		filling = false
	}
	fillKeys := func() {
		n := curKit()
		filling = true
		keys.SetModel(engine.SFKitLabels(n))
		r := roles.CurrentIndex()
		if r < 0 {
			r = 0
		}
		keys.SetCurrentIndex(engine.SFKitRoleIndex(n, []string{"D", "T", "t", "k"}[r]))
		filling = false
	}
	fillRoles()
	fillKeys()
	kits.CurrentIndexChanged().Attach(func() { fillRoles(); fillKeys() })
	roles.CurrentIndexChanged().Attach(func() {
		if !filling {
			fillKeys()
		}
	})
	keys.CurrentIndexChanged().Attach(func() {
		if filling || keys.CurrentIndex() < 0 {
			return
		}
		n, k := curKit(), keys.CurrentIndex()
		locked(func() { eng.AuditionSFKey(n, k) })
	})
	bind, _ := walk.NewPushButton(dlg)
	bind.SetText("اربط الصوت ده بالدور المحدد")
	bind.Clicked().Attach(func() {
		n, r, k := curKit(), roles.CurrentIndex(), keys.CurrentIndex()
		if r < 0 || k < 0 {
			return
		}
		locked(func() { engine.SetSFKitRole(n, []string{"D", "T", "t", "k"}[r], k) })
		saveKitMap()
		fillRoles()
		eng.Say("اتربط " + engine.KitRoleNames[r])
		roles.SetFocus()
	})
	use, _ := walk.NewPushButton(dlg)
	use.SetText("استخدم الكيت ده في الإيقاع وأقفل")
	use.Clicked().Attach(func() {
		n := curKit()
		ki := engine.SFKitIndex(n)
		with(func(st *engine.State) { st.Kit = ki })
		ui(func() { refreshAll() })
		eng.Say("الكيت " + engine.Kits[ki].Name)
		dlg.Accept()
	})
	cb, _ := walk.NewPushButton(dlg)
	cb.SetText("إغلاق")
	cb.Clicked().Attach(func() { dlg.Accept() })
	dlg.SetCancelButton(cb)
	kits.SetFocus()
	runDlg(dlg)
}

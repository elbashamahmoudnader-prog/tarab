package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"organ/engine"

	"github.com/lxn/walk"
)

func dataDir() string {
	if settingsDir != "" {
		return settingsDir
	}
	return recDir()
}

// ---------- registration stepping ----------

var memCur = -1

func stepMem(d int) {
	memMu.Lock()
	var used []int
	for i := range memories {
		if memories[i].Used {
			used = append(used, i)
		}
	}
	cur := memCur
	memMu.Unlock()
	if len(used) == 0 {
		eng.Say("مفيش ذاكرات محفوظة. احفظ بـ Ctrl+Shift+F1 لحد F9.")
		return
	}
	next := used[0]
	if d > 0 {
		for _, u := range used {
			if u > cur {
				next = u
				break
			}
		}
	} else {
		next = used[len(used)-1]
		for i := len(used) - 1; i >= 0; i-- {
			if used[i] < cur {
				next = used[i]
				break
			}
		}
	}
	memRecall(next)
	ui(func() { refreshAll() })
}

// ---------- name prompt ----------

func askText(title, label string) (string, bool) {
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return "", false
	}
	dlg.SetTitle(title)
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 380, Height: 160}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText(label)
	le, _ := walk.NewLineEdit(dlg)
	le.Accessibility().SetName(title)
	ok, _ := walk.NewPushButton(dlg)
	ok.SetText("موافق")
	cancel, _ := walk.NewPushButton(dlg)
	cancel.SetText("إلغاء")
	got := false
	ok.Clicked().Attach(func() { got = true; dlg.Accept() })
	cancel.Clicked().Attach(func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cancel)
	le.SetFocus()
	runDlg(dlg)
	return strings.TrimSpace(le.Text()), got && strings.TrimSpace(le.Text()) != ""
}

// ---------- songs: a saved set of the nine performance memories ----------

type song struct {
	Name string
	Mem  [engine.NMem]engine.Memory
}

func songsPath() string { return filepath.Join(dataDir(), "songs.json") }

func loadSongs() []song {
	b, err := os.ReadFile(songsPath())
	if err != nil {
		return nil
	}
	var s []song
	if json.Unmarshal(b, &s) != nil {
		os.Rename(songsPath(), songsPath()+".bad")
		return nil
	}
	for i := range s {
		for j := range s[i].Mem {
			if s[i].Mem[j].Used {
				s[i].Mem[j].S.Sanitize()
			}
		}
	}
	return s
}

func saveSongs(s []song) {
	b, _ := json.MarshalIndent(s, "", " ")
	tmp := songsPath() + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, songsPath())
	}
}

func songLabel(s song) string {
	n := 0
	for _, m := range s.Mem {
		if m.Used {
			n++
		}
	}
	return s.Name + " (" + itoa(n) + " ذاكرة)"
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

func songsDialog() {
	songs := loadSongs()
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return
	}
	dlg.SetTitle("الأغاني")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 460, Height: 360}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("الأغنية هي مجموعة ذاكراتك التسعة (إيقاع ومقام وسرعة وآلة وجزء لكل ذاكرة). اختار أغنية بالأسهم.")
	lb, _ := walk.NewListBox(dlg)
	lb.Accessibility().SetName("قايمة الأغاني")
	refresh := func(sel int) {
		var m []string
		for _, s := range songs {
			m = append(m, songLabel(s))
		}
		lb.SetModel(m)
		if sel >= 0 && sel < len(m) {
			lb.SetCurrentIndex(sel)
		}
	}
	refresh(0)
	btn := func(t string, f func()) {
		b, _ := walk.NewPushButton(dlg)
		b.SetText(t)
		b.Clicked().Attach(f)
	}
	btn("افتح الأغنية المحددة", func() {
		i := lb.CurrentIndex()
		if i < 0 || i >= len(songs) {
			eng.Say("اختار أغنية الأول.")
			return
		}
		memMu.Lock()
		memories = songs[i].Mem
		memCur = -1
		memMu.Unlock()
		saveSettings()
		eng.Say("فتحت الأغنية " + songs[i].Name + ". Ctrl+PageDown للذاكرة اللي بعدها.")
		dlg.Accept()
		stepMem(1)
	})
	btn("احفظ ذاكراتي الحالية كأغنية جديدة", func() {
		n, ok := askText("اسم الأغنية", "اكتب اسم الأغنية واضغط Enter")
		if !ok {
			return
		}
		memMu.Lock()
		s := song{Name: n, Mem: memories}
		memMu.Unlock()
		replaced := false
		for i := range songs {
			if songs[i].Name == n {
				songs[i] = s
				replaced = true
			}
		}
		if !replaced {
			songs = append(songs, s)
		}
		sort.SliceStable(songs, func(a, b int) bool { return songs[a].Name < songs[b].Name })
		saveSongs(songs)
		refresh(0)
		eng.Say("اتحفظت الأغنية " + n)
	})
	btn("امسح الأغنية المحددة", func() {
		i := lb.CurrentIndex()
		if i < 0 || i >= len(songs) {
			return
		}
		nm := songs[i].Name
		songs = append(songs[:i], songs[i+1:]...)
		saveSongs(songs)
		refresh(i)
		eng.Say("اتمسحت الأغنية " + nm)
	})
	cb, _ := walk.NewPushButton(dlg)
	cb.SetText("إغلاق")
	cb.Clicked().Attach(func() { dlg.Accept() })
	dlg.SetCancelButton(cb)
	lb.SetFocus()
	runDlg(dlg)
}

// ---------- MIDI pedal / controller mapping ----------

func midiMapPath() string { return filepath.Join(dataDir(), "midimap.json") }

func loadMidiMap() {
	b, err := os.ReadFile(midiMapPath())
	if err != nil {
		return
	}
	var m map[string]string
	if json.Unmarshal(b, &m) == nil {
		eng.SetMidiMap(m)
	}
}

func saveMidiMap(m map[string]string) {
	b, _ := json.MarshalIndent(m, "", " ")
	tmp := midiMapPath() + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, midiMapPath())
	}
	eng.SetMidiMap(m)
}

func keyText(k string) string {
	switch {
	case strings.HasPrefix(k, "cc"):
		return "زرار أو دواسة رقم " + k[2:]
	case strings.HasPrefix(k, "pc"):
		return "تغيير صوت رقم " + k[2:]
	}
	return k
}

func midiMapDialog() {
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return
	}
	dlg.SetTitle("دواسة وأزرار MIDI")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 480, Height: 420}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("اختار الإجراء، اضغط اربط، وبعدين اضغط الدواسة أو الزرار على الكيبورد. لازم جهاز MIDI يكون مفتوح من صفحة MIDI.")
	lb, _ := walk.NewListBox(dlg)
	lb.Accessibility().SetName("قايمة الإجراءات")
	m := eng.MidiMapCopy()
	refresh := func() {
		cur := lb.CurrentIndex()
		var rows []string
		for _, a := range engine.MidiActions {
			t := "مش مربوط"
			for k, v := range m {
				if v == a.ID {
					t = keyText(k)
				}
			}
			rows = append(rows, a.Name+": "+t)
		}
		lb.SetModel(rows)
		if cur < 0 {
			cur = 0
		}
		lb.SetCurrentIndex(cur)
	}
	refresh()
	learning := false
	bind, _ := walk.NewPushButton(dlg)
	bind.SetText("اربط (اضغط الدواسة بعد ما تدوس)")
	bind.Clicked().Attach(func() {
		i := lb.CurrentIndex()
		if i < 0 || i >= len(engine.MidiActions) {
			return
		}
		act := engine.MidiActions[i]
		learning = true
		eng.Say("اضغط الدواسة أو الزرار دلوقتي.")
		eng.MidiLearn(func(key string) {
			ui(func() {
				learning = false
				for k, v := range m {
					if v == act.ID || k == key {
						delete(m, k)
					}
				}
				m[key] = act.ID
				saveMidiMap(m)
				refresh()
				lb.SetCurrentIndex(i)
				lb.SetFocus()
				eng.Say("اتربط " + act.Name + " على " + keyText(key))
			})
		})
	})
	clr, _ := walk.NewPushButton(dlg)
	clr.SetText("امسح ربط الإجراء المحدد")
	clr.Clicked().Attach(func() {
		i := lb.CurrentIndex()
		if i < 0 || i >= len(engine.MidiActions) {
			return
		}
		for k, v := range m {
			if v == engine.MidiActions[i].ID {
				delete(m, k)
			}
		}
		saveMidiMap(m)
		refresh()
		eng.Say("اتمسح الربط.")
	})
	cb, _ := walk.NewPushButton(dlg)
	cb.SetText("إغلاق")
	cb.Clicked().Attach(func() {
		if learning {
			eng.MidiLearn(nil)
		}
		dlg.Accept()
	})
	dlg.SetCancelButton(cb)
	lb.SetFocus()
	runDlg(dlg)
	if learning {
		eng.MidiLearn(nil)
	}
}

func openSoundsFolder() {
	d := filepath.Join(recDir(), "Sounds")
	os.MkdirAll(d, 0o755)
	_ = exec.Command("explorer.exe", d).Start()
	eng.Say("فتحت مجلد الأصوات. حط ملفات WAV فيه وافتح البرنامج تاني.")
}

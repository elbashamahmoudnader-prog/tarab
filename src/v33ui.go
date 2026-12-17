package main

import (
	"os"
	"path/filepath"
	"strings"

	"organ/engine"

	"github.com/lxn/walk"
)

// ---------- loop rhythms: install from the program folder, names, rename ----------

func loopsDir() string { return filepath.Join(recDir(), "Loops") }

// installBundledLoops copies the WAV loops that sit in the Loops folder next to the program into
// Documents\Organa\Loops, once per file (a file you delete does not come back).
func installBundledLoops() (copied, found int) {
	exe, err := os.Executable()
	if err != nil {
		return 0, 0
	}
	src := filepath.Join(filepath.Dir(exe), "Loops")
	dst := loopsDir()
	_ = os.MkdirAll(dst, 0o755)
	es, err := os.ReadDir(src)
	if err != nil {
		return 0, 0
	}
	listPath := filepath.Join(dst, "Organa-loops-installed.txt")
	done := map[string]bool{}
	if b, err := os.ReadFile(listPath); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			done[strings.ToLower(strings.TrimSpace(l))] = true
		}
	}
	var added []string
	for _, e := range es {
		n := e.Name()
		ln := strings.ToLower(n)
		if e.IsDir() {
			if ln == "styles" {
				c, f := installStyles(filepath.Join(src, n), filepath.Join(dst, n), done, &added)
				copied += c
				found += f
			}
			continue
		}
		if ln == "loops-sources.txt" {
			if b, err := os.ReadFile(filepath.Join(src, n)); err == nil {
				_ = os.WriteFile(filepath.Join(dst, n), b, 0o644)
			}
			continue
		}
		if !strings.HasSuffix(ln, ".wav") {
			continue
		}
		found++
		if done[ln] {
			continue
		}
		if _, err := os.Stat(filepath.Join(dst, n)); err == nil {
			added = append(added, n)
			continue
		}
		b, err := os.ReadFile(filepath.Join(src, n))
		if err != nil {
			continue
		}
		if os.WriteFile(filepath.Join(dst, n), b, 0o644) == nil {
			copied++
			added = append(added, n)
		}
	}
	if len(added) > 0 {
		f, err := os.OpenFile(listPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		if err == nil {
			for _, n := range added {
				f.WriteString(n + "\r\n")
			}
			f.Close()
		}
	}
	return copied, found
}

func loopNamesPath() string { return filepath.Join(loopsDir(), "names.txt") }

func loadLoopMeta() {
	if b, err := os.ReadFile(filepath.Join(loopsDir(), "loops-sources.txt")); err == nil {
		engine.LoopInfo = engine.ParseKV(string(b))
	}
	if b, err := os.ReadFile(loopNamesPath()); err == nil {
		engine.LoopNames = engine.ParseKV(string(b))
	}
}

func saveLoopNames() {
	var sb strings.Builder
	sb.WriteString("# اسم الإيقاع: المفتاح = الاسم. تقدر تعدّل الملف ده بنفسك وتفتح البرنامج تاني.\r\n")
	for k, v := range engine.LoopNames {
		sb.WriteString(k + " = " + v + "\r\n")
	}
	_ = os.WriteFile(loopNamesPath(), []byte(sb.String()), 0o644)
}

func renameLoopDialog() {
	s := getst()
	i := s.Rhy
	if i < 0 || i >= len(engine.Rhythms) || !strings.HasPrefix(engine.Rhythms[i].ID, "loop:") {
		eng.Say("الإيقاع الحالي مش لوب WAV. اختار إيقاع لوب الأول.")
		return
	}
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return
	}
	dlg.SetTitle("اسم الإيقاع")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 420, Height: 150}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("اكتب الاسم الجديد للإيقاع ثم Enter. لو سبته فاضي هيرجع الاسم الأصلي.")
	le, _ := walk.NewLineEdit(dlg)
	le.Accessibility().SetName("الاسم الجديد")
	le.SetText(engine.Rhythms[i].Name)
	ok, _ := walk.NewPushButton(dlg)
	ok.SetText("احفظ الاسم")
	ok.Clicked().Attach(func() {
		name := le.Text()
		dlg.Accept()
		var key string
		var done bool
		locked(func() { key, done = engine.SetLoopName(i, name) })
		if done {
			saveLoopNames()
			refreshRhythmList()
			ui(func() { refreshAll() })
			eng.Say("الاسم اتحفظ: " + engine.Rhythms[i].Name + ". المفتاح " + key + ".")
		}
	})
	cb, _ := walk.NewPushButton(dlg)
	cb.SetText("إلغاء")
	cb.Clicked().Attach(func() { dlg.Cancel() })
	dlg.SetDefaultButton(ok)
	dlg.SetCancelButton(cb)
	le.SetFocus()
	runDlg(dlg)
}

// ---------- hiding the traditional rhythms ----------

var rhyVis []int

func hiddenRhyPath() string { return filepath.Join(dataDir(), "hidden-rhythms.txt") }

func loadHideRhy() {
	b, err := os.ReadFile(hiddenRhyPath())
	engine.HideRhy = err == nil && strings.Contains(strings.ToLower(string(b)), "on")
	rhyVis = engine.VisibleRhythms()
}

func rhyPos(i int) int {
	for k, v := range rhyVis {
		if v == i {
			return k
		}
	}
	return -1
}

func toggleHideRhy() {
	on := !engine.HideRhy
	engine.HideRhy = on
	v := "off\r\n"
	if on {
		v = "on\r\n"
	}
	_ = os.WriteFile(hiddenRhyPath(), []byte(v), 0o644)
	var name string
	locked(func() {
		if !engine.RhyVisible(eng.St.Rhy) {
			eng.SetRhythm(engine.StepRhy(eng.St.Rhy, 1))
		}
		name = eng.Rhythm().Name
	})
	refreshRhythmList()
	ui(func() { refreshAll() })
	if on {
		eng.Say("الإيقاعات التقليدية اتخفت. فاضلين المهرجانات واللوب وإيقاعاتك. الإيقاع الحالي " + name + ".")
	} else {
		eng.Say("كل الإيقاعات ظهرت تاني. الإيقاع الحالي " + name + ".")
	}
}

// installStyles copies Loops\Styles\<style>\*.wav the same way (once per file, tracked by its relative path).
func installStyles(src, dst string, done map[string]bool, added *[]string) (copied, found int) {
	ds, err := os.ReadDir(src)
	if err != nil {
		return 0, 0
	}
	for _, d := range ds {
		if !d.IsDir() {
			continue
		}
		fs, _ := os.ReadDir(filepath.Join(src, d.Name()))
		for _, f := range fs {
			if f.IsDir() || !strings.HasSuffix(strings.ToLower(f.Name()), ".wav") {
				continue
			}
			found++
			rel := "Styles/" + d.Name() + "/" + f.Name()
			if done[strings.ToLower(rel)] {
				continue
			}
			target := filepath.Join(dst, d.Name(), f.Name())
			if _, err := os.Stat(target); err == nil {
				*added = append(*added, rel)
				continue
			}
			b, err := os.ReadFile(filepath.Join(src, d.Name(), f.Name()))
			if err != nil {
				continue
			}
			_ = os.MkdirAll(filepath.Join(dst, d.Name()), 0o755)
			if os.WriteFile(target, b, 0o644) == nil {
				copied++
				*added = append(*added, rel)
			}
		}
	}
	return
}

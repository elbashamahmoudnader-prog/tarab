package engine

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func writeWav(path string, secs float64, f float64) {
	n := int(secs * SR)
	b := make([]byte, 44+2*n)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+2*n))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], uint32(SR))
	binary.LittleEndian.PutUint32(b[28:], uint32(SR*2))
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(2*n))
	for i := 0; i < n; i++ {
		v := int16(12000 * math.Sin(2*math.Pi*f*float64(i)/SR))
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(v))
	}
	os.WriteFile(path, b, 0o644)
}

func TestLoopRhythm(t *testing.T) {
	d := t.TempDir()
	writeWav(filepath.Join(d, "Maqsum_100bpm_2bars_A.wav"), 4.8, 200)
	writeWav(filepath.Join(d, "Maqsum_100bpm_2bars_B.wav"), 4.8, 400)
	writeWav(filepath.Join(d, "Maqsum_100bpm_fill.wav"), 2.4, 600)
	writeWav(filepath.Join(d, "Maqsum_100bpm_end.wav"), 2.4, 800)
	writeWav(filepath.Join(d, "rhythm 2.wav"), 3.84, 300) // no tokens: tempo guess
	loopOnce = sync.Once{}
	n0 := len(Rhythms)
	names, lg := LoadLoopFolder(d)
	t.Log(names, lg)
	if len(names) != 2 || len(Rhythms) != n0+2 {
		t.Fatal("expected 2 loop rhythms")
	}
	e := New()
	idx := -1
	for i := range Rhythms {
		if Rhythms[i].ID == "loop:maqsum" {
			idx = i
		}
	}
	e.mu.Lock()
	e.ChangeRhythm(idx)
	_ = e.StateText()
	e.St.Intro = false
	e.ToggleArranger(true)
	e.mu.Unlock()
	out := make([]float32, 2*4410)
	dom := func() (float64, bool) {
		e.Render(out)
		var s float64
		for _, v := range out {
			s += float64(v) * float64(v)
		}
		return s, s > 0
	}
	for i := 0; i < 20; i++ { // 2 s
		if _, ok := dom(); !ok {
			t.Fatal("silent while looping")
		}
	}
	e.mu.Lock()
	e.SetVariation("B")
	e.RequestFill()
	e.mu.Unlock()
	for i := 0; i < 50; i++ { // pass the bar end
		dom()
	}
	e.mu.Lock()
	part := e.lp.part
	e.mu.Unlock()
	t.Log("part after fill+B request:", part)
	e.mu.Lock()
	e.RequestEnding()
	e.mu.Unlock()
	for i := 0; i < 200 && e.St.RhythmOn; i++ {
		dom()
	}
	if e.St.RhythmOn {
		t.Fatal("ending did not stop")
	}
}

func TestLoopBundle(t *testing.T) {
	d := t.TempDir()
	for _, p := range []string{"p1", "p2"} {
		fs, _ := filepath.Glob("/tmp/nat/loopsb/" + p + "/*.wav")
		for _, f := range fs {
			b, _ := os.ReadFile(f)
			os.WriteFile(filepath.Join(d, filepath.Base(f)), b, 0o644)
		}
	}
	loopOnce = sync.Once{}
	n0 := len(Rhythms)
	names, lg := LoadLoopFolder(d)
	t.Log(names, "\n"+lg)
	if len(names) != 11 {
		t.Fatal("expected 11")
	}
	LoopInfo = ParseKV("e03 | rhythm17 A")
	e := New()
	out := make([]float32, 2*4410)
	for i := n0; i < len(Rhythms); i++ {
		e.mu.Lock()
		e.St.Intro = false
		e.ChangeRhythm(i)
		w := e.RhythmWords(&Rhythms[i])
		e.ToggleArranger(true)
		e.mu.Unlock()
		var s float64
		for k := 0; k < 30; k++ {
			e.Render(out)
			for _, v := range out {
				s += float64(v) * float64(v)
			}
		}
		if s == 0 {
			t.Fatal("silent", Rhythms[i].Name)
		}
		e.mu.Lock()
		e.ToggleArranger(true)
		e.mu.Unlock()
		t.Log(Rhythms[i].Name, Rhythms[i].Bpm, w)
	}
	HideRhy = true
	v := VisibleRhythms()
	t.Log("visible with hide:", len(v), "of", len(Rhythms))
	HideRhy = false
	SetLoopName(n0, "اسمي")
	if Rhythms[n0].Name != "اسمي" {
		t.Fatal("rename")
	}
}

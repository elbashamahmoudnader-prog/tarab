package engine

import (
	"math"
	"testing"
)

func renderN(e *Engine, blocks int) []float32 {
	var all []float32
	for i := 0; i < blocks; i++ {
		b := make([]float32, 512)
		e.Render(b)
		all = append(all, b...)
	}
	return all
}

func TestSplitInstrument(t *testing.T) {
	e := New()
	e.St.MidiSplit = 60
	e.St.SplitMode = 1
	e.St.Harm = "off"
	ch := e.St.ChordDeg
	e.MidiEvent(0x90, 48, 100)
	e.mu.Lock()
	if _, ok := e.keys["Lmidi48"]; !ok {
		t.Fatal("no left voice")
	}
	if e.St.ChordDeg != ch {
		t.Fatal("mode 1 must not change chord")
	}
	if e.SplitInstIdx() < 0 || e.SplitInstIdx() >= len(Insts) {
		t.Fatal("bad inst")
	}
	e.mu.Unlock()
	renderN(e, 4)
	e.MidiEvent(0x80, 48, 0)
	e.mu.Lock()
	if _, ok := e.keys["Lmidi48"]; ok {
		t.Fatal("not released")
	}
	e.mu.Unlock()
	// mode 0 = old behaviour, no left voice
	e.St.SplitMode = 0
	e.MidiEvent(0x90, 55, 100)
	if _, ok := e.keys["Lmidi55"]; ok {
		t.Fatal("mode 0 plays")
	}
	e.MidiEvent(0x80, 55, 0)
	// both
	e.St.SplitMode = 2
	e.St.SplitInst = 3
	if e.SplitInstIdx() != 2 {
		t.Fatal("explicit inst")
	}
	e.MidiEvent(0x90, 50, 90)
	if _, ok := e.keys["Lmidi50"]; !ok {
		t.Fatal("mode 2 no voice")
	}
	e.MidiEvent(0xB0, 123, 0)
	if _, ok := e.keys["Lmidi50"]; ok {
		t.Fatal("all-off missed left")
	}
	// right hand above split still plays normally
	e.MidiEvent(0x90, 72, 100)
	if _, ok := e.keys["midi72"]; !ok {
		t.Fatal("right hand")
	}
}

func TestModWheel(t *testing.T) {
	e := New()
	e.MidiEvent(0xB0, 1, 127)
	if math.Abs(ModCents-ModMaxCents) > 1e-9 {
		t.Fatal(ModCents)
	}
	e.MidiEvent(0x90, 72, 100)
	a := renderN(e, 40)
	for _, v := range a {
		if v != v {
			t.Fatal("nan")
		}
	}
	e.MidiEvent(0x80, 72, 0)
	renderN(e, 40)
	e.MidiEvent(0xB0, 1, 0)
	if ModCents != 0 {
		t.Fatal("not reset")
	}
	// vibrato changes the waveform vs. no vibrato
	e2 := New()
	e2.MidiEvent(0x90, 72, 100)
	b := renderN(e2, 40)
	diff := 0.0
	for i := range a {
		diff += math.Abs(float64(a[i] - b[i]))
	}
	if diff < 1 {
		t.Fatal("wheel had no effect", diff)
	}
}

func TestBendQuarter(t *testing.T) {
	e := New()
	e.St.MidiQuant = true
	e.St.MidiRange = 1
	e.MidiEvent(0xE0, 0, 0x7F) // full up
	e.mu.Lock()
	off := e.midiOff()
	e.mu.Unlock()
	if math.Abs(off-2) > 0.01 { // range 1 tone = 2 quarter-tone steps
		t.Fatal(off)
	}
}

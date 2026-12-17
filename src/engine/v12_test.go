package engine

import (
	"fmt"
	"math"
	"testing"
)

func TestMaqamSums(t *testing.T) {
	for _, m := range Maqams {
		s := 0
		for _, i := range m.IV {
			s += i
		}
		if s != 24 {
			t.Fatal(m.ID, s)
		}
		if _, ok := Prog[m.ID]; !ok {
			t.Fatal("prog", m.ID)
		}
	}
}

func TestPersist(t *testing.T) {
	e := New()
	e.St.Maqam = 9
	e.St.Inst = 3
	e.St.Rhy = 5
	e.St.Bpm = 77
	e.St.MidiSnap = true
	var mem [NMem]Memory
	e.MemSave(2, &mem)
	b := e.SnapshotJSON(&mem)
	s, ok := ParseSaved(b)
	if !ok || s.S.Maqam != 9 || s.S.Bpm != 77 || !s.S.MidiSnap || !s.Mem[2].Used || s.Mem[2].S.Inst != 3 {
		t.Fatal("roundtrip", ok, s.S.Maqam)
	}
	// garbage values are repaired, not crashed on
	s2, ok := ParseSaved([]byte(`{"S":{"Maqam":99,"Inst":-4,"Rhy":9999,"Bpm":5,"Harm":"x","ChordDeg":0,"Variation":"Z"},"Mem":[{"Used":true,"S":{"Maqam":50}}]}`))
	if !ok || s2.S.Maqam != 0 || s2.S.Rhy != 0 || s2.S.ChordDeg != 1 || s2.Mem[0].S.Maqam != 0 {
		t.Fatal("sanitize")
	}
	if _, ok := ParseSaved([]byte("not json")); ok {
		t.Fatal("bad json accepted")
	}
	f := New()
	f.St.Maqam = 1
	f.MemRecall(2, &mem)
	if f.St.Maqam != 9 || f.St.Inst != 3 || f.St.Rhy != 5 {
		t.Fatal("recall", f.St.Maqam, f.St.Inst, f.St.Rhy)
	}
	f.MemRecall(7, &mem) // empty slot: no change, no panic
	if f.St.Maqam != 9 {
		t.Fatal("empty recall changed state")
	}
}

func TestMidi(t *testing.T) {
	e := New()
	e.St.Inst = idxInst("organ")
	e.St.Rev = 0
	e.St.Port = 0
	seg := func(sec float64) []float32 { b := make([]float32, 2*int(sec*44100)); e.Render(b); return b }
	e.MidiEvent(0x90, 69, 100)
	f0 := zc(seg(0.5))
	e.MidiEvent(0xE0, 0, 0x7F) // full bend up: +2 semitones
	seg(0.2)
	f1 := zc(seg(0.5))
	e.MidiEvent(0xE0, 0, 0x40) // center
	seg(0.2)
	f2 := zc(seg(0.5))
	e.MidiEvent(0xE0, 0x00, 0x50) // about +0.5 -> +1 tone... quantized quarter steps
	seg(0.2)
	f3 := zc(seg(0.5))
	e.MidiEvent(0x80, 69, 0)
	seg(1.5)
	fmt.Printf("midi A4: %.0f  bend+: %.0f (ratio %.3f, want ~1.122)  center %.0f  half %.0f (ratio %.3f)\n", f0, f1, f1/f0, f2, f3, f3/f0)
	if math.Abs(f1/f0-1.1225) > 0.03 || math.Abs(f2/f0-1) > 0.02 {
		t.Fatal("bend")
	}
	if len(e.keys) != 0 {
		t.Fatal("leak", len(e.keys))
	}
	// snap: rast on C, midi E (64 -> step 8) goes to half-flat (7)
	e.St.Maqam = 0
	e.St.Tonic = 0
	if g := MidiSnapStep(&e.St, 8); g != 7 {
		t.Fatal("snap", g)
	}
	// junk must not panic
	for b := 0; b < 256; b++ {
		e.MidiEvent(byte(b), 200, 200)
		e.MidiEvent(byte(b), 0, 0)
	}
	e.MidiEvent(0xB0, 123, 0)
	seg(0.5)
}

func idxInst(id string) int {
	for k := range Insts {
		if Insts[k].ID == id {
			return k
		}
	}
	return 0
}

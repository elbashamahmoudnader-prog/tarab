package engine

import (
	"math"
	"testing"
)

func TestPads(t *testing.T) {
	for m := range Maqams {
		for i := 0; i < NPad; i++ {
			e := New()
			e.St.Maqam = m
			e.St.Bpm = 100
			e.PadPlay(i)
			evs := parsePad(Pads[i], 0)
			if len(evs) < 8 {
				t.Fatal("pad too short", i, len(evs))
			}
			nv := len(e.padV)
			if Pads[i].Kind == "mel" && nv == 0 {
				t.Fatal("no voices", i)
			}
			out := renderN(e, 200)
			peak := 0.0
			for _, v := range out {
				if v != v || math.IsInf(float64(v), 0) {
					t.Fatal("bad sample")
				}
				if a := math.Abs(float64(v)); a > peak {
					peak = a
				}
			}
			if peak < 0.001 {
				t.Fatal("silent pad", i, m)
			}
		}
	}
	e := New()
	e.PadPlay(0)
	e.PadStop()
	if len(e.padV) != 0 {
		t.Fatal("stop")
	}
	e.PadStep(-1)
	if e.PadCur != NPad-1 {
		t.Fatal("step", e.PadCur)
	}
	// pad 4 has 16 trill notes + 3
	if n := len(parsePad(Pads[3], 0)); n != 18 {
		t.Fatal(n)
	}
}

func TestWheelKeys(t *testing.T) {
	e := New()
	e.St.MidiRange = 2
	e.KeyDown("KeyA", false, false)
	e.KeyDown("Space", false, false) // bend up held
	if !e.wheel[0] {
		t.Fatal("not held")
	}
	var last float64
	for i := 0; i < 60; i++ {
		e.Render(make([]float32, 1024))
		e.mu.Lock()
		if e.midiBend < last-1e-12 {
			t.Fatal("not rising")
		}
		last = e.midiBend
		e.mu.Unlock()
	}
	if last < 0.4 || last > 1 {
		t.Fatal("ramp", last)
	}
	// continuous: values in between, not a step
	e.mu.Lock()
	vs := e.keys["KeyA"]
	pt := vs[0].pt
	e.mu.Unlock()
	if pt <= 0 {
		t.Fatal("pitch not bent", pt)
	}
	e.KeyUp("Space")
	for i := 0; i < 80; i++ {
		e.Render(make([]float32, 1024))
	}
	e.mu.Lock()
	if e.midiBend != 0 || e.kbBendOn {
		t.Fatal("no spring back", e.midiBend)
	}
	e.mu.Unlock()
	// down
	e.KeyDown("ShiftRight", false, false)
	for i := 0; i < 30; i++ {
		e.Render(make([]float32, 1024))
	}
	e.mu.Lock()
	if e.midiBend >= 0 {
		t.Fatal("not down")
	}
	e.mu.Unlock()
	e.KeyUp("ShiftRight")
	// mod
	e.KeyDown("Tab", false, false)
	for i := 0; i < 40; i++ {
		e.Render(make([]float32, 1024))
	}
	if ModCents < 0.9*ModMaxCents {
		t.Fatal("mod", ModCents)
	}
	e.KeyUp("Tab")
	for i := 0; i < 40; i++ {
		e.Render(make([]float32, 1024))
	}
	if ModCents != 0 {
		t.Fatal("mod stays", ModCents)
	}
	// remap + off
	e.St.KeyBU = 1
	if e.St.WheelKeyName(0) != "" {
		t.Fatal("off")
	}
	e.St.KeyMD = 2 + 6 // Numpad0
	if e.St.WheelKeyName(2) != "Numpad0" {
		t.Fatal(e.St.WheelKeyName(2))
	}
	// Space is free for status when unbound
	e.KeyDown("Space", false, false)
	// a bound key never plays a note
}

func TestKeyboardSplit(t *testing.T) {
	e := New()
	e.St.SplitMode = 1
	e.KeyDown("KeyZ", false, false)
	e.mu.Lock()
	if _, ok := e.keys["LKeyZ"]; !ok {
		t.Fatal("no left voice")
	}
	if _, ok := e.keys["KeyZ"]; ok {
		t.Fatal("main voice too")
	}
	e.mu.Unlock()
	e.KeyDown("KeyA", false, false) // right hand normal
	e.mu.Lock()
	if _, ok := e.keys["KeyA"]; !ok {
		t.Fatal("right")
	}
	e.mu.Unlock()
	e.KeyUp("KeyZ")
	e.mu.Lock()
	if _, ok := e.keys["LKeyZ"]; ok {
		t.Fatal("left not released")
	}
	e.mu.Unlock()
	e.SplitModeStep()
	e.SplitModeStep() // back to 0
	e.SplitOctStep(1)
	e.SplitPointStep(1)
	if e.St.MidiSplit != 60 {
		t.Fatal(e.St.MidiSplit)
	}
	e.SplitPointStep(1)
	if e.St.MidiSplit != 61 {
		t.Fatal(e.St.MidiSplit)
	}
	e.SplitInstStep(-1)
	if e.St.SplitInst != len(Insts) {
		t.Fatal(e.St.SplitInst)
	}
}

func TestKeyboardSustain(t *testing.T) {
	e := New()
	e.KeyDown("Enter", false, false)
	e.KeyDown("KeyA", false, false)
	e.mu.Lock()
	vs := e.keys["KeyA"]
	e.mu.Unlock()
	if len(vs) == 0 {
		t.Fatal("no voice")
	}
	e.KeyUp("KeyA")
	renderN(e, 20)
	if vs[0].relAt >= 0 {
		t.Fatal("released despite sustain")
	}
	e.KeyUp("Enter")
	if vs[0].relAt < 0 {
		t.Fatal("not released after pedal up")
	}
	// without the pedal, release is immediate
	e.KeyDown("KeyS", false, false)
	vs2 := e.keys["KeyS"]
	e.KeyUp("KeyS")
	if vs2[0].relAt < 0 {
		t.Fatal("no release")
	}
}

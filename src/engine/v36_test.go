package engine

import (
	"os"
	"testing"
)

func TestStyleReal(t *testing.T) {
	if _, err := os.Stat("/tmp/styles"); err != nil {
		t.Skip("no styles")
	}
	names, lg := LoadStyleFolder("/tmp/styles")
	t.Log(names, "\n"+lg)
	if len(names) != 14 {
		t.Fatal("styles", len(names))
	}
	idx := -1
	for i := range Rhythms {
		if Rhythms[i].ID == "loop:style-laf modern" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("no LAF")
	}
	e := New()
	out := make([]float32, 2*4410)
	step := func(sec float64) {
		for i := 0; i < int(sec*10); i++ {
			e.Render(out)
		}
	}
	e.mu.Lock()
	e.ChangeRhythm(idx)
	e.St.Intro = true
	e.St.Bpm = 90
	e.ToggleArranger(true)
	ls := e.loopSetNow()
	t.Log("start part", e.lp.part, ls.summary(), "nbars V1", ls.nbars["A"], "intro", ls.nbars["intro"])
	e.mu.Unlock()
	rec := func(tag string) {
		e.mu.Lock()
		t.Logf("%s: part=%s once=%v pos=%.2fs bar=%d var=%s on=%v", tag, e.lp.part, e.lp.once, e.lp.pos/SR, e.lp.bar, e.St.Variation, e.St.RhythmOn)
		e.mu.Unlock()
	}
	rec("t0")
	step(10.7)
	rec("after intro (expect A)")
	step(1.0)
	e.mu.Lock()
	e.SetVariation("C")
	e.mu.Unlock()
	step(3)
	rec("C requested at ~1s in A (expect fill3 or C)")
	step(1.5)
	rec("later")
	e.mu.Lock()
	e.RequestFill()
	e.mu.Unlock()
	step(3.2)
	rec("after manual fill")
	e.mu.Lock()
	e.RequestEnding()
	e.mu.Unlock()
	step(2.8)
	rec("ending requested")
	step(3)
	rec("end done (expect off)")
	for i := range Rhythms {
		if Rhythms[i].ID == "loop:style-live katakofti" {
			e.mu.Lock()
			e.ChangeRhythm(i)
			e.St.Intro = false
			e.ToggleArranger(true)
			e.RequestEnding()
			e.mu.Unlock()
			step(2.8)
			rec("KATAKOFTI end 2 bars, at 2.8s (expect still end)")
			step(3)
			rec("KATAKOFTI +5.8s (expect off)")
			step(0.5)
			rec("KATAKOFTI +6.3s (expect off)")
		}
	}
	for _, id := range []string{"loop:style-live laff", "loop:style-notempo style"} {
		for i := range Rhythms {
			if Rhythms[i].ID == id {
				ls := LoopSets[id]
				t.Log(id, "bpm", ls.bpm, "guess", ls.guess, "nEnd", ls.nEnd, "nFill", ls.nFill, "bars end2", ls.nbars["end2"], "end", ls.nbars["end"])
				e.mu.Lock()
				e.ChangeRhythm(i)
				e.St.Intro = false
				e.ToggleArranger(true)
				e.CycleEnd()
				e.RequestEnding()
				e.mu.Unlock()
				step(8.5)
				rec(id + " end2 at 8.5s (expect end2 playing)")
				step(3)
				rec(id + " +11.5s")
				step(0.7)
				rec(id + " +12.2s (expect off)")
			}
		}
	}
}

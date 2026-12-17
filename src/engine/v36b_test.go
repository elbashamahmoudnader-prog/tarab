package engine

import (
	"os"
	"testing"
)

func TestStyleEnds(t *testing.T) {
	if _, err := os.Stat("/tmp/styles"); err != nil {
		t.Skip()
	}
	LoadStyleFolder("/tmp/styles")
	id := "loop:style-live live"
	ls := LoopSets[id]
	if ls == nil || ls.nEnd != 2 {
		t.Fatal("no live")
	}
	idx := 0
	for i := range Rhythms {
		if Rhythms[i].ID == id {
			idx = i
		}
	}
	out := make([]float32, 2*4410)
	for sel := 0; sel < 2; sel++ {
		e := New()
		e.mu.Lock()
		e.ChangeRhythm(idx)
		e.St.Intro, e.St.Bpm = false, 90
		e.ToggleArranger(true)
		if sel == 1 {
			e.CycleEnd()
		}
		e.mu.Unlock()
		for i := 0; i < 5; i++ {
			e.Render(out)
		}
		e.mu.Lock()
		e.RequestEnding()
		e.mu.Unlock()
		// ending starts at bar line 2.667s, lasts nbars*2.667
		on, part, first := 0.0, "", ""
		for i := 0; i < 300; i++ {
			e.Render(out)
			e.mu.Lock()
			if first == "" && e.lp.once {
				first = e.lp.part
			}
			if e.St.RhythmOn {
				on = float64(i+1) / 10
				part = e.lp.part
			}
			e.mu.Unlock()
		}
		t.Logf("sel=%d ending part=%s, rhythm stopped after %.1fs from request (expect %s)", sel, first, on+0.5, map[int]string{0: "2.7+8.0=10.7 (END 3 bars)", 1: "2.7+5.3=8.0 (END2 2 bars)"}[sel])
		_ = part
	}
}

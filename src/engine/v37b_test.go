package engine

import (
	"math"
	"os"
	"testing"
	"time"
)

func TestStyleTempo(t *testing.T) {
	if _, err := os.Stat("/tmp/styles"); err != nil {
		t.Skip()
	}
	LoadStyleFolder("/tmp/styles")
	id := "loop:style-live live"
	idx := 0
	for i := range Rhythms {
		if Rhythms[i].ID == id {
			idx = i
		}
	}
	out := make([]float32, 2*4410)
	for _, bpm := range []int{90, 70, 120, 150} {
		e := New()
		e.mu.Lock()
		e.ChangeRhythm(idx)
		e.St.Bpm, e.St.Intro = bpm, true
		e.ToggleArranger(true)
		e.mu.Unlock()
		var sum float64
		n := 0
		sw := -1.0
		t0 := time.Now()
		for i := 0; i < 250; i++ { // 25 s
			e.Render(out)
			for _, v := range out {
				sum += float64(v) * float64(v)
				n++
			}
			e.mu.Lock()
			if sw < 0 && !e.lp.once {
				sw = float64(i+1) / 10
			}
			e.mu.Unlock()
		}
		el := time.Since(t0).Seconds()
		t.Logf("bpm %d: intro (4 bars) ended at %.1fs (expect %.1f), rms %.4f, render CPU %.2fs for 25s audio", bpm, sw, 4*4*60/float64(bpm), math.Sqrt(sum/float64(n)), el)
	}
}

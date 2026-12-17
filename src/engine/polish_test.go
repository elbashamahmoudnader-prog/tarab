package engine

import (
	"fmt"
	"math"
	"testing"
)

func TestPolish(t *testing.T) {
	show := map[string]bool{"maqsum": true, "mahr1": true}
	for i := 17; i < len(Rhythms); i++ {
		r := &Rhythms[i]
		e := New()
		e.SetRhythm(i)
		e.St.ClapMode = 1
		e.StartArranger(true, true)
		buf := make([]float32, 2*4410)
		var seq []string
		last, lastv := "", ""
		sec := 0.0
		step := 0
		endReq := false
		for sec < 70 && !(endReq && !e.St.RhythmOn) {
			e.Render(buf)
			sec += 0.1
			for _, v := range buf {
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					t.Fatalf("%s NaN", r.ID)
				}
			}
			ph := e.sch.phase
			if ph != last || (ph == "A" || ph == "B" || ph == "C" || ph == "D") && e.sch.step == 0 && e.sch.mainBar != step {
				step = e.sch.mainBar
				last = ph
				seq = append(seq, ph)
				if e.sch.plan != nil && r.Midi == "" {
					p := e.sch.plan
					n := len(p.Drum)
					for k, s := range p.Lay {
						if len(s) != n {
							t.Fatalf("%s %s lay %s len %d != %d", r.ID, ph, k, len(s), n)
						}
					}
					prev := -1
					for _, b := range p.Bass {
						if b.Step < prev || b.Step >= n {
							t.Fatalf("%s %s bass order", r.ID, ph)
						}
						prev = b.Step
					}
					if show[r.ID] && ph+p.Drum != lastv {
						lastv = ph + p.Drum
						fmt.Printf("%s %-9s %s\n", r.ID, ph, p.Drum)
					}
				}
			}
			switch {
			case sec > 6 && sec < 6.2:
				e.SetVariation("B")
			case sec > 12 && sec < 12.2:
				e.RequestFill()
			case sec > 15 && sec < 15.2:
				e.SetVariation("C")
			case sec > 24 && sec < 24.2:
				e.SetVariation("D")
			case sec > 33 && sec < 33.2:
				e.StepVariation(-1)
			case sec > 40 && !endReq:
				endReq = true
				e.RequestEnding()
			}
		}
		if e.St.RhythmOn {
			t.Fatalf("%s did not end", r.ID)
		}
		fmt.Println(r.ID, len(seq), seq[:min(len(seq), 12)])
	}
}

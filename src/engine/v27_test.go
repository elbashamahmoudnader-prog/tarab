package engine

import (
	"math"
	"math/rand"
	"testing"
)

func TestListener(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	ok1, ok3, tot := 0, 0, 0
	miss := map[string]int{}
	for m := range Maqams {
		for tn := 0; tn < 24; tn += 2 {
			sc := ScaleSteps(m, tn)
			var ns []lnote
			// a melodic random walk over 2 octaves of the scale, ending on the tonic
			d := 0
			tt := 0.0
			for i := 0; i < 30; i++ {
				d += rng.Intn(5) - 2
				if d < -2 {
					d = -2
				}
				if d > 9 {
					d = 9
				}
				ns = append(ns, lnote{mod(DegreeToStep(d, m, tn), 24), tt})
				tt += 0.4
			}
			ns = append(ns, lnote{mod(sc[0], 24), tt})
			gs, _, _ := detectMaqam(ns, tt)
			tot++
			if gs[0].m == m && gs[0].t == tn {
				ok1++
			} else {
				miss[Maqams[m].ID+">"+Maqams[gs[0].m].ID]++
			}
			for i := 0; i < 3; i++ {
				if gs[i].m == m && gs[i].t == tn {
					ok3++
					break
				}
			}
		}
	}
	t.Logf("top1 %d/%d top3 %d/%d misses %v", ok1, tot, ok3, tot, miss)
	if float64(ok3)/float64(tot) < 0.8 {
		t.Fatal("too low")
	}
}

func TestTempoDroneGuide(t *testing.T) {
	e := New()
	clk := 0.0
	e.Clock = func() float64 { return clk }
	e.St.Mode = "chromatic"
	for i := 0; i < 12; i++ {
		clk = float64(i) * 0.5 // 120 bpm
		e.listen("KeyA", i%5, 0)
	}
	e.TempoFromPlaying()
	if e.St.Bpm < 118 || e.St.Bpm > 122 {
		t.Fatal(e.St.Bpm)
	}
	e.St.Drone = 6
	e.droneTick()
	if len(e.dr.voices) == 0 {
		t.Fatal("no drone")
	}
	t.Log(e.GuideText())
	e.St.Mode = "maqam"
	n := len(e.lis.notes)
	e.listen("KeyA", 3, 0)
	if len(e.lis.notes) != n {
		t.Fatal("maqam mode should not feed the listener")
	}
	buf := make([]float32, 4096)
	e.Render(buf)
	_ = math.Pi
}

package engine

import (
	"math"
	"testing"
)

func zcFreq(x []float32) float64 {
	n := 0
	for i := 1; i < len(x); i++ {
		if (x[i-1] < 0) != (x[i] < 0) {
			n++
		}
	}
	return float64(n) / 2 / (float64(len(x)) / SR)
}

func TestWSOLA(t *testing.T) {
	L := 470401
	buf := make([]float32, L)
	for i := range buf {
		buf[i] = 0.5 * float32(math.Sin(2*math.Pi*220*float64(i)/SR))
	}
	for _, rate := range []float64{0.6, 0.8, 1.2, 1.5, 2} {
		var w wsolaState
		w.reset()
		out := make([]float32, 176400)
		a := 1000.0
		for i := range out {
			out[i] = w.next(buf, true, a)
			a += rate
		}
		f := zcFreq(out[4000:])
		var mx float64
		mi := 0
		for i := 1; i < len(out); i++ {
			if d := math.Abs(float64(out[i] - out[i-1])); d > mx {
				mx = d
				mi = i
			}
		}
		t.Logf("at %d", mi)
		t.Logf("rate %.1f: pitch %.1f Hz (source 220, varispeed would be %.0f), max step %.3f (source max %.3f)", rate, f, 220*rate, mx, 0.5*2*math.Pi*220/SR)
		if math.Abs(f-220) > 4 {
			t.Fatal("pitch changed")
		}
	}
	// clicks every 0.25 s: spacing in the output must be 0.25/rate
	for i := range buf {
		buf[i] = 0
		if i%11025 < 40 {
			buf[i] = 0.9 * float32(math.Sin(float64(i%11025)*0.3))
		}
	}
	for _, rate := range []float64{0.7, 1.4} {
		var w wsolaState
		w.reset()
		out := make([]float32, 264600)
		a := 0.0
		for i := range out {
			out[i] = w.next(buf, true, a)
			a += rate
		}
		var pk []int
		last := -99999
		for i, v := range out {
			if math.Abs(float64(v)) > 0.3 && i-last > 2205 {
				pk = append(pk, i)
				last = i
			}
		}
		if len(pk) < 4 {
			t.Fatal("clicks lost", len(pk))
		}
		sp := float64(pk[len(pk)-1]-pk[1]) / float64(len(pk)-2) / SR
		t.Logf("rate %.1f: %d clicks in 6 s, spacing %.4f s (expect %.4f)", rate, len(pk), sp, 0.25/rate)
	}
}

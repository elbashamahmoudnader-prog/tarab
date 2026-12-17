package engine

import (
	"math"
	"math/rand"
	"testing"
)

// synthetic drum loop: 8 hits per 2 s (every 0.25 s), each a decaying burst of noise and a low tone
func drumLoop() []float32 {
	sr := int(SR)
	L := 2 * sr
	buf := make([]float32, L+1)
	r := rand.New(rand.NewSource(3))
	for h := 0; h < 8; h++ {
		st := h * sr / 4
		for i := 0; i < sr/5 && st+i < L; i++ {
			env := math.Exp(-float64(i) / 2200)
			n := r.Float64()*2 - 1
			buf[st+i] += float32(0.8 * env * (0.6*n + 0.4*math.Sin(2*math.Pi*180*float64(i)/SR)))
		}
	}
	buf[L] = buf[0]
	return buf
}

func runStretch(buf []float32, rate float64, guard bool, secs int) []float32 {
	var w wsolaState
	w.reset()
	out := make([]float32, secs*int(SR))
	a := 0.0
	L := float64(len(buf) - 1)
	for i := range out {
		if guard {
			w.rate = rate
		}
		out[i] = w.next(buf, true, a)
		a += rate
		if a >= L {
			a -= L
			w.prevC -= len(buf) - 1
		}
	}
	return out
}

func TestSlowHitsNotRepeated(t *testing.T) {
	buf := drumLoop()
	for _, rate := range []float64{0.5, 0.7, 0.9} {
		secs := 8
		exp := int(float64(secs) * rate * 4) // hits per output second = 4*rate
		for _, guard := range []bool{false, true} {
			out := runStretch(buf, rate, guard, secs)
			o := findOnsets(append(out, 0)) // reuse the detector on the output
			// count hits after the first second
			n := 0
			for _, p := range o {
				if p > int(SR) {
					n++
				}
			}
			expAfter := exp - int(rate*4)
			var mx float64
			for i := 1; i < len(out); i++ {
				if d := math.Abs(float64(out[i] - out[i-1])); d > mx {
					mx = d
				}
			}
			t.Logf("rate %.1f guard=%v: %d hits after 1 s (ideal %d), max step %.2f", rate, guard, n, expAfter, mx)
			if guard && (n < expAfter-1 || n > expAfter+1) {
				t.Fatalf("hit count off: %d vs %d", n, expAfter)
			}
		}
	}
}

// pre-echo: energy in the 30 ms before each hit's true position, relative to the hit's own level
func preEcho(out []float32, rate float64) float64 {
	sr := int(SR)
	var tot float64
	n := 0
	for k := 2; ; k++ {
		T := int(float64(k*sr/4) / rate)
		if T+2000 > len(out) {
			break
		}
		var e0, e1 float64
		for i := T - 1300; i < T-60; i++ {
			e0 += float64(out[i] * out[i])
		}
		for i := T + 100; i < T+1340; i++ {
			e1 += float64(out[i] * out[i])
		}
		tot += math.Sqrt(e0 / (e1 + 1e-9))
		n++
	}
	return tot / float64(n)
}

func TestSlowPreEcho(t *testing.T) {
	buf := drumLoop()
	for _, rate := range []float64{0.5, 0.7, 0.9} {
		for _, guard := range []bool{false, true} {
			out := runStretch(buf, rate, guard, 8)
			pe := preEcho(out, rate)
			var pk float32
			for _, v := range out[SRi:] {
				if v > pk {
					pk = v
				} else if -v > pk {
					pk = -v
				}
			}
			t.Logf("rate %.1f guard=%v: pre-echo %.3f, peak %.2f", rate, guard, pe, pk)
			if guard && (pe > 0.15 || pk < 0.5 || pk > 1.2) {
				t.Fatal("slow hits not clean", pe, pk)
			}
		}
	}
}

const SRi = 44100

// the new Maghrebi/Mashriqi rhythms play sound in every part, without panics, at the cycle length they declare
func TestNewRhythmsPlay(t *testing.T) {
	ids := map[string]bool{"khaleegy": true, "karachi": true, "samaidarij": true, "dawrhindi": true, "shoush": true, "sudasi": true, "maghribi6": true, "chaabima": true}
	n := 0
	for i, r := range Rhythms {
		if !ids[r.ID] {
			continue
		}
		n++
		for _, k := range []string{"A", "B", "fill", "intro", "end"} {
			for _, pl := range r.Plans[k] {
				if len(pl.Drum) != len(r.Steps) {
					t.Fatal(r.ID, k, "length", len(pl.Drum), len(r.Steps))
				}
				for _, l := range pl.Lay {
					if len(l) != len(r.Steps) {
						t.Fatal(r.ID, k, "lane length")
					}
				}
			}
		}
		e := New()
		e.SetRhythm(i)
		e.StartArranger(true, true)
		var peak float32
		for e.now() < 6 {
			buf := make([]float32, 256)
			e.Render(buf)
			for _, v := range buf {
				if v > peak {
					peak = v
				}
				if v != v {
					t.Fatal("NaN", r.ID)
				}
			}
		}
		t.Logf("%s (%s) peak %.2f", r.Name, r.Meter, peak)
		if peak < 0.01 {
			t.Fatal("silent", r.ID)
		}
	}
	if n != len(ids) {
		t.Fatal("missing rhythms", n)
	}
}

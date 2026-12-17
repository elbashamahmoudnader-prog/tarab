package engine

import (
	"fmt"
	"math"
	"testing"
)

func zc(b []float32) float64 {
	n := 0
	for i := 1; i < len(b)/2; i++ {
		if b[2*(i-1)] < 0 && b[2*i] >= 0 {
			n++
		}
	}
	return float64(n) / (float64(len(b)/2) / 44100)
}

func TestPort(t *testing.T) {
	for _, id := range []string{"nay", "mizmar", "organ", "violin", "oud", "simsimiyya", "accordion"} {
		i := -1
		for k := range Insts {
			if Insts[k].ID == id {
				i = k
			}
		}
		e := New()
		e.St.Inst = i
		e.St.Port = 5
		e.St.Rev = 0
		seg := func(sec float64) []float32 { b := make([]float32, 2*int(sec*44100)); e.Render(b); return b }
		e.Lock()
		e.StartKeyPublic("a", KeyRes{Step: 0})
		e.Unlock()
		s1 := seg(0.5)
		e.Lock()
		e.StartKeyPublic("b", KeyRes{Step: 12})
		nv := len(e.voices)
		e.Unlock()
		g1 := seg(0.06)
		g2 := seg(0.06)
		s2 := seg(0.5)
		e.KeyUp("b") // back to held "a"
		h1 := seg(0.06)
		s3 := seg(0.5)
		e.KeyUp("a")
		seg(1.0)
		jump := 0.0
		all := append(append(append(s1, g1...), g2...), s2...)
		for k := 2; k < len(all); k += 2 {
			if d := math.Abs(float64(all[k] - all[k-2])); d > jump {
				jump = d
			}
		}
		fmt.Printf("%-11s voices %d  f: held %.0f  glide %.0f %.0f  new %.0f  back %.0f -> %.0f  maxjump %.3f\n", id, nv, zc(s1), zc(g1), zc(g2), zc(s2), zc(h1), zc(s3), jump)
		for _, v := range append(s1, s3...) {
			if math.IsNaN(float64(v)) {
				t.Fatal("nan")
			}
		}
	}
}

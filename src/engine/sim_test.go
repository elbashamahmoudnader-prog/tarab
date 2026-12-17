package engine

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

func TestSimUser(t *testing.T) {
	for _, tm := range [][]float64{{0, .45, .9, 1.4, 1.85}, {0, .5, 1.0, 1.5, 2.0, 2.25}, {0, .3, .62, 0.9, 1.25, 1.5}, {0, .6, 1.3, 1.8, 2.5}} {
		e := New()
		e.St.Bpm = 100
		e.EdStart(EdCfg{Beats: 4, Spb: 2, Bars: 1, Part: "A", TolMs: 20, Existing: -1})
		ks := []string{"D", "T", "T", "D", "T", "D"}
		t0 := e.now() + 0.5
		for i, x := range tm {
			rtime(e, t0+x)
			e.EdHit(ks[i], false)
		}
		e.EdStop()
		fmt.Println(tm, "->", e.ed.plan().Drum, "bpm", e.St.Bpm, "bars", e.ed.cfg.Bars, e.ed.note)
		fmt.Println(e.edList())
	}
}

func TestSimVoices(t *testing.T) {
	e := New()
	e.St.Bpm = 100
	e.EdStart(EdCfg{Beats: 4, Spb: 2, Bars: 1, Part: "A", TolMs: 20, Existing: -1})
	ks := []string{"D", "T", "T", "D", "T", "D"}
	tm := []float64{0, .45, .9, 1.4, 1.85, 2.3}
	t0 := e.now() + 0.5
	for i, x := range tm {
		rtime(e, t0+x)
		e.EdHit(ks[i], false)
	}
	e.EdStop()
	seen := map[*voice]bool{}
	for e.ed.phase == "preview" {
		b := make([]float32, 256)
		e.Render(b)
		for _, v := range e.voices {
			if v.pcm && !seen[v] {
				seen[v] = true
				fmt.Printf("voice start %.3f len %d rate %.2f gain %.2f\n", float64(v.start)/SR, len(v.pbuf), v.prate, v.pgain)
			}
		}
	}
	fmt.Println("phase", e.ed.phase)
}

func TestFuzzHuman(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	bad := 0
	total := 0
	for it := 0; it < 40; it++ {
		bpm := 60 + r.Float64()*100
		spb := 2
		d := 60 / bpm / float64(spb)
		nh := 5 + r.Intn(4)
		cell := 0
		var cells []int
		for i := 0; i < nh; i++ {
			cells = append(cells, cell)
			cell += 1 + r.Intn(2)
			if r.Intn(5) == 0 {
				cell++
			}
		}
		e := New()
		e.St.Bpm = 100
		e.EdStart(EdCfg{Beats: 4, Spb: 2, Bars: 1, Part: "A", TolMs: 20, Existing: -1})
		t0 := e.now() + 0.3
		kinds := "DTTDTTDDT"
		var want []string
		for i, c := range cells {
			rtime(e, t0+float64(c)*d+(r.Float64()*2-1)*0.04+(map[bool]float64{true: 0.0, false: 0}[i == 0]))
			e.EdHit(string(kinds[i]), false)
			want = append(want, string(kinds[i]))
		}
		e.EdStop()
		got := strings.ReplaceAll(e.ed.plan().Drum, ".", "")
		total++
		if got != strings.Join(want, "") {
			bad++
			if bad <= 8 {
				fmt.Printf("bpm %.0f cells %v want %s got %s plan %s inferred %d\n", bpm, cells, strings.Join(want, ""), got, e.ed.plan().Drum, e.St.Bpm)
			}
		}
	}
	fmt.Println("bad", bad, "of", total)
}

// compare onset times of the saved playback (through the real arranger path) with what he played
func TestSavedTiming(t *testing.T) {
	base := len(Rhythms)
	// Dum Tak Tak Dum Tak with human, uneven timing (seconds), as he plays it
	tm := []float64{0, 0.52, 0.93, 1.52, 2.1}
	ks := []string{"D", "T", "T", "D", "T"}
	e := New()
	e.St.Bpm = 100
	e.EdStart(EdCfg{Beats: 4, Spb: 2, Bars: 1, Part: "A", TolMs: 20, Existing: -1})
	t0 := e.now() + 0.5
	for i, x := range tm {
		rtime(e, t0+x)
		e.EdHit(ks[i], false)
	}
	e.EdStop()
	fmt.Println("plan", e.ed.plan().Drum, e.ed.plan().Off, "bpm", e.St.Bpm)
	e.EdFinish()
	i, _ := e.EdSave("اختبار")
	if i != base {
		t.Fatal("save")
	}
	js := UserRhythmsJSON()
	Rhythms = Rhythms[:base]
	LoadUserRhythms(js)
	bi := -1
	for k, r := range Rhythms {
		if r.User && r.Name == "اختبار" {
			bi = k
		}
	}
	e2 := New()
	e2.SetRhythm(bi)
	e2.St.Bpm = Rhythms[bi].Bpm
	e2.StartArranger(true, true)
	seen := map[*voice]bool{}
	var starts []float64
	var lens []int
	for e2.now() < 9 {
		e2.Render(make([]float32, 256))
		for _, v := range e2.voices {
			if v.pcm && !seen[v] && v.bus == busDrum {
				seen[v] = true
				starts = append(starts, float64(v.start)/SR)
				lens = append(lens, len(v.pbuf))
			}
		}
	}
	// first pass
	if len(starts) < 5 {
		t.Fatal("too few", len(starts))
	}
	s0 := starts[0]
	for k := 0; k < 5; k++ {
		got := starts[k] - s0
		fmt.Printf("hit %d want %.3f got %.3f diff %.0f ms len %d\n", k, tm[k], got, (got-tm[k])*1000, lens[k])
		if d := got - tm[k]; d > 0.06 || d < -0.06 {
			t.Errorf("hit %d off by %.0f ms", k, d*1000)
		}
	}
}

func TestBuiltinMaqsum(t *testing.T) {
	for i, r := range Rhythms {
		if strings.Contains(r.Name, "مقسوم") && !r.User {
			e := New()
			e.SetRhythm(i)
			e.St.Bpm = 100
			e.StartArranger(true, true)
			seen := map[*voice]bool{}
			var st []float64
			for e.now() < 4 {
				e.Render(make([]float32, 256))
				for _, v := range e.voices {
					if v.pcm && !seen[v] && v.bus == busDrum {
						seen[v] = true
						st = append(st, float64(v.start)/SR)
					}
				}
			}
			fmt.Println(r.Name, r.Steps, "d=0.3s; onsets rel first:")
			for k := 0; k < len(st) && k < 8; k++ {
				fmt.Printf("%.0f ", (st[k]-st[0])*1000)
			}
			fmt.Println()
			return
		}
	}
}

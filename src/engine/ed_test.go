package engine

import (
	"fmt"
	"math"
	"strings"
	"testing"
)

func rtime(e *Engine, to float64) {
	for e.now() < to {
		b := make([]float32, 2*128)
		e.Render(b)
	}
}

// play a pattern given as cell->kind at real tempo bpm (grid spb), starting at now+gap, with jitter.
func play(e *Engine, pat map[int]string, bpm float64, spb int, passes int, n int, jit float64, lat float64) {
	d := 60 / bpm / float64(spb)
	t0 := e.now() + 0.7
	for p := 0; p < passes; p++ {
		for st := 0; st < n; st++ {
			k, ok := pat[st]
			if !ok {
				continue
			}
			j := jit
			if (st+p)%2 == 1 {
				j = -jit
			}
			rtime(e, t0+float64(p*n+st)*d+lat+j)
			e.EdHit(k, true)
		}
	}
}

func TestEditor(t *testing.T) {
	base := len(Rhythms)
	e := New()
	e.St.Bpm = 100
	if m := e.EdStart(EdCfg{Beats: 4, Spb: 4, Bars: 1, Part: "A", TolMs: 20, Existing: -1}); m != "" {
		t.Fatal(m)
	}
	play(e, map[int]string{0: "D", 4: "T", 6: "k", 7: "t", 8: "D", 12: "T"}, 110, 4, 2, 16, 0.02, 0.05)
	e.EdHit("clap", false)
	e.EdUndo()
	e.EdStop()
	pl := e.ed.plan()
	fmt.Println(pl.Drum, pl.Lay["hat"], e.St.Bpm, e.ed.note)
	if pl.Drum != "D...T.ktD...T..." {
		t.Fatal("quantize", pl.Drum)
	}
	if e.St.Bpm < 105 || e.St.Bpm > 115 {
		t.Fatal("tempo", e.St.Bpm)
	}
	empty, ex, _ := e.EdFinish()
	if empty || ex {
		t.Fatal("finish")
	}
	i, msg := e.EdSave("إيقاعي التجريبي")
	fmt.Println(i, msg)
	if i != base || !Rhythms[i].User || Rhythms[i].Bpm != e.St.Bpm {
		t.Fatal("save")
	}
	// play it
	e.St.Rhy = i
	e.St.Bpm = 100
	e.St.Rev = 0
	e.StartArranger(true, true)
	for k := 0; k < 3000; k++ {
		b := make([]float32, 2*512)
		e.Render(b)
		for _, v := range b {
			if math.IsNaN(float64(v)) {
				t.Fatal("nan")
			}
		}
	}
	for _, ph := range []string{"B", "C", "D"} {
		e.SetVariation(ph)
	}
	e.RequestFill()
	e.RequestEnding()
	for k := 0; k < 3000; k++ {
		e.Render(make([]float32, 2*512))
	}
	// persistence round trip
	js := UserRhythmsJSON()
	Rhythms = Rhythms[:base]
	if n := LoadUserRhythms(js); n != 1 || Rhythms[base].Name != "إيقاعي التجريبي" {
		t.Fatal("load", n)
	}
	if LoadUserRhythms([]byte(`[{"user":true,"spb":4,"beats":4,"bars":1,"plans":{"A":[{"drum":"D"}]}}]`)) != 0 {
		t.Fatal("bad accepted")
	}
	// add part B to existing
	e2 := New()
	if m := e2.EdStart(EdCfg{Part: "B", Existing: base}); m != "" {
		t.Fatal(m)
	}
	e2.EdHit("D", false)
	e2.EdFinish()
	_, m2 := e2.EdSave("")
	fmt.Println(m2)
	if len(Rhythms[base].Plans["B"]) != 1 || len(Rhythms) != base+1 {
		t.Fatal("part B")
	}
	// MIDI path + split
	e3 := New()
	e3.St.MidiSplit = 60
	e3.St.ChordDeg = 1
	e3.MidiEvent(0x90, 55, 90) // G below split -> chord degree 5 in rast
	if e3.St.ChordDeg != 5 {
		t.Fatal("split", e3.St.ChordDeg)
	}
	e3.MidiEvent(0x90, 72, 90)
	if len(e3.keys) != 1 {
		t.Fatal("right hand")
	}
	e3.TapTempo(10)
	e3.TapTempo(10.5)
	e3.TapTempo(11)
	if e3.St.Bpm != 120 {
		t.Fatal("tap", e3.St.Bpm)
	}
	e3.ToggleMetro()
	rtime(e3, 2)
	e3.St.MidiCtl = true
	e3.MidiEvent(0xB0, 66, 127)
	if !e3.St.RhythmOn {
		t.Fatal("ctl")
	}
}

func TestDeleteAndDouble(t *testing.T) {
	base := len(Rhythms)
	e := New()
	e.St.Bpm = 100
	e.EdStart(EdCfg{Beats: 4, Spb: 2, Bars: 1, Part: "A", Existing: -1})
	play(e, map[int]string{0: "D", 1: "T", 3: "T"}, 100, 2, 2, 8, 0, 0)
	e.EdStop()
	e.EdFinish()
	i, _ := e.EdSave("حذف")
	e.St.Rhy = i
	if e.DeleteUserRhythm(0) != "" {
		t.Fatal("deleted a built-in")
	}
	if e.DeleteUserRhythm(i) != "حذف" || len(Rhythms) != base || e.St.Rhy != 0 {
		t.Fatal("delete")
	}
}

func TestFlow(t *testing.T) {
	e := New()
	e.St.Bpm = 100
	e.EdStart(EdCfg{Beats: 4, Spb: 2, Bars: 1, Part: "A", Existing: -1})
	rtime(e, 0.5)
	e.EdHit("D", false)
	rtime(e, 1.0)
	e.EdHit("T", false)
	rtime(e, 9) // long silence: no auto stop
	if e.ed.phase != "rec" {
		t.Fatal("phase", e.ed.phase)
	}
	e.EdStop()
	if e.St.Bpm != 100 || !strings.Contains(e.ed.note, "قليل") {
		t.Fatal("fallback", e.St.Bpm, e.ed.note)
	}
	rtime(e, e.now()+8)
	if e.ed.phase != "review" {
		t.Fatal("no review", e.ed.phase)
	}
	e.EdReplay()
	rtime(e, e.now()+8)
	e.EdRetry()
	if e.ed.phase != "rec" || strings.Trim(e.ed.plan().Drum, ".") != "" {
		t.Fatal("retry", e.ed.phase, e.ed.plan().Drum)
	}
	e.EdCancel()
}

func TestMaqsum(t *testing.T) {
	pat := map[int]string{0: "D", 1: "T", 3: "T", 4: "D", 6: "T"}
	for _, bpm := range []float64{70, 90, 100, 120, 140} {
		for _, jit := range []float64{0, 0.03, -0.03} {
			for _, passes := range []int{2, 4} {
				e := New()
				e.St.Bpm = 100
				e.EdStart(EdCfg{Beats: 4, Spb: 2, Bars: 1, Part: "A", TolMs: 20, Existing: -1})
				play(e, pat, bpm, 2, passes, 8, jit, 0.05)
				e.EdStop()
				got := e.ed.plan().Drum
				fmt.Printf("true %v jit %v passes %d -> %s bpm %d\n", bpm, jit, passes, got, e.St.Bpm)
				if got != "DT.TD.T." {
					t.Fatalf("pattern %s", got)
				}
				if math.Abs(float64(e.St.Bpm)-bpm) > bpm*0.06 {
					t.Errorf("tempo %d vs %v", e.St.Bpm, bpm)
				}
			}
		}
	}
}

func TestLongPhrase(t *testing.T) {
	// two different bars played once at 100 bpm, eighth grid: nothing may be cut or folded
	pat := map[int]string{0: "D", 1: "T", 3: "T", 4: "D", 6: "T", 8: "D", 9: "k", 10: "T", 11: "T", 12: "D", 13: "D", 14: "T"}
	e := New()
	e.St.Bpm = 100
	e.EdStart(EdCfg{Beats: 4, Spb: 2, Bars: 1, Part: "A", TolMs: 20, Existing: -1})
	play(e, pat, 100, 2, 1, 16, 0.02, 0.05)
	e.EdStop()
	got := e.ed.plan().Drum
	fmt.Println(got, e.ed.cfg.Bars, e.St.Bpm)
	if got != "DT.TD.T.D.kTTDD" && got != "DT.TD.T.DkTTDDT." {
		t.Fatal(got)
	}
	if e.ed.cfg.Bars != 2 || len(got) != 16 {
		t.Fatal("bars", e.ed.cfg.Bars)
	}
	// preview plays all of it: count drum voices during two passes
	rtime(e, e.now()+0.45)
	cnt := 0
	for e.ed.phase == "preview" {
		b := make([]float32, 256)
		before := len(e.voices)
		e.Render(b)
		if len(e.voices) > before {
			cnt += len(e.voices) - before
		}
	}
	fmt.Println("voices born in preview:", cnt)
	if cnt < 20 {
		t.Fatal("preview too short", cnt)
	}
}

package engine

import (
	"math"
	"testing"
)

var enrichedIDs = []string{"maqsum", "saidi", "baladi", "wahda", "wahdas", "masmoudi", "ayyub", "malfuf", "samai", "zaffa", "fallahi", "shaabi", "khaleegy", "karachi", "samaidarij", "dawrhindi", "shoush", "sudasi", "maghribi6", "chaabima"}

// renderRMS plays the rhythm for secs seconds with the given parts on and returns RMS and peak.
func renderStats(t *testing.T, i int, secs float64, bass, chord, kit bool) (rms, peak float64) {
	e := New()
	e.SetRhythm(i)
	e.St.PBass, e.St.PChord = bass, chord
	e.St.PKit, e.St.PHat, e.St.PClap, e.St.PSag, e.St.PPerc2 = kit, kit, kit, kit, kit
	e.StartArranger(false, true)
	var sum float64
	var n int
	for e.now() < secs {
		buf := make([]float32, 256)
		e.Render(buf)
		for _, v := range buf {
			if v != v {
				t.Fatal("NaN")
			}
			a := math.Abs(float64(v))
			if a > peak {
				peak = a
			}
			sum += a * a
			n++
		}
	}
	return math.Sqrt(sum / float64(n)), peak
}

func TestEnrichedRhythms(t *testing.T) {
	want := map[string]bool{}
	for _, id := range enrichedIDs {
		want[id] = true
	}
	found := 0
	for i, r := range Rhythms {
		if !want[r.ID] {
			continue
		}
		found++
		if !r.Full {
			t.Fatal(r.ID, "not Full")
		}
		for _, k := range []string{"A", "B", "fill", "intro", "end", "introFill", "endFill"} {
			pl := r.Plans[k][0]
			n := len(pl.Drum)
			if n != len(r.Steps) {
				t.Fatal(r.ID, k, "drum length")
			}
			for nm, l := range pl.Lay {
				if len(l) != n {
					t.Fatal(r.ID, k, nm, "lane length")
				}
			}
			for _, b := range pl.Bass {
				if b.Step < 0 || b.Step >= n {
					t.Fatal(r.ID, k, "bass step")
				}
			}
			for _, c := range pl.Chord {
				if c.Step < 0 || c.Step >= n {
					t.Fatal(r.ID, k, "chord step")
				}
			}
		}
		full, pf := renderStats(t, i, 14, true, true, true)
		bare, _ := renderStats(t, i, 14, false, false, false)
		bassOnly, _ := renderStats(t, i, 14, true, false, false)
		t.Logf("%-12s %-5s rms full %.3f drums-only %.3f bass-only %.3f peak %.2f", r.ID, r.Meter, full, bare, bassOnly, pf)
		if full < 0.005 || pf > 1.0001 {
			t.Fatal("level", r.ID, full, pf)
		}
		if full < bare*1.03 {
			t.Fatal("not fuller than drums only", r.ID)
		}
	}
	if found != len(enrichedIDs) {
		t.Fatal("found", found)
	}
}

func TestSTYRhythmsGone(t *testing.T) {
	for _, r := range Rhythms {
		if r.Midi != "" || r.Family == "ياماها (ملفات)" {
			t.Fatal("Yamaha-style rhythm still built in", r.ID)
		}
	}
	if len(Midis) != 0 {
		t.Fatal("midi styles remain")
	}
}

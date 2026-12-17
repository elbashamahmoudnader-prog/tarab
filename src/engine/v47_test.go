package engine

import (
	"math"
	"testing"
)

// Regression tests for the Dec 8 review pass. Each one covers a path that used to panic or silently do nothing.

// ToggleSync used to change a copy of the state, so the sync-start never actually armed.
func TestToggleSyncReachesState(t *testing.T) {
	e := New()
	e.ToggleSync()
	if !e.St.Sync {
		t.Fatal("Sync not set after ToggleSync")
	}
	e.ToggleSync()
	if e.St.Sync {
		t.Fatal("Sync not cleared after second ToggleSync")
	}
}

// A damaged or old user rhythm file can leave a rhythm with no patterns at all.
func TestRhythmWithNoPatternsIsSafe(t *testing.T) {
	e := New()
	i := e.St.Rhy
	old := Rhythms[i].Plans
	Rhythms[i].Plans = nil
	defer func() { Rhythms[i].Plans = old }()
	if p := e.planFor(&Rhythms[i], "A"); p == nil {
		t.Fatal("planFor returned nil")
	}
	if p := userPlan(&Rhythm{ID: "u"}, "fill"); p == nil {
		t.Fatal("userPlan returned nil")
	}
	e.St.RhythmOn = true
	for k := 0; k < 8; k++ {
		e.schedStep(float64(k) * 0.1)
	}
	if !e.St.RhythmOn {
		t.Fatal("arranger stopped on a rhythm with no patterns")
	}
}

// NaN reaching the output stage used to become a wild index into the soft-clip table.
func TestSoftclipHandlesBadInput(t *testing.T) {
	if got := softclip(math.NaN()); got != 0 {
		t.Fatalf("softclip(NaN) = %v", got)
	}
	if got := softclip(math.Inf(1)); got > 1 || got < -1 {
		t.Fatalf("softclip(+Inf) = %v", got)
	}
	if got := softclip(math.Inf(-1)); got > 1 || got < -1 {
		t.Fatalf("softclip(-Inf) = %v", got)
	}
	if got := softclip(0.5); got <= 0 || got >= 1 {
		t.Fatalf("softclip(0.5) = %v", got)
	}
	if got := softclip(3); got < 0.9 || got >= 1 {
		t.Fatalf("softclip(3) = %v, want the saturated ceiling", got)
	}
}

// SetRhythm used to index the rhythm table with whatever it was given.
func TestSetRhythmOutOfRange(t *testing.T) {
	e := New()
	before := e.St.Rhy
	e.SetRhythm(-1)
	e.SetRhythm(len(Rhythms))
	e.SetRhythm(len(Rhythms) + 99)
	if e.St.Rhy != before {
		t.Fatalf("rhythm changed by an invalid index: %d", e.St.Rhy)
	}
}

// A rhythm naming a MIDI style that is not loaded must not panic on the audio path.
func TestMissingMidiStyleIsSafe(t *testing.T) {
	e := New()
	i := e.St.Rhy
	old := Rhythms[i].Midi
	Rhythms[i].Midi = "not-loaded"
	defer func() { Rhythms[i].Midi = old }()
	r := &Rhythms[i]
	if s := e.midiPick(r, "A"); s != nil {
		t.Fatalf("expected no section, got %+v", s)
	}
	if p := e.planFor(r, "A"); p == nil {
		t.Fatal("planFor nil for a MIDI rhythm")
	}
	_ = e.RhythmWords(r)
	_ = e.plan(r, "A")
	e.St.RhythmOn = true
	for k := 0; k < 6; k++ {
		e.schedStep(float64(k) * 0.1)
	}
	if !e.St.RhythmOn {
		t.Fatal("arranger stopped on a rhythm with a missing MIDI style")
	}
	// a section with no bars at all must not divide the clock by zero or index an empty grid
	sec := &MidiSec{}
	sec.prep()
	e.sch.msec = sec
	e.sch.step = 0
	e.midiStep(0, 0.1)
}

// The count-in click must actually make a sound, or he counts into silence.
func TestClickNowMakesSound(t *testing.T) {
	e := New()
	e.ClickNow(true)
	peak := 0.0
	for k := 0; k < 8; k++ {
		buf := make([]float32, 512)
		e.Render(buf)
		for _, v := range buf {
			if a := math.Abs(float64(v)); a > peak {
				peak = a
			}
		}
	}
	if peak <= 0 {
		t.Fatal("count-in click is silent")
	}
}

// Numpad3 speaks the pattern of every rhythm: none of them may come back empty.
func TestEveryRhythmHasSpokenWords(t *testing.T) {
	e := New()
	for i := range Rhythms {
		if w := e.RhythmWords(&Rhythms[i]); w == "" {
			t.Fatal(Rhythms[i].ID, "has no spoken pattern")
		}
	}
}

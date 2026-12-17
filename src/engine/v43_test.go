package engine

import (
	"os"
	"testing"
)

func TestLiveKeys(t *testing.T) {
	e := New()
	out := make([]float32, 2*4410)
	e.mu.Lock()
	e.St.Intro = true // user setting must not force the intro on the plain start key
	e.ToggleRhythmNoIntro()
	if !e.St.RhythmOn || e.sch.mode == "intro" {
		t.Fatal("plain start must not use intro", e.sch.mode)
	}
	if !e.St.Intro {
		t.Fatal("setting changed")
	}
	e.PlayIntro(1)
	if !e.St.RhythmOn || e.sch.mode != "intro" {
		t.Fatal("intro 1", e.sch.mode)
	}
	e.PlayIntro(3)
	e.PlayEnding(2)
	e.PlayVariation(2)
	e.mu.Unlock()
	for i := 0; i < 30; i++ {
		e.Render(out)
	}
	e.mu.Lock()
	e.PlayEnding(1)
	e.ToggleRhythmNoIntro()
	e.mu.Unlock()
}

func TestLiveKeysStyle(t *testing.T) {
	if _, err := os.Stat("/tmp/styles"); err != nil {
		t.Skip("no styles")
	}
	LoadStyleFolder("/tmp/styles")
	idx := -1
	for i := range Rhythms {
		if Rhythms[i].ID == "loop:style-laf modern" {
			idx = i
		}
	}
	if idx < 0 {
		t.Skip()
	}
	e := New()
	out := make([]float32, 2*4410)
	e.mu.Lock()
	e.ChangeRhythm(idx)
	ls := e.loopSetNow()
	t.Log(ls.summary())
	e.ToggleRhythmNoIntro()
	if e.lp.once {
		t.Fatal("started with intro")
	}
	e.PlayIntro(2)
	if ls.nIntro >= 2 && (!e.lp.once || e.lp.part != "intro2") {
		t.Fatal("intro2", e.lp.part, e.lp.once)
	}
	e.PlayIntro(3)
	e.PlayEnding(2)
	e.mu.Unlock()
	for i := 0; i < 50; i++ {
		e.Render(out)
	}
}

func TestLiveImmediate(t *testing.T) {
	if _, err := os.Stat("/tmp/styles"); err != nil {
		t.Skip("no styles")
	}
	LoadStyleFolder("/tmp/styles")
	idx := -1
	for i := range Rhythms {
		if Rhythms[i].ID == "loop:style-laf modern" {
			idx = i
		}
	}
	e := New()
	out := make([]float32, 2*4410)
	e.mu.Lock()
	e.ChangeRhythm(idx)
	e.St.AutoFill = true
	e.ToggleRhythmNoIntro()
	e.mu.Unlock()
	for i := 0; i < 15; i++ {
		e.Render(out)
	}
	e.mu.Lock()
	e.PlayVariation(3)
	if e.lp.part != "fill3" && e.lp.part != "fill" && !e.lp.once {
		t.Fatal("not immediate", e.lp.part)
	}
	t.Log("after var3:", e.lp.part, e.lp.once, e.lp.pendVar)
	e.mu.Unlock()
	for i := 0; i < 60; i++ {
		e.Render(out)
	}
	e.mu.Lock()
	t.Log("later:", e.lp.part, e.lp.once, e.St.Variation)
	if e.St.Variation != "C" {
		t.Fatal("variation not reached", e.St.Variation)
	}
	e.BreakNow()
	if !e.lp.once {
		t.Fatal("break")
	}
	e.PlayEnding(1)
	t.Log("end:", e.lp.part)
	e.mu.Unlock()
	// generated rhythm
	e2 := New()
	e2.mu.Lock()
	e2.ToggleRhythmNoIntro()
	e2.mu.Unlock()
	for i := 0; i < 10; i++ {
		e2.Render(out)
	}
	e2.mu.Lock()
	e2.PlayVariation(2)
	if e2.sch.step != 0 {
		t.Fatal("sch not reset")
	}
	e2.BreakNow()
	e2.PlayEnding(1)
	e2.mu.Unlock()
	for i := 0; i < 30; i++ {
		e2.Render(out)
	}
}

func TestRhyGroup(t *testing.T) {
	if _, err := os.Stat("/tmp/styles"); err != nil {
		t.Skip("no styles")
	}
	LoadStyleFolder("/tmp/styles")
	if !HasLoopRhythms() {
		t.Fatal("no loops")
	}
	RhyGroup = 0
	v0 := VisibleRhythms()
	for _, i := range v0 {
		if RhyIsLoop(i) {
			t.Fatal("loop in builtin group")
		}
	}
	f := FirstInGroup(1)
	if f < 0 || !RhyIsLoop(f) {
		t.Fatal("first loop", f)
	}
	e := New()
	e.mu.Lock()
	e.SetRhythm(f)
	if RhyGroup != 1 || !RhyVisible(f) {
		t.Fatal("sync")
	}
	if StepRhy(f, 1) == f && len(VisibleRhythms()) > 1 {
		t.Fatal("step")
	}
	e.SetRhythm(v0[0])
	e.mu.Unlock()
	if RhyGroup != 0 {
		t.Fatal("back")
	}
	t.Log(len(v0), "builtin;", len(Rhythms)-len(v0), "other")
}

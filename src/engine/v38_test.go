package engine

import (
	"encoding/json"
	"os"
	"testing"
)

func TestMemory16(t *testing.T) {
	e := New()
	var mem [NMem]Memory
	for i := range mem {
		mem[i].S = NewState()
	}
	// slot 12 (index 11): style with its own intro/end selection, other volumes, name
	if _, err := os.Stat("/tmp/styles"); err == nil {
		LoadStyleFolder("/tmp/styles")
	}
	idx := -1
	for i := range Rhythms {
		if Rhythms[i].ID == "loop:style-live live" {
			idx = i
		}
	}
	e.mu.Lock()
	if idx >= 0 {
		e.ChangeRhythm(idx)
		ls := e.loopSetNow()
		ls.introSel, ls.endSel = 2, 1
	}
	e.St.Vol, e.St.Rvol, e.St.Rev, e.St.Chorus, e.St.Harm, e.St.Bpm = 77, 55, 6, 4, "fifth", 101
	e.mu.Unlock()
	e.MemSave(11, &mem)
	e.MemRename(11, "عرس", &mem)
	e.MemSave(11, &mem) // saving again keeps the name
	if mem[11].Name != "عرس" || !mem[11].Used {
		t.Fatal("name lost")
	}
	// change everything, then add a rhythm so indexes shift, then recall
	e.mu.Lock()
	e.St = NewState()
	Rhythms = append([]Rhythm{Rhythms[0]}, Rhythms...) // every index +1
	if idx >= 0 {
		idx++
		LoopSets["loop:style-live live"].introSel = 0
	}
	e.mu.Unlock()
	mem[11].S.Rhy = 0 // the stored index is now wrong on purpose
	if !e.MemRecall(11, &mem) {
		t.Fatal("recall failed")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.St.Vol != 77 || e.St.Rvol != 55 || e.St.Rev != 6 || e.St.Chorus != 4 || e.St.Harm != "fifth" || e.St.Bpm != 101 {
		t.Fatalf("settings not restored: %+v", e.St)
	}
	if idx >= 0 {
		if Rhythms[e.St.Rhy].ID != "loop:style-live live" {
			t.Fatal("rhythm found by ID failed", Rhythms[e.St.Rhy].ID)
		}
		if ls := e.loopSetNow(); ls.introSel != 2 || ls.endSel != 1 {
			t.Fatal("intro/end selection not restored")
		}
	}
	Rhythms = Rhythms[1:]
	// clear one slot
	e.mu.Unlock()
	e.MemClear(11, &mem)
	e.mu.Lock()
	if mem[11].Used || mem[11].Name != "" {
		t.Fatal("clear failed")
	}
	// JSON: an old 9-slot file loads, a new one round-trips with names
	old := []byte(`{"S":{},"Mem":[{"Used":true,"S":{"Maqam":2,"Inst":0,"Rhy":0,"Bpm":90,"Vol":60,"Rev":3}},{"Used":false,"S":{}}]}`)
	s, ok := ParseSaved(old)
	if !ok || !s.Mem[0].Used || s.Mem[0].S.Maqam != 2 {
		t.Fatal("old file")
	}
	mem[3] = Memory{Used: true, S: NewState(), Name: "اختبار"}
	b, _ := json.Marshal(Saved{S: NewState(), Mem: mem})
	s2, ok := ParseSaved(b)
	if !ok || s2.Mem[3].Name != "اختبار" || len(s2.Mem) != NMem {
		t.Fatal("round trip")
	}
}

package engine

import (
	"encoding/json"
	"strings"
)

// NMem is the number of performance memories (registrations).
const NMem = 16

// Memory is one registration: the whole performance setup. Name is the user's own name for the slot. The rhythm and instrument are
// also stored by ID, so a memory still finds them after loops, styles or SF2 files were added (the index alone would shift).
type Memory struct {
	Used     bool
	S        State
	Name     string `json:",omitempty"`
	RhyID    string `json:",omitempty"`
	InstID   string `json:",omitempty"`
	IntroSel int    `json:",omitempty"`
	EndSel   int    `json:",omitempty"`
}

type Saved struct {
	S   State
	Mem [NMem]Memory
}

func inR(v, lo, hi int) bool { return v >= lo && v <= hi }

func styleKeyOf(r *Rhythm) string { return r.Family + "|" + r.BassID + "|" + r.ChordID }

// Sanitize fixes any out-of-range field (from an old or hand-edited file). Never panics.
func (st *State) Sanitize() {
	d := NewState()
	st.Mode = "maqam"
	if !inR(st.Maqam, 0, len(Maqams)-1) {
		st.Maqam = d.Maqam
	}
	st.Tonic = mod(st.Tonic, 24)
	if !inR(st.Octave, -3, 3) {
		st.Octave = 0
	}
	if !inR(st.Vol, 0, 100) {
		st.Vol = d.Vol
	}
	if !inR(st.Drone, 0, 10) {
		st.Drone = 0
	}
	if !inR(st.DroneInst, 0, len(Insts)-1) {
		st.DroneInst = 0
	}
	if !inR(st.Chorus, 0, 10) {
		st.Chorus = 0
	}
	if !inR(st.Rev, 0, 10) {
		st.Rev = d.Rev
	}
	if st.Ann != "off" && st.Ann != "name" && st.Ann != "degree" {
		st.Ann = d.Ann
	}
	for i := range st.Bars {
		if !inR(st.Bars[i], 0, 8) {
			st.Bars = d.Bars
			break
		}
	}
	if idx(PresetOrder, st.Preset) < 0 {
		st.Preset = "custom"
	}
	if !inR(st.Inst, 0, len(Insts)-1) {
		st.Inst = 0
	}
	if !inR(st.Kit, 0, len(Kits)-1) {
		st.Kit = 0
	}
	if _, ok := Harms[st.Harm]; !ok {
		st.Harm = "off"
	}
	if !inR(st.Rhy, 0, len(Rhythms)-1) {
		st.Rhy = 0
	}
	if !inR(st.Bpm, 30, 240) {
		st.Bpm = Rhythms[st.Rhy].Bpm
	}
	for _, p := range []*int{&st.Rvol, &st.Avol, &st.Bvol, &st.Lvol} {
		if !inR(*p, 0, 100) {
			*p = 60
		}
	}
	if !inR(st.ChordDeg, 1, 7) {
		st.ChordDeg = 1
	}
	if idx([]string{"A", "B", "C", "D"}, st.Variation) < 0 {
		st.Variation = "A"
	}
	if r := &Rhythms[st.Rhy]; r.Midi != "" && (st.Variation == "C" || st.Variation == "D") {
		if _, ok := midiSecs(r.Midi)[st.Variation]; !ok {
			st.Variation = "B"
		}
	}
	if idx(ChordOrder, st.ChordMode) < 0 {
		st.ChordMode = "follow"
	}
	if st.ChordPat != "tak" && st.ChordPat != "hold" {
		st.ChordPat = "tak"
	}
	if !inR(st.ClapMode, 0, len(ClapModes)-1) {
		st.ClapMode = 1
	}
	if !inR(st.BassInst, 0, len(Insts)-1) {
		st.BassInst = d.BassInst
	}
	if !inR(st.ChordInst, 0, len(Insts)-1) {
		st.ChordInst = d.ChordInst
	}
	if !inR(st.Human, 0, 10) {
		st.Human = d.Human
	}
	if !inR(st.Port, 0, 10) {
		st.Port = 0
	}
	if !inR(st.MidiRange, 1, 12) {
		st.MidiRange = 2
	}
	if !inR(st.Trans, -12, 12) {
		st.Trans = 0
	}
	if st.MidiSplit != 0 && !inR(st.MidiSplit, 24, 108) {
		st.MidiSplit = 0
	}
	if !inR(st.SplitMode, 0, 2) {
		st.SplitMode = 0
	}
	if !inR(st.SplitOct, -3, 3) {
		st.SplitOct = 0
	}
	if st.SplitInst < 0 || st.SplitInst > len(Insts) {
		st.SplitInst = 0
	}
	for _, p := range []*int{&st.KeyBU, &st.KeyBD, &st.KeyMD, &st.KeySU} {
		if *p < 0 || *p >= 2+len(WheelCodes) {
			*p = 0
		}
	}
	st.RhythmOn = false
	st.Sync = false
	st.styleKey = styleKeyOf(&Rhythms[st.Rhy])
}

// Snapshot returns the settings (and memories) as JSON.
func (e *Engine) SnapshotJSON(mem *[NMem]Memory) []byte {
	e.mu.Lock()
	s := Saved{S: e.St}
	e.mu.Unlock()
	if mem != nil {
		s.Mem = *mem
	}
	b, _ := json.MarshalIndent(s, "", " ")
	return b
}

// ParseSaved reads a settings file. Missing fields keep the defaults.
func ParseSaved(b []byte) (Saved, bool) {
	s := Saved{S: NewState()}
	for i := range s.Mem {
		s.Mem[i].S = NewState()
	}
	if json.Unmarshal(b, &s) != nil {
		return Saved{}, false
	}
	s.S.Sanitize()
	for i := range s.Mem {
		if s.Mem[i].Used {
			s.Mem[i].S.Sanitize()
		}
	}
	return s, true
}

// Apply loads startup settings (before audio is running the arranger).
func (e *Engine) Apply(s State) {
	e.mu.Lock()
	dev := e.St.MidiDev
	_ = dev
	e.St = s
	e.mu.Unlock()
}

// MemDesc is a short spoken description.
func (e *Engine) MemDesc(s *State) string {
	g := ""
	if InstIsMine(s.Inst) {
		g = " (SF2)"
	}
	return "آلة " + Insts[s.Inst].Name + g + "، إيقاع " + Rhythms[s.Rhy].Name + " " + itoa(s.Bpm) + " نبضة، مقام " + Maqams[s.Maqam].Name + " على " + NameOfStep(s.Tonic) + "، صوت " + itoa(s.Vol) + " وإيقاع " + itoa(s.Rvol)
}

// MemLabel is how a slot is spoken: its number and name.
func MemLabel(i int, m *Memory) string {
	if m.Name != "" {
		return "الذاكرة " + itoa(i+1) + " " + m.Name
	}
	return "الذاكرة " + itoa(i+1)
}

func (e *Engine) MemSave(i int, mem *[NMem]Memory) {
	e.mu.Lock()
	s := e.St
	s.RhythmOn = false
	s.Sync = false
	m := Memory{Used: true, S: s, Name: mem[i].Name}
	if s.Rhy >= 0 && s.Rhy < len(Rhythms) {
		m.RhyID = Rhythms[s.Rhy].ID
	}
	if s.Inst >= 0 && s.Inst < len(Insts) {
		m.InstID = Insts[s.Inst].ID
	}
	if ls := e.loopSetNow(); ls != nil {
		m.IntroSel, m.EndSel = ls.introSel, ls.endSel
	}
	mem[i] = m
	d := e.MemDesc(&s)
	e.mu.Unlock()
	e.say("اتحفظت " + MemLabel(i, &m) + ": " + d)
}

// MemRename sets the name of a slot (empty clears it).
func (e *Engine) MemRename(i int, name string, mem *[NMem]Memory) {
	mem[i].Name = strings.TrimSpace(name)
	e.say("اسم الذاكرة " + itoa(i+1) + ": " + func() string {
		if mem[i].Name == "" {
			return "من غير اسم"
		}
		return mem[i].Name
	}())
}

// MemClear puts one slot back to its original (empty) state.
func (e *Engine) MemClear(i int, mem *[NMem]Memory) {
	mem[i] = Memory{S: NewState()}
	e.say("الذاكرة " + itoa(i+1) + " رجعت فاضية.")
}

// MemRecall loads a slot. Returns true when it was loaded (the caller then refreshes the screen: the instrument group may have changed).
func (e *Engine) MemRecall(i int, mem *[NMem]Memory) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !mem[i].Used {
		e.say(MemLabel(i, &mem[i]) + " فاضية. للحفظ: Ctrl+Shift+F" + itoa(i+1) + " أو Ctrl+Shift+K.")
		return false
	}
	ns := mem[i].S
	ns.Sanitize()
	note := ""
	if id := mem[i].RhyID; id != "" {
		found := false
		for k := range Rhythms {
			if Rhythms[k].ID == id {
				ns.Rhy, found = k, true
				break
			}
		}
		if !found {
			note += " الإيقاع المحفوظ مش موجود دلوقتي."
		}
	}
	if id := mem[i].InstID; id != "" {
		found := false
		for k := range Insts {
			if Insts[k].ID == id {
				ns.Inst, found = k, true
				break
			}
		}
		if !found {
			note += " الآلة المحفوظة مش موجودة دلوقتي (ملف SF2 اتشال؟)."
		}
	}
	if ns.Inst >= 0 && ns.Inst < len(Insts) {
		if InstIsMine(ns.Inst) {
			InstGroup = 1
		} else {
			InstGroup = 0
		}
	}
	cur := e.St
	if ns.Rhy != cur.Rhy {
		e.SetRhythm(ns.Rhy)
	}
	SyncRhyGroup(ns.Rhy)
	ns.RhythmOn = cur.RhythmOn
	ns.Sync = cur.Sync
	ns.MidiDev = cur.MidiDev
	ns.styleKey = styleKeyOf(&Rhythms[ns.Rhy])
	if cur.RhythmOn {
		ns.Variation = cur.Variation
		if r := &Rhythms[ns.Rhy]; r.Midi != "" && (ns.Variation == "C" || ns.Variation == "D") {
			if _, ok := midiSecs(r.Midi)[ns.Variation]; !ok {
				ns.Variation = "B"
			}
		}
	}
	e.St = ns
	if ls := e.loopSetNow(); ls != nil {
		if mem[i].IntroSel >= 0 && (ls.nIntro == 0 || mem[i].IntroSel < ls.nIntro) {
			ls.introSel = mem[i].IntroSel
		}
		if mem[i].EndSel >= 0 && (ls.nEnd == 0 || mem[i].EndSel < ls.nEnd) {
			ls.endSel = mem[i].EndSel
		}
		if !cur.RhythmOn {
			e.loopStart()
		}
	}
	e.say(MemLabel(i, &mem[i]) + ": " + e.MemDesc(&ns) + "." + note)
	return true
}

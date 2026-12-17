package engine

import (
	"math"
	"strings"
)

func (e *Engine) midiOff() float64 {
	rg := e.St.MidiRange
	if rg < 1 {
		rg = 2
	}
	v := e.midiBend * float64(rg) * 2 // quarter-tone steps
	if e.St.MidiQuant && !e.kbBendOn {
		v = math.Round(v)
	}
	return v
}

// MidiSnapStep moves a step to the nearest degree of the current maqam (ties go down).
func MidiSnapStep(st *State, step int) int {
	rel := step - st.Tonic
	oct := floorDiv(rel, 24)
	r := rel - oct*24
	cum := []int{0}
	c := 0
	for _, i := range Maqams[st.Maqam].IV {
		c += i
		cum = append(cum, c)
	}
	best, bd := 0, 1000
	for _, x := range cum {
		d := r - x
		if d < 0 {
			d = -d
		}
		if d < bd {
			best, bd = x, d
		}
	}
	return st.Tonic + oct*24 + best
}

// MidiEvent handles one short MIDI message (status, data1, data2).
func (e *Engine) MidiEvent(b0, b1, b2 byte) {
	if e.EdActive() { // rhythm editor: keys are drum pads
		if b0&0xF0 == 0x90 && b2 > 0 {
			if k := midiDrumKind(int(b1)); k != "" {
				e.EdHit(k, b2 >= 100)
			}
		}
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.midiStart == nil {
		e.midiStart = map[string]float64{}
	}
	switch b0 & 0xF0 {
	case 0x90:
		if b2 > 0 {
			e.midiOn(int(b1), int(b2))
		} else {
			e.midiOffNote(int(b1))
		}
	case 0x80:
		e.midiOffNote(int(b1))
	case 0xE0:
		v := int(b1) | int(b2)<<7
		e.midiBend = float64(v-8192) / 8192
		if e.midiBend > 1 {
			e.midiBend = 1
		}
		e.applyBend()
	case 0xC0:
		e.midiMapped("pc" + itoa(int(b1)))
	case 0xB0:
		if b1 == 1 {
			e.SetMod(float64(b2) / 127)
		}
		if b1 == 123 || b1 == 120 {
			e.midiAllOff()
		}
		if e.ccDown == nil {
			e.ccDown = map[byte]bool{}
		}
		if b2 < 64 {
			e.ccDown[b1] = false
		} else if !e.ccDown[b1] && b1 != 123 && b1 != 120 {
			e.ccDown[b1] = true
			if e.midiMapped("cc" + itoa(int(b1))) {
				return
			}
		}
		if e.St.MidiCtl && b2 >= 64 {
			switch b1 {
			case 64:
				e.RequestFill()
			case 66:
				e.ToggleArranger(false)
			case 67:
				e.StepVariation(1)
			}
		}
	case 0xF0:
		if e.St.MidiCtl {
			switch b0 {
			case 0xFA, 0xFB:
				if !e.St.RhythmOn {
					e.ToggleArranger(false)
				}
			case 0xFC:
				if e.St.RhythmOn {
					e.ToggleArranger(false)
				}
			}
		}
	}
}

// ModCents is the current vibrato depth (cents) from the mod wheel.
var ModCents float64

// ModMaxCents: full-wheel depth (about a third of a quarter tone).
const ModMaxCents = 35

// SetMod sets the mod wheel position 0..1.
func (e *Engine) SetMod(x float64) {
	if x < 0 {
		x = 0
	}
	if x > 1 {
		x = 1
	}
	ModCents = x * ModMaxCents
}

// SplitInstIdx: the instrument the left hand plays (auto = a violin-like one).
func (e *Engine) SplitInstIdx() int {
	k := e.St.SplitInst
	if k > 0 && k <= len(Insts) {
		return k - 1
	}
	for _, key := range []string{"كمانج", "كمان", "violin", "Violin"} {
		for i := range Insts {
			if strings.Contains(Insts[i].Name, key) {
				return i
			}
		}
	}
	return e.St.Inst
}

// splitPlay: a left-hand note played by its own instrument (single voice, no harmony).
func (e *Engine) splitPlay(n, vel int) {
	st := &e.St
	step := (n-60)*2 + st.SplitOct*24 + st.Trans*2
	if st.MidiSnap {
		step = MidiSnapStep(st, step)
	}
	code := "L" + midiCode(n)
	if l, ok := e.keys[code]; ok {
		for _, v := range l {
			v.release(e.frame)
		}
	}
	f := FreqOfStep(step) * math.Pow(2, e.midiOff()/24)
	v := e.makeVoice(e.SplitInstIdx(), f, e.now(), 0.25+0.75*float64(vel)/127, busMaster)
	if v == nil {
		return
	}
	v.modv = true
	e.keys[code] = []*voice{v}
	e.sayNote(NameOfStep(step))
}

func midiCode(n int) string { return "midi" + itoa(n) }

func (e *Engine) midiOn(n, vel int) {
	st := &e.St
	if st.MidiSplit > 0 && n < st.MidiSplit {
		if st.SplitMode != 0 {
			e.splitPlay(n, vel)
		}
		if st.SplitMode != 1 {
			e.midiLeft(n)
		}
		return
	}
	step := (n-60)*2 + st.Octave*24 + st.Trans*2
	if st.MidiSnap {
		step = MidiSnapStep(st, step)
	}
	off := e.midiOff()
	vf := 0.25 + 0.75*float64(vel)/127
	r := KeyRes{Step: step, Off: off, Vel: vf}
	code := midiCode(n)
	e.startKey(code, r)
	e.midiStart[code] = off
	nm := NameOfStep(step)
	e.Cur = nm
	if st.Sync && !st.RhythmOn {
		st.Sync = false
		e.StartArranger(st.Intro, true)
		e.say("بدأت المرافقة.")
	}
	e.sayNote(nm)
}

func (e *Engine) midiOffNote(n int) {
	code := midiCode(n)
	if l, ok := e.keys["L"+code]; ok {
		delete(e.keys, "L"+code)
		for _, v := range l {
			v.release(e.frame)
		}
	}
	delete(e.midiStart, code)
	e.stopKey(code)
}

func (e *Engine) midiAllOff() {
	for code := range e.midiStart {
		e.stopKey(code)
	}
	e.midiStart = map[string]float64{}
	for code := range e.keys {
		if strings.HasPrefix(code, "Lmidi") {
			e.stopKey(code)
		}
	}
}

// MidiAllOff releases every MIDI-held note.
func (e *Engine) MidiAllOff() {
	e.mu.Lock()
	e.midiAllOff()
	e.mu.Unlock()
}

// midiLeft: a left-hand note picks the accompaniment chord (nearest maqam degree).
func (e *Engine) midiLeft(n int) {
	st := &e.St
	rel := mod((n-60)*2-st.Tonic, 24)
	cum := []int{0}
	c := 0
	for _, i := range Maqams[st.Maqam].IV {
		c += i
		cum = append(cum, c)
	}
	best, bd := 0, 1000
	for i, x := range cum {
		d := rel - x
		if d < 0 {
			d = -d
		}
		if d < bd {
			best, bd = i, d
		}
	}
	st.ChordDeg = best%7 + 1
	e.sayNote(e.ChordMsg(st.ChordDeg))
}

// applyBend moves every held melody note to the current bend.
func (e *Engine) applyBend() {
	if e.St.Port != 0 {
		return
	}
	off := e.midiOff()
	for code, st0 := range e.midiStart {
		vs, ok := e.keys[code]
		if !ok {
			delete(e.midiStart, code)
			continue
		}
		for _, v := range vs {
			v.pt = (off - st0) * math.Ln2 / 24
			v.om = 200
			v.sm = true
		}
	}
}

func (e *Engine) setBend(q float64) {
	rg := float64(e.St.MidiRange)
	if rg < 1 {
		rg = 2
	}
	b := q / (rg * 2)
	if b > 1 {
		b = 1
	}
	if b < -1 {
		b = -1
	}
	e.midiBend = b
	e.applyBend()
}

// splitKey: a computer-keyboard left-hand (bottom row) note played by the split instrument.
func (e *Engine) splitKey(code string, step int) {
	st := &e.St
	step += st.SplitOct * 24
	k := "L" + code
	if l, ok := e.keys[k]; ok {
		for _, v := range l {
			v.release(e.frame)
		}
	}
	f := FreqOfStep(step)
	v := e.makeVoice(e.SplitInstIdx(), f, e.now(), 0.85, busMaster)
	if v == nil {
		return
	}
	v.modv = true
	e.keys[k] = []*voice{v}
	e.sayNote(NameOfStep(step))
}

// SplitModeStep cycles what the left hand does; SplitInstStep picks another left instrument.
func (e *Engine) SplitModeStep() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.St.SplitMode = (e.St.SplitMode + 1) % 3
	e.say("الشمال: " + []string{"كورد مرافقة", "آلة بتعزف: " + Insts[e.SplitInstIdx()].Name, "الاتنين، والآلة " + Insts[e.SplitInstIdx()].Name}[e.St.SplitMode])
}

func (e *Engine) SplitInstStep(d int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := len(Insts) + 1
	e.St.SplitInst = ((e.St.SplitInst+d)%n + n) % n
	e.say("آلة الشمال: " + Insts[e.SplitInstIdx()].Name)
}

func (e *Engine) SplitOctStep(d int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	o := e.St.SplitOct + d
	if o < -3 || o > 3 {
		e.say("ده آخر أوكتاف للشمال")
		return
	}
	e.St.SplitOct = o
	e.say("أوكتاف الشمال " + octTxt(o))
}

// SplitPointStep moves the MIDI split point (a note number) by d semitones; first press sets 60.
func (e *Engine) SplitPointStep(d int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.St.MidiSplit == 0 {
		e.St.MidiSplit = 60
	} else {
		e.St.MidiSplit += d
	}
	if e.St.MidiSplit < 24 {
		e.St.MidiSplit = 24
	}
	if e.St.MidiSplit > 108 {
		e.St.MidiSplit = 108
	}
	e.say("نقطة التقسيم " + NameOfStep((e.St.MidiSplit-60)*2) + "، رقم " + itoa(e.St.MidiSplit))
}

// SplitOff turns the split point off.
func (e *Engine) SplitOff() {
	e.mu.Lock()
	e.St.MidiSplit = 0
	e.mu.Unlock()
	e.Say("التقسيم اتقفل")
}

// Wheel keys: one plain key each, held like a wheel. Bend glides smoothly while held and springs back on release.
var WheelCodes = []string{"Space", "Tab", "ShiftRight", "F10", "F11", "F12", "Numpad0", "Numpad1", "Numpad2", "Enter"}
var wheelDefault = [4]string{"Space", "ShiftRight", "Tab", "Enter"} // bend up, bend down, mod, sustain

// WheelKeyName: the key (as code) for function f (0 up, 1 down, 2 mod); "" if switched off.
func (st *State) WheelKeyName(f int) string {
	v := [4]int{st.KeyBU, st.KeyBD, st.KeyMD, st.KeySU}[f]
	switch {
	case v == 0:
		return wheelDefault[f]
	case v == 1 || v-2 >= len(WheelCodes):
		return ""
	}
	return WheelCodes[v-2]
}

func (e *Engine) wheelKey(c string, down bool) bool {
	hit := false
	for f := 0; f < 4; f++ {
		if n := e.St.WheelKeyName(f); n != "" && n == c {
			if f == 3 {
				e.sustain = down
				if !down {
					for _, v := range e.susHeld {
						v.release(e.frame)
					}
					e.susHeld = nil
				}
			} else {
				e.wheel[f] = down
			}
			hit = true
		}
	}
	return hit
}

// wheelTick moves the bend and mod levels toward what the held keys ask for.
func (e *Engine) wheelTick(m int) {
	dt := float64(m) / SR
	tgt := 0.0
	if e.wheel[0] {
		tgt++
	}
	if e.wheel[1] {
		tgt--
	}
	if tgt != 0 || e.kbBendOn {
		cur := e.midiBend
		if !e.kbBendOn {
			cur = 0
		}
		rate := dt / 0.7
		if tgt == 0 {
			rate = dt / 0.12
		}
		if cur < tgt {
			cur = math.Min(tgt, cur+rate)
		} else if cur > tgt {
			cur = math.Max(tgt, cur-rate)
		}
		e.kbBendOn = cur != 0
		e.midiBend = cur
		e.applyBend()
	}
	if e.wheel[2] || e.modLvl > 0 {
		if e.wheel[2] {
			e.modLvl = math.Min(1, e.modLvl+dt/0.35)
		} else {
			e.modLvl = math.Max(0, e.modLvl-dt/0.3)
		}
		ModCents = e.modLvl * ModMaxCents
	}
}

package engine

import "strings"

func (e *Engine) sayNote(s string) {
	if e.St.Ann == "off" {
		return
	}
	select {
	case <-e.Notes:
	default:
	}
	select {
	case e.Notes <- s:
	default:
	}
}

func octTxt(o int) string {
	if o > 0 {
		return "فوق " + itoa(o)
	} else if o < 0 {
		return "تحت " + itoa(-o)
	}
	return "عادي"
}

func (e *Engine) ScaleText() string {
	var p []string
	for _, s := range ScaleSteps(e.St.Maqam, e.St.Tonic) {
		p = append(p, NameOfStep(s))
	}
	return strings.Join(p, "، ")
}

func (e *Engine) LayerText() string {
	var p []string
	for _, g := range LayerGroups {
		s := " مقفول"
		if e.St.GroupOn(g.ID) {
			s = " شغال"
		}
		p = append(p, g.Name+s)
	}
	return strings.Join(p, "، ")
}
func (e *Engine) partsText() string {
	s := "الأجزاء: "
	st := &e.St
	if st.PDrums {
		s += "إيقاع "
	}
	if st.PBass {
		s += "باص "
	}
	if st.PChord {
		s += "كوردات"
	}
	if !st.PDrums && !st.PBass && !st.PChord {
		s += "كلها مقفولة"
	}
	return s
}
func (e *Engine) accText() string {
	st := &e.St
	s := e.varLabel(st.Variation) + "، الكورد " + ChordModes[st.ChordMode] + "، " + e.partsText()
	if st.ChordPat == "tak" {
		s += "، كوردات على التك"
	} else {
		s += "، كورد ممدود"
	}
	if st.Sync {
		s += "، بدء متزامن جاهز"
	}
	return s
}
func (e *Engine) StateText() string {
	st := &e.St
	r := e.Rhythm()
	ins := &Insts[st.Inst]
	kind := " (صوت مولّد)"
	if ins.Samp != "" && bankReady(ins.Samp) {
		kind = " (صوت حقيقي)"
	}
	on := "واقف"
	if st.RhythmOn {
		on = "شغال"
	}
	return "مقام " + Maqams[st.Maqam].Name + " على " + NameOfStep(st.Tonic) + "، الأوكتاف " + octTxt(st.Octave) + "، الآلة " + ins.Name + kind +
		"، هارموني " + Harms[st.Harm].Name + "، الصوت " + itoa(st.Vol) + ". الإيقاع " + r.Name + " بآلة " + Kits[st.Kit].Name + " " + r.Meter + " " + itoa(st.Bpm) + " نبضة، " + on +
		". " + e.accText() + ". الطبقات: " + e.LayerText() + ". كورد الدرجة " + Numerals[st.ChordDeg-1] + ". النغمات: " + e.ScaleText()
}

// NowText is the short "what is playing now" line (also shown in the status bar). Lock must be held.
func (e *Engine) NowText() string {
	st := &e.St
	r := e.Rhythm()
	on := "واقف"
	if st.RhythmOn {
		on = "شغال"
	}
	pt := map[string]string{"A": "أ", "B": "ب", "C": "ج", "D": "د"}[st.Variation]
	return "الإيقاع " + r.Name + "، الجزء " + pt + "، " + itoa(st.Bpm) + " نبضة، " + on + ". المقام " + Maqams[st.Maqam].Name + "، الآلة " + Insts[st.Inst].Name
}

func (e *Engine) togglePart(p *bool, label string) {
	*p = !*p
	if *p {
		e.say(label + " شغال")
	} else {
		e.say(label + " مقفول")
	}
}

func (e *Engine) ChordMsg(deg int) string {
	cv := ChordVoicing(e.St.Maqam, deg, e.St.Tonic)
	return "كورد " + NameOfStep(cv.RootStep) + "، الدرجة " + Numerals[deg-1]
}

func (e *Engine) SetInst(i int) { e.St.Inst = i }

// KeyUp releases a held note key.
func (e *Engine) KeyUp(code string) {
	e.mu.Lock()
	e.wheelKey(code, false)
	if e.sustain && e.St.Port == 0 {
		if l, ok := e.keys[code]; ok {
			delete(e.keys, code)
			delete(e.midiStart, code)
			e.susHeld = append(e.susHeld, l...)
			e.mu.Unlock()
			return
		}
		if l, ok := e.keys["L"+code]; ok {
			delete(e.keys, "L"+code)
			e.susHeld = append(e.susHeld, l...)
			e.mu.Unlock()
			return
		}
	}
	delete(e.midiStart, code)
	if l, ok := e.keys["L"+code]; ok {
		delete(e.keys, "L"+code)
		for _, v := range l {
			v.release(e.frame)
		}
	}
	e.stopKey(code)
	e.mu.Unlock()
}

// KeyDown handles a play-mode key (JS code names). Returns true if the key was used.
func (e *Engine) KeyDown(c string, shift, repeat bool) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := &e.St
	if st.ChordMode == "manual" && st.Mode == "maqam" {
		if i := idx(rowLow, c); i >= 0 {
			if repeat {
				return true
			}
			st.ChordDeg = i%7 + 1
			e.sayNote(e.ChordMsg(st.ChordDeg))
			return true
		}
	}
	if !shift && e.wheelKey(c, true) {
		return true
	}
	if r, ok := st.ResolveKey(c, shift); ok {
		if repeat || e.KeyHeld(c) {
			return true
		}
		if st.SplitMode != 0 && st.ChordMode != "manual" && idx(rowLow, c) >= 0 {
			e.splitKey(c, r.Step)
			return true
		}
		if e.midiBend != 0 {
			r.Off = e.midiOff()
		}
		e.startKey(c, r)
		if e.midiStart == nil {
			e.midiStart = map[string]float64{}
		}
		e.midiStart[c] = r.Off
		n := NameOfStep(r.Step)
		e.Cur = n
		if st.ChordMode == "follow" && r.Degree > 0 {
			st.ChordDeg = Follow[r.Degree-1]
		}
		if st.Sync && !st.RhythmOn {
			st.Sync = false
			e.StartArranger(st.Intro, true)
			e.say("بدأت المرافقة.")
		}
		if st.Ann == "degree" && r.Degree > 0 {
			e.sayNote(n + "، درجة " + itoa(r.Degree))
		} else {
			e.sayNote(n)
		}
		return true
	}
	digit := -1
	if len(c) == 6 && c[:5] == "Digit" && c[5] >= '1' && c[5] <= '8' {
		digit = int(c[5] - '1')
	}
	switch {
	case c == "Digit9" && shift:
		e.togglePart(&st.PBass, "الباص")
	case c == "Digit0" && shift:
		e.togglePart(&st.PChord, "الكوردات")
	case c == "Minus" && shift:
		e.togglePart(&st.PDrums, "الإيقاع")
	case c == "Equal" && shift:
		st.Inst = StepVisible(st.Inst, 1)
		e.say("الآلة " + Insts[st.Inst].Name)
	case digit >= 0 && shift:
		if vis := VisibleInsts(); digit < len(vis) {
			st.Inst = vis[digit]
			e.say("الآلة " + Insts[st.Inst].Name)
		} else {
			e.say("مفيش آلة بالرقم ده")
		}
	case digit >= 0:
		st.Maqam = digit
		e.say("مقام " + Maqams[digit].Name + " على " + NameOfStep(st.Tonic))
	case c == "Insert" && shift:
		st.ClapMode = (st.ClapMode + 1) % len(ClapModes)
		m := "شكل السقفة: " + ClapModes[st.ClapMode]
		if !e.Rhythm().ClapModes {
			m += ". بيشتغل في المهرجانات بس."
		}
		e.say(m)
	case c == "Backquote" && shift:
		st.Kit = (st.Kit + 1) % len(Kits)
		e.say("آلة الإيقاع: " + Kits[st.Kit].Name)
	case c == "Backquote":
		e.say(e.StateText())
	case c == "Digit9":
		e.ChangeRhythm(StepRhy(st.Rhy, -1))
	case c == "Digit0":
		e.ChangeRhythm(StepRhy(st.Rhy, 1))
	case c == "Minus" || c == "Equal":
		d := -5
		if c == "Equal" {
			d = 5
		}
		st.Bpm += d
		if st.Bpm < 30 {
			st.Bpm = 30
		}
		if st.Bpm > 240 {
			st.Bpm = 240
		}
		e.say("السرعة " + itoa(st.Bpm))
	case c == "Enter":
		e.ToggleSync()
	case shift && (c == "Home" || c == "End" || c == "Delete" || c == "PageUp" || c == "PageDown"):
		g := LayerGroups[map[string]int{"Home": 0, "End": 1, "Delete": 2, "PageUp": 3, "PageDown": 4}[c]]
		e.togglePart(st.GroupPtr(g.ID), g.Name)
	case c == "Space" && shift:
		e.say(e.LayerText() + ".")
	case c == "PageUp":
		if st.RhythmOn {
			e.say("المرافقة شغالة بالفعل.")
		} else {
			e.StartArranger(true, false)
		}
	case c == "PageDown":
		e.RequestEnding()
	case c == "Home":
		e.SetVariation("A")
	case c == "End":
		e.SetVariation("B")
	case c == "Insert" || c == "F9":
		e.SetVariation("C")
	case c == "Period" && !shift:
		e.SetVariation("D")
	case c == "Delete":
		e.RequestFill()
	case c == "Backslash" && shift:
		if st.ChordPat == "tak" {
			st.ChordPat = "hold"
			e.say("نمط الكوردات: كورد ممدود")
		} else {
			st.ChordPat = "tak"
			e.say("نمط الكوردات: ضربة على كل تك")
		}
	case c == "Backslash":
		k := (idxs(ChordOrder, st.ChordMode) + 1) % len(ChordOrder)
		st.ChordMode = ChordOrder[k]
		m := "الكورد: " + ChordModes[st.ChordMode]
		if st.ChordMode == "manual" {
			m += ". الصف السفلي Z لـ M بقى لاختيار الكورد."
		}
		e.say(m)
	case c == "Backspace":
		st.Harm = HarmOrder[(idxs(HarmOrder, st.Harm)+1)%len(HarmOrder)]
		e.say("هارموني " + Harms[st.Harm].Name)
	case c == "ArrowLeft" || c == "ArrowRight":
		d := 2
		if shift {
			d = 1
		}
		if c == "ArrowLeft" {
			d = -d
		}
		st.Tonic += d
		for st.Tonic < 0 {
			st.Tonic += 24
			st.Octave--
		}
		for st.Tonic > 23 {
			st.Tonic -= 24
			st.Octave++
		}
		if st.Octave < -2 {
			st.Octave = -2
		}
		if st.Octave > 2 {
			st.Octave = 2
		}
		e.say("القرار " + NameOfStep(st.Tonic))
	case (c == "ArrowUp" || c == "ArrowDown") && shift:
		d := -5
		if c == "ArrowUp" {
			d = 5
		}
		st.Vol += d
		if st.Vol < 0 {
			st.Vol = 0
		}
		if st.Vol > 100 {
			st.Vol = 100
		}
		e.say("الصوت " + itoa(st.Vol))
	case c == "ArrowUp" || c == "ArrowDown":
		n2 := st.Octave - 1
		if c == "ArrowUp" {
			n2 = st.Octave + 1
		}
		if n2 < -2 || n2 > 2 {
			e.say("ده آخر أوكتاف")
		} else {
			st.Octave = n2
			e.say("أوكتاف " + octTxt(n2))
		}
	case c == "Space":
		e.say(e.StateText())
	default:
		return false
	}
	return true
}

func idxs(a []string, s string) int { return idx(a, s) }

func (e *Engine) ToggleSync() {
	// e.St is a struct value: a copy would be changed and the toggle would never reach the engine.
	e.St.Sync = !e.St.Sync
	if e.St.Sync {
		e.say("بدء متزامن جاهز. المرافقة هتبدأ مع أول نغمة تعزفها.")
	} else {
		e.say("البدء المتزامن اتلغى.")
	}
}

func (e *Engine) NextVariation() {
	o := []string{"A", "B", "C", "D"}
	i := 0
	for j, v := range o {
		if v == e.St.Variation {
			i = j + 1
		}
	}
	e.SetVariation(o[i%4])
}

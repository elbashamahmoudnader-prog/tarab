package engine

// Live style keys (F-row in play mode). Lock held by caller.

// withIntro runs f with the intro setting forced.
func (e *Engine) withIntro(on bool, f func()) {
	old := e.St.Intro
	e.St.Intro = on
	f()
	e.St.Intro = old
}

// ToggleRhythmNoIntro starts the current variation directly (no intro), or stops.
func (e *Engine) ToggleRhythmNoIntro() {
	if e.St.RhythmOn {
		e.StopArranger(false)
		e.say("المرافقة وقفت.")
		return
	}
	e.withIntro(false, func() { e.StartArranger(false, false) })
}

// PlayIntro starts the accompaniment with intro n (1..3). Restarts if already running.
func (e *Engine) PlayIntro(n int) {
	ls := e.loopSetNow()
	have := 1
	if ls != nil && ls.nIntro > 0 {
		have = ls.nIntro
	}
	if ls != nil && ls.nIntro == 0 && !ls.has("intro") {
		have = 0
	}
	if have == 0 {
		e.say("الإيقاع ده مفيهوش إنترو.")
		return
	}
	if n > have {
		if have == 1 {
			e.say("الإنترو " + itoa(n) + " مش موجود. الإيقاع ده فيه إنترو واحد بس.")
		} else {
			e.say("الإنترو " + itoa(n) + " مش موجود. الإيقاع ده فيه " + itoa(have) + " إنترو.")
		}
		return
	}
	if e.St.RhythmOn {
		e.StopArranger(false)
	}
	if ls != nil && ls.nIntro > 0 {
		ls.introSel = n - 1
	}
	e.withIntro(true, func() { e.StartArranger(true, true) })
	r := e.Rhythm()
	e.say("إنترو " + itoa(n) + ". " + r.Name + "، " + itoa(e.St.Bpm) + " نبضة.")
}

// schNow makes the step scheduler start a new cycle right away.
func (e *Engine) schNow() {
	s := &e.sch
	if s.mode == "ending" || s.mode == "intro" {
		s.mode = "main"
	}
	s.step = 0
	s.next = e.now() + 0.03
}

// PlayVariation switches to variation n (1..4 = A..D) at once: fill first (if auto fill is on), then the variation.
func (e *Engine) PlayVariation(n int) {
	v := string(rune('A' + n - 1))
	if !e.St.RhythmOn {
		e.SetVariation(v)
		return
	}
	if ls := e.loopSetNow(); ls != nil {
		if !ls.has(v) {
			e.say("الجزء ده مش موجود في الإيقاع ده.")
			return
		}
		lp := &e.lp
		lp.pendEnd, lp.pendFill = false, false
		if ls.style && e.St.AutoFill && ls.nFill > 0 {
			ls.goPart(lp, secName("fill", fillFor(ls, v)), true, 0)
			lp.pendVar = v
		} else {
			ls.goPart(lp, v, false, 0)
			e.St.Variation, lp.pendVar = v, ""
		}
		e.say(e.varLabel(v) + ".")
		return
	}
	r := e.Rhythm()
	if (v == "C" || v == "D") && r.Midi != "" {
		if _, ok := midiSecs(r.Midi)[v]; !ok {
			e.say("الجزء ده مش موجود في الإيقاع ده.")
			return
		}
	}
	s := &e.sch
	s.pendVar, s.pendEnd = v, false
	s.pendFill = e.St.AutoFill && !(isSTY(r) && len(r.Plans["fill"]) == 0)
	e.schNow()
	e.say(VarNames[v] + ".")
}

// BreakNow plays the fill at once, then returns to the playing variation.
func (e *Engine) BreakNow() {
	if !e.St.RhythmOn {
		e.say("المرافقة مش شغالة.")
		return
	}
	if ls := e.loopSetNow(); ls != nil {
		if !ls.style || ls.nFill == 0 {
			if !ls.has("fill") {
				e.say("الإيقاع ده مفيهوش بريك.")
				return
			}
			ls.goPart(&e.lp, "fill", true, 0)
			return
		}
		v := e.St.Variation
		if e.lp.pendVar != "" {
			v = e.lp.pendVar
		}
		e.lp.pendFill, e.lp.pendEnd = false, false
		ls.goPart(&e.lp, secName("fill", fillFor(ls, v)), true, 0)
		e.say("بريك.")
		return
	}
	if r := e.Rhythm(); isSTY(r) && len(r.Plans["fill"]) == 0 {
		e.say("الإيقاع ده مفيهوش بريك.")
		return
	}
	e.sch.pendFill, e.sch.pendEnd = true, false
	e.schNow()
	e.say("بريك.")
}

// PlayEnding plays ending n (1..3).
func (e *Engine) PlayEnding(n int) {
	if !e.St.RhythmOn {
		e.say("المرافقة مش شغالة.")
		return
	}
	ls := e.loopSetNow()
	have := 1
	if ls != nil && ls.nEnd > 0 {
		have = ls.nEnd
	}
	if n > have {
		if have == 1 {
			e.say("الختام " + itoa(n) + " مش موجود. الإيقاع ده فيه ختام واحد بس.")
		} else {
			e.say("الختام " + itoa(n) + " مش موجود. الإيقاع ده فيه " + itoa(have) + " ختام.")
		}
		return
	}
	if ls != nil && ls.nEnd > 0 {
		ls.endSel = n - 1
	}
	if ls != nil {
		nx := ls.endPart()
		if !ls.has(nx) {
			e.say("الإيقاع ده مفيهوش ختام.")
			return
		}
		e.lp.pendFill, e.lp.pendVar, e.lp.pendEnd = false, "", false
		ls.goPart(&e.lp, nx, true, 0)
		e.say("ختام " + itoa(n) + ".")
		return
	}
	e.sch.pendEnd, e.sch.pendFill = true, false
	e.schNow()
	e.say("ختام.")
}

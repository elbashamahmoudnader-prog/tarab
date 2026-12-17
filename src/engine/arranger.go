package engine

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

var strokeWord = map[byte]string{'D': "دم", 'T': "تك", 'k': "كا", 't': "تك خفيف", '.': "سكتة"}

func (e *Engine) RhythmWords(r *Rhythm) string {
	if ls := LoopSets[r.ID]; ls != nil {
		var ps []string
		for _, p := range []string{"A", "B", "C", "D", "intro", "fill", "end"} {
			if ls.has(p) {
				ps = append(ps, p)
			}
		}
		inf := LoopInfo[strings.TrimPrefix(r.ID, "loop:")]
		if inf != "" {
			inf = " الملفات: " + inf + "."
		}
		if ls.style {
			return "ستايل WAV كامل: " + ls.summary() + "."
		}
		return "لوب WAV، أجزاء: " + strings.Join(ps, " ") + "." + inf
	}
	if r.Midi != "" {
		if ms := Midis[r.Midi]; ms != nil {
			return ms.Info
		}
		return ""
	}
	var w []string
	for i := 0; i < len(r.Steps); i++ {
		w = append(w, strokeWord[r.Steps[i]])
	}
	return strings.Join(w, "، ")
}

func phraseCycles(r *Rhythm) int {
	if float64(len(r.Steps))/float64(r.Spb) < 4 {
		return 2
	}
	return 1
}

// emptyPlan stands in for a rhythm whose patterns are missing (a damaged or old user file): the clock keeps running and
// nothing is played, instead of indexing an empty slice on the audio thread.
var emptyPlan = &Plan{}

func (e *Engine) plan(r *Rhythm, ph string) *Plan {
	l := r.Plans[ph]
	if len(l) == 0 {
		l = r.Plans["A"]
	}
	if len(l) == 0 {
		return emptyPlan
	}
	cm := e.St.ClapMode
	if cm < 0 || cm >= len(l) {
		cm = 0
	}
	return &l[cm]
}

func (e *Engine) chordDegNow() int {
	if e.sch.force1 {
		return 1
	}
	if e.St.ChordMode == "prog" {
		return Prog[Maqams[e.St.Maqam].ID][e.sch.cyc%4]
	}
	return e.St.ChordDeg
}

func (e *Engine) releaseHeld(t float64) {
	for _, v := range e.sch.held {
		v.release(e.fr(t))
	}
	e.sch.held = nil
}

func (e *Engine) startHold(t float64, deg int, dur float64) { e.startHoldV(t, deg, dur, 1) }

// startHoldV: sc scales the velocity (a soft pad under the stabs uses less than 1).
func (e *Engine) startHoldV(t float64, deg int, dur, sc float64) {
	e.releaseHeld(t)
	cv := ChordVoicing(e.St.Maqam, deg, e.St.Tonic)
	var made []*voice
	for i, s := range cv.Notes {
		vel := 0.7
		if i == 0 {
			vel = 0.9
		}
		vel *= sc
		if v := e.makeVoice(e.St.ChordInst, FreqOfStep(s), t, vel, busAcc); v != nil {
			made = append(made, v)
			v.release(e.fr(t + dur))
		}
	}
	e.sch.held = made
	e.sch.heldDeg = deg
}

func (e *Engine) chordStab(t float64, deg int, dur float64) {
	cv := ChordVoicing(e.St.Maqam, deg, e.St.Tonic)
	for _, s := range cv.Notes {
		if v := e.makeVoice(e.St.ChordInst, FreqOfStep(s), t, 0.55, busAcc); v != nil {
			v.release(e.fr(t + dur))
		}
	}
}

// chordArp: the chord notes one after another, quickly, low to high (a small broken-chord figure).
func (e *Engine) chordArp(t float64, deg int, d, dur float64) {
	cv := ChordVoicing(e.St.Maqam, deg, e.St.Tonic)
	ns := append([]int(nil), cv.Notes[:]...)
	sort.Ints(ns)
	gap := math.Min(d*0.35, 0.07)
	for i, s := range ns {
		if v := e.makeVoice(e.St.ChordInst, FreqOfStep(s), t+float64(i)*gap, 0.5-0.05*float64(i), busAcc); v != nil {
			v.release(e.fr(t + float64(i)*gap + dur))
		}
	}
}

func (e *Engine) playBass(k string, t, ln float64, deg int, vel float64) {
	cv := ChordVoicing(e.St.Maqam, deg, e.St.Tonic)
	s2 := cv.Oct
	if k == "r" {
		s2 = cv.Bass
	} else if k == "5" {
		s2 = cv.Fifth
	}
	if v := e.makeVoice(e.St.BassInst, FreqOfStep(s2), t, vel, busBass); v != nil {
		v.release(e.fr(t + ln))
	}
}

func (e *Engine) pickPhase() string {
	s := &e.sch
	r := e.Rhythm()
	var ph string
	switch {
	case s.mode == "ending":
		if s.endLeft > 0 {
			if s.endLeft == 1 {
				ph = "endFill"
			} else {
				ph = "end"
			}
			s.endLeft--
		} else {
			ph = "final"
		}
	case s.mode == "intro":
		if s.introLeft == 1 {
			ph = "introFill"
		} else {
			ph = "intro"
		}
		s.introLeft--
		if s.introLeft <= 0 {
			s.mode = "main"
		}
	case s.pendEnd:
		s.pendEnd = false
		s.mode = "ending"
		s.endLeft = e.introCycles(r)
		if s.endLeft == 1 {
			ph = "endFill"
		} else {
			ph = "end"
		}
		s.endLeft--
	case s.pendFill:
		ph = "fill"
		s.pendFill = false
		if s.pendVar != "" {
			e.St.Variation = s.pendVar
			s.pendVar = ""
		}
	default:
		if s.pendVar != "" {
			e.St.Variation = s.pendVar
			s.pendVar = ""
		}
		ph = e.St.Variation
	}
	return ph
}

func (e *Engine) drumHit(stroke byte, t float64, accent bool, gm float64, stp int) {
	if e.Rhythm().User {
		stp, accent = 0, true // played exactly as pressed in the editor
	}
	k := &Kits[e.St.Kit]
	var parts []KitPart
	switch stroke {
	case 'D':
		parts = k.D
	case 'T':
		parts = k.T
	case 't':
		parts = k.LowT
	case 'k':
		parts = k.K
	}
	for _, p := range parts {
		odd := (stroke == 'k' || stroke == 't') && stp%2 == 1
		rate := 1.0
		if p.R != 0 {
			rate = p.R
		}
		if odd {
			rate *= 1.09
		}
		g := 1.0
		if odd {
			g = 0.8
		}
		if gm == 0 {
			gm = 1
		}
		g *= gm * p.G
		if stroke == 'D' && !accent {
			g *= 0.82
		}
		tt := t + e.hT(stroke == 'k' || stroke == 't')
		if tt < e.now() {
			tt = e.now()
		}
		e.pcm(p.N, tt, g*e.hV(), rate, busDrum)
	}
}

func (e *Engine) layerHit(name string, vel, t float64, step int) {
	r := e.Rhythm()
	if r.User {
		step = 0
	}
	snd := r.Snd[name]
	if snd == nil {
		snd = LayerSnd[name]
	}
	if name == "sag" {
		if step%2 == 1 {
			snd = []KitPart{{N: "sag2", G: .4, R: 1.07}}
		} else {
			snd = []KitPart{{N: "sag2", G: .55, R: 1}}
		}
	}
	for _, p := range snd {
		b := busLay
		if p.N == "k808" {
			b = busDrum
		}
		tt := t + e.hT(vel < 0.6)
		if tt < e.now() {
			tt = e.now()
		}
		vv := vel * e.hV()
		if vv > 1 {
			vv = 1
		}
		e.pcm(p.N, tt, p.G*(0.25+0.75*vv), p.R, b)
	}
}

// isSTY: a rhythm imported from a Yamaha style. It has no intro or fill sections of its own, and switches part at bar lines.
func isSTY(r *Rhythm) bool { return r.User && strings.HasSuffix(r.ID, "_sty") }

// rawBus/rawGain: imported (STY) hits go to the layer bus, which has no tanh drive stage; the old route (busDrum) saturated.
var rawBus = busLay
var rawGain = 0.4

func (e *Engine) playLayers(lay map[string]string, step int, t float64, pl *Plan, d float64) {
	for _, nm := range LayerNames {
		if !e.St.GroupOn(layerGroupOf[nm]) {
			continue
		}
		s := lay[nm]
		if step >= len(s) || s[step] == '.' {
			continue
		}
		v, ok := Vel[s[step]]
		if !ok {
			v = 0.7
		}
		e.layerHit(nm, v, t+pl.offSec(nm, step, d), step)
	}
	if len(lay) > len(LayerNames) {
		var ks []string
		for k := range lay {
			if isRawLay(k) {
				ks = append(ks, k)
			}
		}
		sort.Strings(ks)
		for _, k := range ks {
			s := lay[k]
			if step >= len(s) || s[step] < 'a' || s[step] > 'p' {
				continue
			}
			nn, _ := strconv.Atoi(k[1:])
			base, rate, g := styVoice(nn)
			tt := t + pl.offSec(k, step, d)
			if tt < e.now() {
				tt = e.now()
			}
			e.pcm(base, tt, rawGain*g*(0.15+0.85*rawVel(s[step])), rate, rawBus)
		}
	}
}

func (e *Engine) playFinal(t float64) {
	r := e.Rhythm()
	if e.St.PDrums {
		e.drumHit('D', t, true, r.Dg, 0)
		e.drumHit('T', t, true, r.Dg, 0)
	}
	if e.St.PKit {
		e.layerHit("crash", 1, t, 0)
		e.layerHit("kick", 1, t, 0)
	}
	if e.St.PClap {
		e.layerHit("clap", 1, t, 0)
	}
	cv := ChordVoicing(e.St.Maqam, 1, e.St.Tonic)
	if e.St.PChord {
		for _, s := range cv.Notes {
			if v := e.makeVoice(e.St.ChordInst, FreqOfStep(s), t, 0.9, busAcc); v != nil {
				v.release(e.fr(t + 2.2))
			}
		}
	}
	if e.St.PBass {
		if v := e.makeVoice(e.St.BassInst, FreqOfStep(cv.Bass), t, 1, busBass); v != nil {
			v.release(e.fr(t + 2.0))
		}
	}
}

var mrole = []struct {
	n   string
	g   float64
	typ int
	grp string
}{{"dum", 1, 0, ""}, {"tak", .9, 0, ""}, {"ka", .7, 0, ""}, {"ka2", .7, 0, ""}, {"ttak", .7, 0, ""}, {"riq", .8, 1, "pSag"}, {"riqs", .6, 1, "pSag"}, {"sag1", .6, 1, "pSag"}, {"sag2", .6, 1, "pSag"}, {"sag3", .6, 1, "pSag"}, {"shk", .6, 1, "pSag"}, {"tamb", .6, 1, "pSag"}, {"hatc", .5, 1, "pHat"}, {"hatc2", .5, 1, "pHat"}, {"hato", .5, 1, "pHat"}, {"kick", 1, 1, "pKit"}, {"snare", .8, 1, "pKit"}, {"rim", .7, 1, "pKit"}, {"clap", .8, 1, "pClap"}, {"crash", .8, 1, "pKit"}, {"tomL", .8, 1, "pKit"}, {"tomH", .8, 1, "pKit"}, {"daff", 1, 0, ""}}

func (e *Engine) midiHit(role int, amp float64, t float64) {
	if role < 0 || role >= len(mrole) {
		return
	}
	m := mrole[role]
	if m.typ == 0 {
		if !e.St.PDrums {
			return
		}
	} else if !e.St.GroupOn(m.grp) {
		return
	}
	v := amp / 100
	b := busLay
	if m.typ == 0 {
		b = busDrum
	}
	e.pcm(m.n, t, m.g*(0.25+0.75*v), 1, b)
}

func (sec *MidiSec) prep() *midiIx {
	if sec.ix != nil {
		return sec.ix
	}
	n := sec.Bars * 16
	ix := &midiIx{make([][][]float64, n), make([][][]float64, n), make([][][]float64, n)}
	put := func(arr [][][]float64, tick float64, item []float64) {
		s := int(math.Floor(tick / 480))
		f := (tick - float64(s)*480) / 480
		if s >= 0 && s < n {
			arr[s] = append(arr[s], append([]float64{f}, item...))
		}
	}
	for _, e := range sec.H {
		put(ix.h, e[0], []float64{e[1], e[2]})
	}
	for _, e := range sec.B {
		put(ix.b, e[0], []float64{e[1], e[2], e[3]})
	}
	for _, e := range sec.C {
		put(ix.c, e[0], []float64{e[1], e[2]})
	}
	sec.ix = ix
	return ix
}

// midiSecs: the sections of a MIDI style, or nil when that style is not loaded (never a nil-pointer panic).
func midiSecs(id string) map[string]*MidiSec {
	if ms := Midis[id]; ms != nil {
		return ms.Secs
	}
	return nil
}

func (e *Engine) midiPick(r *Rhythm, ph string) *MidiSec {
	S := midiSecs(r.Midi)
	v := e.St.Variation
	switch ph {
	case "A", "B", "C", "D":
		if s, ok := S[ph]; ok {
			return s
		}
		return S["A"]
	case "intro", "introFill":
		if s, ok := S["intro"]; ok {
			return s
		}
		if s, ok := S[v]; ok {
			return s
		}
		return S["A"]
	case "end", "endFill":
		if s, ok := S["end"]; ok {
			return s
		}
	}
	if s, ok := S["f"+v+v]; ok {
		return s
	}
	for k, s := range S {
		if len(k) == 3 && k[0] == 'f' && k[2] == v[0] {
			return s
		}
	}
	for k, s := range S {
		if k[0] == 'f' {
			return s
		}
	}
	if s, ok := S[v]; ok {
		return s
	}
	return S["A"]
}

func (e *Engine) midiStep(t, d float64) {
	sec := e.sch.msec
	if sec == nil {
		return
	}
	ix := sec.prep()
	s := e.sch.step
	if s < 0 || s >= len(ix.h) {
		return
	}
	deg := e.chordDegNow()
	for _, en := range ix.h[s] {
		e.midiHit(int(en[1]), en[2], t+en[0]*d)
	}
	if e.St.PBass {
		for _, en := range ix.b[s] {
			note := int(en[1])
			pc := note % 12
			k := "5"
			if pc == 0 {
				if note >= 47 {
					k = "o"
				} else {
					k = "r"
				}
			} else if math.Min(float64(pc), float64(12-pc)) <= math.Abs(float64(pc-7)) {
				k = "r"
			}
			e.playBass(k, t+en[0]*d, math.Min(en[3]/480*d*0.95, 1.3), deg, en[2]/127)
		}
	}
	if e.St.PChord {
		for _, en := range ix.c[s] {
			e.chordStab(t+en[0]*d, deg, math.Min(math.Max(en[2]/480*d, 0.12), 0.5))
		}
	}
}

func (e *Engine) schedStep(t float64) {
	s := &e.sch
	r := e.Rhythm()
	e.hz = r.Midi == "" && !r.User
	plain := r.User && !e.St.UserAcc
	n := len(r.Steps)
	if r.Midi != "" {
		n = 16
		if s.msec != nil {
			n = s.msec.Bars * 16
		}
	}
	d := 60 / float64(e.St.Bpm) / float64(r.Spb)
	if isSTY(r) && s.mode == "main" && s.step > 0 && s.pendVar != "" && !s.pendFill && r.Beats > 0 && s.step%(r.Beats*r.Spb) == 0 {
		// an imported or recorded multi-bar rhythm switches part at the next bar line, keeping its position
		e.St.Variation = s.pendVar
		s.pendVar = ""
		s.plan = e.planFor(r, e.St.Variation)
	}
	if s.step == 0 {
		ph := e.pickPhase()
		s.phase = ph
		s.force1 = ph == "intro" || ph == "introFill" || ph == "final"
		if ph == "final" {
			e.hz = false
			if r.Midi == "" {
				e.playFinal(t)
			}
			e.releaseHeld(t)
			s.finalDone = true
			s.next = t + 10
			e.StopArranger(true)
			return
		}
		isF := ph == "fill" || ph == "introFill" || ph == "endFill"
		s.crashNow = s.afterFill && !isF
		s.afterFill = isF
		s.plan = e.planFor(r, ph)
		if r.Midi != "" {
			s.msec = e.midiPick(r, ph)
			if s.msec == nil {
				// the style file is missing or damaged: keep the clock going, play nothing
				s.msec = &MidiSec{Bars: 1}
			}
			if s.msec.Bars < 1 {
				s.msec.Bars = 1
			}
			n = s.msec.Bars * 16
		}
	}
	plan := s.plan
	if r.Midi != "" {
		e.midiStep(t, d)
		s.next = t + d
		s.step++
		if s.step >= n {
			s.step = 0
			s.cyc++
		}
		return
	}
	var c byte = '.'
	if s.step < len(plan.Drum) {
		c = plan.Drum[s.step]
	}
	deg := e.chordDegNow()
	remain := float64(n-s.step)*d - 0.04
	if c != '.' && e.St.PDrums {
		e.drumHit(c, t+plan.offSec("D", s.step, d), s.step == 0, r.Dg, s.step)
	}
	if s.step == 0 && s.crashNow && e.St.PKit {
		e.layerHit("crash", 1, t, 0)
	}
	e.playLayers(plan.Lay, s.step, t, plan, d)
	if e.St.PBass && !plain {
		for i, b := range plan.Bass {
			if b.Step == s.step {
				nx := n
				if i+1 < len(plan.Bass) {
					nx = plan.Bass[i+1].Step
				}
				ln := math.Min(float64(nx-s.step)*d*0.95, 1.3)
				vel := 0.85
				if s.step == 0 {
					vel = 1
				}
				bd := deg
				if b.Nx {
					bd = e.nextDeg(deg)
					vel *= 0.8
				}
				e.playBass(b.K, t, ln, bd, math.Min(vel*e.hV(), 1))
			}
		}
	}
	if plain {
	} else if e.St.PChord && e.St.ChordPat == "tak" {
		if c == 'T' {
			e.chordStab(t, deg, math.Min(d*1.3, 0.4))
		}
		if r.Full {
			hold, arp := false, false
			for _, ce := range plan.Chord {
				if ce.Step == s.step {
					if ce.T == "hold" {
						hold = true
					} else if ce.T == "arp" {
						arp = true
					}
				}
			}
			if hold || (s.held != nil && s.heldDeg != deg) {
				e.startHoldV(t, deg, remain, 0.42)
			}
			if arp && c != 'T' {
				e.chordArp(t, deg, d, math.Min(d*1.8, 0.45))
			}
		}
	} else if e.St.PChord {
		hold, stab, arp := false, false, false
		for _, ce := range plan.Chord {
			if ce.Step == s.step {
				switch ce.T {
				case "hold":
					hold = true
				case "arp":
					arp = true
				default:
					stab = true
				}
			}
		}
		if hold || (s.held != nil && s.heldDeg != deg) {
			e.startHold(t, deg, remain)
		}
		if stab {
			e.chordStab(t, deg, math.Min(d*1.6, 0.5))
		}
		if arp {
			e.chordArp(t, deg, d, math.Min(d*1.8, 0.45))
		}
	}
	s.next = t + d
	s.step++
	if s.step >= n {
		s.step = 0
		s.cyc++
	}
}

func (e *Engine) tick() {
	e.metroTick()
	if e.ed != nil && e.ed.active {
		e.edTick()
		return
	}
	if !e.St.RhythmOn {
		return
	}
	if isLoop(e.Rhythm()) {
		return
	}
	look := 0.15
	if e.Rhythm().User {
		look = 0.4 // recorded micro-timing can pull a hit earlier than its step
	}
	for e.St.RhythmOn && e.sch.next < e.now()+look {
		e.schedStep(e.sch.next)
	}
}

// ---- arranger control (call with the lock held) ----
func (e *Engine) StartArranger(withIntro, silent bool) {
	s := &e.sch
	e.St.RhythmOn = true
	s.step, s.cyc = 0, 0
	s.pendFill, s.pendEnd, s.pendVar = false, false, ""
	s.mainBar, s.fillN = 0, 0
	s.finalDone, s.held, s.afterFill, s.crashNow = false, nil, false, false
	if withIntro && !isSTY(e.Rhythm()) {
		s.mode = "intro"
		s.introLeft = e.introCycles(e.Rhythm())
	} else {
		s.mode = "main"
	}
	s.next = e.now() + 0.08
	e.loopStart()
	if !silent {
		pre := ""
		if withIntro {
			pre = "مقدمة ثم "
		}
		r := e.Rhythm()
		e.say(pre + e.varLabel(e.St.Variation) + ". " + r.Name + " " + r.Meter + "، " + itoa(e.St.Bpm) + " نبضة.")
	}
}

func (e *Engine) StopArranger(afterFinal bool) {
	e.St.RhythmOn = false
	if !afterFinal {
		e.releaseHeld(e.now())
	}
	if afterFinal {
		e.say("ختام.")
	}
}

func (e *Engine) ToggleArranger(silent bool) {
	if e.St.RhythmOn {
		e.StopArranger(false)
		if !silent {
			e.say("المرافقة وقفت.")
		}
	} else {
		e.StartArranger(e.St.Intro, silent)
	}
}
func (e *Engine) RequestEnding() {
	if !e.St.RhythmOn {
		e.say("المرافقة مش شغالة.")
		return
	}
	if isLoop(e.Rhythm()) {
		e.lp.pendEnd = true
		if e.loopSetNow() != nil && e.loopSetNow().style {
			e.say("ختام " + e.loopSetNow().endLabel() + "في البار الجاية.")
			return
		}
		e.say("الختام في نهاية الدورة.")
		return
	}
	e.sch.pendEnd = true
	e.say("الختام في الدورة الجاية.")
}
func (e *Engine) RequestFill() {
	if !e.St.RhythmOn {
		e.say("المرافقة مش شغالة.")
		return
	}
	if ls := e.loopSetNow(); ls != nil {
		if ls.style && ls.nFill > 0 {
			e.requestStyleFill(ls)
			return
		}
		if !ls.has("fill") {
			e.say("اللوب ده مفيهوش فيل.")
			return
		}
		e.lp.pendFill = true
		e.say("فيل إن في نهاية الدورة.")
		return
	}
	if r := e.Rhythm(); isSTY(r) && len(r.Plans["fill"]) == 0 {
		e.say("الإيقاع ده مفيهوش فيل.")
		return
	}
	e.sch.pendFill = true
	e.say("فيل إن في الدورة الجاية.")
}
func (e *Engine) SetVariation(v string) {
	if e.loopSetVar(v) {
		return
	}
	r := e.Rhythm()
	if (v == "C" || v == "D") && r.Midi != "" {
		ok := false
		if r.Midi != "" {
			_, ok = midiSecs(r.Midi)[v]
		}
		if !ok {
			e.say("الجزء ده مش موجود في الإيقاع ده.")
			return
		}
	}
	if e.St.RhythmOn {
		e.sch.pendVar = v
		if r := e.Rhythm(); e.St.AutoFill && !(isSTY(r) && len(r.Plans["fill"]) == 0) {
			e.sch.pendFill = true
		}
		m := VarNames[v] + " في الدورة الجاية"
		if e.St.AutoFill {
			m += " بعد فيل إن."
		} else {
			m += "."
		}
		e.say(m)
	} else {
		e.St.Variation = v
		e.say(VarNames[v] + ".")
	}
}

// StepVariation moves to the previous/next main part (A, B, C, D), skipping parts the rhythm lacks.
func (e *Engine) StepVariation(d int) {
	order := "ABCD"
	i := strings.Index(order, e.St.Variation)
	if i < 0 {
		i = 0
	}
	r := e.Rhythm()
	for k := 0; k < 4; k++ {
		i = (i + 4 + d) % 4
		v := string(order[i])
		if (v == "C" || v == "D") && r.Midi != "" {
			if _, ok := midiSecs(r.Midi)[v]; !ok {
				continue
			}
		}
		e.SetVariation(v)
		return
	}
}

func instIndex(id string) int {
	for i := range Insts {
		if Insts[i].ID == id {
			return i
		}
	}
	return -1
}

func (e *Engine) applyStyleInst(r *Rhythm) string {
	key := r.Family + "|" + r.BassID + "|" + r.ChordID
	if e.St.styleKey == key {
		return ""
	}
	e.St.styleKey = key
	msg := ""
	if b := instIndex(r.BassID); b >= 0 {
		e.St.BassInst = b
		msg += " الباص " + Insts[b].Name + "."
	}
	if c := instIndex(r.ChordID); c >= 0 {
		e.St.ChordInst = c
		msg += " الكوردات " + Insts[c].Name + "."
	}
	return msg
}

// SetRhythm selects a rhythm (loads its tempo and style instruments). Returns the style message.
func (e *Engine) SetRhythm(i int) string {
	if i < 0 || i >= len(Rhythms) {
		return ""
	}
	SyncRhyGroup(i)
	e.St.Bpm = Rhythms[i].Bpm
	e.St.Rhy = i
	if Rhythms[i].Midi != "" && (e.St.Variation == "C" || e.St.Variation == "D") {
		if _, ok := midiSecs(Rhythms[i].Midi)[e.St.Variation]; !ok {
			e.St.Variation = "B"
		}
	}
	im := e.applyStyleInst(&Rhythms[i])
	if isLoop(&Rhythms[i]) {
		e.loopStart()
	}
	if e.St.RhythmOn {
		e.sch.step, e.sch.cyc = 0, 0
		e.sch.mainBar = 0
		e.sch.next = e.now() + 0.08
		e.sch.mode = "main"
		e.sch.pendFill = false
	}
	return im
}

func (e *Engine) ChangeRhythm(i int) {
	im := e.SetRhythm(i)
	r := e.Rhythm()
	e.say(r.Name + " " + r.Meter + "، " + itoa(e.St.Bpm) + " نبضة." + im + " " + e.RhythmWords(r))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}

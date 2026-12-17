package engine

import (
	"math"
	"sort"
	"strings"
)

// ---------- the listener: maqam detection from what is played ----------

type lnote struct {
	pc int
	t  float64
}

type listener struct {
	notes   []lnote
	mode    int // 0 off, 1 hints after a pause, 2 follow (hints + move the maqam)
	pending string
	lastAt  float64 // when the last hint or follow was spoken
	lastKey int     // last claimed maqam*24+tonic, -1 none
	since   int     // notes since the last claim
	lastT   float64
	lastStp int
	has     bool
	onsets  []float64
}

type guess struct {
	m, t  int
	score float64
}

func (e *Engine) lisNow() float64 {
	if e.Clock != nil {
		return e.Clock()
	}
	return e.now()
}

// listen records one played note. Notes that only restate the current maqam are ignored:
// in maqam mode (or with MIDI snap) every note is in the scale, so they say nothing.
func (e *Engine) listen(code string, step int, off float64) {
	st := &e.St
	isMidi := strings.HasPrefix(code, "midi")
	if isMidi && st.MidiSnap {
		return
	}
	if !isMidi && st.Mode != "chromatic" {
		return
	}
	s := step + int(math.Round(off))
	t := e.lisNow()
	l := &e.lis
	l.notes = append(l.notes, lnote{mod(s, 24), t})
	if len(l.notes) > 64 {
		l.notes = l.notes[len(l.notes)-64:]
	}
	l.onsets = append(l.onsets, t)
	if len(l.onsets) > 32 {
		l.onsets = l.onsets[len(l.onsets)-32:]
	}
	l.lastT, l.lastStp, l.has = t, s, true
	l.since++
}

// detect ranks every maqam on every tonic against the recent notes (newer notes count more).
func detectMaqam(notes []lnote, now float64) ([]guess, int, int) {
	var w [24]float64
	tot := 0.0
	distinct := 0
	for _, n := range notes {
		a := math.Exp(-(now - n.t) / 25)
		w[n.pc] += a
		tot += a
	}
	for _, x := range w {
		if tot > 0 && x/tot > 0.03 {
			distinct++
		}
	}
	if tot == 0 {
		return nil, 0, 0
	}
	lastPC := notes[len(notes)-1].pc
	var gs []guess
	for m := range Maqams {
		for t := 0; t < 24; t++ {
			var in [24]bool
			c := t
			in[c] = true
			cnt := 1
			for _, iv := range Maqams[m].IV[:6] {
				c = (c + iv) % 24
				in[c] = true
				cnt++
			}
			inW, outW := 0.0, 0.0
			covered := 0
			for pc := 0; pc < 24; pc++ {
				if in[pc] {
					inW += w[pc]
					if w[pc]/tot > 0.05 {
						covered++
					}
				} else {
					outW += w[pc]
				}
			}
			sc := (inW-0.9*outW)/tot + 0.25*w[t]/tot + 0.3*float64(covered)/7
			if lastPC == t {
				sc += 0.12
			}
			gs = append(gs, guess{m, t, sc})
		}
	}
	sort.SliceStable(gs, func(a, b int) bool { return gs[a].score > gs[b].score })
	return gs, len(notes), distinct
}

func gname(g guess) string { return Maqams[g.m].Name + " على " + NameOfStep(g.t) }

// Verdict returns a spoken estimate. conf: 0 not enough notes, 1 low, 2 medium, 3 high.
func (e *Engine) verdict() (string, int, guess) {
	l := &e.lis
	if len(l.notes) == 0 {
		return "لسه ماسمعتش نغمات. اعزف شوية في الوضع الكروماتي أو من كيبورد MIDI من غير تقريب، وبعدها اسأل.", 0, guess{}
	}
	gs, n, d := detectMaqam(l.notes, e.lisNow())
	if n < 8 || d < 4 {
		return "محتاج نغمات أكتر أسمعها (لعبت " + itoa(n) + " وفيهم " + itoa(d) + " درجات مختلفة).", 0, guess{}
	}
	best := gs[0]
	var second guess
	for _, g := range gs[1:] {
		if g.m != best.m || g.t != best.t {
			second = g
			break
		}
	}
	gap := best.score - second.score
	conf := 1
	if best.score >= 0.9 && gap >= 0.08 {
		conf = 3
	} else if best.score >= 0.75 && gap >= 0.03 {
		conf = 2
	}
	var s string
	switch conf {
	case 3:
		s = "غالبا " + gname(best) + "."
	case 2:
		s = "يشبه " + gname(best) + "."
	default:
		s = "مش متأكد، ممكن " + gname(best)
		s += " أو " + gname(second) + "."
	}
	if conf >= 2 {
		s += " التاني: " + gname(second) + "."
	}
	return s, conf, best
}

// SayMaqamGuess speaks the current estimate.
func (e *Engine) SayMaqamGuess() {
	e.mu.Lock()
	defer e.mu.Unlock()
	s, _, _ := e.verdict()
	e.say(s)
}

// AdoptGuess sets the maqam and tonic to the estimate.
func (e *Engine) AdoptGuess() {
	e.mu.Lock()
	defer e.mu.Unlock()
	s, conf, g := e.verdict()
	if conf == 0 {
		e.say(s)
		return
	}
	e.St.Maqam, e.St.Tonic = g.m, g.t
	e.lis.lastKey = g.m*24 + g.t
	e.say("ضبطت " + gname(g) + ".")
}

// CycleListener cycles off, hints, follow.
func (e *Engine) CycleListener() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.lis.mode = (e.lis.mode + 1) % 3
	e.lis.lastKey = -1
	e.lis.since = 0
	switch e.lis.mode {
	case 0:
		e.say("المستمع مقفول.")
	case 1:
		e.say("المستمع بيدّي تلميح بعد ما توقف شوية.")
	default:
		e.say("المستمع بيتبعك: بيغيّر المقام والمرافقة لوحده لما يتأكد. شغال بس في الوضع الكروماتي أو MIDI.")
	}
}

// listenTick runs every audio block (lock held): after a pause it may speak a hint or follow.
func (e *Engine) listenTick() {
	l := &e.lis
	if l.mode == 0 || !l.has || l.since < 10 {
		return
	}
	now := e.lisNow()
	if now-l.lastT < 1.3 || now-l.lastAt < 20 {
		return
	}
	s, conf, g := e.verdict()
	l.since = 0
	if conf < 2 {
		return
	}
	k := g.m*24 + g.t
	if k == l.lastKey {
		return
	}
	l.lastKey = k
	l.lastAt = now
	if l.mode == 2 && conf >= 3 && (e.St.Maqam != g.m || e.St.Tonic != g.t) {
		e.St.Maqam, e.St.Tonic = g.m, g.t
		e.say("بتلعب " + gname(g) + ". المرافقة اتبعتك.")
		return
	}
	e.say(s)
}

// ---------- improvisation guide ----------

func (e *Engine) GuideText() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := &e.St
	m := Maqams[st.Maqam]
	sc := ScaleSteps(st.Maqam, st.Tonic)
	var sb strings.Builder
	sb.WriteString(m.Name + " على " + NameOfStep(st.Tonic) + ". القرار " + NameOfStep(st.Tonic) + "، ونغمة الارتكاز التانية تقريبا " + NameOfStep(sc[4]) + ".")
	for i, iv := range m.IV[:6] {
		if iv == 6 {
			sb.WriteString(" الفاصلة الكبيرة بين " + NameOfStep(sc[i]) + " و" + NameOfStep(sc[i+1]) + "، دي اللي بتدي الطابع.")
			break
		}
	}
	for i, iv := range m.IV[:6] {
		if iv == 3 {
			sb.WriteString(" فيه ربع تون في " + NameOfStep(sc[i+1]) + ".")
			break
		}
	}
	l := &e.lis
	if l.has {
		pc := mod(l.lastStp, 24)
		deg := -1
		for i := 0; i < 7; i++ {
			if mod(sc[i], 24) == pc {
				deg = i
			}
		}
		if deg >= 0 {
			up := sc[(deg+1)%8]
			dn := sc[(deg+6)%7]
			sb.WriteString(" إنت على " + NameOfStep(pc) + "، درجة " + itoa(deg+1) + ". فوقها " + NameOfStep(up) + " وتحتها " + NameOfStep(dn) + ".")
			if deg != 0 && deg != 4 {
				best, bd := 0, 99
				for _, d := range []int{0, 4} {
					dist := mod(sc[d]-pc, 24)
					if dist > 12 {
						dist = 24 - dist
					}
					if dist < bd {
						bd, best = dist, d
					}
				}
				sb.WriteString(" أقرب نغمة استقرار " + NameOfStep(sc[best]) + ".")
			} else {
				sb.WriteString(" دي نغمة استقرار، تقدر توقف عليها.")
			}
		} else {
			sb.WriteString(" آخر نغمة لعبتها (" + NameOfStep(pc) + ") برا المقام.")
		}
	}
	return sb.String()
}

// ---------- tempo from playing ----------

func (e *Engine) TempoFromPlaying() {
	e.mu.Lock()
	defer e.mu.Unlock()
	l := &e.lis
	now := e.lisNow()
	var ts []float64
	for _, t := range l.onsets {
		if now-t < 14 {
			ts = append(ts, t)
		}
	}
	if len(ts) < 6 {
		e.say("محتاج 6 نغمات على الأقل في آخر كام ثانية. اعزف بإيقاع ثابت وجرب تاني.")
		return
	}
	best, bc := 0, 0.0
	coh := make([]float64, 241)
	for b := 50; b <= 180; b++ {
		p := 60.0 / float64(b)
		var sx, sy float64
		for _, t := range ts {
			a := 2 * math.Pi * math.Mod(t, p) / p
			sx += math.Cos(a)
			sy += math.Sin(a)
		}
		c := math.Hypot(sx, sy) / float64(len(ts))
		coh[b] = c
		if c > bc {
			bc = c
		}
	}
	for b := 180; b >= 50; b-- {
		if coh[b] >= bc*0.93 {
			best = b
			break
		}
	}
	if bc < 0.6 || best == 0 {
		e.say("مش لاقي نبضة واضحة في عزفك.")
		return
	}
	e.St.Bpm = best
	e.say("السرعة " + itoa(best) + " نبضة على عزفك.")
}

// ---------- drone that follows the maqam ----------

type droneSt struct {
	voices []*voice
	key    int
	until  float64
}

func (e *Engine) droneTick() {
	st := &e.St
	d := &e.dr
	if st.Drone <= 0 {
		if len(d.voices) > 0 {
			t := e.now()
			for _, v := range d.voices {
				v.release(e.fr(t))
			}
			d.voices = nil
		}
		return
	}
	t := e.now()
	key := (st.Maqam*24+st.Tonic)*1000 + st.DroneInst*10 + st.Drone
	if key == d.key && len(d.voices) > 0 && t < d.until-1.5 {
		return
	}
	if len(d.voices) > 0 && key != d.key {
		for _, v := range d.voices {
			v.release(e.fr(t))
		}
	}
	base := st.Tonic - 24
	steps := []int{base, DegreeToStep(4, st.Maqam, base), base + 24}
	vel := 0.55 * float64(st.Drone) / 10
	dur := 16.0
	var made []*voice
	for i, s := range steps {
		vv := vel
		if i == 2 {
			vv *= 0.5
		}
		if v := e.makeVoice(st.DroneInst, FreqOfStep(s), t, vv, busAcc); v != nil {
			v.release(e.fr(t + dur))
			made = append(made, v)
		}
	}
	d.voices = made
	d.key = key
	d.until = t + dur
}

package engine

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
)

// ---------- live rhythm editor ----------

type EdCfg struct {
	Beats, Spb, Bars, CountBars int
	Part                        string
	Metro                       bool
	CompMs                      int
	Announce, Overdub, AutoFix  bool
	SilenceSec                  int
	TolMs                       int
	Existing                    int // index in Rhythms of a user rhythm to add a part to, or -1
}

type edEv struct {
	kind   string
	accent bool
	t      float64 // engine time of the key press
}

type edState struct {
	active   bool
	cfg      EdCfg
	r        *Rhythm
	n        int
	step     int
	cstep    int
	phase    string // count, rec, preview, review
	passes   int
	next     float64
	anchor   float64 // engine time of step 0 of the first recording pass
	lastHit  float64
	base     edSnap
	events   []edEv
	cleared  bool
	bpm      float64 // tempo used (inferred from the hits)
	mult     float64 // user doubling/halving of the inferred tempo
	note     string  // how the tempo was chosen
	fixedBpm float64 // >0: tempo given by an existing rhythm
	startBpm int
	recent   map[string]float64
}

type edSnap struct {
	drum string
	lay  map[string]string
	off  map[string][]int
}

func dots(n int) string { return strings.Repeat(".", n) }

func (ed *edState) plan() *Plan { return &ed.r.Plans[ed.cfg.Part][0] }

func newBlankPlan(n int) Plan {
	p := Plan{Drum: dots(n), Lay: map[string]string{}}
	for _, l := range LayerNames {
		p.Lay[l] = dots(n)
	}
	return p
}

func (ed *edState) takeSnap() edSnap {
	pl := ed.plan()
	s := edSnap{drum: pl.Drum, lay: map[string]string{}}
	for k, v := range pl.Lay {
		s.lay[k] = v
	}
	if pl.Off != nil {
		s.off = map[string][]int{}
		for k, v := range pl.Off {
			s.off[k] = append([]int(nil), v...)
		}
	}
	return s
}

func (ed *edState) stepDur(bpm int) float64 { return 60 / float64(bpm) / float64(ed.cfg.Spb) }

// snap maps a (fractional) grid position to a cell. Tolerance: a hit within tolMs of a beat
// or half-beat cell goes to that cell, otherwise to the nearest cell.
func (ed *edState) snap(pos float64, d float64) int {
	return ((ed.snapRaw(pos, d) % ed.n) + ed.n) % ed.n
}

func (ed *edState) snapRaw(pos float64, d float64) int {
	spb := ed.cfg.Spb
	best := int(math.Round(pos))
	if ed.cfg.TolMs > 0 {
		tol := float64(ed.cfg.TolMs) / 1000 / d
		b := math.Round(pos/float64(spb)) * float64(spb)
		if math.Abs(pos-b) <= tol {
			best = int(b)
		} else if spb%2 == 0 {
			h := float64(spb / 2)
			hb := math.Round(pos/h) * h
			if math.Abs(pos-hb) <= tol {
				best = int(hb)
			}
		}
	}
	if best < 0 {
		best = 0
	}
	return best
}

// chooseBars picks the loop length in bars so that nothing he played is cut off or overwritten:
// the smallest length where the later passes repeat the first one, otherwise everything he played.
func (ed *edState) chooseBars(cells []int) int {
	bar := ed.cfg.Beats * ed.cfg.Spb
	mx := 0
	for _, c := range cells {
		if c > mx {
			mx = c
		}
	}
	maxBars := 256 / bar
	if maxBars < 1 {
		maxBars = 1
	}
	need := mx/bar + 1
	if need > maxBars {
		need = maxBars
	}
	for _, b := range []int{1, 2, 4, 8, 16, 32} {
		if b > maxBars {
			break
		}
		n := b * bar
		last := mx / n
		if last == 0 {
			return b
		}
		seg := make([]map[string]bool, last+1)
		for i := range seg {
			seg[i] = map[string]bool{}
		}
		for i, c := range cells {
			seg[c/n][ed.events[i].kind+"@"+itoa(c%n)] = true
		}
		ok := true
		for sidx := 1; sidx <= last && ok; sidx++ {
			for k := range seg[sidx] {
				if !seg[0][k] {
					ok = false
					break
				}
			}
			if (sidx < last || last == 1) && len(seg[sidx]) != len(seg[0]) {
				ok = false
			}
		}
		if ok {
			return b
		}
	}
	return need
}

// rebuild writes the part from the starting content plus the events.
func (ed *edState) rebuild(d float64) {
	if ed.cfg.Existing < 0 {
		cells := make([]int, len(ed.events))
		for i, ev := range ed.events {
			cells[i] = ed.snapRaw((ev.t-ed.events[0].t)/d, d)
		}
		b := 1
		if len(cells) > 0 {
			b = ed.chooseBars(cells)
		}
		ed.cfg.Bars = b
		ed.r.Bars = b
		ed.n = ed.cfg.Beats * ed.cfg.Spb * b
	}
	pl := ed.plan()
	if ed.cleared || ed.cfg.Existing < 0 {
		b := newBlankPlan(ed.n)
		pl.Drum, pl.Lay, pl.Off = b.Drum, b.Lay, nil
	} else {
		pl.Drum = ed.base.drum
		pl.Lay = map[string]string{}
		for k, v := range ed.base.lay {
			pl.Lay[k] = v
		}
		pl.Off = nil
		if ed.base.off != nil {
			pl.Off = map[string][]int{}
			for k, v := range ed.base.off {
				pl.Off[k] = append([]int(nil), v...)
			}
		}
	}
	sum := map[string][]float64{}
	cnt := map[string][]int{}
	for _, ev := range ed.events {
		pos := (ev.t - ed.events[0].t) / d
		raw := ed.snapRaw(pos, d)
		st := ((raw % ed.n) + ed.n) % ed.n
		ed.write(ev, st)
		key := ev.kind
		if len(key) == 1 {
			key = "D"
		}
		if sum[key] == nil {
			sum[key] = make([]float64, ed.n)
			cnt[key] = make([]int, ed.n)
		}
		sum[key][st] += pos - float64(raw)
		cnt[key][st]++
	}
	// keep his real timing: the offset of each hit from its cell, unless it is within the tolerance (then the cell is exact)
	for key, sv := range sum {
		for st, c := range cnt[key] {
			if c == 0 {
				continue
			}
			o := sv[st] / float64(c)
			if math.Abs(o)*d*1000 <= float64(ed.cfg.TolMs) {
				o = 0
			}
			if o > 0.5 {
				o = 0.5
			}
			if o < -0.5 {
				o = -0.5
			}
			v := int(math.Round(o * 1000))
			if v == 0 && (pl.Off == nil || pl.Off[key] == nil) {
				continue
			}
			if pl.Off == nil {
				pl.Off = map[string][]int{}
			}
			if len(pl.Off[key]) != ed.n {
				pl.Off[key] = make([]int, ed.n)
			}
			pl.Off[key][st] = v
		}
	}
}

func (ed *edState) write(ev edEv, st int) {
	pl := ed.plan()
	if len(ev.kind) == 1 {
		pl.Drum = setCh(pl.Drum, st, ev.kind[0], false)
	} else {
		c := byte('x')
		if ev.accent {
			c = 'X'
		}
		pl.Lay[ev.kind] = setCh(pl.Lay[ev.kind], st, c, false)
	}
}

// EdStart begins a live recording session. Returns an error text ("" = ok).
func (e *Engine) EdStart(c EdCfg) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ed != nil && e.ed.active {
		return "المحرر شغال بالفعل."
	}
	var r *Rhythm
	if c.Existing >= 0 {
		if c.Existing >= len(Rhythms) || !Rhythms[c.Existing].User {
			return "الإيقاع ده مش من إيقاعاتك."
		}
		src := &Rhythms[c.Existing]
		cp := *src
		cp.Plans = map[string][]Plan{}
		for k, l := range src.Plans {
			var nl []Plan
			for i := range l {
				nl = append(nl, *clonePlan(&l[i]))
			}
			cp.Plans[k] = nl
		}
		r = &cp
		c.Spb, c.Beats, c.Bars = r.Spb, r.Beats, r.Bars
	} else {
		r = &Rhythm{Name: "", Meter: itoa(c.Beats) + "/4", Spb: c.Spb, Family: "مستخدم", BassID: "oud", ChordID: "strings", Dg: 1, FillKind: "snare", User: true, Beats: c.Beats, Bars: c.Bars, Plans: map[string][]Plan{}}
	}
	n := c.Beats * c.Spb * c.Bars
	if n < 4 || n > 256 {
		return "طول الحلقة غير مناسب."
	}
	if r.Plans == nil {
		r.Plans = map[string][]Plan{}
	}
	if len(r.Plans[c.Part]) == 0 {
		r.Plans[c.Part] = []Plan{newBlankPlan(n)}
	}
	pl := &r.Plans[c.Part][0]
	if len(pl.Drum) != n {
		pl.Drum = dots(n)
	}
	for _, l := range LayerNames {
		if len(pl.Lay[l]) != n {
			pl.Lay[l] = dots(n)
		}
	}
	if e.St.RhythmOn {
		e.StopArranger(false)
	}
	e.StopAll()
	r.Bpm = e.St.Bpm
	ed := &edState{active: true, cfg: c, r: r, n: n, phase: "rec", recent: map[string]float64{}}
	ed.mult = 1
	ed.startBpm = e.St.Bpm
	if c.Existing >= 0 && r.Bpm > 0 {
		ed.fixedBpm = float64(r.Bpm)
		e.St.Bpm = r.Bpm
	}
	ed.next = e.now() + 0.2
	ed.base = ed.takeSnap()
	e.ed = ed
	return ""
}

func (e *Engine) EdActive() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.ed != nil && e.ed.active
}

func (e *Engine) click(t float64, accent bool) {
	l := LayerSnd["rim"]
	if len(l) == 0 {
		return
	}
	rate := 1.5
	if accent {
		rate = 2.2
	}
	e.pcm(l[0].N, t, 0.55, rate, busLay)
}

// ClickNow plays one metronome click immediately (the recording count-in schedules four of them).
func (e *Engine) ClickNow(accent bool) {
	e.mu.Lock()
	e.click(e.now()+0.02, accent)
	e.mu.Unlock()
}

func (e *Engine) edTick() {
	ed := e.ed
	if ed.phase == "review" {
		return
	}
	if ed.phase == "rec" {
		return // free playing: nothing is scheduled, the tempo is inferred at the end
	}
	for ed.active && ed.phase != "review" && ed.next < e.now()+0.4 {
		e.edStep(ed.next)
	}
}

// inferTempo finds the beat tempo (bpm) at which the hit times sit best on a grid of spb cells per beat.
// Times are relative to the first hit. ok=false when there are too few hits to decide.
func inferTempo(rel []float64, spb int) (bpm float64, mse float64, ok bool) {
	ts := append([]float64(nil), rel...)
	sort.Float64s(ts)
	var dist []float64
	for _, t := range ts {
		if len(dist) == 0 || t-dist[len(dist)-1] > 0.06 {
			dist = append(dist, t)
		}
	}
	if len(ts) < 4 || len(dist) < 3 {
		return 0, 0, false
	}
	type cand struct{ bpm, mse float64 }
	var cs []cand
	best := math.Inf(1)
	for b := 50.0; b <= 260; b += 0.5 {
		d := 60 / b / float64(spb)
		bad := false
		for i := 1; i < len(dist); i++ {
			// two different hits must never land in the same cell (one would overwrite the other)
			if math.Round(dist[i]/d) == math.Round(dist[i-1]/d) || math.Round((dist[i]-dist[i-1])/d) < 1 {
				bad = true
				break
			}
		}
		if bad {
			continue
		}
		sum := 0.0
		for _, t := range dist {
			e := t/d - math.Round(t/d)
			sum += e * e
		}
		m := sum / float64(len(dist))
		cs = append(cs, cand{b, m})
		if m < best {
			best = m
		}
	}
	if len(cs) == 0 {
		return 0, 0, false
	}
	// among the good fits take the slowest tempo (a faster tempo always fits too, as it only adds cells), but not below 60
	pick := 0.0
	for _, c := range cs {
		if c.bpm >= 60 && c.mse <= best*1.5+0.002 && (pick == 0 || c.bpm < pick) {
			pick, mse = c.bpm, c.mse
		}
	}
	if pick == 0 {
		for _, c := range cs {
			if c.mse <= best*1.5+0.002 && (pick == 0 || c.bpm > pick) {
				pick, mse = c.bpm, c.mse
			}
		}
	}
	// refine around the pick: lowest error within +-1.5 bpm
	rb, rm := pick, math.Inf(1)
	for b := pick - 1.5; b <= pick+1.5; b += 0.05 {
		d := 60 / b / float64(spb)
		sum := 0.0
		for _, t := range dist {
			e := t/d - math.Round(t/d)
			sum += e * e
		}
		if m := sum / float64(len(dist)); m < rm {
			rb, rm = b, m
		}
	}
	return rb, rm, true
}

// edFit chooses the tempo (inferred, or fixed by an existing rhythm), applies it and rebuilds the part (lock held).
func (e *Engine) edFit() float64 {
	ed := e.ed
	bpm := float64(ed.startBpm)
	ed.note = "عدد الضربات قليل أو مش واضح، فاستخدمت السرعة الحالية " + itoa(int(bpm)) + "."
	if ed.fixedBpm > 0 {
		bpm = ed.fixedBpm
		ed.note = "السرعة من الإيقاع الأصلي " + itoa(int(bpm)) + "."
	} else if len(ed.events) > 0 {
		rel := make([]float64, len(ed.events))
		for i, ev := range ed.events {
			rel[i] = ev.t - ed.events[0].t
		}
		if b, m, ok := inferTempo(rel, ed.cfg.Spb); ok {
			bpm = b * ed.mult
			q := "مضبوطة"
			if m > 0.03 {
				q = "تقريبية (ضرباتك مش متساوية أوي)"
			}
			ed.note = "السرعة اللي استنتجتها " + itoa(int(math.Round(bpm))) + " نبضة في الدقيقة، " + q + "."
		} else if ed.mult != 1 {
			bpm = bpm * ed.mult
		}
	}
	if bpm < 30 {
		bpm = 30
	}
	if bpm > 240 {
		bpm = 240
	}
	ed.bpm = bpm
	e.St.Bpm = int(math.Round(bpm))
	ed.r.Bpm = e.St.Bpm
	d := 60 / bpm / float64(ed.cfg.Spb)
	ed.rebuild(d)
	return d
}

// edStop ends free recording, infers the tempo from the hits, and starts the preview (lock held).
func (e *Engine) edStop() {
	ed := e.ed
	e.edFit()
	ed.phase = "preview"
	ed.step, ed.passes = 0, 0
	ed.next = e.now() + 0.4
	e.say("وقفت التسجيل. " + ed.note + " هسمّعك اللي عزفته بالظبط.")
}

// EdTempoScale doubles (2) or halves (0.5) the inferred tempo and replays.
func (e *Engine) EdTempoScale(f float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ed := e.ed
	if ed == nil || !ed.active || ed.fixedBpm > 0 {
		return
	}
	nm := ed.mult * f
	if nm > 4 || nm < 0.25 {
		return
	}
	ed.mult = nm
	e.edFit()
	if ed.phase != "rec" {
		ed.phase = "preview"
		ed.step, ed.passes = 0, 0
		ed.next = e.now() + 0.3
	}
	e.say(ed.note)
}

func (e *Engine) EdStop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ed != nil && e.ed.active && e.ed.phase == "rec" {
		e.edStop()
	}
}

func (e *Engine) EdReplay() {
	e.mu.Lock()
	defer e.mu.Unlock()
	ed := e.ed
	if ed != nil && ed.active && (ed.phase == "review" || ed.phase == "preview") {
		ed.phase = "preview"
		ed.step, ed.passes = 0, 0
		ed.next = e.now() + 0.3
	}
}

// EdRetry throws the take away and starts again from the count-in.
func (e *Engine) EdRetry() {
	e.mu.Lock()
	defer e.mu.Unlock()
	ed := e.ed
	if ed == nil || !ed.active {
		return
	}
	ed.events, ed.cleared, ed.mult = nil, false, 1
	ed.rebuild(ed.stepDur(e.St.Bpm))
	ed.step, ed.cstep = 0, 0
	ed.recent = map[string]float64{}
	ed.phase = "rec"
	e.say("من الأول.")
}

func (e *Engine) EdPhase() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ed == nil || !e.ed.active {
		return ""
	}
	return e.ed.phase
}

func (e *Engine) edStep(t float64) {
	ed := e.ed
	d := ed.stepDur(e.St.Bpm)
	spb := ed.cfg.Spb
	hum := e.St.Human
	e.St.Human = 0
	defer func() { e.St.Human = hum }()
	if ed.phase == "count" {
		if ed.cstep%spb == 0 {
			e.click(t, (ed.cstep/spb)%ed.cfg.Beats == 0)
		}
		ed.cstep++
		ed.next = t + d
		if ed.cstep >= ed.cfg.CountBars*ed.cfg.Beats*spb {
			ed.phase = "rec"
			ed.step = 0
			ed.anchor = ed.next
			e.say("سجّل")
		}
		return
	}
	rec := ed.phase == "rec"
	pl := ed.plan()
	if rec && ed.cfg.Metro && ed.step%spb == 0 {
		e.click(t, (ed.step/spb)%ed.cfg.Beats == 0)
	}
	audible := !rec || ed.cfg.Overdub
	if c := pl.Drum[ed.step]; audible && c != '.' && !(rec && ed.justHit(string(c), ed.step, t)) {
		e.drumHit(c, t+pl.offSec("D", ed.step, d), true, ed.r.Dg, 0)
	}
	for _, nm := range LayerNames {
		s := pl.Lay[nm]
		if audible && ed.step < len(s) && s[ed.step] != '.' && !(rec && ed.justHit(nm, ed.step, t)) {
			v := Vel[s[ed.step]]
			if v == 0 {
				v = 0.7
			}
			e.layerHit(nm, v, t+pl.offSec(nm, ed.step, d), 0)
		}
	}
	ed.next = t + d
	ed.step++
	if ed.step >= ed.n {
		ed.step = 0
		if ed.phase == "preview" {
			ed.passes++
			if ed.passes >= 2 {
				ed.phase = "review"
				e.say("خلص السماع. Enter للحفظ، Space سماع تاني، Backspace إعادة التسجيل.")
			}
		}
	}
}

// justHit: a hit the player just made live must not sound a second time when the loop reaches its step.
func (ed *edState) justHit(kind string, step int, t float64) bool {
	h, ok := ed.recent[kind+"@"+itoa(step)]
	return ok && math.Abs(t-h) < 0.25
}

var edKindName = map[string]string{"D": "دم", "T": "تك", "t": "تك خفيف", "k": "كا", "kick": "كيك", "snare": "سنير", "rim": "ريم", "tom": "تُم", "crash": "كراش", "hat": "هاي هات", "hato": "هاي هات مفتوح", "clap": "تصفيقة", "sag": "صاجات", "tamb": "تمبورين", "daff": "دف"}

// EdHit plays a drum sound live and, in the recording phase, stores it at the nearest cell.
func (e *Engine) EdHit(kind string, accent bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ed := e.ed
	if ed == nil || !ed.active {
		return
	}
	hum := e.St.Human
	e.St.Human = 0
	t := e.now()
	vel := 0.72
	if accent {
		vel = 1
	}
	if len(kind) == 1 {
		e.drumHit(kind[0], t, true, ed.r.Dg, 0)
	} else {
		e.layerHit(kind, vel, t, 0)
	}
	e.St.Human = hum
	if ed.phase != "rec" {
		return
	}
	ed.lastHit = t
	ht := t
	if e.Clock != nil {
		ht = e.Clock() // real time: the audio clock moves in buffer-sized jumps
	}
	ed.events = append(ed.events, edEv{kind: kind, accent: accent, t: ht})
	if ed.cfg.Announce {
		e.sayNote(edKindName[kind])
	}
}

func (e *Engine) EdUndo() {
	e.mu.Lock()
	defer e.mu.Unlock()
	ed := e.ed
	if ed == nil || !ed.active {
		return
	}
	d := ed.stepDur(e.St.Bpm)
	switch {
	case len(ed.events) > 0:
		ed.events = ed.events[:len(ed.events)-1]
	case ed.cleared:
		ed.cleared = false
	default:
		e.say("مفيش حاجة أتراجع عنها.")
		return
	}
	_ = d
	e.edFit()
	e.say("تراجعت عن آخر ضربة.")
}

func (e *Engine) EdClear() {
	e.mu.Lock()
	defer e.mu.Unlock()
	ed := e.ed
	if ed == nil || !ed.active {
		return
	}
	ed.events, ed.cleared = nil, true
	ed.rebuild(ed.stepDur(e.St.Bpm))
	e.say("مسحت الجزء كله. Backspace للتراجع.")
}

func (e *Engine) EdMetro() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ed != nil && e.ed.active {
		e.ed.cfg.Metro = !e.ed.cfg.Metro
		if e.ed.cfg.Metro {
			e.say("الميترونوم شغال.")
		} else {
			e.say("الميترونوم مقفول.")
		}
	}
}

func (ed *edState) posText(st int) string {
	spb := ed.cfg.Spb
	bar := st/(spb*ed.cfg.Beats) + 1
	inBar := st % (spb * ed.cfg.Beats)
	beat := inBar/spb + 1
	c := inBar % spb
	s := ""
	if ed.cfg.Bars > 1 {
		s += "ميزان " + itoa(bar) + " "
	}
	s += "نبضة " + itoa(beat)
	switch {
	case c == 0:
	case spb%2 == 0 && c == spb/2:
		s += " ونص"
	default:
		s += " خانة " + itoa(c+1) + " من " + itoa(spb)
	}
	return s
}

// EdList describes exactly what the part contains: sound and position, in time order.
func (e *Engine) edList() string {
	ed := e.ed
	e.edFit()
	pl := ed.plan()
	var parts []string
	for i := 0; i < ed.n; i++ {
		var ks []string
		if c := pl.Drum[i]; c != '.' {
			ks = append(ks, edKindName[string(c)])
		}
		for _, nm := range LayerNames {
			if s := pl.Lay[nm]; i < len(s) && s[i] != '.' {
				ks = append(ks, edKindName[nm])
			}
		}
		if len(ks) > 0 {
			parts = append(parts, strings.Join(ks, " و")+" على "+ed.posText(i))
		}
	}
	if len(parts) == 0 {
		return "الجزء فاضي."
	}
	return itoa(len(parts)) + " موضع: " + strings.Join(parts, "، ") + "."
}

func (e *Engine) EdList() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ed == nil || !e.ed.active {
		return ""
	}
	return e.edList()
}

// EdTiming reports how far each recorded hit was from its cell (negative = early).
func (e *Engine) EdTiming() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	ed := e.ed
	if ed == nil || !ed.active {
		return ""
	}
	if len(ed.events) == 0 {
		return "مفيش ضربات مسجلة."
	}
	d := e.edFit()
	var out []string
	for _, ev := range ed.events {
		pos := (ev.t - ed.events[0].t) / d
		st := ed.snap(pos, d)
		dev := pos - float64(st)
		for dev > float64(ed.n)/2 {
			dev -= float64(ed.n)
		}
		for dev < -float64(ed.n)/2 {
			dev += float64(ed.n)
		}
		ms := int(math.Round(dev * d * 1000))
		w := "بالظبط"
		if ms > 5 {
			w = "متأخر " + itoa(ms) + " مللي"
		} else if ms < -5 {
			w = "بدري " + itoa(-ms) + " مللي"
		}
		out = append(out, edKindName[ev.kind]+" "+ed.posText(st)+" "+w)
	}
	if len(out) > 24 {
		out = out[len(out)-24:]
	}
	return ed.note + " " + strings.Join(out, "، ") + "."
}

func (e *Engine) EdStatus() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	ed := e.ed
	if ed == nil || !ed.active {
		return ""
	}
	return "الجزء " + ed.cfg.Part + "، " + itoa(ed.cfg.Beats) + " نبضات في الميزان، " + itoa(ed.cfg.Spb) + " خانة في النبضة، " + itoa(ed.cfg.Bars) + " ميزان، السرعة " + itoa(e.St.Bpm) + ". " + e.edList()
}

// EdFinish stops the session and returns the draft (nil if nothing was recorded), whether it is an existing rhythm.
func (e *Engine) EdFinish() (empty bool, existing bool, partName string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ed := e.ed
	if ed == nil || !ed.active {
		return true, false, ""
	}
	ed.active = false
	pl := ed.plan()
	empty = strings.Trim(pl.Drum, ".") == ""
	for _, l := range LayerNames {
		if strings.Trim(pl.Lay[l], ".") != "" {
			empty = false
		}
	}
	return empty, ed.cfg.Existing >= 0, ed.cfg.Part
}

func (e *Engine) EdCancel() {
	e.mu.Lock()
	if e.ed != nil {
		e.ed.active = false
		e.ed = nil
	}
	e.mu.Unlock()
}

// derive bass and chord events from the drum line.
func derive(p *Plan, n int) {
	p.Bass = []BassEv{{Step: 0, K: "r"}}
	p.Chord = []ChordEv{{Step: 0, T: "hold"}}
	for i := 0; i < n && i < len(p.Drum); i++ {
		switch p.Drum[i] {
		case 'D':
			if i > 0 {
				p.Bass = append(p.Bass, BassEv{Step: i, K: "r"})
			}
		case 'T':
			p.Chord = append(p.Chord, ChordEv{Step: i, T: "stab"})
		}
	}
}

func makeFill(src *Plan, n, spb int) Plan {
	f := *clonePlan(src)
	b := []byte(f.Drum)
	for i := n - spb; i < n; i++ {
		if i >= 0 && i < len(b) {
			if (i-(n-spb))%2 == 0 {
				b[i] = 'T'
			} else {
				b[i] = 'k'
			}
		}
	}
	f.Drum = string(b)
	f.Bass = []BassEv{{Step: 0, K: "r"}}
	f.Chord = []ChordEv{{Step: 0, T: "hold"}}
	return f
}

// EdSave stores the finished draft. name is used for a new rhythm. Returns the rhythm index and a message.
func (e *Engine) EdSave(name string) (int, string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	ed := e.ed
	if ed == nil {
		return -1, "مفيش جلسة."
	}
	r := ed.r
	for k, l := range r.Plans {
		if k == "fill" {
			continue
		}
		for i := range l {
			derive(&l[i], ed.n)
		}
	}
	a, ok := r.Plans["A"]
	if !ok {
		for _, k := range []string{"B", "C", "D"} {
			if l, ok2 := r.Plans[k]; ok2 {
				a = l
				break
			}
		}
	}
	if len(a) > 0 {
		delete(r.Plans, "fill")
		r.Steps = a[0].Drum
	}
	var idx int
	var msg string
	if ed.cfg.Existing >= 0 {
		idx = ed.cfg.Existing
		old := Rhythms[idx]
		r.ID, r.Name = old.ID, old.Name
		Rhythms[idx] = *r
		msg = "اتحفظ الجزء " + ed.cfg.Part + " في الإيقاع " + r.Name + "."
	} else {
		name = strings.TrimSpace(name)
		if name == "" {
			name = "إيقاعي " + itoa(len(Rhythms)+1)
		}
		r.Name = name
		r.ID = "user" + strconv.Itoa(len(Rhythms)) + "_" + strconv.Itoa(int(e.now()*1000))
		Rhythms = append(Rhythms, *r)
		idx = len(Rhythms) - 1
		msg = "اتحفظ الإيقاع " + name + " (الجزء " + ed.cfg.Part + "). رقمه في قايمة الإيقاعات " + itoa(idx+1) + "."
	}
	e.ed = nil
	return idx, msg
}

func UserRhythmsJSON() []byte {
	var u []Rhythm
	for _, r := range Rhythms {
		if r.User {
			u = append(u, r)
		}
	}
	b, _ := json.MarshalIndent(u, "", " ")
	return b
}

// LoadUserRhythms appends saved user rhythms (bad entries are skipped). Returns how many were added.
func LoadUserRhythms(b []byte) int {
	var u []Rhythm
	if json.Unmarshal(b, &u) != nil {
		return 0
	}
	cnt := 0
	for _, r := range u {
		if !r.User || r.Spb < 1 || r.Beats < 1 || r.Bars < 1 || len(r.Plans) == 0 {
			continue
		}
		n := r.Beats * r.Spb * r.Bars
		ok := true
		for _, l := range r.Plans {
			if len(l) == 0 {
				ok = false
				break
			}
			for pi := range l {
				p := &l[pi]
				for k, o := range p.Off {
					if len(o) != n {
						delete(p.Off, k)
						continue
					}
					for i, v := range o {
						if v > 500 {
							o[i] = 500
						} else if v < -500 {
							o[i] = -500
						}
					}
				}
				if len(p.Drum) != n || p.Lay == nil {
					ok = false
				}
				for _, nm := range LayerNames {
					if len(p.Lay[nm]) != n {
						ok = false
					}
				}
			}
		}
		if !ok || len(r.Plans["A"]) == 0 {
			continue
		}
		if r.Bpm < 30 || r.Bpm > 240 {
			r.Bpm = 100
		}
		r.Steps = r.Plans["A"][0].Drum
		r.Midi = ""
		Rhythms = append(Rhythms, r)
		cnt++
	}
	return cnt
}

// ---------- drum mapping for MIDI (General MIDI drum notes + 4 oriental strokes) ----------
func midiDrumKind(n int) string {
	switch n {
	case 48:
		return "D"
	case 50:
		return "T"
	case 52:
		return "t"
	case 53:
		return "k"
	case 35, 36:
		return "kick"
	case 38, 40:
		return "snare"
	case 37, 39:
		return "rim"
	case 41, 43, 45, 47:
		return "tom"
	case 49, 51, 55, 57:
		return "crash"
	case 42, 44:
		return "hat"
	case 46:
		return "hato"
	case 54:
		return "tamb"
	case 69, 70:
		return "sag"
	case 56, 58, 59, 60:
		return "daff"
	}
	return ""
}

// ---------- metronome and tap tempo ----------
func (e *Engine) beatsPerBar() int {
	m := e.Rhythm().Meter
	if i := strings.IndexByte(m, '/'); i > 0 {
		if n, err := strconv.Atoi(m[:i]); err == nil && n >= 1 && n <= 16 {
			return n
		}
	}
	return 4
}

func (e *Engine) ToggleMetro() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.metroOn = !e.metroOn
	if e.metroOn {
		e.metroNext = e.now() + 0.1
		e.metroBeat = 0
		e.say("الميترونوم شغال، " + itoa(e.St.Bpm) + " نبضة.")
	} else {
		e.say("الميترونوم مقفول.")
	}
}

func (e *Engine) metroTick() {
	if !e.metroOn || (e.ed != nil && e.ed.active) {
		return
	}
	for e.metroNext < e.now()+0.15 {
		e.click(e.metroNext, e.metroBeat%e.beatsPerBar() == 0)
		e.metroBeat++
		e.metroNext += 60 / float64(e.St.Bpm)
	}
}

// TapTempo gets wall-clock seconds of a tap.
func (e *Engine) TapTempo(sec float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if n := len(e.tap); n > 0 && sec-e.tap[n-1] > 2.5 {
		e.tap = nil
	}
	e.tap = append(e.tap, sec)
	if len(e.tap) > 6 {
		e.tap = e.tap[1:]
	}
	if len(e.tap) < 2 {
		e.say("اضغط تاني على نفس النبضة.")
		return
	}
	avg := (e.tap[len(e.tap)-1] - e.tap[0]) / float64(len(e.tap)-1)
	b := int(math.Round(60 / avg))
	if b < 30 {
		b = 30
	}
	if b > 240 {
		b = 240
	}
	e.St.Bpm = b
	e.say(itoa(b))
}

// DeleteUserRhythm removes one of the user's own rhythms. Returns its name ("" if not allowed).
// Rhythm indexes above it shift down by one; the caller fixes saved memories with the same rule.
func (e *Engine) DeleteUserRhythm(idx int) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if idx < 0 || idx >= len(Rhythms) || !Rhythms[idx].User {
		return ""
	}
	if e.ed != nil && e.ed.active {
		return ""
	}
	if e.St.RhythmOn {
		e.StopArranger(false)
	}
	name := Rhythms[idx].Name
	Rhythms = append(Rhythms[:idx:idx], Rhythms[idx+1:]...)
	switch {
	case e.St.Rhy == idx:
		e.St.Rhy = 0
		e.St.Bpm = Rhythms[0].Bpm
		e.St.styleKey = ""
	case e.St.Rhy > idx:
		e.St.Rhy--
	}
	return name
}

// FixMemoryAfterDelete applies the same index shift to saved memories.
func FixMemoryAfterDelete(mem *[NMem]Memory, idx int) {
	for i := range mem {
		if !mem[i].Used {
			continue
		}
		switch {
		case mem[i].S.Rhy == idx:
			mem[i].S.Rhy = 0
		case mem[i].S.Rhy > idx:
			mem[i].S.Rhy--
		}
	}
}

package engine

import (
	"sort"
	"strings"
)

// Generated variations, intros, endings and fills for the self-made rhythms.
// Yamaha-file rhythms (Midi != "") are never touched.

type pkey struct {
	id, ph string
	cm, v  int
}

var polishCache = map[pkey]*Plan{}

func clonePlan(p *Plan) *Plan {
	q := &Plan{Drum: p.Drum}
	q.Bass = append([]BassEv(nil), p.Bass...)
	q.Chord = append([]ChordEv(nil), p.Chord...)
	q.Lay = map[string]string{}
	for k, v := range p.Lay {
		q.Lay[k] = v
	}
	if p.Off != nil {
		q.Off = map[string][]int{}
		for k, v := range p.Off {
			q.Off[k] = append([]int(nil), v...)
		}
	}
	return q
}

// offSec: the recorded micro-timing of the hit on this line and step, in seconds (0 when none).
func (p *Plan) offSec(key string, step int, d float64) float64 {
	if p == nil || p.Off == nil {
		return 0
	}
	o := p.Off[key]
	if step < 0 || step >= len(o) {
		return 0
	}
	return float64(o[step]) / 1000 * d
}

func setCh(s string, i int, c byte, onlyEmpty bool) string {
	if i < 0 || i >= len(s) {
		return s
	}
	if onlyEmpty && s[i] != '.' {
		return s
	}
	b := []byte(s)
	b[i] = c
	return string(b)
}

func (p *Plan) setLay(name string, i int, c byte) {
	if s, ok := p.Lay[name]; ok {
		p.Lay[name] = setCh(s, i, c, true)
	}
}

func (p *Plan) setDrum(i int, c byte) { p.Drum = setCh(p.Drum, i, c, true) }

func (p *Plan) sortBass() {
	sort.SliceStable(p.Bass, func(i, j int) bool { return p.Bass[i].Step < p.Bass[j].Step })
}

func (p *Plan) addBass(step int, k string, nx bool) {
	for _, b := range p.Bass {
		if b.Step == step {
			return
		}
	}
	p.Bass = append(p.Bass, BassEv{Step: step, K: k, Nx: nx})
	p.sortBass()
}

func (p *Plan) addChordStab(step int) {
	for _, c := range p.Chord {
		if c.Step == step {
			return
		}
	}
	p.Chord = append(p.Chord, ChordEv{Step: step, T: "stab"})
}

func beatOf(r *Rhythm, n int) int {
	b := r.Spb
	if b <= 0 || b >= n {
		b = 4
	}
	if b >= n {
		b = 1
	}
	return b
}

func isMahr(r *Rhythm) bool { return r.Family == "مهرجانات" }

func (p *Plan) ghost(r *Rhythm) {
	n := len(p.Drum)
	if isMahr(r) {
		p.setLay("hato", n/2-1, 'x')
		p.setLay("clap", n-3, 'o')
		p.setLay("kick", n/2+2, 'x')
		return
	}
	cnt := 0
	for i := 1; i < n && cnt < 2; i += 2 {
		nx := p.Drum[(i+1)%n]
		if p.Drum[i] == '.' && (nx == 'D' || nx == 'T') {
			p.setDrum(i, 'k')
			cnt++
		}
	}
}

func (p *Plan) bassAlt() {
	n := len(p.Drum)
	done := false
	for i, b := range p.Bass {
		if b.Step >= n/2 && b.K == "r" {
			p.Bass[i].K = "5"
			done = true
			break
		}
	}
	if !done {
		p.addBass(n/2, "5", false)
	}
	p.addChordStab(n / 2)
}

func (p *Plan) turn(r *Rhythm) {
	n := len(p.Drum)
	if n < 4 {
		return
	}
	p.setDrum(n-2, 'k')
	p.setDrum(n-1, 't')
	if isMahr(r) || r.Family == "شعبي" {
		p.setLay("snare", n-2, 'o')
		p.setLay("snare", n-1, 'x')
		p.setLay("hato", n-1, 'x')
	} else {
		p.setLay("rim", n-1, 'o')
	}
	p.addBass(n-1, "r", true)
	p.addChordStab(n - 2)
}

func (p *Plan) sparse(r *Rhythm, beatsOnly bool) {
	n := len(p.Drum)
	b := beatOf(r, n)
	d := []byte(p.Drum)
	for i, c := range d {
		if c != 'D' && c != 'T' {
			d[i] = '.'
		} else if beatsOnly && i%b != 0 {
			d[i] = '.'
		}
	}
	p.Drum = string(d)
	keep := map[string]bool{"hat": true, "sag": true, "tamb": true}
	if beatsOnly {
		keep = map[string]bool{"hat": true}
	}
	for k, s := range p.Lay {
		if !keep[k] {
			p.Lay[k] = strings.Repeat(".", len(s))
		}
	}
	if len(p.Bass) > 0 {
		p.Bass = []BassEv{{Step: 0, K: "r"}}
	}
	p.Chord = []ChordEv{{Step: 0, T: "hold"}}
}

func (p *Plan) accentFill(a *Plan, r *Rhythm) {
	n := len(p.Drum)
	if len(a.Drum) != n || n < 8 {
		return
	}
	h := n / 2
	tail := []byte("DkTkDkTT")
	d := []byte(a.Drum[:h])
	for i := 0; i < n-h; i++ {
		d = append(d, tail[i%len(tail)])
	}
	d[n-1] = 'T'
	p.Drum = string(d)
}

func (p *Plan) breakFill(a *Plan, r *Rhythm) {
	n := len(p.Drum)
	if len(a.Drum) != n || n < 8 {
		return
	}
	b := beatOf(r, n)
	lb := n - b
	d := []byte(a.Drum[:lb])
	d = append(d, 'D')
	for i := lb + 1; i < n; i++ {
		d = append(d, '.')
	}
	p.Drum = string(d)
	for k, s := range p.Lay {
		bs := []byte(s)
		for i := lb; i < len(bs); i++ {
			bs[i] = '.'
		}
		p.Lay[k] = string(bs)
	}
	p.setLay("kick", lb, 'X')
	if _, ok := p.Lay["kick"]; ok {
		p.Lay["kick"] = setCh(p.Lay["kick"], lb, 'X', false)
	}
}

func (p *Plan) lift(r *Rhythm) {
	n := len(p.Drum)
	p.ghost(r)
	p.setLay("crash", 0, 'X')
	p.setLay("hato", n/2-1, 'x')
	p.setLay("hato", n-1, 'x')
	p.setLay("tamb", n/2, 'o')
	p.addBass(n/4, "5", false)
	p.addBass(n/2, "r", false)
	p.addBass(3*n/4, "o", false)
	p.addChordStab(n / 4)
	p.addChordStab(n / 2)
	p.addChordStab(3 * n / 4)
}

func (e *Engine) planFor(r *Rhythm, ph string) *Plan {
	if r.Midi != "" {
		return e.plan(r, ph)
	}
	if r.User {
		return userPlan(r, ph)
	}
	if len(r.Plans["A"]) == 0 {
		return emptyPlan // damaged rhythm table: keep the clock running instead of indexing nothing
	}
	cm := e.St.ClapMode
	if cm >= len(r.Plans["A"]) {
		cm = 0
	}
	src := ph
	if ph == "C" {
		src = "B"
	} else if ph == "D" {
		src = "A"
	}
	if len(r.Plans[src]) == 0 {
		src = "A"
	}
	if cm >= len(r.Plans[src]) {
		cm = 0
	}
	if len(r.Plans[src]) == 0 {
		return emptyPlan
	}
	base := &r.Plans[src][cm]
	v := 0
	switch ph {
	case "A", "B", "C", "D":
		v = e.sch.mainBar % 4
		e.sch.mainBar++
	case "fill":
		v = e.sch.fillN % 3
		e.sch.fillN++
	case "introFill":
		v = 1
	}
	key := pkey{r.ID, ph, cm, v}
	if p, ok := polishCache[key]; ok {
		return p
	}
	pick := func(n string) *Plan {
		l := r.Plans[n]
		c := cm
		if c >= len(l) {
			c = 0
		}
		return clonePlan(&l[c])
	}
	a := pick("A")
	var p *Plan
	switch ph {
	case "A", "B", "C", "D":
		p = clonePlan(base)
		if ph == "C" {
			p.lift(r)
		} else if ph == "D" {
			p.sparse(r, false)
			p.bassAlt()
		}
		switch v {
		case 1:
			p.ghost(r)
		case 2:
			p.bassAlt()
		case 3:
			p.turn(r)
		}
	case "fill":
		p = clonePlan(base)
		switch v {
		case 1:
			p.accentFill(a, r)
		case 2:
			p.breakFill(a, r)
		}
	case "introFill":
		p = pick("fill")
		p.accentFill(a, r)
		p.Bass = []BassEv{{Step: 0, K: "r"}}
	case "intro":
		p = a
		p.sparse(r, false)
	case "end":
		p = a
		p.sparse(r, true)
	case "endFill":
		p = pick("fill")
		p.Bass = []BassEv{{Step: 0, K: "r"}}
		p.Chord = []ChordEv{{Step: 0, T: "hold"}}
	default:
		p = clonePlan(base)
	}
	polishCache[key] = p
	return p
}

// ---- humanization ----
func (e *Engine) rnd() float64 {
	x := e.hrng
	if x == 0 {
		x = 2463534242
	}
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	e.hrng = x
	return float64(x>>8) / float64(1<<24)
}

func (e *Engine) hT(weak bool) float64 {
	h := float64(e.St.Human)
	if !e.hz || h <= 0 {
		return 0
	}
	j := (e.rnd() - 0.5) * 0.0016 * h
	if weak {
		j += 0.0012 * h
	}
	return j
}

func (e *Engine) hV() float64 {
	h := float64(e.St.Human)
	if !e.hz || h <= 0 {
		return 1
	}
	return 1 + (e.rnd()-0.5)*0.05*h
}

func (e *Engine) introCycles(r *Rhythm) int {
	if r.Midi != "" {
		return phraseCycles(r)
	}
	return 2 * phraseCycles(r)
}

func (e *Engine) nextDeg(deg int) int {
	if e.St.ChordMode == "prog" {
		return Prog[Maqams[e.St.Maqam].ID][(e.sch.cyc+1)%4]
	}
	return deg
}

// userPlan returns the recorded plan itself (no polish). Missing parts fall back to A.
func userPlan(r *Rhythm, ph string) *Plan {
	key := ph
	switch ph {
	case "introFill", "endFill":
		key = "fill"
	case "intro", "end":
		key = "A"
	}
	l := r.Plans[key]
	if len(l) == 0 {
		l = r.Plans["A"]
	}
	if len(l) == 0 {
		return emptyPlan
	}
	return &l[0]
}

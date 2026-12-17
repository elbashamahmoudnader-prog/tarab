package engine

import (
	"encoding/binary"
	"errors"
	"math"
	"sort"
	"strings"
)

// ---------- single-hit editor for saved rhythms ----------

type stepEd struct {
	idx    int
	part   string
	n      int
	cur    int
	backup *Plan
	on     bool
}

func (r *Rhythm) cells() int { return r.Beats * r.Spb * r.Bars }

func seKinds(pl *Plan, i int) []string {
	var ks []string
	if i < len(pl.Drum) && pl.Drum[i] != '.' {
		ks = append(ks, string(pl.Drum[i]))
	}
	for _, nm := range LayerNames {
		if s := pl.Lay[nm]; i < len(s) && s[i] != '.' {
			ks = append(ks, nm)
		}
	}
	return ks
}

func stepPos(r *Rhythm, i int) string {
	spb := r.Spb
	bar := i/(spb*r.Beats) + 1
	in := i % (spb * r.Beats)
	s := ""
	if r.Bars > 1 {
		s = "ميزان " + itoa(bar) + " "
	}
	s += "نبضة " + itoa(in/spb+1)
	c := in % spb
	switch {
	case c == 0:
	case spb%2 == 0 && c == spb/2:
		s += " ونص"
	default:
		s += " خانة " + itoa(c+1)
	}
	return s
}

// SEParts lists the parts of a saved rhythm that can be edited (A..D that exist).
func (e *Engine) SEParts(idx int) []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []string
	if idx < 0 || idx >= len(Rhythms) || !Rhythms[idx].User {
		return nil
	}
	for _, p := range []string{"A", "B", "C", "D"} {
		if len(Rhythms[idx].Plans[p]) > 0 {
			out = append(out, p)
		}
	}
	return out
}

func (e *Engine) SEStart(idx int, part string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if idx < 0 || idx >= len(Rhythms) || !Rhythms[idx].User || len(Rhythms[idx].Plans[part]) == 0 {
		return "مش قادر أفتح الجزء ده."
	}
	if (e.ed != nil && e.ed.active) || (e.se != nil && e.se.on) {
		return "في محرر شغال."
	}
	r := &Rhythms[idx]
	pl := &r.Plans[part][0]
	e.se = &stepEd{idx: idx, part: part, n: r.cells(), backup: clonePlan(pl), on: true}
	if len(pl.Drum) != e.se.n {
		e.se = nil
		return "الإيقاع ده شكله غير سليم."
	}
	return ""
}

func (e *Engine) sePlan() (*Rhythm, *Plan) {
	r := &Rhythms[e.se.idx]
	return r, &r.Plans[e.se.part][0]
}

func (e *Engine) seDescribe() string {
	r, pl := e.sePlan()
	i := e.se.cur
	ks := seKinds(pl, i)
	s := stepPos(r, i) + ": "
	if len(ks) == 0 {
		return s + "فاضية"
	}
	var nm []string
	for _, k := range ks {
		w := edKindName[k]
		key := "D"
		if len(k) > 1 {
			key = k
		}
		if o := pl.Off[key]; i < len(o) && o[i] != 0 {
			ms := int(math.Round(float64(o[i]) / 1000 * 60 / float64(r.Bpm) / float64(r.Spb) * 1000))
			if ms > 0 {
				w += " متأخر " + itoa(ms)
			} else if ms < 0 {
				w += " بدري " + itoa(-ms)
			}
		}
		nm = append(nm, w)
	}
	return s + strings.Join(nm, " و")
}

// SEMove moves the cursor and returns the short text to speak.
func (e *Engine) SEMove(delta int) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.se == nil || !e.se.on {
		return ""
	}
	e.se.cur = ((e.se.cur+delta)%e.se.n + e.se.n) % e.se.n
	return e.seDescribe()
}

func (e *Engine) SEJump(end bool) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.se == nil || !e.se.on {
		return ""
	}
	e.se.cur = 0
	if end {
		e.se.cur = e.se.n - 1
	}
	return e.seDescribe()
}

func (e *Engine) SEBeat(dir int) string {
	e.mu.Lock()
	r := Rhythms
	_ = r
	if e.se == nil || !e.se.on {
		e.mu.Unlock()
		return ""
	}
	spb := Rhythms[e.se.idx].Spb
	e.mu.Unlock()
	return e.SEMove(dir * spb)
}

func (e *Engine) seSetOff(key string, i, v int) {
	_, pl := e.sePlan()
	if pl.Off == nil {
		pl.Off = map[string][]int{}
	}
	if len(pl.Off[key]) != e.se.n {
		pl.Off[key] = make([]int, e.se.n)
	}
	pl.Off[key][i] = v
}

// SEHit adds the sound at the cursor, or removes it when it is already there (pressing it again).
func (e *Engine) SEHit(kind string, accent bool) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.se == nil || !e.se.on {
		return ""
	}
	r, pl := e.sePlan()
	i := e.se.cur
	if len(kind) == 1 {
		if pl.Drum[i] == kind[0] {
			pl.Drum = setCh(pl.Drum, i, '.', false)
			e.seSetOff("D", i, 0)
			return "مسحت " + edKindName[kind] + ". " + e.seDescribe()
		}
		pl.Drum = setCh(pl.Drum, i, kind[0], false)
		e.seSetOff("D", i, 0)
		e.drumHit(kind[0], e.now(), true, r.Dg, 0)
	} else {
		s := pl.Lay[kind]
		if i < len(s) && s[i] != '.' {
			pl.Lay[kind] = setCh(s, i, '.', false)
			e.seSetOff(kind, i, 0)
			return "مسحت " + edKindName[kind] + ". " + e.seDescribe()
		}
		c := byte('x')
		if accent {
			c = 'X'
		}
		pl.Lay[kind] = setCh(s, i, c, false)
		e.seSetOff(kind, i, 0)
		v := 0.72
		if accent {
			v = 1
		}
		e.layerHit(kind, v, e.now(), 0)
	}
	return e.seDescribe()
}

func (e *Engine) SEClear() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.se == nil || !e.se.on {
		return ""
	}
	_, pl := e.sePlan()
	i := e.se.cur
	pl.Drum = setCh(pl.Drum, i, '.', false)
	e.seSetOff("D", i, 0)
	for _, nm := range LayerNames {
		pl.Lay[nm] = setCh(pl.Lay[nm], i, '.', false)
		e.seSetOff(nm, i, 0)
	}
	return "مسحت الخانة. " + e.seDescribe()
}

// SENudge shifts all hits at the cursor later (+ms) or earlier (-ms), up to half a step.
func (e *Engine) SENudge(ms int) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.se == nil || !e.se.on {
		return ""
	}
	r, pl := e.sePlan()
	i := e.se.cur
	if len(seKinds(pl, i)) == 0 {
		return "الخانة فاضية."
	}
	stepMs := 60 / float64(r.Bpm) / float64(r.Spb) * 1000
	dv := int(math.Round(float64(ms) / stepMs * 1000))
	for _, k := range seKinds(pl, i) {
		key := "D"
		if len(k) > 1 {
			key = k
		}
		cur := 0
		if o := pl.Off[key]; i < len(o) {
			cur = o[i]
		}
		v := cur + dv
		if v > 500 {
			v = 500
		}
		if v < -500 {
			v = -500
		}
		e.seSetOff(key, i, v)
	}
	return e.seDescribe()
}

// SEList reads every hit of the part in order.
func (e *Engine) SEList() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.se == nil || !e.se.on {
		return ""
	}
	r, pl := e.sePlan()
	var parts []string
	for i := 0; i < e.se.n; i++ {
		if ks := seKinds(pl, i); len(ks) > 0 {
			var nm []string
			for _, k := range ks {
				nm = append(nm, edKindName[k])
			}
			parts = append(parts, strings.Join(nm, " و")+" "+stepPos(r, i))
		}
	}
	if len(parts) == 0 {
		return "الجزء فاضي."
	}
	return itoa(len(parts)) + " ضربة: " + strings.Join(parts, "، ") + "."
}

// SEPlay starts or stops listening to the rhythm being edited.
func (e *Engine) SEPlay() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.se == nil || !e.se.on {
		return ""
	}
	if e.St.RhythmOn {
		e.StopArranger(false)
		return "وقف."
	}
	e.SetRhythm(e.se.idx)
	e.St.Variation = e.se.part
	e.StartArranger(false, true)
	return "شغّال."
}

func (e *Engine) SEActive() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.se != nil && e.se.on
}

func (e *Engine) SESave() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.se == nil || !e.se.on {
		return ""
	}
	r, pl := e.sePlan()
	derive(pl, e.se.n)
	if e.se.part == "A" {
		r.Steps = pl.Drum
	}
	e.St.RhythmOn = false
	e.se.on = false
	e.se = nil
	return "اتحفظ التعديل."
}

func (e *Engine) SECancel() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.se == nil {
		return
	}
	r, _ := e.sePlan()
	r.Plans[e.se.part][0] = *e.se.backup
	e.St.RhythmOn = false
	e.se.on = false
	e.se = nil
}

// ---------- export / import ----------

// ExportRhythmJSON returns one saved rhythm in the same file format the program saves.
func ExportRhythmJSON(idx int) ([]byte, error) {
	if idx < 0 || idx >= len(Rhythms) || !Rhythms[idx].User {
		return nil, errors.New("مش إيقاع من إيقاعاتك")
	}
	saved := Rhythms
	Rhythms = []Rhythm{Rhythms[idx]}
	b := UserRhythmsJSON()
	Rhythms = saved
	return b, nil
}

// ImportRhythms adds the rhythms of a shared file. Returns the new names.
func ImportRhythms(b []byte) []string {
	before := len(Rhythms)
	if LoadUserRhythms(b) == 0 {
		return nil
	}
	var names []string
	for i := before; i < len(Rhythms); i++ {
		r := &Rhythms[i]
		name := strings.TrimSpace(r.Name)
		if name == "" {
			name = "إيقاع مستورد"
		}
		base := name
		for k := 2; ; k++ {
			dup := false
			for j := 0; j < i; j++ {
				if Rhythms[j].Name == name {
					dup = true
				}
			}
			if !dup {
				break
			}
			name = base + " " + itoa(k)
		}
		r.Name = name
		r.ID = "user" + itoa(i) + "_imp" + itoa(i*7919)
		names = append(names, name)
	}
	return names
}

// RenderRhythmWAV renders the saved rhythm (drums as recorded) for the given number of loops as a 16-bit stereo WAV.
func RenderRhythmWAV(idx, loops int) ([]byte, error) {
	if idx < 0 || idx >= len(Rhythms) {
		return nil, errors.New("إيقاع غلط")
	}
	if loops < 1 {
		loops = 2
	}
	e := New()
	e.St.Rev = 0
	e.mu.Lock()
	e.SetRhythm(idx)
	e.St.Variation = "A"
	e.StartArranger(false, true)
	r := &Rhythms[idx]
	bpm := e.St.Bpm
	if bpm < 30 {
		bpm = 100
	}
	loopSec := float64(r.cells()) * 60 / float64(bpm) / float64(r.Spb)
	start := e.now() + 0.08 // the arranger starts 80 ms after StartArranger
	e.mu.Unlock()
	total := int(loopSec*float64(loops)*SR) * 2
	skip := int(math.Round(start*SR)) * 2
	var all []int16
	buf := make([]float32, 2*512)
	for len(all) < skip+total {
		e.Render(buf)
		for _, v := range buf {
			x := float64(v)
			if x > 1 {
				x = 1
			}
			if x < -1 {
				x = -1
			}
			all = append(all, int16(x*32767))
		}
	}
	pcm := all[skip : skip+total]
	data := make([]byte, len(pcm)*2)
	for i, s := range pcm {
		binary.LittleEndian.PutUint16(data[i*2:], uint16(s))
	}
	h := make([]byte, 44)
	copy(h, "RIFF")
	binary.LittleEndian.PutUint32(h[4:], uint32(36+len(data)))
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 1)
	binary.LittleEndian.PutUint16(h[22:], 2)
	binary.LittleEndian.PutUint32(h[24:], uint32(SR))
	binary.LittleEndian.PutUint32(h[28:], uint32(SR)*4)
	binary.LittleEndian.PutUint16(h[32:], 4)
	binary.LittleEndian.PutUint16(h[34:], 16)
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], uint32(len(data)))
	return append(h, data...), nil
}

// ---------- Yamaha STY import (drum channels only, best effort) ----------

type styEv struct {
	tick     int
	ch, note int
	vel      int
	sec      int // start tick of its section (drum events only)
}

type styMark struct {
	tick int
	name string
}

func readVar(b []byte, p int) (int, int) {
	v := 0
	for i := 0; i < 4 && p < len(b); i++ {
		c := b[p]
		p++
		v = v<<7 | int(c&0x7f)
		if c&0x80 == 0 {
			break
		}
	}
	return v, p
}

// ImportSTY converts the Main A..D sections of a Yamaha style file into a saved rhythm (see ImportSTYDiag).
func ImportSTY(b []byte, name string) (int, string, error) {
	i, rep, _, err := ImportSTYDiag(b, name)
	return i, rep, err
}

// styKind maps a General-MIDI style drum note to one of the ordinary kit sounds (never to the darbuka Dum/Tak).
// known=false for notes outside the standard table: they still play, as kick (low), tom (middle) or hat (high).
// rawVelCh packs a MIDI velocity (1..127) into one letter a..p (16 levels); rawVel unpacks it.
func rawVelCh(v int) byte {
	if v < 1 {
		v = 1
	}
	if v > 127 {
		v = 127
	}
	return byte('a' + (v-1)/8)
}

func rawVel(c byte) float64 { return (float64(c-'a')*8 + 4.5) / 127 }

func isRawLay(k string) bool {
	if len(k) < 2 || k[0] != 'n' {
		return false
	}
	for i := 1; i < len(k); i++ {
		if k[i] < '0' || k[i] > '9' {
			return false
		}
	}
	return true
}

// styVoice gives every STY drum note its own stand-in sound: a base sample by role, pitched by the note number
// so that two different notes never sound the same. Never darbuka, riq or tabla.
func styVoice(n int) (string, float64, float64) {
	st := func(ref int, per float64) float64 {
		r := math.Pow(2, float64(n-ref)*per/12)
		return math.Max(0.6, math.Min(1.6, r))
	}
	switch {
	case n == 39:
		return "clap", 1, .8
	case n == 42:
		return "hatc", 1, .55
	case n == 44:
		return "hatc2", 1, .5
	case n == 46:
		return "hato", 1, .55
	case n == 38 || n == 40 || (n >= 27 && n <= 34):
		return "snare", st(39, .8), .85
	case n == 37 || n == 56:
		return "rim", st(37, .5), .7
	case n == 35 || n == 36 || n < 27 || (n > 34 && n < 37):
		return "kick", st(36, .6), 1
	case n == 41 || n == 43 || n == 45 || n == 47:
		return "tomL", st(45, 1), .85
	case n == 48 || n == 50:
		return "tomH", st(49, 1), .85
	case n == 49 || n == 51 || n == 52 || n == 53 || n == 55 || n == 57 || n == 59:
		return "crash", st(52, .5), .75
	case n == 54 || n == 58:
		return "tamb", st(56, .6), .6
	case n >= 60 && n <= 66:
		return "tomH", st(60, .8) * 1.3, .8
	case n == 67 || n == 68:
		return "rim", st(67, 1) * 1.5, .7
	case n == 69 || n == 70 || n == 82:
		return "shk", st(70, .4), .6
	case n >= 71 && n <= 81:
		return "rim", st(75, .6) * 1.2, .65
	case n < 40:
		return "kick", st(36, .6), 1
	case n < 60:
		return "tomL", st(45, 1), .85
	}
	return "hatc", st(70, .05), .5
}

func styKind(n int) (kind string, known bool) {
	switch n {
	case 35, 36:
		return "kick", true
	case 38, 40:
		return "snare", true
	case 37, 56:
		return "rim", true
	case 39:
		return "clap", true
	case 41, 43, 45, 47, 48, 50, 60, 61, 62, 63, 64, 65, 66:
		return "tom", true
	case 42, 44:
		return "hat", true
	case 46:
		return "hato", true
	case 49, 51, 52, 53, 55, 57, 59:
		return "crash", true
	case 54, 58:
		return "tamb", true
	case 69, 70, 82:
		return "sag", true
	case 67, 68:
		return "rim", true
	}
	switch {
	case n < 40:
		return "kick", false
	case n < 60:
		return "tom", false
	}
	return "hat", false
}

// ImportSTYDiag converts Main A..D of a Yamaha style into a saved rhythm. Drum channels are the two
// rhythm channels (9 and 10) and any channel whose bank is set to the drum kit (bank MSB 127).
// Notes outside the known table are kept: low ones become Dum, high ones Tak.
// It returns the new index, a short report, and a full diagnostic text for a log file.
func ImportSTYDiag(b []byte, name string) (int, string, string, error) {
	var lg strings.Builder
	fail := func(m string) (int, string, string, error) {
		lg.WriteString("فشل: " + m + "\n")
		return -1, "", lg.String(), errors.New(m)
	}
	if len(b) < 14 || string(b[:4]) != "MThd" {
		return fail("الملف مش ستايل MIDI (مفيش MThd)")
	}
	ppq := int(binary.BigEndian.Uint16(b[12:14]))
	lg.WriteString("حجم الملف " + itoa(len(b)) + " بايت، تنسيق MIDI " + itoa(int(binary.BigEndian.Uint16(b[8:10]))) + "، عدد المسارات المعلن " + itoa(int(binary.BigEndian.Uint16(b[10:12]))) + "، PPQ " + itoa(ppq) + "\n")
	if ppq <= 0 || ppq&0x8000 != 0 {
		return fail("نوع التوقيت في الملف مش مدعوم")
	}
	p := 8 + int(binary.BigEndian.Uint32(b[4:8]))
	var evs []styEv
	var marks []styMark
	drumBank := map[int]bool{}
	bpm := 0
	num, den := 0, 0
	tracks := 0
	var chunks []string
	for p+8 <= len(b) {
		id := string(b[p : p+4])
		ln := int(binary.BigEndian.Uint32(b[p+4 : p+8]))
		p += 8
		if ln < 0 || p+ln > len(b) {
			ln = len(b) - p
		}
		chunks = append(chunks, id+":"+itoa(ln))
		if id != "MTrk" {
			p += ln
			continue
		}
		tracks++
		t := b[p : p+ln]
		p += ln
		q, tick, run := 0, 0, byte(0)
		for q < len(t) {
			var dt int
			dt, q = readVar(t, q)
			tick += dt
			if q >= len(t) {
				break
			}
			s := t[q]
			if s == 0xFF {
				if q+2 > len(t) {
					break
				}
				typ := t[q+1]
				var l int
				l, q = readVar(t, q+2)
				if q+l > len(t) {
					break
				}
				d := t[q : q+l]
				q += l
				switch {
				case typ == 0x06:
					marks = append(marks, styMark{tick, strings.TrimSpace(string(d))})
				case typ == 0x51 && l == 3 && bpm == 0:
					us := int(d[0])<<16 | int(d[1])<<8 | int(d[2])
					if us > 0 {
						bpm = int(math.Round(60e6 / float64(us)))
					}
				case typ == 0x58 && l >= 2 && num == 0:
					num, den = int(d[0]), 1<<d[1]
				}
				continue
			}
			if s == 0xF0 || s == 0xF7 {
				var l int
				l, q = readVar(t, q+1)
				q += l
				continue
			}
			if s&0x80 != 0 {
				run = s
				q++
			} else if run == 0 {
				break
			}
			st := run
			n := 2
			if st&0xF0 == 0xC0 || st&0xF0 == 0xD0 {
				n = 1
			}
			if q+n > len(t) {
				break
			}
			if st&0xF0 == 0x90 && t[q+1] > 0 {
				evs = append(evs, styEv{tick: tick, ch: int(st & 0x0F), note: int(t[q]), vel: int(t[q+1])})
			}
			if st&0xF0 == 0xB0 && t[q] == 0 && t[q+1] == 127 {
				drumBank[int(st&0x0F)] = true
			}
			q += n
		}
	}
	lg.WriteString("أجزاء الملف: " + strings.Join(chunks, " ") + "، مسارات MTrk اتقرت: " + itoa(tracks) + "\n")
	// notes per channel, whole file
	perCh := map[int]map[int]int{}
	for _, ev := range evs {
		if perCh[ev.ch] == nil {
			perCh[ev.ch] = map[int]int{}
		}
		perCh[ev.ch][ev.note]++
	}
	var chs []int
	for c := range perCh {
		chs = append(chs, c)
	}
	sort.Ints(chs)
	for _, c := range chs {
		var ns []int
		tot := 0
		for n, k := range perCh[c] {
			ns = append(ns, n)
			tot += k
		}
		sort.Ints(ns)
		var parts []string
		for _, n := range ns {
			parts = append(parts, itoa(n)+"×"+itoa(perCh[c][n]))
		}
		role := ""
		if c == 8 || c == 9 || drumBank[c] {
			role = " [قناة درامز]"
		}
		lg.WriteString("قناة " + itoa(c+1) + role + ": " + itoa(tot) + " نغمة: " + strings.Join(parts, " ") + "\n")
	}
	if len(marks) == 0 {
		return fail("مفيش علامات أقسام (Main A وغيرها) في الملف")
	}
	var mk []string
	for _, m := range marks {
		mk = append(mk, m.name+"@"+itoa(m.tick))
	}
	lg.WriteString("العلامات: " + strings.Join(mk, "، ") + "\n")
	if num == 0 {
		num, den = 4, 4
	}
	if bpm < 30 || bpm > 240 {
		bpm = 100
	}
	beats := num * 4 / den
	if beats < 1 || num*4%den != 0 {
		beats = num
	}
	barTicks := ppq * beats
	lg.WriteString("الميزان " + itoa(num) + "/" + itoa(den) + "، السرعة " + itoa(bpm) + "، طول الميزان بالتيك " + itoa(barTicks) + "\n")
	sort.SliceStable(marks, func(i, j int) bool { return marks[i].tick < marks[j].tick })
	type sec struct {
		part      string
		start, ln int
	}
	var secs []sec
	for i, m := range marks {
		nm := strings.ToLower(strings.ReplaceAll(m.name, " ", ""))
		part := ""
		switch nm {
		case "maina":
			part = "A"
		case "mainb":
			part = "B"
		case "mainc":
			part = "C"
		case "maind":
			part = "D"
		}
		if part == "" {
			continue
		}
		end := m.tick
		for j := i + 1; j < len(marks); j++ {
			if marks[j].tick > m.tick {
				end = marks[j].tick
				break
			}
		}
		if end <= m.tick {
			end = m.tick + barTicks
		}
		secs = append(secs, sec{part, m.tick, end - m.tick})
	}
	if len(secs) == 0 {
		return fail("ما لقيتش Main A أو B أو C أو D")
	}
	isDrum := func(ch int) bool { return ch == 8 || ch == 9 || drumBank[ch] }
	var drum []styEv
	for _, ev := range evs {
		if isDrum(ev.ch) {
			for _, s := range secs {
				if ev.tick >= s.start && ev.tick < s.start+s.ln {
					ev.sec = s.start
					drum = append(drum, ev)
					break
				}
			}
		}
	}
	kindOf := func(note int) (string, bool) { _, kn := styKind(note); return "n" + itoa(note), kn }
	bars := 1
	for _, s := range secs {
		nb := (s.ln + barTicks/2) / barTicks
		if nb > bars {
			bars = nb
		}
		lg.WriteString("قسم " + s.part + ": يبدأ " + itoa(s.start) + "، طوله " + itoa(s.ln) + " تيك، حوالي " + itoa((s.ln+barTicks/2)/barTicks) + " ميزان\n")
	}
	maxBars := bars
	// choose the grid: fewest cells with two different hits, then the smallest error
	type cand struct {
		spb  int
		err  float64
		coll int
	}
	var best cand
	have := false
	for _, spb := range []int{4, 3, 6, 8, 12, 16} {
		if ppq%spb != 0 || beats*spb > 256 {
			continue
		}
		cell := float64(ppq) / float64(spb)
		sum, c, coll := 0.0, 0, 0
		seen := map[string]int{}
		for _, ev := range drum {
			x := float64(ev.tick-ev.sec) / cell
			sum += math.Abs(x - math.Round(x))
			c++
			k, _ := kindOf(ev.note)
			if len(k) == 1 {
				k = "D"
			}
			key := itoa(ev.sec) + "/" + itoa(int(math.Round(x))) + k
			if t0, ok := seen[key]; ok && t0 != ev.tick {
				coll++
			}
			seen[key] = ev.tick
		}
		if c == 0 {
			continue
		}
		cd := cand{spb, sum / float64(c), coll}
		if !have || cd.coll < best.coll || (cd.coll == best.coll && cd.err < best.err-0.1) {
			best, have = cd, true
		}
	}
	if !have {
		return fail("ما لقيتش ضربات درامز في الأقسام (قنوات 9 و10 أو أي قناة درامز)")
	}
	spb := best.spb
	for bars*beats*spb > 256 {
		bars--
	}
	cellTicks := float64(ppq) / float64(spb)
	n := bars * beats * spb
	lg.WriteString("الشبكة: " + itoa(spb) + " خانة في النبضة، خانات متداخلة (ضربتين في نفس الخانة) " + itoa(best.coll) + "، متوسط الانحراف عن الخانة " + itoa(int(best.err*100)) + "٪، طول الإيقاع " + itoa(bars) + " ميزان (أطول قسم " + itoa(maxBars) + ")\n")
	r := Rhythm{Name: name, Meter: itoa(beats) + "/4", Spb: spb, Family: "مستخدم", BassID: "oud", ChordID: "strings", Dg: 1, FillKind: "snare", User: true, Beats: beats, Bars: bars, Bpm: bpm, Plans: map[string][]Plan{}}
	mapped, unmappedHits, hits, overw := 0, 0, 0, 0
	used := map[int]string{}
	var parts []string
	for _, s := range secs {
		if _, dup := r.Plans[s.part]; dup {
			continue
		}
		pl := newBlankPlan(n)
		sumOff := map[string][]float64{}
		cntOff := map[string][]int{}
		secCells := int(math.Round(float64(s.ln) / cellTicks))
		if secCells < 1 {
			secCells = 1
		}
		got := 0
		for _, ev := range drum {
			if ev.tick < s.start || ev.tick >= s.start+s.ln {
				continue
			}
			kind, known := kindOf(ev.note)
			used[ev.note] = kind
			pos := float64(ev.tick-s.start) / cellTicks
			cell := int(math.Round(pos))
			off := pos - float64(cell)
			got++
			if known {
				mapped++
			} else {
				unmappedHits++
			}
			for c := cell; c < n; c += secCells {
				key := "D"
				if len(kind) == 1 {
					if pl.Drum[c] != '.' && pl.Drum[c] != kind[0] {
						overw++
					}
					pl.Drum = setCh(pl.Drum, c, kind[0], false)
				} else {
					key = kind
					ch := rawVelCh(ev.vel)
					if _, ok := pl.Lay[kind]; !ok {
						pl.Lay[kind] = dots(n)
					}
					if c == cell && pl.Lay[kind][c] != '.' {
						overw++
						if pl.Lay[kind][c] > ch {
							ch = pl.Lay[kind][c]
						}
					}
					pl.Lay[kind] = setCh(pl.Lay[kind], c, ch, false)
				}
				if sumOff[key] == nil {
					sumOff[key] = make([]float64, n)
					cntOff[key] = make([]int, n)
				}
				sumOff[key][c] += off
				cntOff[key][c]++
			}
		}
		hits += got
		lg.WriteString("قسم " + s.part + ": " + itoa(got) + " ضربة\n")
		for key, sv := range sumOff {
			for c, cn := range cntOff[key] {
				if cn == 0 {
					continue
				}
				o := sv[c] / float64(cn)
				if math.Abs(o) < 0.03 {
					continue
				}
				if o > 0.5 {
					o = 0.5
				}
				if o < -0.5 {
					o = -0.5
				}
				if pl.Off == nil {
					pl.Off = map[string][]int{}
				}
				if len(pl.Off[key]) != n {
					pl.Off[key] = make([]int, n)
				}
				pl.Off[key][c] = int(math.Round(o * 1000))
			}
		}
		derive(&pl, n)
		r.Plans[s.part] = []Plan{pl}
		parts = append(parts, s.part)
	}
	if hits == 0 {
		return fail("ما لقيتش ضربات درامز في الأقسام")
	}
	var un []int
	for nn := range used {
		un = append(un, nn)
	}
	sort.Ints(un)
	var mp []string
	for _, nn := range un {
		tag := ""
		if _, ok := styKind(nn); !ok {
			tag = "*"
		}
		vb, vr, _ := styVoice(nn)
		mp = append(mp, itoa(nn)+"→"+vb+"×"+itoa(int(vr*100+.5))+"٪"+tag)
	}
	lg.WriteString("النغمات (كل نغمة ليها صوت بديل خاص بيها، * = خارج جدول GM): " + strings.Join(mp, " ") + "\n")
	lg.WriteString("الضربات: " + itoa(hits) + " (معروفة " + itoa(mapped) + "، خارج الجدول " + itoa(unmappedHits) + ")، ضربات اتدمجت (نفس النغمة في نفس الخانة): " + itoa(overw) + "، ضربات اتشالت: 0\n")
	if _, ok := r.Plans["A"]; !ok {
		for _, k := range []string{"B", "C", "D"} {
			if l, ok2 := r.Plans[k]; ok2 {
				r.Plans["A"] = l
				break
			}
		}
	}
	r.Steps = r.Plans["A"][0].Drum
	r.ID = "user" + itoa(len(Rhythms)) + "_sty"
	Rhythms = append(Rhythms, r)
	rep := "استوردت " + strings.Join(parts, " ") + "، " + itoa(hits) + " ضربة، " + itoa(bars) + " ميزان، السرعة " + itoa(bpm) + "."
	if unmappedHits > 0 {
		rep += " " + itoa(unmappedHits) + " ضربة بنغمات خارج جدول GM، كل نغمة بصوت بديل خاص بيها."
	}
	if overw > 0 {
		rep += " " + itoa(overw) + " ضربة اتدمجت مع ضربة بنفس النغمة في نفس الخانة."
	}
	rep += " الدرامز بس. التفاصيل في ملف Organa-sty-log في المستندات."
	return len(Rhythms) - 1, rep, lg.String(), nil
}

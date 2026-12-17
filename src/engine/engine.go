package engine

import (
	"math"
	"sync"
	"sync/atomic"
	"time"
)

type sched struct {
	step, cyc           int
	mode                string
	introLeft, endLeft  int
	pendFill, pendEnd   bool
	pendVar             string
	plan                *Plan
	phase               string
	held                []*voice
	heldDeg             int
	force1, finalDone   bool
	afterFill, crashNow bool
	next                float64
	msec                *MidiSec
	mainBar, fillN      int
}

type Engine struct {
	Clock       func() float64 // optional wall clock (seconds) used to time editor hits
	mu          sync.Mutex
	St          State
	frame       int64
	voices      []*voice
	keys        map[string][]*voice
	sch         sched
	lp          loopState
	hz          bool
	lastF       float64
	lastK       string
	mstack      []monoEnt
	mv          []*voice
	mbase       []float64
	hrng        uint32
	conv        *convolver
	chor        chorusFx
	lis         listener
	watchInst   [4]int
	dr          droneSt
	midiMap     map[string]string
	midiLearnFn func(string)
	ccDown      map[byte]bool
	OnMemStep   func(int)
	comp        *compressor
	Msgs        chan string // messages for speech (arranger-originated)
	Notes       chan string
	bb          [nBus][blk]float32
	rng         uint32
	Cur         string
	midiBend    float64
	padV        []*voice
	bendKey     int
	sustain     bool
	susHeld     []*voice
	wheel       [3]bool // 0 bend up, 1 bend down, 2 mod
	modLvl      float64
	kbBendOn    bool
	PadCur      int
	midiStart   map[string]float64
	ed          *edState
	se          *stepEd
	metroOn     bool
	metroNext   float64
	metroBeat   int
	tap         []float64
}

func New() *Engine {
	e := &Engine{St: NewState(), keys: map[string][]*voice{}, conv: newConvolver(), comp: newComp(), Msgs: make(chan string, 16), Notes: make(chan string, 4), rng: 1}
	e.St.Bpm = Rhythms[0].Bpm
	e.lis.lastKey = -1
	e.watchInst = [4]int{-1, -1, -1, -1}
	return e
}

func (e *Engine) Lock()   { e.mu.Lock() }
func (e *Engine) Unlock() { e.mu.Unlock() }

func (e *Engine) now() float64 { return float64(e.frame) / SR }
func (e *Engine) fr(t float64) int64 {
	return int64(math.Round(t * SR))
}

func (e *Engine) say(s string) {
	select {
	case e.Msgs <- s:
	default:
	}
}

func (e *Engine) Rhythm() *Rhythm { return &Rhythms[e.St.Rhy] }

// ---------- voices ----------
func (e *Engine) bestSample(name string, f float64) *Sample {
	b := bankGet(name)
	if len(b) == 0 {
		e.lazyKick(name)
		return nil
	}
	var best *Sample
	bd := 1e9
	for i := range b {
		d := math.Abs(math.Log(f / b[i].Root))
		if d < bd {
			bd = d
			best = &b[i]
		}
	}
	return best
}

func (e *Engine) addVoice(v *voice) *voice {
	v.seed = e.rng
	e.rng = e.rng*1664525 + 1013904223
	if len(e.voices) >= 160 {
		e.stealVoice()
	}
	e.voices = append(e.voices, v)
	return v
}

// makeVoice: start time in seconds (absolute), vel 0..1
func (e *Engine) makeVoice(instIdx int, f float64, when float64, vel float64, b bus) *voice {
	v := e.makeVoice0(instIdx, f, when, vel, b)
	if v != nil && instIdx >= 0 && instIdx < len(Insts) {
		v.peak *= e.instGain(instIdx)
	}
	return v
}

func (e *Engine) makeVoice0(instIdx int, f float64, when float64, vel float64, b bus) *voice {
	spec := &Insts[instIdx]
	start := e.fr(when)
	if start < e.frame {
		start = e.frame
	}
	if spec.Samp != "" {
		if sm := e.bestSample(spec.Samp, f); sm != nil && len(sm.Buf) > 4 {
			v := &voice{start: start, relAt: -1, bus: b, samp: true, sbuf: sm.Buf, hasLoop: sm.HasLoop, loopS: sm.LoopS, loopE: sm.LoopE}
			dets := []float64{0}
			if spec.Ens {
				dets = []float64{-9, 0, 9}
			}
			for _, d := range dets {
				v.srate = append(v.srate, f/sm.Root*math.Pow(2, d/1200))
				v.spos = append(v.spos, 0)
			}
			g := spec.SGain
			if g == 0 && spec.KS != nil {
				g = spec.KS.Gain
			}
			if g == 0 {
				g = 0.9
			}
			v.peak = vel * g
			v.att = spec.SAtt
			if v.att == 0 {
				v.att = 0.003
			}
			v.relT = spec.Rel
			if v.relT == 0 {
				v.relT = 0.15
			}
			if spec.SCut > 0 {
				v.hasLP = true
				v.lp.lowpass(spec.SCut, 1)
			}
			return e.addVoice(v)
		}
	}
	v := &voice{start: start, relAt: -1, bus: b, f: f, relT: spec.Rel}
	if v.relT == 0 {
		v.relT = 0.12
	}
	if spec.Kind == "organ" {
		sum := 0
		for _, w := range e.St.Bars {
			sum += w
		}
		if sum == 0 {
			return nil
		}
		m := float64(sum)
		if m < 8 {
			m = 8
		}
		norm := 1 / m * 1.5
		vib := 0.0
		if e.St.Vib {
			vib = 12
		}
		for i, w := range e.St.Bars {
			if w > 0 {
				v.oscs = append(v.oscs, osc{typ: "sine", ratio: DrawbarRatio[i], gain: float64(w) * norm})
			}
		}
		v.vibDepth = vib
		v.peak = vel
		v.att = 0.02
		return e.addVoice(v)
	}
	if len(spec.Osc) == 0 {
		return nil
	}
	v.hasFilt = true
	v.filt = &biquad{}
	v.cut0 = math.Min(spec.Cut0+f, 12000)
	v.cut1 = spec.Cut1
	v.fdec = spec.Fdec
	v.filt.lowpass(v.cut0, 0.7)
	for _, fm := range spec.Formants {
		var q biquad
		q.peaking(fm.F, fm.Q, fm.G)
		v.forms = append(v.forms, q)
	}
	for _, p := range spec.Osc {
		v.oscs = append(v.oscs, osc{typ: p.T, ratio: p.R, gain: p.G, detune: p.D})
	}
	v.vibDepth = spec.Vib
	v.scoop = spec.Scoop
	if spec.Noise > 0 {
		v.noise = spec.Noise
		v.nbp.bandpass(math.Min(f*2, 20000), 2)
	}
	v.peak = vel * spec.Peak
	v.att = spec.Att
	if v.att <= 0 {
		v.att = 0.001
	}
	if spec.Dec > 0 {
		v.decOn = true
		v.dec = spec.Dec
		v.sus = spec.Sus
	}
	return e.addVoice(v)
}

func (e *Engine) pcm(name string, when, gain, rate float64, b bus) bool {
	buf, ok := Perc[name]
	if !ok || len(buf) < 4 {
		return false
	}
	st := e.fr(when)
	if st < e.frame {
		st = e.frame
	}
	if rate == 0 {
		rate = 1
	}
	e.addVoice(&voice{start: st, relAt: -1, bus: b, pcm: true, pbuf: buf, prate: rate, pgain: gain})
	return true
}

// ---------- keys ----------
func (e *Engine) harmSteps(r KeyRes) []int {
	h := Harms[e.St.Harm]
	var out []int
	root := e.St.Tonic + e.St.Octave*24
	if e.St.Mode == "maqam" && r.HasRaw {
		for _, d := range h.Deg {
			out = append(out, DegreeToStep(r.Raw+d, e.St.Maqam, root)+(r.Step-DegreeToStep(r.Raw, e.St.Maqam, root)))
		}
	} else {
		for _, c := range h.Chrom {
			out = append(out, r.Step+c)
		}
	}
	return out
}

type monoEnt struct {
	code  string
	freqs []float64
}

func (e *Engine) keyFreqs(r KeyRes) ([]float64, []float64) {
	fs := []float64{FreqOfStep(r.Step)}
	vs := []float64{1}
	defer func() {
		for i := range fs {
			if r.Off != 0 {
				fs[i] *= math.Pow(2, r.Off/24)
			}
			if r.Vel > 0 {
				vs[i] *= r.Vel
			}
		}
	}()
	for i, s := range e.harmSteps(r) {
		vel := 0.4
		if i == 0 && r.HasRaw {
			vel = 0.5
		}
		fs = append(fs, FreqOfStep(s))
		vs = append(vs, vel)
	}
	return fs, vs
}

func (e *Engine) mkList(fs, vs []float64, now float64) []*voice {
	var list []*voice
	for i := range fs {
		if v := e.makeVoice(e.St.Inst, fs[i], now, vs[i], busMaster); v != nil {
			list = append(list, v)
		}
	}
	return list
}

func sustaining(l []*voice) bool {
	if len(l) == 0 {
		return false
	}
	for _, v := range l {
		if v.samp && !v.hasLoop || !v.samp && v.decOn {
			return false
		}
	}
	return true
}

func (e *Engine) canRetarget(fs []float64) bool {
	if len(e.mv) == 0 || len(fs) != len(e.mv) || len(e.mbase) != len(fs) {
		return false
	}
	for i, v := range e.mv {
		if v.dead || v.released || v.relAt >= 0 {
			return false
		}
		if math.Abs(math.Log(fs[i]/e.mbase[i])) > math.Ln2 {
			return false
		}
	}
	return true
}

func (e *Engine) retarget(fs []float64) {
	T := float64(e.St.Port) * 0.03
	if T < 0.03 {
		T = 0.03
	}
	for i, v := range e.mv {
		v.pt = math.Log(fs[i] / e.mbase[i])
		v.om = 6 / T
		v.sm = true
	}
}

func (e *Engine) releaseMono() {
	for _, v := range e.mv {
		v.release(e.frame)
	}
	e.mv, e.mbase = nil, nil
}

func (e *Engine) stackIndex(code string) int {
	for i, m := range e.mstack {
		if m.code == code {
			return i
		}
	}
	return -1
}

func (e *Engine) startKey(code string, r KeyRes) {
	e.listen(code, r.Step, r.Off)
	e.stopKey(code)
	now := e.now()
	fs, vs := e.keyFreqs(r)
	if e.St.Port > 0 {
		ent := monoEnt{code, fs}
		// sustaining sounds: one continuous voice that glides to the new pitch (legato)
		if len(e.mstack) > 0 && e.canRetarget(fs) && sustaining(e.mv) {
			e.retarget(fs)
			e.mstack = append(e.mstack, ent)
			e.keys[code] = e.mv
			return
		}
		// plucked or too far: new voice. The held one is never cut.
		list := e.mkList(fs, vs, now)
		for _, v := range list {
			v.modv = true
		}
		if sustaining(list) {
			if len(e.mstack) > 0 {
				e.releaseMono()
			}
			e.mv, e.mbase = list, fs
			e.mstack = append(e.mstack, ent)
		} else if e.lastK != "" && e.lastF > 0 {
			if _, held := e.keys[e.lastK]; held {
				if l := math.Log(e.lastF / fs[0]); l != 0 && math.Abs(l) <= math.Ln2 {
					glN := int64(float64(e.St.Port) * 0.03 * SR)
					for _, v := range list {
						v.glLn, v.glN = l, glN
					}
				}
			}
		}
		e.keys[code] = list
		e.lastK, e.lastF = code, fs[0]
		return
	}
	l := e.mkList(fs, vs, now)
	for _, v := range l {
		v.modv = true
	}
	e.keys[code] = l
}
func (e *Engine) stopKey(code string) {
	if idx := e.stackIndex(code); idx >= 0 {
		top := idx == len(e.mstack)-1
		e.mstack = append(e.mstack[:idx], e.mstack[idx+1:]...)
		delete(e.keys, code)
		if len(e.mstack) == 0 {
			e.releaseMono()
			return
		}
		if top {
			t := e.mstack[len(e.mstack)-1]
			if e.canRetarget(t.freqs) {
				e.retarget(t.freqs) // glide back to the note still held
				e.keys[t.code] = e.mv
			} else {
				e.releaseMono()
			}
		}
		return
	}
	l, ok := e.keys[code]
	if !ok {
		return
	}
	delete(e.keys, code)
	for _, v := range l {
		v.release(e.frame)
	}
}
func (e *Engine) StopAll() {
	e.sustain = false
	for _, v := range e.susHeld {
		v.release(e.frame)
	}
	e.susHeld = nil
	e.lastK = ""
	for k := range e.keys {
		e.stopKey(k)
	}
	e.mstack = nil
	e.releaseMono()
}
func (e *Engine) KeyHeld(code string) bool { _, ok := e.keys[code]; return ok }

// ---------- audio render ----------
func (e *Engine) busGain(b bus) float64 {
	st := &e.St
	switch b {
	case busAcc:
		return math.Pow(0.5, 2) * 1.2 * AccTrim * rhyScale(st) * e.fullBoost(2.4)
	case busBass:
		return math.Pow(0.6, 2) * 1.4 * AccTrim * rhyScale(st) * e.fullBoost(1.9)
	case busDrum:
		return math.Pow(0.7, 2) * 2.2 * DrumTrim * rhyScale(st)
	case busLay:
		return math.Pow(0.7, 2) * 1.7 * DrumTrim * rhyScale(st)
	}
	return 1
}

var scv [2049]float64

func init() {
	for q := 0; q < 2049; q++ {
		u := float64(q)/1024 - 1
		scv[q] = 0.95 * math.Tanh(2.05*u) / 0.967
	}
}
func softclip(x float64) float64 {
	if x != x { // NaN (from a damaged sample or an out-of-range setting) would index scv out of bounds
		return 0
	}
	if x > 1 {
		x = 1
	} else if x < -1 {
		x = -1
	}
	p := (x + 1) * 1024
	i := int(p)
	if i >= 2048 {
		return scv[2048]
	}
	f := p - float64(i)
	return scv[i]*(1-f) + scv[i+1]*f
}

// Render fills interleaved stereo float32 (len = 2*frames)
// SlowBlocks counts 64-frame blocks that took over 5 ms to render (a risk for crackle with a 20 ms buffer).
var SlowBlocks, MaxBlockMs, TotalBlocks int64

func AudioStats() string {
	return "إحصاء الصوت: كتل بطيئة (أكتر من 5 مللي) " + itoa(int(atomic.LoadInt64(&SlowBlocks))) + " من " + itoa(int(atomic.LoadInt64(&TotalBlocks))) + "، أبطأ كتلة " + itoa(int(atomic.LoadInt64(&MaxBlockMs))) + " مللي"
}

func (e *Engine) Render(out []float32) {
	n := len(out) / 2
	for off := 0; off < n; {
		m := n - off
		if m > blk {
			m = blk
		}
		ts := time.Now()
		e.mu.Lock()
		e.tick()
		e.wheelTick(m)
		e.watchInstruments()
		e.droneTick()
		e.listenTick()
		e.block(out[2*off:2*(off+m)], m)
		e.mu.Unlock()
		if d := time.Since(ts); d > 5*time.Millisecond {
			atomic.AddInt64(&SlowBlocks, 1)
			if int64(d/time.Millisecond) > atomic.LoadInt64(&MaxBlockMs) {
				atomic.StoreInt64(&MaxBlockMs, int64(d/time.Millisecond))
			}
		}
		atomic.AddInt64(&TotalBlocks, 1)
		off += m
	}
}

func (e *Engine) block(out []float32, m int) {
	for b := range e.bb {
		for i := 0; i < m; i++ {
			e.bb[b][i] = 0
		}
	}
	e.loopMix(m)
	live := e.voices[:0]
	for _, v := range e.voices {
		v.render(e.bb[v.bus][:m], e.frame, m, 0)
		if !v.dead {
			live = append(live, v)
		} else {
			// drop references
		}
	}
	for i := len(live); i < len(e.voices); i++ {
		e.voices[i] = nil
	}
	e.voices = live
	st := &e.St
	gA, gB, gD, gL := e.busGain(busAcc), e.busGain(busBass), e.busGain(busDrum), e.busGain(busLay)
	mg := math.Pow(float64(st.Vol)/100, 2) * 0.6 * OutTrim
	wet := float64(st.Rev) / 10 * 0.8
	for i := 0; i < m; i++ {
		ms := (float64(e.bb[busMaster][i]) + float64(e.bb[busAcc][i])*gA + float64(e.bb[busBass][i])*gB) * mg
		wl, wr := e.conv.process(ms)
		drum := tanhf(2.2*float64(e.bb[busDrum][i])*gD) / tanhf(2.2)
		lay := float64(e.bb[busLay][i]) * gL
		cl, cr := e.chor.process(ms)
		cw := float64(st.Chorus) / 10 * 0.55
		l := ms + wl*wet + drum + lay + cl*cw
		r := ms + wr*wet + drum + lay + cr*cw
		l, r = e.comp.run(l, r)
		out[2*i] = float32(softclip(l * 0.5))
		out[2*i+1] = float32(softclip(r * 0.5))
	}
	e.frame += int64(m)
}

// TestVoice is for offline tests.
func (e *Engine) TestVoice(inst int, f, when, dur float64) {
	if v := e.makeVoice(inst, f, when, 1, busMaster); v != nil {
		v.release(e.fr(when + dur))
	}
}

// Say queues a message for speech (lock must be held or not: channel is safe).
func (e *Engine) Say(s string) { e.say(s) }

// StartKeyPublic starts a note from outside key handling (lock held by caller).
func (e *Engine) StartKeyPublic(code string, r KeyRes) { e.startKey(code, r) }

// SetRhythmLocked is used by the settings UI (takes the lock itself).
func (e *Engine) SetRhythmLocked(i int) {
	e.mu.Lock()
	e.SetRhythm(i)
	e.mu.Unlock()
}

// fullBoost: the enriched built-in rhythms carry a real bass line and pad, which were measured about 10 and 15 dB under the drums
// with the shared accompaniment trim. They get this extra gain so the arrangement is heard; other rhythms are unchanged.
func (e *Engine) fullBoost(g float64) float64 {
	if e.St.Rhy >= 0 && e.St.Rhy < len(Rhythms) && Rhythms[e.St.Rhy].Full {
		return g
	}
	return 1
}

package engine

import "math"

const SR = 44100.0

func expf(x float64) float64  { return math.Exp(x) }
func sinf(x float64) float64  { return math.Sin(x) }
func tanhf(x float64) float64 { return math.Tanh(x) }

// ---- biquad (WebAudio-style formulas) ----
type biquad struct {
	b0, b1, b2, a1, a2 float64
	x1, x2, y1, y2     float64
}

func (q *biquad) set(b0, b1, b2, a0, a1, a2 float64) {
	q.b0, q.b1, q.b2, q.a1, q.a2 = b0/a0, b1/a0, b2/a0, a1/a0, a2/a0
}
func (q *biquad) lowpass(f, qdb float64) {
	if f > SR/2*0.99 {
		f = SR / 2 * 0.99
	}
	w := 2 * math.Pi * f / SR
	Q := math.Pow(10, qdb/20)
	al := math.Sin(w) / (2 * Q)
	c := math.Cos(w)
	q.set((1-c)/2, 1-c, (1-c)/2, 1+al, -2*c, 1-al)
}
func (q *biquad) bandpass(f, Q float64) {
	w := 2 * math.Pi * f / SR
	al := math.Sin(w) / (2 * Q)
	c := math.Cos(w)
	q.set(al, 0, -al, 1+al, -2*c, 1-al)
}
func (q *biquad) peaking(f, Q, gdb float64) {
	w := 2 * math.Pi * f / SR
	A := math.Pow(10, gdb/40)
	al := math.Sin(w) / (2 * Q)
	c := math.Cos(w)
	q.set(1+al*A, -2*c, 1-al*A, 1+al/A, -2*c, 1-al/A)
}
func (q *biquad) run(x float64) float64 {
	y := q.b0*x + q.b1*q.x1 + q.b2*q.x2 - q.a1*q.y1 - q.a2*q.y2
	q.x2, q.x1 = q.x1, x
	q.y2, q.y1 = q.y1, y
	return y
}

type bus int

const (
	busMaster bus = iota
	busAcc
	busBass
	busDrum
	busLay
	nBus
)

const blk = 64

type osc struct {
	typ    string
	ratio  float64
	gain   float64
	detune float64
	phase  float64
}

type voice struct {
	start, relAt int64
	bus          bus
	dead         bool
	released     bool
	relStart     int64
	relV0        float64
	// envelope
	peak, att, dec, sus, relT float64
	decOn                     bool
	// one-shot pcm
	pcm         bool
	pbuf        []float32
	ppos, prate float64
	pgain       float64
	// sample voice
	samp         bool
	sbuf         []float32
	spos         []float64
	srate        []float64
	hasLoop      bool
	loopS, loopE float64
	// synth voice
	f              float64
	oscs           []osc
	vibDepth       float64
	modv           bool // melody voice: the mod wheel adds vibrato
	scoop          float64
	filt           *biquad
	hasFilt        bool
	cut0, cut1     float64
	fdec           float64
	forms          []biquad
	noise          float64
	nbp            biquad
	hasLP          bool
	lp             biquad // sample lowpass
	ccount         int
	glLn           float64 // portamento: ln of start/target pitch ratio
	glN            int64
	sm             bool // legato glide: critically damped pitch follower
	pl, pv, pt, om float64
	seed           uint32
}

func (v *voice) envAt(frame int64) float64 {
	t := float64(frame-v.start) / SR
	if t < 0 {
		return 0.0001
	}
	if t < v.att {
		return 0.0001 + (v.peak-0.0001)*t/v.att
	}
	if v.decOn {
		tg := v.peak*v.sus + 0.0001
		return tg + (v.peak-tg)*math.Exp(-(t-v.att)/(v.dec/3))
	}
	return v.peak
}

func (v *voice) release(atFrame int64) {
	if v.released || v.relAt >= 0 {
		return
	}
	if atFrame < v.start {
		atFrame = v.start
	}
	v.relAt = atFrame
}

func (v *voice) rnd() float64 {
	v.seed = v.seed*1664525 + 1013904223
	return float64(v.seed)/4294967296*2 - 1
}

func polyblep(t, dt float64) float64 {
	if t < dt {
		t /= dt
		return t + t - t*t - 1
	} else if t > 1-dt {
		t = (t - 1) / dt
		return t*t + t + t + 1
	}
	return 0
}

func (o *osc) sample(freq float64) float64 {
	dt := freq / SR
	if dt > 0.45 {
		dt = 0.45
	}
	var y float64
	switch o.typ {
	case "sine":
		y = math.Sin(2 * math.Pi * o.phase)
	case "sawtooth":
		y = 2*o.phase - 1
		y -= polyblep(o.phase, dt)
	case "square":
		if o.phase < 0.5 {
			y = 1
		} else {
			y = -1
		}
		y += polyblep(o.phase, dt)
		y -= polyblep(math.Mod(o.phase+0.5, 1), dt)
	default: // triangle
		y = 4*math.Abs(o.phase-0.5) - 1
		y = -y
	}
	o.phase += dt
	if o.phase >= 1 {
		o.phase -= 1
	}
	return y
}

// render adds this voice into out (mono block) for frames [f0, f0+n)
func (v *voice) render(out []float32, f0 int64, n int, lfoPh0 float64) {
	for i := 0; i < n; i++ {
		fr := f0 + int64(i)
		if fr < v.start {
			continue
		}
		if v.relAt >= 0 && !v.released && fr >= v.relAt {
			if !v.pcm {
				v.relV0 = v.envAt(fr)
				v.released = true
				v.relStart = fr
			}
		}
		var gain float64 = 1
		if v.pcm {
			p := int(v.ppos)
			if p+1 >= len(v.pbuf) {
				v.dead = true
				return
			}
			fr2 := v.ppos - float64(p)
			s := float64(v.pbuf[p])*(1-fr2) + float64(v.pbuf[p+1])*fr2
			v.ppos += v.prate
			out[i] += float32(s * v.pgain)
			continue
		}
		if v.released {
			ts := float64(fr-v.relStart) / SR
			if ts > v.relT+0.15 {
				v.dead = true
				return
			}
			gain = 0.0001 + (v.relV0-0.0001)*math.Exp(-ts/(v.relT/3))
		} else {
			gain = v.envAt(fr)
		}
		gm := 1.0
		if v.sm {
			acc := v.om*v.om*(v.pt-v.pl) - 2*v.om*v.pv
			v.pv += acc / SR
			v.pl += v.pv / SR
			if math.Abs(v.pt-v.pl) < 1e-6 && math.Abs(v.pv) < 1e-5 {
				v.pl, v.pv = v.pt, 0
			}
			gm = math.Exp(v.pl)
		} else if v.glN > 0 {
			if p := float64(fr-v.start) / float64(v.glN); p < 1 {
				sp := p * p * (3 - 2*p)
				gm = math.Exp(v.glLn * (1 - sp))
			}
		}
		if v.modv && ModCents > 0 {
			gm *= math.Exp2(ModCents * math.Sin(2*math.Pi*5.5*(float64(fr)/SR)) / 1200)
		}
		var s float64
		if v.samp {
			for k := range v.spos {
				p := v.spos[k]
				if v.hasLoop && p >= v.loopE {
					p = v.loopS + math.Mod(p-v.loopS, v.loopE-v.loopS)
					v.spos[k] = p
				}
				ip := int(p)
				if ip+1 >= len(v.sbuf) {
					if !v.hasLoop {
						continue
					}
					ip = len(v.sbuf) - 2
				}
				fr2 := p - float64(ip)
				s += float64(v.sbuf[ip])*(1-fr2) + float64(v.sbuf[ip+1])*fr2
				v.spos[k] += v.srate[k] * gm
			}
			if !v.hasLoop {
				ended := true
				for k := range v.spos {
					if int(v.spos[k])+1 < len(v.sbuf) {
						ended = false
					}
				}
				if ended {
					v.dead = true
					return
				}
			}
			if v.hasLP {
				s = v.lp.run(s)
			}
		} else {
			t := float64(fr-v.start) / SR
			lfo := math.Sin(2 * math.Pi * 5.5 * (float64(fr) / SR))
			sc := 0.0
			if v.scoop != 0 && t < 0.06 {
				sc = -v.scoop * (1 - t/0.06)
			}
			var sum float64
			for k := range v.oscs {
				o := &v.oscs[k]
				cents := o.detune + sc + v.vibDepth*lfo
				fq := v.f * o.ratio * gm
				if cents != 0 {
					fq *= math.Pow(2, cents/1200)
				}
				sum += o.sample(fq) * o.gain
			}
			if v.hasFilt {
				if v.fdec > 0.15 && t < v.fdec+0.02 && (i&15) == 0 {
					c := v.cut0
					if t < v.fdec {
						c = v.cut0 * math.Pow(v.cut1/v.cut0, t/v.fdec)
					} else {
						c = v.cut1
					}
					v.filt.lowpass(c, 0.7)
				}
				sum = v.filt.run(sum)
				for k := range v.forms {
					sum = v.forms[k].run(sum)
				}
			}
			if v.noise > 0 {
				sum += v.nbp.run(v.rnd()) * v.noise
			}
			s = sum
		}
		out[i] += float32(s * gain)
	}
}

// ---- FFT convolution reverb (mirrors the web version's noise impulse response) ----
type cplx struct{ r, i float64 }

func fft(a []cplx, inv bool) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for l := 2; l <= n; l <<= 1 {
		ang := 2 * math.Pi / float64(l)
		if inv {
			ang = -ang
		}
		wr, wi := math.Cos(ang), -math.Sin(ang)
		for i := 0; i < n; i += l {
			cr, ci := 1.0, 0.0
			for j := 0; j < l/2; j++ {
				u := a[i+j]
				v := a[i+j+l/2]
				vr := v.r*cr - v.i*ci
				vi := v.r*ci + v.i*cr
				a[i+j] = cplx{u.r + vr, u.i + vi}
				a[i+j+l/2] = cplx{u.r - vr, u.i - vi}
				cr, ci = cr*wr-ci*wi, cr*wi+ci*wr
			}
		}
	}
	if inv {
		for i := range a {
			a[i].r /= float64(n)
			a[i].i /= float64(n)
		}
	}
}

const cb = 512 // convolution block

type convolver struct {
	parts  int
	H      [2][][]cplx // [ch][part][fftsize]
	fdl    [][]cplx    // frequency-domain delay line of input
	pos    int
	inbuf  []float64
	fill   int
	outbuf [2][]float64
	outpos int
	tails  [2][]float64
}

func newConvolver() *convolver {
	l := int(SR * 2)
	seed := uint32(987654321)
	var ir [2][]float64
	sumsq := 0.0
	for c := 0; c < 2; c++ {
		ir[c] = make([]float64, l)
		for i := 0; i < l; i++ {
			seed = seed*1664525 + 1013904223
			r := float64(seed)/4294967296*2 - 1
			e := 1 - float64(i)/float64(l)
			v := r * e * e * e
			ir[c][i] = v
			sumsq += v * v
		}
	}
	power := math.Sqrt(sumsq / float64(2*l))
	if power < 0.000125 || math.IsNaN(power) {
		power = 0.000125
	}
	scale := 1 / power * 0.00125
	cv := &convolver{}
	cv.parts = (l + cb - 1) / cb
	for c := 0; c < 2; c++ {
		cv.H[c] = make([][]cplx, cv.parts)
		for p := 0; p < cv.parts; p++ {
			a := make([]cplx, 2*cb)
			for i := 0; i < cb; i++ {
				k := p*cb + i
				if k < l {
					a[i].r = ir[c][k] * scale
				}
			}
			fft(a, false)
			cv.H[c][p] = a
		}
	}
	cv.fdl = make([][]cplx, cv.parts)
	for p := range cv.fdl {
		cv.fdl[p] = make([]cplx, 2*cb)
	}
	cv.inbuf = make([]float64, cb)
	cv.outbuf[0] = make([]float64, cb)
	cv.outbuf[1] = make([]float64, cb)
	return cv
}

var tmpA = make([]cplx, 2*cb)

// push one input sample, returns stereo output (delayed by one block)
func (cv *convolver) process(x float64) (float64, float64) {
	l, r := cv.outbuf[0][cv.outpos], cv.outbuf[1][cv.outpos]
	cv.outpos++
	cv.inbuf[cv.fill] = x
	cv.fill++
	if cv.fill == cb {
		cv.fill = 0
		cv.outpos = 0
		// newest spectrum into delay line slot
		cv.pos = (cv.pos + 1) % cv.parts
		a := cv.fdl[cv.pos]
		for i := 0; i < 2*cb; i++ {
			a[i] = cplx{}
		}
		for i := 0; i < cb; i++ {
			a[i].r = cv.inbuf[i]
		}
		fft(a, false)
		// overlap-save needs previous block: we use zero-padded blocks + overlap-add
		for c := 0; c < 2; c++ {
			acc := tmpA
			for i := range acc {
				acc[i] = cplx{}
			}
			for p := 0; p < cv.parts; p++ {
				fa := cv.fdl[(cv.pos-p+cv.parts)%cv.parts]
				h := cv.H[c][p]
				for i := 0; i < 2*cb; i++ {
					acc[i].r += fa[i].r*h[i].r - fa[i].i*h[i].i
					acc[i].i += fa[i].r*h[i].i + fa[i].i*h[i].r
				}
			}
			fft(acc, true)
			// overlap-add: first half + stored tail
			for i := 0; i < cb; i++ {
				cv.outbuf[c][i] = acc[i].r + cv.tailv(c, i)
			}
			cv.setTail(c, acc)
		}
	}
	return l, r
}

func (cv *convolver) tailv(c, i int) float64 {
	if cv.tails[c] == nil {
		return 0
	}
	return cv.tails[c][i]
}
func (cv *convolver) setTail(c int, acc []cplx) {
	if cv.tails[c] == nil {
		cv.tails[c] = make([]float64, cb)
	}
	for i := 0; i < cb; i++ {
		cv.tails[c][i] = acc[cb+i].r
	}
}

// ---- compressor (follows Chromium's DynamicsCompressor static curve) ----
type compressor struct {
	env, makeup, att, rl float64
	linTh, kneeTh, k     float64
	yKneeDb, slope       float64
	table                [1201]float64 // gain for input dB -100..+20 step 0.1
}

func lin2db(x float64) float64 { return 20 * math.Log10(x) }
func db2lin(x float64) float64 { return math.Pow(10, x/20) }

func (c *compressor) kneeCurve(x, k float64) float64 {
	if x < c.linTh {
		return x
	}
	return c.linTh + (1-math.Exp(-k*(x-c.linTh)))/k
}
func (c *compressor) slopeAt(x, k float64) float64 {
	if x < c.linTh {
		return 1
	}
	x2 := x * 1.001
	y, y2 := c.kneeCurve(x, k), c.kneeCurve(x2, k)
	return (lin2db(y2) - lin2db(y)) / (lin2db(x2) - lin2db(x))
}
func (c *compressor) saturate(x float64) float64 {
	if x < c.kneeTh {
		return c.kneeCurve(x, c.k)
	}
	xd := lin2db(x)
	yd := c.yKneeDb + c.slope*(xd-lin2db(c.kneeTh))
	return db2lin(yd)
}

func newComp() *compressor {
	c := &compressor{att: math.Exp(-1 / (SR * 0.003)), rl: math.Exp(-1 / (SR * 0.25))}
	th, kn, ratio := -24.0, 30.0, 12.0
	c.linTh = db2lin(th)
	c.slope = 1 / ratio
	c.kneeTh = db2lin(th + kn)
	minK, maxK, k := 0.1, 10000.0, 5.0
	for i := 0; i < 15; i++ {
		if c.slopeAt(c.kneeTh, k) < c.slope {
			maxK = k
		} else {
			minK = k
		}
		k = math.Sqrt(minK * maxK)
	}
	c.k = k
	c.yKneeDb = lin2db(c.kneeCurve(c.kneeTh, k))
	c.makeup = math.Pow(1/c.saturate(1.0), 0.6)
	for i := range c.table {
		x := db2lin(-100 + float64(i)*0.1)
		c.table[i] = c.saturate(x) / x
	}
	return c
}

func (c *compressor) gainFor(x float64) float64 {
	if x < 1e-5 {
		return 1
	}
	p := (lin2db(x) + 100) * 10
	if p < 0 {
		return c.table[0]
	}
	if p >= 1200 {
		return c.table[1200]
	}
	i := int(p)
	f := p - float64(i)
	return c.table[i]*(1-f) + c.table[i+1]*f
}

func (c *compressor) run(l, r float64) (float64, float64) {
	pk := math.Max(math.Abs(l), math.Abs(r))
	if pk > c.env {
		c.env = c.att*c.env + (1-c.att)*pk
	} else {
		c.env = c.rl*c.env + (1-c.rl)*pk
	}
	e := math.Max(c.env, pk*0.5)
	g := c.gainFor(e) * c.makeup
	return l * g, r * g
}

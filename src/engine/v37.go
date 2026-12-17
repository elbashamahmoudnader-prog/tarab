package engine

import (
	"math"
	"sync"
)

// ---------- pitch-preserving tempo change for WAV loops and styles (WSOLA) ----------
// The loop is read in overlapping 1024-sample frames (23 ms). For each new frame the program looks +-256 samples around the nominal
// position for the start that continues the previous frame most smoothly (waveform similarity), and adds it with a Hann window
// at a hop of 256 (75% overlap, so no material is skipped up to double speed). The tempo changes (nominal position moves faster or slower), the pitch does not. At the original tempo the
// audio is read straight from the file (no processing). Only WAV loops/styles use this.

const (
	wsN   = 1024
	wsHs  = wsN / 4
	wsTol = 256
)

// Stretch turns the pitch-preserving tempo change on or off (on by default).
var Stretch = true

type wsolaState struct {
	ola   [wsN + wsHs]float32
	j     int
	prevC int
	ready bool
	fresh bool
	part  string
	rate  float64 // set by the caller: source samples per output sample (slow-tempo transient guard when below 0.95)
}

var wsWin [wsN]float32
var wsFresh [wsN]float32

func init() {
	for i := range wsWin {
		wsWin[i] = float32(0.25 * (1 - math.Cos(2*math.Pi*float64(i)/wsN)))
	}
	for p := range wsFresh {
		v := 1.0
		for k := 1; k*wsHs <= p; k++ {
			v -= float64(wsWin[p-k*wsHs])
		}
		if p < 48 {
			v *= float64(p) / 48
		}
		wsFresh[p] = float32(v)
	}
}

func (w *wsolaState) reset() { w.ready, w.fresh, w.j = false, true, 0 }

func tapAt(buf []float32, circ bool, i int) float32 {
	if circ {
		L := len(buf) - 1
		i %= L
		if i < 0 {
			i += L
		}
		return buf[i]
	}
	if i < 0 || i >= len(buf) {
		return 0
	}
	return buf[i]
}

func grab(dst []float32, buf []float32, circ bool, start int) {
	for i := range dst {
		dst[i] = tapAt(buf, circ, start+i)
	}
}

// next returns the next output sample of the stretched part. a is the nominal source position of this output sample.
func (w *wsolaState) next(buf []float32, circ bool, a float64) float32 {
	if !w.ready || w.j >= wsHs {
		if w.ready {
			copy(w.ola[:wsN], w.ola[wsHs:])
			for i := wsN; i < wsN+wsHs; i++ {
				w.ola[i] = 0
			}
		}
		var ons []int
		c := int(a)
		forced := false
		off := 0
		if w.rate > 0 && w.rate < slowGuard && len(buf) > 4*wsN {
			ons = onsetsOf(buf)
			if len(ons) > 0 {
				L := len(buf) - 1
				p := int(a)
				if circ {
					p = ((p % L) + L) % L
				}
				span := int(w.rate*float64(wsHs)) + 1
				for _, o := range ons {
					for _, oo := range [2]int{o, o + L} {
						if oo >= p && oo < p+span && !w.fresh {
							c, forced = oo, true
							off = int(float64(oo-p) / w.rate)
							if off >= wsHs {
								off = wsHs - 1
							}
							if !circ && oo >= L {
								forced = false
							}
						}
					}
				}
				if !forced {
					c = p
				}
			}
		}
		w.frame(buf, circ, c, forced, off, ons)
		w.j, w.ready = 0, true
	}
	v := w.ola[w.j]
	w.j++
	return v
}

// slowGuard: below this tempo ratio the loop is slowed; hits are then protected from being repeated by the overlapping frames.
const slowGuard = 0.95

// onsets cache: sample positions of the drum hits in a loop buffer, found once per buffer.
var (
	onsMu    sync.Mutex
	onsCache = map[*float32]onsEntry{}
)

type onsEntry struct {
	n  int
	os []int
}

func onsetsOf(buf []float32) []int {
	if len(buf) == 0 {
		return nil
	}
	k := &buf[0]
	onsMu.Lock()
	defer onsMu.Unlock()
	if e, ok := onsCache[k]; ok && e.n == len(buf) {
		return e.os
	}
	if len(onsCache) > 400 {
		onsCache = map[*float32]onsEntry{}
	}
	os := findOnsets(buf)
	onsCache[k] = onsEntry{len(buf), os}
	return os
}

// findOnsets looks for sudden rises in the high-passed energy (blocks of 128 samples, minimum 50 ms apart).
func findOnsets(buf []float32) []int {
	const blk = 128
	nb := (len(buf) - 1) / blk
	if nb < 16 {
		return nil
	}
	e := make([]float64, nb)
	var tot float64
	for b := 0; b < nb; b++ {
		var s float64
		for i := b*blk + 1; i < (b+1)*blk; i++ {
			d := float64(buf[i] - buf[i-1])
			s += d * d
		}
		e[b] = s
		tot += s
	}
	mean := tot / float64(nb)
	if mean < 1e-12 {
		return nil
	}
	var res []int
	last := -1 << 30
	for b := 1; b < nb; b++ {
		var prev float64
		n := 0
		for k := b - 4; k < b; k++ {
			if k >= 0 {
				prev += e[k]
				n++
			}
		}
		prev /= float64(n)
		if e[b] > 4*prev+0.2*mean && e[b] > 0.5*mean {
			// refine: first sample with a big step in this or the previous block
			var mx float64
			for i := (b-1)*blk + 1; i < (b+1)*blk; i++ {
				if d := math.Abs(float64(buf[i] - buf[i-1])); d > mx {
					mx = d
				}
			}
			o := b * blk
			for i := (b-1)*blk + 1; i < (b+1)*blk; i++ {
				if math.Abs(float64(buf[i]-buf[i-1])) > 0.2*mx {
					o = i - 16
					break
				}
			}
			if o < 0 {
				o = 0
			}
			if o-last >= 2205 {
				res = append(res, o)
				last = o
			}
		}
	}
	return res
}

// nearOnsets returns the last onset at or before pos (or none) and the first one after it, handling the loop wrap.
func nearOnsets(ons []int, L, pos int) (prev, next int, hp, hn bool) {
	best, bn := -1<<30, 1<<30
	for _, o := range ons {
		for _, oo := range [3]int{o - L, o, o + L} {
			if oo <= pos && oo > best {
				best = oo
			}
			if oo > pos && oo < bn {
				bn = oo
			}
		}
	}
	return best, bn, best > -1<<29, bn < 1<<29
}

var wsSeg [2*wsTol + wsN]float32
var wsTpl [wsN]float32

// freshAt is the window of a frame that starts off samples after a hop boundary: later frames start at k*hop-off.
func freshAt(p, off int) float32 {
	v := 1.0
	for k := 1; k*wsHs-off <= p; k++ {
		if q := p - (k*wsHs - off); q >= 0 && q < wsN {
			v -= float64(wsWin[q])
		}
	}
	if v < 0 {
		v = 0
	}
	if p < 48 {
		v *= float64(p) / 48
	}
	return float32(v)
}

func (w *wsolaState) frame(buf []float32, circ bool, ai int, forced bool, off int, ons []int) {
	c := ai
	L := len(buf) - 1
	if !w.fresh && !forced {
		minD, maxD := 0, 2*wsTol
		lo := ai - wsTol
		if len(ons) > 0 {
			// stay clear of hits: a frame may not start inside the previous hit's attack or reach the next hit early
			op, on, hp, hn := nearOnsets(ons, L, ai)
			if hp && op+64 > lo {
				minD = op + 64 - lo
			}
			if hn && on-64 < ai+wsTol {
				maxD = on - 64 - lo
			}
			if minD < 0 {
				minD = 0
			}
			if maxD > 2*wsTol {
				maxD = 2 * wsTol
			}
			if maxD < minD {
				maxD = minD
			}
		}
		grab(wsSeg[:], buf, circ, lo)
		grab(wsTpl[:], buf, circ, w.prevC+wsHs)
		best, bs := wsTol, -1e30
		if best < minD {
			best = minD
		}
		if best > maxD {
			best = maxD
		}
		for d := minD; d <= maxD; d++ {
			if !circ && lo+d < 0 {
				continue
			}
			var dot, en float64
			s := wsSeg[d : d+wsN]
			for n := 0; n < wsN; n += 2 {
				dot += float64(s[n] * wsTpl[n])
				en += float64(s[n] * s[n])
			}
			sc := dot / math.Sqrt(en+1e-9)
			if sc > bs {
				bs, best = sc, d
			}
		}
		c = lo + best
	}
	// where does the next hit start inside this frame? The frame fades out before it so no hit is heard twice.
	cut := wsN
	if len(ons) > 0 {
		_, on, _, hn := nearOnsets(ons, L, c+31)
		if hn && on-c < wsN {
			cut = on - c
		}
	}
	for i := 0; i < wsN; i++ {
		x := tapAt(buf, circ, c+i)
		win := wsWin[i]
		if w.fresh {
			win = wsFresh[i] // a new part starts: the downbeat keeps its attack (1 ms ramp against a click)
		} else if forced {
			win = freshAt(i, off) // a hit starts mid-hop: same idea, the next frames come off+... later
		}
		if i >= cut {
			win = 0
		} else if i >= cut-48 {
			win *= float32(cut-i) / 48
		}
		w.ola[off+i] += x * win
	}
	w.prevC = c
	w.fresh = false
}

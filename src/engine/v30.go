package engine

import (
	"math"
	"os"
	"sort"
	"strings"
)

// ---------- loudness matching for sampled instruments ----------

// levelSamples scales the samples of one instrument so its level matches the built-in sampled
// instruments (measured: looped sounds about 0.35 and plucked sounds about 0.22 RMS over the first 0.6 s).
// Shared buffers are scaled once. The peak is kept below 1.6 (the master soft-clips beyond that).
func levelSamples(list []Sample) float64 {
	if len(list) == 0 {
		return 1
	}
	n6 := int(0.6 * SR)
	sum, cnt := 0.0, 0
	loop := false
	peak := 0.0
	seen := map[*float32]bool{}
	var bufs [][]float32
	for _, s := range list {
		if len(s.Buf) == 0 || seen[&s.Buf[0]] {
			continue
		}
		seen[&s.Buf[0]] = true
		bufs = append(bufs, s.Buf)
		if s.HasLoop {
			loop = true
		}
		m := len(s.Buf)
		if m > n6 {
			m = n6
		}
		e := 0.0
		for _, v := range s.Buf[:m] {
			e += float64(v) * float64(v)
			if a := math.Abs(float64(v)); a > peak {
				peak = a
			}
		}
		sum += e / float64(m)
		cnt++
	}
	if cnt == 0 || sum <= 0 {
		return 1
	}
	rms := math.Sqrt(sum / float64(cnt))
	target := 0.22
	if loop {
		target = 0.35
	}
	g := target / rms
	if g > 8 {
		g = 8
	}
	if g < 0.1 {
		g = 0.1
	}
	if peak*g > 1.6 {
		g = 1.6 / peak
	}
	for _, b := range bufs {
		for i := range b {
			b[i] *= float32(g)
		}
	}
	return g
}

// ---------- SF2 drum / percussion presets as rhythm kits ----------

type sfDrumKey struct {
	Key  int
	Name string
	sid  int
}

type SFKit struct {
	ID   string
	Name string
	sf   *sf2File
	keys []sfDrumKey
	role map[string]int // D, T, t, k -> index into keys
	kit  int            // index into Kits
	n    int
}

var SFKits []*SFKit

var kitRoles = []string{"D", "T", "t", "k"}
var KitRoleNames = []string{"دم (الضربة التقيلة)", "تك", "تك خفيف", "كا"}

func (sf *sf2File) drumKeys(pi int) []sfDrumKey {
	var out []sfDrumKey
	seen := map[int]bool{}
	for _, pz := range sf.presets[pi].zones {
		ii, ok := genOf(pz, 41)
		if !ok || int(ii) >= len(sf.insts) {
			continue
		}
		var global sf2Zone
		for zi, iz := range sf.insts[ii] {
			sidv, has := genOf(iz, 53)
			if !has {
				if zi == 0 {
					global = iz
				}
				continue
			}
			kr, ok := genOf(iz, 43)
			if !ok {
				kr, ok = genOf(global, 43)
			}
			lo, hi := 0, 127
			if ok {
				lo, hi = int(uint16(kr)&0xff), int(uint16(kr)>>8)
			}
			vr, vok := genOf(iz, 44)
			if vok {
				if a, b := int(uint16(vr)&0xff), int(uint16(vr)>>8); 100 < a || 100 > b {
					continue
				}
			}
			if int(sidv) >= len(sf.hdrs) {
				continue
			}
			h := sf.hdrs[sidv]
			if h.typ&0x8000 != 0 || h.typ == 2 || h.end <= h.start || h.rate == 0 || int64(h.end)*2 > sf.smplLen {
				continue
			}
			if lo > hi {
				continue
			}
			if seen[lo] {
				continue
			}
			seen[lo] = true
			nm := h.name
			if hi > lo {
				nm += " (مفاتيح " + itoa(lo) + " إلى " + itoa(hi) + ")"
			}
			out = append(out, sfDrumKey{lo, nm, int(sidv)})
		}
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].Key < out[b].Key })
	return out
}

func (sf *sf2File) readOneShot(sid int) []float32 {
	h := sf.hdrs[sid]
	f, err := os.Open(sf.path)
	if err != nil {
		return nil
	}
	defer f.Close()
	n := int(h.end - h.start)
	if n > int(h.rate)*3 {
		n = int(h.rate) * 3
	}
	raw := make([]byte, n*2)
	if _, err := f.ReadAt(raw, sf.smplOff+int64(h.start)*2); err != nil && n > 0 {
		// short read at the very end of the file is fine
	}
	src := make([]float32, n)
	pk := 0.0
	for k := range src {
		src[k] = float32(int16(rd16(raw[2*k:]))) / 32768
		if a := math.Abs(float64(src[k])); a > pk {
			pk = a
		}
	}
	if pk < 1e-4 {
		return nil
	}
	ratio := SR / float64(h.rate)
	m := int(float64(n) * ratio)
	if m < 64 {
		return nil
	}
	buf := make([]float32, m)
	g := float32(0.9 / pk)
	for k := range buf {
		x := float64(k) / ratio
		i0 := int(x)
		fr := float32(x - float64(i0))
		a := src[i0]
		b := a
		if i0+1 < n {
			b = src[i0+1]
		}
		buf[k] = (a + (b-a)*fr) * g
	}
	fo := int(0.03 * SR)
	if len(buf) > fo {
		for k := 0; k < fo; k++ {
			buf[len(buf)-1-k] *= float32(k) / float32(fo)
		}
	}
	return buf
}

func guessRoles(keys []sfDrumKey) map[string]int {
	has := func(n string, subs ...string) bool {
		n = strings.ToLower(n)
		for _, s := range subs {
			if strings.Contains(n, s) {
				return true
			}
		}
		return false
	}
	pick := func(skip map[int]bool, subs ...string) int {
		for i, k := range keys {
			if !skip[i] && has(k.Name, subs...) {
				return i
			}
		}
		return -1
	}
	used := map[int]bool{}
	r := map[string]int{}
	set := func(role string, subs ...string) {
		i := pick(used, subs...)
		if i < 0 {
			i = -1
		}
		r[role] = i
		if i >= 0 {
			used[i] = true
		}
	}
	set("D", "doum", "dum", "dom", "bass", "kick", "low")
	set("T", "tak", "tek", "tik", "high", "slap")
	set("t", "tak", "tek", "tik", "rim", "ghost", "soft")
	set("k", "ka", "sak", "rim", "side", "tamb", "click")
	// anything still unset takes the next unused key in order
	next := 0
	for _, role := range kitRoles {
		if r[role] >= 0 {
			continue
		}
		for next < len(keys) && used[next] {
			next++
		}
		if next < len(keys) {
			r[role] = next
			used[next] = true
		} else {
			r[role] = 0
		}
	}
	return r
}

func (k *SFKit) percName(role string) string { return "sf2k:" + k.ID + ":" + role }

func (k *SFKit) apply(role string) {
	i := k.role[role]
	if i < 0 || i >= len(k.keys) {
		return
	}
	if b := k.sf.readOneShot(k.keys[i].sid); b != nil {
		Perc[k.percName(role)] = b
	}
}

func addSFKit(sf *sf2File, pi int, base string, saved map[string]int) *SFKit {
	keys := sf.drumKeys(pi)
	if len(keys) < 2 {
		return nil
	}
	k := &SFKit{ID: strings.ToLower(base) + ":" + itoa(pi), Name: "كيت SF2 " + base + ": " + sf.presets[pi].name, sf: sf, keys: keys}
	k.role = guessRoles(keys)
	for role, key := range saved {
		for i, kk := range keys {
			if kk.Key == key {
				k.role[role] = i
			}
		}
	}
	for _, role := range kitRoles {
		k.apply(role)
	}
	part := func(role string, g float64) []KitPart { return []KitPart{{N: k.percName(role), G: g}} }
	Kits = append(Kits, Kit{ID: "sf2kit:" + k.ID, Name: k.Name, D: part("D", 1), T: part("T", 1), LowT: part("t", 0.5), K: part("k", 0.9)})
	k.kit = len(Kits) - 1
	k.n = len(SFKits)
	SFKits = append(SFKits, k)
	return k
}

// SFKitRoles returns the saved mapping (role -> MIDI key) of every SF2 kit, keyed by kit ID.
func SFKitRoles() map[string]map[string]int {
	m := map[string]map[string]int{}
	for _, k := range SFKits {
		r := map[string]int{}
		for role, i := range k.role {
			if i >= 0 && i < len(k.keys) {
				r[role] = k.keys[i].Key
			}
		}
		m[k.ID] = r
	}
	return m
}

var sfKitSaved = map[string]map[string]int{}

// SetSFKitSaved gives the loader the mapping to apply the next time kits are created.
func SetSFKitSaved(m map[string]map[string]int) {
	if m != nil {
		sfKitSaved = m
	}
}

// SFKitLabels lists the keys of kit n as "key N: sample name".
func SFKitLabels(n int) []string {
	var o []string
	for _, k := range SFKits[n].keys {
		o = append(o, "مفتاح "+itoa(k.Key)+": "+k.Name)
	}
	return o
}

// SFKitRoleIndex tells which key index a role uses.
func SFKitRoleIndex(n int, role string) int { return SFKits[n].role[role] }

// SetSFKitRole maps a role to a key of the kit. Call with the engine lock held.
func SetSFKitRole(n int, role string, keyIdx int) {
	k := SFKits[n]
	if keyIdx < 0 || keyIdx >= len(k.keys) {
		return
	}
	k.role[role] = keyIdx
	k.apply(role)
}

// SFKitIndex is the index in Kits of SF2 kit n.
func SFKitIndex(n int) int { return SFKits[n].kit }

// AuditionSFKey plays one key of kit n at once. Call with the engine lock held.
func (e *Engine) AuditionSFKey(n, keyIdx int) {
	k := SFKits[n]
	if keyIdx < 0 || keyIdx >= len(k.keys) {
		return
	}
	nm := "sf2audition"
	if b := k.sf.readOneShot(k.keys[keyIdx].sid); b != nil {
		Perc[nm] = b
		e.pcm(nm, e.now(), 1, 1, busDrum)
	}
}

// ---------- tail shaping (SF2 recordings often carry their own room) and loading ahead ----------

// SFTail is the decay time constant, in seconds, applied to non-looped SF2 samples after their first 0.35 s.
// 0 leaves the samples as recorded.
var SFTail = 1.6

func shapeTail(b []float32) {
	if SFTail <= 0 {
		return
	}
	t0 := int(0.35 * SR)
	for i := t0; i < len(b); i++ {
		b[i] *= float32(math.Exp(-float64(i-t0) / SR / SFTail))
	}
}

// CycleSFTail steps through tail settings and drops the decoded SF2 sounds so they rebuild with the new one.
func (e *Engine) CycleSFTail() string {
	opts := []float64{1.6, 0.8, 0.4, 0}
	names := []string{"عادي", "قصير", "قصير جدا", "زي ما هو مسجّل"}
	next := 0
	for i, o := range opts {
		if o == SFTail {
			next = (i + 1) % len(opts)
		}
	}
	SFTail = opts[next]
	bankMu.Lock()
	for k := range Bank {
		if strings.HasPrefix(k, "sf2:") {
			delete(Bank, k)
		}
	}
	bankMu.Unlock()
	e.watchInst = [4]int{-1, -1, -1, -1}
	return names[next]
}

// watchInstruments loads, ahead of the first note, the SF2 sounds of the chosen instruments.
func (e *Engine) watchInstruments() {
	st := &e.St
	cur := [4]int{st.Inst, st.BassInst, st.ChordInst, st.DroneInst}
	if cur == e.watchInst {
		return
	}
	e.watchInst = cur
	for k, i := range cur {
		if i < 0 || i >= len(Insts) {
			continue
		}
		if k == 3 && st.Drone == 0 {
			continue
		}
		key := Insts[i].Samp
		bankMu.RLock()
		_, lz := lazyBank[key]
		have := len(Bank[key]) > 0
		bankMu.RUnlock()
		if lz && !have {
			main := k == 0
			preloadKey(key, Insts[i].Name, func(n string) {
				if main {
					e.say("الصوت جاهز")
				}
			})
		}
	}
}

// stealVoice silences one voice when too many play at once (the oldest released one, else the oldest sound).
func (e *Engine) stealVoice() {
	for _, v := range e.voices {
		if !v.dead && (v.released || v.relAt >= 0) && !v.pcm {
			v.dead = true
			return
		}
	}
	for _, v := range e.voices {
		if !v.dead && !v.pcm {
			v.dead = true
			return
		}
	}
}

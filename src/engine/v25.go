package engine

import (
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// ---------- lazy sample bank (used for SF2 presets, decoded on first use) ----------

var bankMu sync.RWMutex
var lazyBank = map[string]func() []Sample{}
var lazyBusy = map[string]bool{}

func bankGet(name string) []Sample {
	bankMu.RLock()
	b := Bank[name]
	_, lz := lazyBank[name]
	bankMu.RUnlock()
	if len(b) > 0 || !lz {
		return b
	}
	return nil
}

func bankReady(name string) bool { return len(bankGet(name)) > 0 }

// PreloadInst starts decoding the instrument in the background if it is an SF2 preset.
// done is called (from the background goroutine) once it is ready.
func PreloadInst(idx int, done func(name string)) {
	if idx < 0 || idx >= len(Insts) {
		return
	}
	preloadKey(Insts[idx].Samp, Insts[idx].Name, done)
}

func preloadKey(key, name string, done func(name string)) {
	bankMu.Lock()
	fn, lz := lazyBank[key]
	if !lz || len(Bank[key]) > 0 || lazyBusy[key] {
		bankMu.Unlock()
		return
	}
	lazyBusy[key] = true
	bankMu.Unlock()
	go func() {
		s := fn()
		bankMu.Lock()
		Bank[key] = s
		delete(lazyBusy, key)
		bankMu.Unlock()
		if done != nil {
			done(name)
		}
	}()
}

// ---------- SF2 reader ----------

type sf2Hdr struct {
	name                     string
	start, end, sLoop, eLoop uint32
	rate                     uint32
	pitch                    byte
	corr                     int8
	typ                      uint16
}
type sf2Gen struct {
	op  uint16
	amt int16
}
type sf2Zone struct{ gens []sf2Gen }

type sf2Preset struct {
	name       string
	prog, bank int
	zones      []sf2Zone
}

type sf2File struct {
	path      string
	smplOff   int64
	smplLen   int64
	presets   []sf2Preset
	insts     [][]sf2Zone
	instNames []string
	hdrs      []sf2Hdr
}

func rd16(b []byte) uint16 { return binary.LittleEndian.Uint16(b) }
func rd32(b []byte) uint32 { return binary.LittleEndian.Uint32(b) }
func cstr(b []byte) string {
	for i, c := range b {
		if c == 0 {
			b = b[:i]
			break
		}
	}
	return strings.TrimSpace(string(b))
}

func parseSF2(path string) (*sf2File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var h [12]byte
	if _, err := io.ReadFull(f, h[:]); err != nil || string(h[0:4]) != "RIFF" || string(h[8:12]) != "sfbk" {
		return nil, errors.New("مش ملف SF2 صالح")
	}
	sf := &sf2File{path: path}
	chunks := map[string][]byte{}
	pos := int64(12)
	for {
		var ch [8]byte
		if _, err := f.ReadAt(ch[:], pos); err != nil {
			break
		}
		id := string(ch[0:4])
		sz := int64(rd32(ch[4:8]))
		if id == "LIST" {
			var t [4]byte
			f.ReadAt(t[:], pos+8)
			lt := string(t[:])
			// walk sub-chunks
			p := pos + 12
			end := pos + 8 + sz
			for p+8 <= end {
				var sc [8]byte
				if _, err := f.ReadAt(sc[:], p); err != nil {
					break
				}
				sid := string(sc[0:4])
				ssz := int64(rd32(sc[4:8]))
				if lt == "sdta" && sid == "smpl" {
					sf.smplOff = p + 8
					sf.smplLen = ssz
				} else if lt == "pdta" {
					if ssz > 200<<20 {
						return nil, errors.New("ملف SF2 تالف")
					}
					buf := make([]byte, ssz)
					f.ReadAt(buf, p+8)
					chunks[sid] = buf
				}
				p += 8 + ssz + ssz&1
			}
		}
		pos += 8 + sz + sz&1
	}
	if sf.smplLen == 0 || chunks["phdr"] == nil || chunks["shdr"] == nil {
		return nil, errors.New("ملف SF2 ناقص (مفيش عينات أو بريسيتات)")
	}
	readGens := func(b []byte) []sf2Gen {
		var g []sf2Gen
		for i := 0; i+4 <= len(b); i += 4 {
			g = append(g, sf2Gen{rd16(b[i:]), int16(rd16(b[i+2:]))})
		}
		return g
	}
	bagIdx := func(b []byte) []int {
		var r []int
		for i := 0; i+4 <= len(b); i += 4 {
			r = append(r, int(rd16(b[i:])))
		}
		return r
	}
	pgen, igen := readGens(chunks["pgen"]), readGens(chunks["igen"])
	pbag, ibag := bagIdx(chunks["pbag"]), bagIdx(chunks["ibag"])
	zones := func(bags []int, gens []sf2Gen, first, last int) []sf2Zone {
		var z []sf2Zone
		for b := first; b < last && b+1 < len(bags); b++ {
			a, e := bags[b], bags[b+1]
			if a > len(gens) {
				a = len(gens)
			}
			if e > len(gens) {
				e = len(gens)
			}
			if a > e {
				continue
			}
			z = append(z, sf2Zone{gens[a:e]})
		}
		return z
	}
	ib := chunks["inst"]
	for i := 0; i+44 <= len(ib); i += 22 {
		sf.instNames = append(sf.instNames, cstr(ib[i:i+20]))
		sf.insts = append(sf.insts, zones(ibag, igen, int(rd16(ib[i+20:])), int(rd16(ib[i+22+20:]))))
	}
	ph := chunks["phdr"]
	for i := 0; i+76 <= len(ph); i += 38 {
		p := sf2Preset{name: cstr(ph[i : i+20]), prog: int(rd16(ph[i+20:])), bank: int(rd16(ph[i+22:]))}
		p.zones = zones(pbag, pgen, int(rd16(ph[i+24:])), int(rd16(ph[i+38+24:])))
		sf.presets = append(sf.presets, p)
	}
	sh := chunks["shdr"]
	for i := 0; i+46 <= len(sh); i += 46 {
		sf.hdrs = append(sf.hdrs, sf2Hdr{cstr(sh[i : i+20]), rd32(sh[i+20:]), rd32(sh[i+24:]), rd32(sh[i+28:]), rd32(sh[i+32:]), rd32(sh[i+36:]), sh[i+40], int8(sh[i+41]), rd16(sh[i+44:])})
	}
	return sf, nil
}

func genOf(z sf2Zone, op uint16) (int16, bool) {
	for _, g := range z.gens {
		if g.op == op {
			return g.amt, true
		}
	}
	return 0, false
}

// build decodes the samples of one preset (one velocity layer, around velocity 100).
func (sf *sf2File) build(pi int) []Sample {
	p := sf.presets[pi]
	f, err := os.Open(sf.path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []Sample
	cache := map[int]*Sample{}
	for _, pz := range p.zones {
		ii, ok := genOf(pz, 41)
		if !ok || int(ii) >= len(sf.insts) {
			continue
		}
		pcoarse, _ := genOf(pz, 51)
		pfine, _ := genOf(pz, 52)
		var global sf2Zone
		bestVel := map[string]int{}
		for zi, iz := range sf.insts[ii] {
			if _, has := genOf(iz, 53); !has {
				if zi == 0 {
					global = iz
				}
				continue
			}
			g := func(op uint16) (int16, bool) {
				if v, ok := genOf(iz, op); ok {
					return v, true
				}
				return genOf(global, op)
			}
			k := krKey(g)
			d := velDist(g)
			if b, ok := bestVel[k]; !ok || d < b {
				bestVel[k] = d
			}
		}
		for zi, iz := range sf.insts[ii] {
			if _, has := genOf(iz, 53); !has {
				if zi == 0 {
					global = iz
				}
				continue
			}
			get := func(op uint16) (int16, bool) {
				if v, ok := genOf(iz, op); ok {
					return v, true
				}
				return genOf(global, op)
			}
			if vd := velDist(get); vd > bestVel[krKey(get)] {
				continue
			}
			sid, _ := get(53)
			if int(sid) >= len(sf.hdrs) {
				continue
			}
			h := sf.hdrs[sid]
			if h.typ&0x8000 != 0 || h.typ == 2 { // ROM, or right half of a stereo pair
				continue
			}
			if h.end <= h.start || h.rate == 0 || int64(h.end)*2 > sf.smplLen {
				continue
			}
			sm := cache[int(sid)]
			if sm == nil {
				n := int(h.end - h.start)
				mode, _ := get(54)
				ls := int64(h.sLoop) - int64(h.start)
				le := int64(h.eLoop) - int64(h.start)
				if o, ok := get(2); ok {
					ls += int64(o)
				}
				if o, ok := get(3); ok {
					le += int64(o)
				}
				looped := mode&1 == 1 && le > ls+16 && le <= int64(n)
				maxN := int(h.rate) * 5
				if looped {
					// a looped note never plays past the loop end, so keep only up to it
					maxN = int(le) + 2
					if maxN > int(h.rate)*30 {
						looped = false
						maxN = int(h.rate) * 5
					}
				}
				if n > maxN {
					n = maxN
				}
				raw := make([]byte, n*2)
				if _, err := f.ReadAt(raw, sf.smplOff+int64(h.start)*2); err != nil && err != io.EOF {
					continue
				}
				src := make([]float32, n)
				for k := range src {
					src[k] = float32(int16(rd16(raw[2*k:]))) / 32768
				}
				ratio := SR / float64(h.rate)
				m := int(float64(n) * ratio)
				if m < 64 {
					continue
				}
				buf := make([]float32, m)
				for k := range buf {
					x := float64(k) / ratio
					i0 := int(x)
					fr := float32(x - float64(i0))
					a := src[i0]
					b := a
					if i0+1 < n {
						b = src[i0+1]
					}
					buf[k] = a + (b-a)*fr
				}
				s := &Sample{Buf: buf}
				if looped && le <= int64(n) {
					s.HasLoop = true
					s.LoopS = float64(ls) * ratio
					s.LoopE = float64(le) * ratio
				}
				if !s.HasLoop {
					shapeTail(buf)
				}
				fo := int(0.03 * SR)
				if !s.HasLoop && len(buf) > fo {
					for k := 0; k < fo; k++ {
						buf[len(buf)-1-k] *= float32(k) / float32(fo)
					}
				}
				cache[int(sid)] = s
				sm = s
			}
			root := int(h.pitch)
			if v, ok := get(58); ok && v >= 0 && v <= 127 {
				root = int(v)
			}
			cents := float64(h.corr)
			for _, g := range []struct {
				op uint16
				m  float64
			}{{51, 100}, {52, 1}} {
				if v, ok := get(g.op); ok {
					cents += float64(v) * g.m
				}
			}
			cents += float64(pcoarse)*100 + float64(pfine)
			// the root note, kept as a frequency; tuning shifts where the sample really sits
			cp := *sm
			cp.Root = 440 * math.Pow(2, (float64(root)-69)/12-cents/1200)
			out = append(out, cp)
		}
	}
	// stable order, drop exact duplicates of a root
	sort.SliceStable(out, func(a, b int) bool { return out[a].Root < out[b].Root })
	levelSamples(out)
	return out
}

// LoadSoundFonts lists the presets of every .sf2 in dir as instruments ("SF2 name: preset").
// Samples are decoded the first time a preset is chosen. Safe to call once.
var sfOnce sync.Once

// SFSummary is a short Arabic status of the last scan, for the user to hear.
var SFSummary string

func safeParse(path string) (sf *sf2File, err error) {
	defer func() {
		if r := recover(); r != nil {
			sf, err = nil, errors.New("الملف شكله غير متوقع وفشلت قراءته")
		}
	}()
	return parseSF2(path)
}

func LoadSoundFonts(dir string) ([]string, string) {
	var names []string
	var lg strings.Builder
	sfOnce.Do(func() {
		fs, _ := filepath.Glob(filepath.Join(dir, "*.sf2"))
		f2, _ := filepath.Glob(filepath.Join(dir, "*.SF2"))
		seen := map[string]bool{}
		var all []string
		for _, f := range append(fs, f2...) {
			if !seen[strings.ToLower(f)] {
				seen[strings.ToLower(f)] = true
				all = append(all, f)
			}
		}
		sort.Strings(all)
		if len(all) == 0 {
			lg.WriteString("مفيش ملفات SF2 في " + dir + "\n")
			SFSummary = "مفيش ملفات SF2 في مجلد SoundFonts."
			return
		}
		okFiles, badFiles, empty, totalN, totalK := 0, 0, 0, 0, 0
		firstBad := ""
		for _, path := range all {
			base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
			sf, err := safeParse(path)
			if err != nil {
				lg.WriteString(filepath.Base(path) + ": " + err.Error() + "\n")
				badFiles++
				if firstBad == "" {
					firstBad = filepath.Base(path) + ": " + err.Error()
				}
				continue
			}
			okFiles++
			n, nk := 0, 0
			for pi, p := range sf.presets {
				if p.bank >= 128 && p.name != "EOP" && len(p.zones) > 0 {
					if k := addSFKit(sf, pi, base, sfKitSaved[strings.ToLower(base)+":"+itoa(pi)]); k != nil {
						nk++
					}
					continue
				}
				if p.name == "EOP" || p.bank >= 128 || len(p.zones) == 0 {
					continue
				}
				pi := pi
				key := "sf2:" + strings.ToLower(base) + ":" + itoa(p.bank) + ":" + itoa(p.prog) + ":" + itoa(pi)
				lazyBank[key] = func() []Sample { return sf.build(pi) }
				nm := p.name
				if nm == "" {
					nm = "preset " + itoa(p.prog)
				}
				Insts = append(Insts, Inst{ID: key, Name: "SF2 " + base + ": " + nm, Samp: key, SGain: 1.0, SAtt: 0.004, Rel: 0.15})
				names = append(names, nm)
				n++
			}
			totalN += n
			totalK += nk
			if n == 0 && nk == 0 {
				empty++
				lg.WriteString(filepath.Base(path) + ": الملف اتقرا بس مفيهوش بريسيتات تتعزف\n")
			}
			lg.WriteString(filepath.Base(path) + ": " + itoa(n) + " صوت (بيتحمّل الصوت لما تختاره، ممكن ياخد ثواني)، و" + itoa(nk) + " كيت إيقاع\n")
		}
		SFSummary = itoa(len(all)) + " ملف SF2: اتقرا " + itoa(okFiles) + "، فيهم " + itoa(totalN) + " آلة و" + itoa(totalK) + " كيت إيقاع."
		if badFiles > 0 {
			SFSummary += " فشل " + itoa(badFiles) + " ملف. أولهم " + firstBad + "."
		}
		if empty > 0 {
			SFSummary += " " + itoa(empty) + " ملف مفيهوش آلات."
		}
	})
	return names, lg.String()
}

func (e *Engine) lazyKick(key string) {
	bankMu.RLock()
	_, lz := lazyBank[key]
	busy := lazyBusy[key]
	bankMu.RUnlock()
	if !lz || busy {
		return
	}
	name := key
	for i := range Insts {
		if Insts[i].Samp == key {
			name = Insts[i].Name
		}
	}
	e.say("بحمّل الصوت، لحظة")
	preloadKey(key, name, func(n string) { e.say("الصوت جاهز") })
}

// krKey names a zone's key range, so velocity layers of the same keys can be compared.
func krKey(get func(uint16) (int16, bool)) string {
	if v, ok := get(43); ok {
		return itoa(int(uint16(v)&0xff)) + "-" + itoa(int(uint16(v)>>8))
	}
	return "all"
}

// velDist is 0 when the zone's velocity range holds 100, else how far it is from 100.
func velDist(get func(uint16) (int16, bool)) int {
	v, ok := get(44)
	if !ok {
		return 0
	}
	lo, hi := int(uint16(v)&0xff), int(uint16(v)>>8)
	switch {
	case 100 < lo:
		return lo - 100
	case 100 > hi:
		return 100 - hi
	}
	return 0
}

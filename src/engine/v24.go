package engine

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// ---------- WAV sound library (Documents\Organa\Sounds) ----------

var noteTok = regexp.MustCompile(`(?i)(?:^|[_\-\s.])([A-G])([#b]?)(-?\d)(?:$|[_\-\s.])`)
var midiTok = regexp.MustCompile(`(?i)(?:^|[_\-\s.])midi(\d{1,3})(?:$|[_\-\s.])`)

var soundsOnce sync.Once

// DecodeWAV reads PCM 8/16/24/32 or float32 WAV (any channel count, any rate) and returns mono samples at SR.
func DecodeWAV(b []byte) ([]float32, error) {
	if len(b) < 44 || string(b[:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil, errStr("مش ملف WAV")
	}
	p := 12
	var tag, ch, bits int
	var rate int
	var data []byte
	for p+8 <= len(b) {
		id := string(b[p : p+4])
		ln := int(binary.LittleEndian.Uint32(b[p+4 : p+8]))
		p += 8
		if ln < 0 || p+ln > len(b) {
			ln = len(b) - p
		}
		switch id {
		case "fmt ":
			if ln >= 16 {
				tag = int(binary.LittleEndian.Uint16(b[p:]))
				ch = int(binary.LittleEndian.Uint16(b[p+2:]))
				rate = int(binary.LittleEndian.Uint32(b[p+4:]))
				bits = int(binary.LittleEndian.Uint16(b[p+14:]))
				if tag == 0xFFFE && ln >= 26 {
					tag = int(binary.LittleEndian.Uint16(b[p+24:]))
				}
			}
		case "data":
			data = b[p : p+ln]
		}
		p += ln + ln&1
	}
	if ch < 1 || rate < 8000 || len(data) == 0 {
		return nil, errStr("ملف WAV ناقص")
	}
	bps := bits / 8
	if bps < 1 || bps > 4 || !(tag == 1 || (tag == 3 && bits == 32)) {
		return nil, errStr("صيغة WAV مش مدعومة (المدعوم PCM وfloat32)")
	}
	n := len(data) / (bps * ch)
	mono := make([]float32, n)
	for i := 0; i < n; i++ {
		var acc float64
		for c := 0; c < ch; c++ {
			o := (i*ch + c) * bps
			var v float64
			switch {
			case tag == 3:
				v = float64(math.Float32frombits(binary.LittleEndian.Uint32(data[o:])))
			case bps == 1:
				v = (float64(data[o]) - 128) / 128
			case bps == 2:
				v = float64(int16(binary.LittleEndian.Uint16(data[o:]))) / 32768
			case bps == 3:
				x := int32(uint32(data[o])<<8|uint32(data[o+1])<<16|uint32(data[o+2])<<24) >> 8
				v = float64(x) / 8388608
			default:
				v = float64(int32(binary.LittleEndian.Uint32(data[o:]))) / 2147483648
			}
			acc += v
		}
		mono[i] = float32(acc / float64(ch))
	}
	if rate != int(SR) {
		m := int(float64(n) * SR / float64(rate))
		out := make([]float32, m)
		for i := range out {
			x := float64(i) * float64(rate) / SR
			j := int(x)
			f := float32(x - float64(j))
			if j+1 >= n {
				out[i] = mono[n-1]
			} else {
				out[i] = mono[j]*(1-f) + mono[j+1]*f
			}
		}
		mono = out
	}
	return mono, nil
}

type errStr string

func (e errStr) Error() string { return string(e) }

// detectRoot estimates the pitch (Hz) of a sample by autocorrelation. conf is 0..1.
func detectRoot(s []float32) (float64, float64) {
	start := int(0.06 * SR)
	if start+4096 > len(s) {
		start = len(s) / 4
	}
	w := 4096
	if start+w > len(s) {
		w = len(s) - start
	}
	if w < 1500 {
		return 261.63, 0
	}
	x := s[start : start+w]
	var e0 float64
	for _, v := range x {
		e0 += float64(v) * float64(v)
	}
	if e0 < 1e-6 {
		return 261.63, 0
	}
	sr := SR
	minLag, maxLag := int(sr/1000), int(sr/60)
	if maxLag > w/2 {
		maxLag = w / 2
	}
	best, bl := 0.0, 0
	prev, prev2 := 0.0, 0.0
	for lag := minLag; lag <= maxLag; lag++ {
		var c, e1 float64
		for i := 0; i+lag < w; i++ {
			c += float64(x[i]) * float64(x[i+lag])
			e1 += float64(x[i+lag]) * float64(x[i+lag])
		}
		r := c / math.Sqrt(e0*e1+1e-12)
		// first strong local maximum wins (avoids octave-down errors)
		if lag > minLag+1 && prev > prev2 && prev >= r && prev > 0.6 && best == 0 {
			best, bl = prev, lag-1
			break
		}
		prev2, prev = prev, r
	}
	if bl == 0 {
		return 261.63, 0
	}
	return SR / float64(bl), best
}

var noteSemis = map[string]int{"C": 0, "D": 2, "E": 4, "F": 5, "G": 7, "A": 9, "B": 11}

// LoadSoundFolder loads every .wav in dir as a sampled instrument and appends them to Insts.
// Files named like oud_C3.wav, oud_G3.wav (a note name or midi60 in the name) become one multi-sampled instrument.
// It returns the instrument names and a log for the user. Safe to call once; later calls do nothing.
func LoadSoundFolder(dir string) ([]string, string) {
	var names []string
	var lg strings.Builder
	soundsOnce.Do(func() {
		fs, _ := filepath.Glob(filepath.Join(dir, "*.wav"))
		more, _ := filepath.Glob(filepath.Join(dir, "*.WAV"))
		seen := map[string]bool{}
		var all []string
		for _, f := range append(fs, more...) {
			if !seen[strings.ToLower(f)] {
				seen[strings.ToLower(f)] = true
				all = append(all, f)
			}
		}
		sort.Strings(all)
		if len(all) == 0 {
			lg.WriteString("مفيش ملفات WAV في " + dir + "\n")
			return
		}
		groups := map[string][]Sample{}
		var order []string
		for _, f := range all {
			b, err := os.ReadFile(f)
			if err != nil {
				lg.WriteString(filepath.Base(f) + ": ما قدرتش أقراه\n")
				continue
			}
			if len(b) > 60<<20 {
				lg.WriteString(filepath.Base(f) + ": كبير أوي (أكتر من 60 ميجا)، اتخطى\n")
				continue
			}
			s, err := DecodeWAV(b)
			if err != nil {
				lg.WriteString(filepath.Base(f) + ": " + err.Error() + "\n")
				continue
			}
			base := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
			root, how := 0.0, ""
			if m := midiTok.FindStringSubmatchIndex(base); m != nil {
				n, _ := strconv.Atoi(base[m[2]:m[3]])
				root = 440 * math.Pow(2, float64(n-69)/12)
				how = "من الاسم (midi" + itoa(n) + ")"
				base = strings.Trim(base[:m[0]]+base[m[1]-0:], "_- .")
			} else if m := noteTok.FindStringSubmatchIndex(base); m != nil {
				nm := strings.ToUpper(base[m[2]:m[3]])
				sem := noteSemis[nm]
				switch strings.ToLower(base[m[4]:m[5]]) {
				case "#":
					sem++
				case "b":
					sem--
				}
				oc, _ := strconv.Atoi(base[m[6]:m[7]])
				n := 12*(oc+1) + sem
				root = 440 * math.Pow(2, float64(n-69)/12)
				how = "من الاسم (" + base[m[2]:m[7]] + ")"
				base = strings.Trim(base[:m[0]]+base[m[7]:], "_- .")
			}
			// trim leading silence, cap length, normalize, fade
			i0 := 0
			for i0 < len(s) && math.Abs(float64(s[i0])) < 0.003 {
				i0++
			}
			s = s[i0:]
			if len(s) > int(10*SR) {
				s = s[:int(10*SR)]
			}
			if len(s) < 800 {
				lg.WriteString(filepath.Base(f) + ": قصير أوي، اتخطى\n")
				continue
			}
			pk := 0.0
			for _, v := range s {
				if a := math.Abs(float64(v)); a > pk {
					pk = a
				}
			}
			if pk < 1e-4 {
				lg.WriteString(filepath.Base(f) + ": صامت، اتخطى\n")
				continue
			}
			g := float32(0.9 / pk)
			for k := range s {
				s[k] *= g
			}
			fo := int(0.02 * SR)
			for k := 0; k < fo; k++ {
				s[len(s)-1-k] *= float32(k) / float32(fo)
			}
			if root == 0 {
				r, conf := detectRoot(s)
				root = r
				how = "اتحدد تلقائي " + itoa(int(r+.5)) + " هرتز (ثقة " + itoa(int(conf*100)) + "٪)"
				if conf < 0.6 {
					how += "، ضعيفة: سمّي الملف باسم النغمة مثل oud_C3.wav"
				}
			}
			if base == "" {
				base = strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
			}
			key := "file:" + strings.ToLower(base)
			if _, ok := groups[key]; !ok {
				order = append(order, key)
				names = append(names, base)
			}
			groups[key] = append(groups[key], Sample{Root: root, Buf: s})
			lg.WriteString(filepath.Base(f) + ": " + ftoa1(float64(len(s))/SR) + " ث، النغمة " + how + " -> " + base + "\n")
		}
		for i, key := range order {
			levelSamples(groups[key])
			Bank[key] = groups[key]
			Insts = append(Insts, Inst{ID: key, Name: "ملف: " + names[i], Samp: key, SGain: 1.0, SAtt: 0.003, Rel: 0.25})
		}
	})
	return names, lg.String()
}

func ftoa1(f float64) string {
	i := int(f*10 + .5)
	return itoa(i/10) + "." + itoa(i%10)
}

// ---------- MIDI controller / pedal mapping ----------

// MidiActions are the things a pedal or a controller button can do.
var MidiActions = []struct{ ID, Name string }{
	{"partA", "الجزء أ"}, {"partB", "الجزء ب"}, {"partC", "الجزء ج"}, {"partD", "الجزء د"},
	{"partNext", "الجزء اللي بعده"}, {"partPrev", "الجزء اللي قبله"},
	{"fill", "فيل إن"}, {"ending", "ختام"}, {"startstop", "تشغيل أو إيقاف المرافقة"},
	{"memNext", "الذاكرة اللي بعدها"}, {"memPrev", "الذاكرة اللي قبلها"},
	{"pad1", "جملة 1 (تقسيمة هابطة)"}, {"pad2", "جملة 2 (تقسيمة صاعدة)"}, {"pad3", "جملة 3 (قفلة)"}, {"pad4", "جملة 4 (هزّة)"},
	{"pad5", "جملة 5 (سؤال وجواب)"}, {"pad6", "جملة 6 (جري سريع)"}, {"pad7", "جملة 7 (ضربات)"}, {"pad8", "جملة 8 (ختام)"}, {"padStop", "إيقاف الجملة"},
}

// SetMidiMap replaces the controller map. Keys are "cc<number>" or "pc<number>", values are MidiActions ids.
func (e *Engine) SetMidiMap(m map[string]string) {
	e.mu.Lock()
	e.midiMap = map[string]string{}
	for k, v := range m {
		e.midiMap[k] = v
	}
	e.mu.Unlock()
}

func (e *Engine) MidiMapCopy() map[string]string {
	e.mu.Lock()
	defer e.mu.Unlock()
	o := map[string]string{}
	for k, v := range e.midiMap {
		o[k] = v
	}
	return o
}

// MidiLearn makes the next controller button press (CC value 64 or more, or a program change) call fn
// with its key instead of acting. fn nil cancels learning.
func (e *Engine) MidiLearn(fn func(key string)) {
	e.mu.Lock()
	e.midiLearnFn = fn
	e.mu.Unlock()
}

// midiMapped handles a controller press. Lock held. Returns true if it was used.
func (e *Engine) midiMapped(key string) bool {
	if fn := e.midiLearnFn; fn != nil {
		e.midiLearnFn = nil
		go fn(key)
		return true
	}
	act, ok := e.midiMap[key]
	if !ok {
		return false
	}
	switch act {
	case "partA", "partB", "partC", "partD":
		e.SetVariation(string(act[4] - 'A' + 'A'))
	case "partNext":
		e.StepVariation(1)
	case "partPrev":
		e.StepVariation(-1)
	case "fill":
		e.RequestFill()
	case "ending":
		e.RequestEnding()
	case "startstop":
		e.ToggleArranger(false)
	case "pad1", "pad2", "pad3", "pad4", "pad5", "pad6", "pad7", "pad8":
		e.PadPlay(int(act[3] - '1'))
	case "padStop":
		e.PadStop()
	case "memNext":
		if e.OnMemStep != nil {
			go e.OnMemStep(1)
		}
	case "memPrev":
		if e.OnMemStep != nil {
			go e.OnMemStep(-1)
		}
	}
	return true
}

// ---------- chorus ----------

type chorusFx struct {
	buf [4096]float32
	w   int
	ph  float64
}

func (c *chorusFx) process(x float64) (float64, float64) {
	c.buf[c.w] = float32(x)
	c.ph += 2 * math.Pi * 0.35 / SR
	rd := func(d float64) float64 {
		p := float64(c.w) - d
		if p < 0 {
			p += 4096
		}
		i := int(p)
		f := p - float64(i)
		a := float64(c.buf[i&4095])
		b := float64(c.buf[(i+1)&4095])
		return a*(1-f) + b*f
	}
	l := rd((0.018 + 0.004*math.Sin(c.ph)) * SR)
	r := rd((0.022 + 0.004*math.Sin(c.ph+2.1)) * SR)
	c.w = (c.w + 1) & 4095
	return l, r
}

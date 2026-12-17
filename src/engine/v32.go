package engine

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// ---------- WAV loop rhythms (Documents\Organa\Loops) ----------
// One rhythm per name. Parts come from the file name: Name_A.wav, Name_B, Name_C, Name_D, Name_intro, Name_fill, Name_end.
// A file with no part suffix is part A. Tokens: 95bpm, 2bars, 3beats (beats per bar, default 4).
// Every part must be a whole number of bars: the program switches parts at the end of the loop.

type loopSet struct {
	parts map[string][]float32
	bpm   float64
	pbpm  map[string]float64
	guess bool
	key   string
	beats int
	bars  map[string]int
	style bool
	nbars map[string]int
	introSel int
	nIntro, nFill, nEnd int
	fillSel int
	endSel  int
}

var LoopSets = map[string]*loopSet{}

type loopState struct {
	part     string  // part playing now
	pos      float64 // position in source frames
	once     bool    // playing intro, fill or end (no wrap)
	pendEnd  bool
	pendFill bool
	pendVar  string
	fillPart string
	bar      int
	w        wsolaState
}

var (
	reBpm   = regexp.MustCompile(`(?i)(?:^|[_\-\s.])(\d{2,3}(?:\.\d)?)\s?bpm(?:$|[_\-\s.])`)
	reBars  = regexp.MustCompile(`(?i)(?:^|[_\-\s.])(\d{1,2})\s?bars?(?:$|[_\-\s.])`)
	reBeats = regexp.MustCompile(`(?i)(?:^|[_\-\s.])(\d{1,2})\s?beats?(?:$|[_\-\s.])`)
)

func isLoop(r *Rhythm) bool { return strings.HasPrefix(r.ID, "loop:") }

func loopPartOf(base string) (string, string) {
	i := strings.LastIndexAny(base, "_-")
	if i >= 0 {
		switch strings.ToLower(base[i+1:]) {
		case "a", "main":
			return strings.TrimRight(base[:i], "_- "), "A"
		case "b":
			return strings.TrimRight(base[:i], "_- "), "B"
		case "c":
			return strings.TrimRight(base[:i], "_- "), "C"
		case "d":
			return strings.TrimRight(base[:i], "_- "), "D"
		case "intro":
			return strings.TrimRight(base[:i], "_- "), "intro"
		case "fill", "fillin":
			return strings.TrimRight(base[:i], "_- "), "fill"
		case "end", "ending", "outro", "final":
			return strings.TrimRight(base[:i], "_- "), "end"
		}
	}
	return base, "A"
}

func stripTokens(s string) string {
	for _, re := range []*regexp.Regexp{reBpm, reBars, reBeats} {
		s = re.ReplaceAllString(s, "_")
	}
	return strings.Trim(s, "_- ")
}

var loopOnce sync.Once

// LoadLoopFolder turns the WAV files in dir into loop rhythms. Returns the rhythm names and a log.
func LoadLoopFolder(dir string) ([]string, string) {
	var names []string
	var lg strings.Builder
	loopOnce.Do(func() {
		all, _ := filepath.Glob(filepath.Join(dir, "*.wav"))
		more, _ := filepath.Glob(filepath.Join(dir, "*.WAV"))
		seen := map[string]bool{}
		var fs []string
		for _, f := range append(all, more...) {
			if !seen[strings.ToLower(f)] {
				seen[strings.ToLower(f)] = true
				fs = append(fs, f)
			}
		}
		sort.Strings(fs)
		if len(fs) == 0 {
			lg.WriteString("مفيش ملفات إيقاع WAV في " + dir + "\n")
			return
		}
		type tmp struct {
			ls    *loopSet
			order int
		}
		sets := map[string]*tmp{}
		var order []string
		for _, f := range fs {
			b, err := os.ReadFile(f)
			if err != nil {
				lg.WriteString(filepath.Base(f) + ": ما قدرتش أقراه\n")
				continue
			}
			if len(b) > 80<<20 {
				lg.WriteString(filepath.Base(f) + ": كبير أوي (أكتر من 80 ميجا)، اتخطى\n")
				continue
			}
			buf, err := DecodeWAV(b)
			if err != nil || len(buf) < int(SR)/10 {
				msg := "قصير جدا"
				if err != nil {
					msg = err.Error()
				}
				lg.WriteString(filepath.Base(f) + ": " + msg + "\n")
				continue
			}
			base := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
			name, part := loopPartOf(base)
			bpm, bars, beats := 0.0, 0, 0
			if m := reBpm.FindStringSubmatch(base); m != nil {
				bpm, _ = strconv.ParseFloat(m[1], 64)
			}
			if m := reBars.FindStringSubmatch(base); m != nil {
				bars, _ = strconv.Atoi(m[1])
			}
			if m := reBeats.FindStringSubmatch(base); m != nil {
				beats, _ = strconv.Atoi(m[1])
			}
			nm := stripTokens(name)
			if nm == "" {
				nm = base
			}
			key := strings.ToLower(nm)
			t := sets[key]
			if t == nil {
				t = &tmp{ls: &loopSet{parts: map[string][]float32{}, bars: map[string]int{}, pbpm: map[string]float64{}, beats: 4, key: key}}
				t.ls.parts["name"] = nil
				sets[key] = t
				order = append(order, key)
				names = append(names, nm)
				t.ls.parts = map[string][]float32{}
				LoopSets["loop:"+key] = t.ls
				lgName[key] = nm
			}
			ls := t.ls
			if part == "A" || part == "B" || part == "C" || part == "D" {
				buf = seamless(buf, 661)
			}
			ls.parts[part] = buf
			if beats > 0 {
				ls.beats = beats
			}
			if bpm > 0 {
				ls.bpm = bpm
				ls.pbpm[part] = bpm
			}
			ls.bars[part] = bars
		}
		for _, key := range order {
			ls := LoopSets["loop:"+key]
			base := ls.parts["A"]
			if base == nil {
				for _, p := range []string{"B", "C", "D"} {
					if ls.parts[p] != nil {
						ls.parts["A"] = ls.parts[p]
						base = ls.parts["A"]
						break
					}
				}
			}
			if base == nil {
				lg.WriteString(lgName[key] + ": مفيش جزء رئيسي، اتخطى\n")
				delete(LoopSets, "loop:"+key)
				continue
			}
			// level: every loop set is brought to the same loudness as the built-in rhythms on the drum bus
			{
				var sum float64
				for _, v := range base {
					sum += float64(v) * float64(v)
				}
				if r := math.Sqrt(sum / float64(len(base))); r > 1e-4 {
					f := float32(math.Min(0.25/r, 12))
					for _, p := range ls.parts {
						for i := range p {
							p[i] *= f
						}
					}
				}
			}
			if ls.bpm == 0 {
				// estimate: the bar count that puts the tempo nearest 100 within 60..180
				dur := float64(len(base)) / float64(SR)
				best, bb := 0.0, 0
				for _, nb := range []int{1, 2, 4, 8, 16} {
					if ls.bars["A"] > 0 && nb != ls.bars["A"] {
						continue
					}
					v := float64(nb*ls.beats) * 60 / dur
					if v >= 60 && v <= 180 && (best == 0 || math.Abs(v-100) < math.Abs(best-100)) {
						best, bb = v, nb
					}
				}
				if best == 0 {
					best = 100
				}
				_ = bb
				ls.bpm, ls.guess = math.Round(best), true
			}
			meter := itoa(ls.beats) + "/4"
			if ls.beats == 6 {
				meter = "6/8"
			}
			for _, p := range []string{"A", "B", "C", "D", "intro", "fill", "end"} {
				if ls.parts[p] != nil && ls.pbpm[p] == 0 {
					ls.pbpm[p] = ls.bpm
				}
			}
			if v := ls.pbpm["A"]; v > 0 {
				ls.bpm = v
			}
			r := Rhythm{ID: "loop:" + key, Name: loopDisplayName(key, lgName[key], ls.bpm), Meter: meter, Spb: 4, Bpm: int(math.Round(ls.bpm)), Family: "loop", User: true, Beats: ls.beats, Bars: 1}
			Rhythms = append(Rhythms, r)
			var ps []string
			for _, p := range []string{"A", "B", "C", "D", "intro", "fill", "end"} {
				if ls.parts[p] != nil {
					ps = append(ps, p)
				}
			}
			note := ""
			if ls.guess {
				note = " (السرعة تقدير، اكتب 95bpm في اسم الملف لضبطها)"
			}
			lg.WriteString(fmt.Sprintf("%s: %s، %d نبضة%s\n", lgName[key], strings.Join(ps, " "), int(ls.bpm), note))
		}
	})
	return names, lg.String()
}

var lgName = map[string]string{}

func (ls *loopSet) has(p string) bool { return ls.parts[p] != nil }

func (e *Engine) loopSetNow() *loopSet {
	r := e.Rhythm()
	if !isLoop(r) {
		return nil
	}
	return LoopSets[r.ID]
}

// LoopStart is called when the arranger starts on a loop rhythm.
func (e *Engine) loopStart() {
	ls := e.loopSetNow()
	if ls == nil {
		return
	}
	lp := &e.lp
	*lp = loopState{part: "A", pos: 0}
	lp.w.reset()
	if v := e.St.Variation; ls.has(v) {
		lp.part = v
	}
	if e.St.Intro && ls.nIntro > 0 {
		lp.part, lp.once = secName("intro", ls.introSel+1), true
	} else if e.St.Intro && ls.has("intro") {
		lp.part, lp.once = "intro", true
	}
}

func (e *Engine) loopSetVar(v string) bool {
	ls := e.loopSetNow()
	if ls == nil {
		return false
	}
	if !ls.has(v) {
		e.say("الجزء ده مش موجود في اللوب ده.")
		return true
	}
	if e.St.RhythmOn {
		e.lp.pendVar = v
		if ls.style {
			m := e.varLabel(v) + " في البار الجاية"
			if e.St.AutoFill && ls.nFill > 0 && !e.lp.once {
				e.lp.pendFill, e.lp.fillPart = true, secName("fill", fillFor(ls, v))
				m += " بعد فيل"
			}
			e.say(m + ".")
		} else {
			e.say(VarNames[v] + " في نهاية الدورة.")
		}
	} else {
		e.St.Variation = v
		e.say(e.varLabel(v) + ".")
	}
	return true
}

// loopMix adds m frames of the playing loop into the layer bus. Lock held.
func (e *Engine) loopMix(m int) {
	if !e.St.RhythmOn {
		return
	}
	ls := e.loopSetNow()
	if ls == nil {
		return
	}
	lp := &e.lp
	buf := ls.parts[lp.part]
	if buf == nil {
		lp.part, lp.once = "A", false
		buf = ls.parts["A"]
	}
	pb := ls.pbpm[lp.part]
	if pb <= 0 {
		pb = ls.bpm
	}
	rate := float64(e.St.Bpm) / pb
	if math.Abs(float64(e.St.Bpm)-pb) <= 0.5 {
		rate = 1
	}
	if rate < 0.25 {
		rate = 0.25
	}
	if rate > 4 {
		rate = 4
	}
	stretch := Stretch && rate != 1
	bus := e.bb[busDrum][:m]
	g := float32(LoopGain)
	for i := 0; i < m; i++ {
		// style sets switch on bar lines inside a long part (variation, fill and ending requests)
		if ls.style && !lp.once {
			if bf := ls.barLen(lp.part, buf); bf > 0 {
				bi := int(lp.pos / bf)
				if bi != lp.bar {
					lp.bar = bi
					if bi < ls.nbars[lp.part] {
						var nx string
						switch {
						case lp.pendEnd:
							nx = ls.endPart()
							lp.pendEnd = false
							if !ls.has(nx) {
								e.St.RhythmOn = false
								return
							}
							ls.goPart(lp, nx, true, lp.pos-float64(bi)*bf)
						case lp.pendFill && lp.fillPart != "" && ls.has(lp.fillPart):
							lp.pendFill = false
							ls.goPart(lp, lp.fillPart, true, lp.pos-float64(bi)*bf)
						case lp.pendVar != "" && !lp.pendFill:
							e.St.Variation = lp.pendVar
							ls.goPart(lp, lp.pendVar, false, lp.pos-float64(bi)*bf)
							lp.pendVar = ""
						}
						buf = ls.parts[lp.part]
					}
				}
			}
		}
		if int(lp.pos) >= len(buf)-1 {
			// end of the part: decide what comes next (always on a bar line)
			next := lp.part
			switch {
			case lp.part == "end" || strings.HasPrefix(lp.part, "end") && lp.once:
				e.St.RhythmOn = false
				return
			case lp.pendEnd && ls.has(ls.endPart()):
				next, lp.once = ls.endPart(), true
				lp.pendEnd = false
			case lp.pendEnd:
				e.St.RhythmOn = false
				lp.pendEnd = false
				return
			case lp.pendFill && ls.has(lp.fillPartOr()):
				next, lp.once = lp.fillPartOr(), true
				lp.pendFill = false
			default:
				lp.pendFill = false
				if lp.once {
					lp.once = false
					next = e.St.Variation
					if !ls.has(next) {
						next = "A"
					}
				}
				if lp.pendVar != "" {
					next, e.St.Variation, lp.pendVar = lp.pendVar, lp.pendVar, ""
				}
			}
			lp.part = next
			lp.pos -= float64(len(buf) - 1)
			lp.w.prevC -= len(buf) - 1
			if lp.pos < 0 {
				lp.pos = 0
			}
			lp.bar = 0
			buf = ls.parts[lp.part]
			if buf == nil {
				lp.part = "A"
				buf = ls.parts["A"]
			}
		}
		if stretch {
			if lp.w.part != lp.part {
				lp.w.reset()
				lp.w.part = lp.part
			}
			lp.w.rate = rate
			bus[i] += g * lp.w.next(buf, !lp.once, lp.pos)
		} else {
			lp.w.reset()
			k := int(lp.pos)
			fr := float32(lp.pos - float64(k))
			bus[i] += g * (buf[k]*(1-fr) + buf[k+1]*fr)
		}
		lp.pos += rate
	}
}

// seamless crossfades the last xf frames of a looping part into its start, so the repeat has no click.
// The part gets xf frames shorter (about 15 ms), which keeps the loop on the bar grid to within 0.2%.
func seamless(b []float32, xf int) []float32 {
	if len(b) < xf*8 {
		return b
	}
	n := len(b) - xf
	o := make([]float32, n+1)
	copy(o, b[:n])
	for i := 0; i < xf; i++ {
		w := float32(i) / float32(xf)
		o[i] = b[i]*w + b[n+i]*(1-w)
	}
	o[n] = o[0]
	return o
}

// ---------- names and sources of loop rhythms ----------

var LoopNames = map[string]string{} // key -> the user's own name
var LoopInfo = map[string]string{}  // key -> where the parts came from (shown when the rhythm is chosen)
var reAutoKey = regexp.MustCompile(`^e(\d+)$`)

func loopDisplayName(key, raw string, bpm float64) string {
	if n := LoopNames[key]; n != "" {
		return n
	}
	if m := reAutoKey.FindStringSubmatch(key); m != nil {
		n, _ := strconv.Atoi(m[1])
		return "إيقاع " + itoa(n) + " (" + itoa(int(math.Round(bpm))) + ")"
	}
	if ls := LoopSets["loop:"+key]; ls != nil && ls.style {
		return "ستايل " + raw
	}
	return "لوب " + raw
}

// ParseKV reads "key = value" or "key|value" lines (# starts a comment).
func ParseKV(b string) map[string]string {
	m := map[string]string{}
	for _, l := range strings.Split(strings.ReplaceAll(b, "\r", ""), "\n") {
		l = strings.TrimSpace(strings.TrimPrefix(l, "\ufeff"))
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		i := strings.IndexAny(l, "=|")
		if i <= 0 {
			continue
		}
		k, v := strings.ToLower(strings.TrimSpace(l[:i])), strings.TrimSpace(l[i+1:])
		if v != "" {
			m[k] = v
		}
	}
	return m
}

// SetLoopName renames the loop rhythm at index i (names are remembered by the program in LoopNames).
func SetLoopName(i int, name string) (key string, ok bool) {
	if i < 0 || i >= len(Rhythms) || !isLoop(&Rhythms[i]) {
		return "", false
	}
	key = strings.TrimPrefix(Rhythms[i].ID, "loop:")
	name = strings.TrimSpace(name)
	if name == "" {
		delete(LoopNames, key)
	} else {
		LoopNames[key] = name
	}
	ls := LoopSets[Rhythms[i].ID]
	b := 0.0
	if ls != nil {
		b = ls.bpm
	}
	Rhythms[i].Name = loopDisplayName(key, lgName[key], b)
	return key, true
}

// ---------- hiding the traditional built-in rhythms (kept, only hidden from the lists) ----------

var HideRhy bool

// RhyKept: festival (mahraganat) and mawlid rhythms, loops and the user's own rhythms stay when the others are hidden.
func RhyKept(r *Rhythm) bool {
	return r.User || isLoop(r) || r.Family == "مهرجانات" || strings.Contains(r.Name, "مولد")
}

func RhyVisible(i int) bool {
	return (!HideRhy || RhyKept(&Rhythms[i])) && rhyGroupOf(i) == RhyGroup
}

func VisibleRhythms() []int {
	var v []int
	for i := range Rhythms {
		if RhyVisible(i) {
			v = append(v, i)
		}
	}
	return v
}

func StepRhy(cur, d int) int {
	v := VisibleRhythms()
	if len(v) == 0 {
		return cur
	}
	pos := -1
	for k, i := range v {
		if i == cur {
			pos = k
		}
	}
	if pos < 0 {
		if d > 0 {
			return v[0]
		}
		return v[len(v)-1]
	}
	return v[(pos+len(v)+d)%len(v)]
}

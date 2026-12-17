package engine

import "math"

type Maqam struct {
	ID, Name string
	IV       [7]int
}

var Maqams = []Maqam{
	{"rast", "راست", [7]int{4, 3, 3, 4, 4, 3, 3}},
	{"bayati", "بياتي", [7]int{3, 3, 4, 4, 2, 4, 4}},
	{"hijaz", "حجاز", [7]int{2, 6, 2, 4, 2, 4, 4}},
	{"saba", "صبا", [7]int{3, 3, 2, 6, 2, 4, 4}},
	{"nahawand", "نهاوند", [7]int{4, 2, 4, 4, 2, 6, 2}},
	{"sikah", "سيكاه", [7]int{3, 4, 4, 3, 3, 4, 3}},
	{"ajam", "عجم", [7]int{4, 4, 2, 4, 4, 4, 2}},
	{"kurd", "كرد", [7]int{2, 4, 4, 4, 2, 4, 4}},
	{"nawaathar", "نوا أثر", [7]int{4, 2, 6, 2, 2, 6, 2}},
	{"hijazkar", "حجاز كار", [7]int{2, 6, 2, 4, 2, 6, 2}},
	{"suznak", "سوزناك", [7]int{4, 3, 3, 4, 2, 6, 2}},
	{"nikriz", "نكريز", [7]int{4, 2, 6, 2, 4, 2, 4}},
	{"husayni", "حسيني", [7]int{3, 3, 4, 4, 3, 3, 4}},
	// v45: branch maqamat (draft tables, built from jins structure; need ear review)
	{"huzam", "هزام وراحة الأرواح", [7]int{3, 4, 2, 6, 2, 4, 3}},
	{"jiharkah", "جهاركاه", [7]int{4, 4, 2, 4, 4, 3, 3}},
	{"husayniush", "حسيني عشيران", [7]int{3, 3, 4, 3, 3, 4, 4}},
	{"bayatishuri", "بياتي شوري", [7]int{3, 3, 4, 2, 6, 2, 4}},
	{"shawqafza", "شوق أفزا", [7]int{4, 4, 2, 4, 2, 6, 2}},
	{"nahawandkurd", "نهاوند كرد", [7]int{4, 2, 4, 4, 2, 4, 4}},
	{"hijazrast", "حجاز راست", [7]int{2, 6, 2, 4, 3, 3, 4}},
	{"rastnahawand", "راست نهاوند", [7]int{4, 3, 3, 4, 4, 2, 4}},
	{"ajamnahawand", "عجم نهاوند", [7]int{4, 4, 2, 4, 4, 2, 4}},
}

var StepNames = []string{"دو", "دو نصف دييز", "ري بيمول", "ري نصف بيمول", "ري", "ري نصف دييز", "مي بيمول", "مي نصف بيمول", "مي", "فا نصف بيمول", "فا", "فا نصف دييز", "فا دييز", "صول نصف بيمول", "صول", "صول نصف دييز", "لا بيمول", "لا نصف بيمول", "لا", "لا نصف دييز", "سي بيمول", "سي نصف بيمول", "سي", "دو نصف بيمول"}

const C4 = 261.6256

func mod(a, n int) int { return ((a % n) + n) % n }
func floorDiv(a, n int) int {
	q := a / n
	if (a%n != 0) && ((a < 0) != (n < 0)) {
		q--
	}
	return q
}

func NameOfStep(s int) string  { return StepNames[mod(s, 24)] }
func FreqOfStep(s int) float64 { return C4 * math.Pow(2, float64(s)/24) }

func ScaleSteps(m, tonic int) []int {
	s := []int{tonic}
	t := tonic
	for _, i := range Maqams[m].IV {
		t += i
		s = append(s, t)
	}
	return s
}

func DegreeToStep(deg, m, root int) int {
	oct := floorDiv(deg, 7)
	idx := mod(deg, 7)
	c := 0
	for i := 0; i < idx; i++ {
		c += Maqams[m].IV[i]
	}
	return root + oct*24 + c
}

var rowHome = []string{"KeyA", "KeyS", "KeyD", "KeyF", "KeyG", "KeyH", "KeyJ", "KeyK", "KeyL", "Semicolon", "Quote"}
var rowUp = []string{"KeyQ", "KeyW", "KeyE", "KeyR", "KeyT", "KeyY", "KeyU", "KeyI", "KeyO", "KeyP", "BracketLeft", "BracketRight"}
var rowLow = []string{"KeyZ", "KeyX", "KeyC", "KeyV", "KeyB", "KeyN", "KeyM", "Comma", "Period", "Slash"}

var chrom = map[string]int{
	"KeyA": 0, "KeyW": 1, "KeyS": 2, "KeyE": 3, "KeyD": 4, "KeyF": 5, "KeyT": 6, "KeyG": 7, "KeyY": 8, "KeyH": 9, "KeyU": 10, "KeyJ": 11, "KeyK": 12, "KeyO": 13, "KeyL": 14, "KeyP": 15, "Semicolon": 16, "Quote": 17, "BracketLeft": 18, "BracketRight": 19,
	"KeyZ": -12, "KeyX": -10, "KeyC": -8, "KeyV": -7, "KeyB": -5, "KeyN": -3, "KeyM": -1, "Comma": 0, "Period": 2, "Slash": 4,
}

func idx(a []string, s string) int {
	for i, x := range a {
		if x == s {
			return i
		}
	}
	return -1
}

type KeyRes struct {
	Step   int
	Degree int // 0 = none
	Raw    int
	HasRaw bool
	Off    float64 // extra pitch offset in quarter-tone steps (MIDI pitch bend)
	Vel    float64 // 0 = default
}

func (st *State) ResolveKey(code string, shift bool) (KeyRes, bool) {
	root := st.Tonic + st.Octave*24
	var r KeyRes
	if st.Mode == "maqam" {
		d, ok := 0, false
		if i := idx(rowHome, code); i >= 0 {
			d, ok = i, true
		} else if i := idx(rowUp, code); i >= 0 {
			d, ok = 7+i, true
		} else if i := idx(rowLow, code); i >= 0 {
			d, ok = -7+i, true
		}
		if !ok {
			return r, false
		}
		r.Step = DegreeToStep(d, st.Maqam, root)
		r.Degree = mod(d, 7) + 1
		r.Raw = d
		r.HasRaw = true
	} else {
		v, ok := chrom[code]
		if !ok {
			return r, false
		}
		r.Step = root + v*2
	}
	r.Step += st.Trans * 2
	if shift {
		r.Step--
	}
	return r, true
}

var Presets = map[string][6]int{"full": {8, 8, 6, 4, 3, 2}, "flute": {3, 8, 4, 0, 0, 0}, "reed": {0, 8, 2, 5, 6, 5}}
var PresetOrder = []string{"full", "flute", "reed", "custom"}
var PresetNames = []string{"أرغن كامل", "فلوت ناعم", "قصبة (ريد)", "مخصص"}

var DrawbarNames = []string{"16 قدم (أوكتاف تحت)", "8 قدم (الأساسي)", "4 قدم (أوكتاف فوق)", "2 و 2 على 3 (الخامسة)", "2 قدم (أوكتافين فوق)", "1 قدم (3 أوكتافات فوق)"}
var DrawbarRatio = []float64{0.5, 1, 2, 3, 4, 8}

type Harm struct {
	Name  string
	Deg   []int
	Chrom []int
}

var HarmOrder = []string{"off", "octave", "fifth", "triad", "full"}
var Harms = map[string]Harm{
	"off":    {"بدون", nil, nil},
	"octave": {"أوكتاف تحت", []int{-7}, []int{-24}},
	"fifth":  {"خامسة تحت", []int{-3}, []int{-14}},
	"triad":  {"ثلاثي", []int{-2, -4}, []int{-14, -24}},
	"full":   {"ثلاثي مع باص", []int{-2, -4, -11}, []int{-14, -24, -36}},
}

var Prog = map[string][4]int{"rast": {1, 4, 5, 1}, "ajam": {1, 4, 5, 1}, "sikah": {1, 4, 5, 1}, "bayati": {1, 4, 1, 5}, "hijaz": {1, 4, 1, 5}, "saba": {1, 4, 1, 5}, "nahawand": {1, 4, 1, 5}, "kurd": {1, 4, 1, 5}, "nawaathar": {1, 4, 1, 5}, "hijazkar": {1, 4, 1, 5}, "suznak": {1, 4, 5, 1}, "nikriz": {1, 4, 1, 5}, "husayni": {1, 4, 1, 5},
	"huzam": {1, 4, 1, 5}, "jiharkah": {1, 4, 5, 1}, "husayniush": {1, 4, 1, 5}, "bayatishuri": {1, 4, 1, 5}, "shawqafza": {1, 4, 1, 5}, "nahawandkurd": {1, 4, 1, 5}, "hijazrast": {1, 4, 1, 5}, "rastnahawand": {1, 4, 5, 1}, "ajamnahawand": {1, 4, 5, 1}}
var Numerals = []string{"الأولى", "التانية", "التالتة", "الرابعة", "الخامسة", "السادسة", "السابعة"}
var Follow = []int{1, 5, 1, 4, 1, 4, 5}
var ChordOrder = []string{"follow", "manual", "prog"}
var ChordModes = map[string]string{"follow": "تتبع اللحن", "manual": "يدوي بالصف السفلي", "prog": "تتابع تلقائي"}
var ChordModeList = []string{"تتبع اللحن", "يدوي بالصف السفلي", "تتابع تلقائي"}
var ClapModes = []string{"على الدم والتك (أربع سقفات)", "أربع سقفات متساوية على النبضات", "على التك بس"}
var VarNames = map[string]string{"A": "الجزء الرئيسي أ", "B": "الجزء الرئيسي ب", "C": "الجزء الرئيسي ج", "D": "الجزء الرئيسي د"}

type LayerGroup struct {
	ID, Name string
	Layers   []string
}

var LayerNames = []string{"kick", "snare", "rim", "tom", "crash", "hat", "hato", "clap", "sag", "tamb", "daff"}
var LayerGroups = []LayerGroup{
	{"pKit", "الدرامز: كيك وسنير وكراش", []string{"kick", "snare", "rim", "tom", "crash"}},
	{"pHat", "هاي هات", []string{"hat", "hato"}},
	{"pClap", "سقفة", []string{"clap"}},
	{"pSag", "صاجات سكسكة", []string{"sag"}},
	{"pPerc2", "رق ودف", []string{"tamb", "daff"}},
}
var layerGroupOf = map[string]string{}

func init() {
	for _, g := range LayerGroups {
		for _, l := range g.Layers {
			layerGroupOf[l] = g.ID
		}
	}
}

var Vel = map[byte]float64{'X': 1, 'x': 0.72, 'o': 0.42}

func normStep(x, lo int) int {
	for x < lo {
		x += 24
	}
	for x >= lo+24 {
		x -= 24
	}
	return x
}

type Voicing struct {
	Notes                      [3]int
	Bass, Fifth, Oct, RootStep int
}

func ChordVoicing(m, deg, tonic int) Voicing {
	rs := DegreeToStep(deg-1, m, tonic)
	sh := normStep(rs, -24) - rs
	bsh := normStep(rs, -48) - rs
	var v Voicing
	for i, o := range []int{0, 2, 4} {
		v.Notes[i] = DegreeToStep(deg-1+o, m, tonic) + sh
	}
	v.Bass = rs + bsh
	v.Fifth = DegreeToStep(deg-1+4, m, tonic) + bsh
	v.Oct = rs + bsh + 24
	v.RootStep = rs
	return v
}

// State is every user setting (same names as the web app's st object).
type State struct {
	Maqam, Tonic, Octave            int
	Mode                            string
	Vol, Rev                        int
	Chorus                          int
	Drone, DroneInst                int
	Ann                             string // off, name, degree
	Vib                             bool
	Bars                            [6]int
	Preset                          string
	Inst, Kit                       int
	Harm                            string
	Rhy                             int
	Bpm                             int
	Rvol, Avol, Bvol, Lvol          int
	ChordDeg                        int
	RhythmOn                        bool
	Variation                       string
	AutoFill, Intro, Sync           bool
	ChordMode, ChordPat             string
	ClapMode                        int
	PKit, PHat, PClap, PSag, PPerc2 bool
	PDrums, PBass, PChord           bool
	BassInst, ChordInst             int
	Human, Port                     int
	MidiSnap, MidiQuant             bool
	MidiRange                       int
	MidiDev                         string
	Trans, MidiSplit                int
	KeyBU, KeyBD, KeyMD, KeySU     int // wheel keys: 0 default, 1 off, k = WheelCodes[k-2]
	PadCur                          bool // multi pad phrases use the current instrument instead of their own
	SplitMode, SplitInst, SplitOct  int // left hand: 0 chords, 1 instrument, 2 both; SplitInst 0 = auto (violin), k = Insts[k-1]
	MidiCtl, UserAcc                bool
	styleKey                        string
}

func NewState() State {
	return State{Mode: "maqam", Vol: 60, Rev: 3, Ann: "name", Bars: Presets["full"], Preset: "full", Harm: "off", Bpm: 100, Rvol: 70, Avol: 50, Bvol: 60, Lvol: 70,
		ChordDeg: 1, Variation: "A", AutoFill: true, Intro: true, ChordMode: "follow", ChordPat: "tak", ClapMode: 1,
		PKit: true, PHat: true, PClap: true, PSag: true, PPerc2: true, PDrums: true, PBass: true, PChord: true, BassInst: 1, ChordInst: 6, Human: 4, MidiQuant: true, MidiRange: 2}
}

func (st *State) GroupOn(id string) bool {
	switch id {
	case "pKit":
		return st.PKit
	case "pHat":
		return st.PHat
	case "pClap":
		return st.PClap
	case "pSag":
		return st.PSag
	case "pPerc2":
		return st.PPerc2
	}
	return false
}
func (st *State) GroupPtr(id string) *bool {
	switch id {
	case "pKit":
		return &st.PKit
	case "pHat":
		return &st.PHat
	case "pClap":
		return &st.PClap
	case "pSag":
		return &st.PSag
	}
	return &st.PPerc2
}

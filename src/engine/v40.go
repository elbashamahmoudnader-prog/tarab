package engine

import (
	"math"
	"strconv"
	"strings"
)

// Multi pad: short original phrases generated on the current maqam, tonic and tempo.
// Nothing here is taken from any song or recording. Phrases are written as
// degree sequences (0 = tonic, 7 = octave, negative = below). The quarter tones come
// from the maqam itself; "~n" adds n quarter-tone steps to a note.

const NPad = 8

type PadDef struct {
	Name string
	Kind string // "mel" or "perc"
	Inst string // preferred built-in instrument name (melodic pads)
	Seq  string // tokens: deg[~q]:beats[!]  r:beats  or strokes D T t k for perc
}

func rep(s string, n int) string { return strings.TrimSpace(strings.Repeat(s+" ", n)) }

var Pads = [NPad]PadDef{
	{"تقسيمة هابطة بالناي", "mel", "ناي", "7:1.5 6:.5 5:1 6:.5 5:.5 4~-1:.75 3:.25 4:.5 3:1.5 r:.25 2:.5 3:.5 2:.5 1:1 0:3"},
	{"تقسيمة صاعدة بالعود", "mel", "عود", "0:1.5 r:.25 1:.25 2:.5 1:.25 2:.25 3:1 2:.5 3:.5 4:.5 3:.25 4:.25 5:1.5 4:.5 3:.5 4:2"},
	{"قفلة هابطة بالقانون", "mel", "قانون", "4:.5 3:.5 2~-1:.5 3:.5 2:1 1:.5 2:.5 1:.5 0:.5 -1~1:.5 0:3"},
	{"هزّة وزخرفة على الدرجة الثالثة", "mel", "ناي", rep("2:.125 3:.125", 8) + " 2:.25 3:2.5"},
	{"سؤال وجواب", "mel", "عود", "0:.5 1:.5 2:.5 1:.5 2:1 r:.5 2:.5 3:.5 4:.5 3:.5 2:1 r:.5 4:.5 3:.5 2:.5 1:.5 0:2"},
	{"جري سريع صاعد", "mel", "قانون", "0:.25 1:.25 2:.25 3:.25 4:.25 5:.25 6:.25 7:1.5"},
	{"ضربات مقسوم وفيل سريع", "perc", "", "D:.5 T:.5 r:.5 T:.5 D:.5 r:.5 T:.5 r:.5 D:.5 T:.5 r:.5 T:.5 D:.25 k:.25 t:.25 k:.25 T:.25 k:.25 t:.25 k:.25 D:.25 k:.25 t:.25 k:.25 T:1"},
	{"ضربة ختام", "perc", "", "D:.5 T:.25 T:.25 D:.5 T:.5 D:.25 T:.25 D:.25 T:.25 D!:2"},
}

type padEv struct {
	step  int
	at    float64 // beats from start
	dur   float64
	vel   float64
	stk   byte
	rest  bool
	perc  bool
	accnt bool
}

func parsePad(def PadDef, root int) []padEv {
	var out []padEv
	at := 0.0
	for _, tok := range strings.Fields(def.Seq) {
		i := strings.LastIndexByte(tok, ':')
		if i < 0 {
			continue
		}
		head, ds := tok[:i], tok[i+1:]
		acc := strings.HasSuffix(ds, "!") || strings.HasSuffix(head, "!")
		ds = strings.TrimSuffix(ds, "!")
		head = strings.TrimSuffix(head, "!")
		dur, err := strconv.ParseFloat(ds, 64)
		if err != nil || dur <= 0 {
			continue
		}
		ev := padEv{at: at, dur: dur, vel: 0.8, accnt: acc}
		if acc {
			ev.vel = 1
		}
		switch {
		case head == "r":
			ev.rest = true
		case def.Kind == "perc":
			ev.perc = true
			ev.stk = head[0]
		default:
			q := 0
			if j := strings.IndexByte(head, '~'); j >= 0 {
				q, _ = strconv.Atoi(head[j+1:])
				head = head[:j]
			}
			d, err := strconv.Atoi(head)
			if err != nil {
				continue
			}
			ev.step = DegreeToStep(d, 0, 0) // placeholder, replaced by the caller (needs the maqam)
			ev.step = d*1000 + q            // packed: degree*1000 + quarter-tone adjust
		}
		out = append(out, ev)
		at += dur
	}
	return out
}

func (e *Engine) padInstIdx(def PadDef) int {
	if e.St.PadCur || def.Inst == "" {
		return e.St.Inst
	}
	for i := range Insts {
		if Insts[i].Name == def.Inst {
			return i
		}
	}
	return e.St.Inst
}

// PadStop cuts the phrase that is playing.
func (e *Engine) PadStop() {
	for _, v := range e.padV {
		if v.start > e.frame {
			v.dead = true
		} else {
			v.release(e.frame)
		}
	}
	e.padV = nil
}

// PadName is the short spoken name of a pad.
func PadName(i int) string {
	if i < 0 || i >= NPad {
		return ""
	}
	return Pads[i].Name
}

// PadPlay starts pad i (0-based) now. A pad that is already sounding is cut first.
func (e *Engine) PadPlay(i int) {
	if i < 0 || i >= NPad {
		return
	}
	e.PadStop()
	e.PadCur = i
	def := Pads[i]
	st := &e.St
	bpm := float64(st.Bpm)
	if bpm < 30 {
		bpm = 100
	}
	beat := 60 / bpm
	root := st.Tonic + st.Octave*24 + st.Trans*2
	t0 := e.now() + 0.03
	inst := e.padInstIdx(def)
	for _, ev := range parsePad(def, root) {
		if ev.rest {
			continue
		}
		t := t0 + ev.at*beat
		if ev.perc {
			e.drumHit(ev.stk, t, ev.accnt, 1, 0)
			continue
		}
		deg := int(math.Round(float64(ev.step) / 1000))
		q := ev.step - deg*1000
		step := DegreeToStep(deg, st.Maqam, root) + q
		f := FreqOfStep(step)
		v := e.makeVoice(inst, f, t, ev.vel*0.9, busMaster)
		if v == nil {
			continue
		}
		d := ev.dur * beat
		if d < 0.12 {
			d = 0.12
		}
		v.release(e.fr(t + d*0.95))
		e.padV = append(e.padV, v)
	}
	e.say("جملة " + itoa(i+1) + ": " + def.Name)
}

// PadStep moves the selected pad (and says its name).
func (e *Engine) PadStep(d int) {
	e.PadCur = ((e.PadCur+d)%NPad + NPad) % NPad
	e.say("جملة " + itoa(e.PadCur+1) + ": " + Pads[e.PadCur].Name)
}

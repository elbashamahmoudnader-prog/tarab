package engine

import (
	"embed"
	"encoding/json"
	"fmt"
)

//go:embed data/*.json data/samp/*.raw
var dataFS embed.FS

type OscSpec struct {
	T string  `json:"t"`
	R float64 `json:"r"`
	G float64 `json:"g"`
	D float64 `json:"d"`
}
type Formant struct{ F, Q, G float64 }
type Inst struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Kind     string    `json:"kind"`
	Samp     string    `json:"samp"`
	SGain    float64   `json:"sGain"`
	SAtt     float64   `json:"sAtt"`
	SCut     float64   `json:"sCut"`
	Rel      float64   `json:"rel"`
	Ens      bool      `json:"ens"`
	Osc      []OscSpec `json:"osc"`
	Formants []Formant `json:"formants"`
	Att      float64   `json:"att"`
	Dec      float64   `json:"dec"`
	Sus      float64   `json:"sus"`
	Cut0     float64   `json:"cut0"`
	Cut1     float64   `json:"cut1"`
	Fdec     float64   `json:"fdec"`
	Noise    float64   `json:"noise"`
	Vib      float64   `json:"vib"`
	Scoop    float64   `json:"scoop"`
	Peak     float64   `json:"peak"`
	KS       *struct {
		Gain float64 `json:"gain"`
	} `json:"ks"`
}
type KitPart struct {
	N string  `json:"n"`
	G float64 `json:"g"`
	R float64 `json:"r"`
}
type Kit struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	D    []KitPart `json:"D"`
	T    []KitPart `json:"T"`
	LowT []KitPart `json:"t"`
	K    []KitPart `json:"k"`
}
type BassEv struct {
	Step int    `json:"step"`
	K    string `json:"k"`
	Nx   bool   `json:"nx"`
}
type ChordEv struct {
	Step int    `json:"step"`
	T    string `json:"t"`
}
type Plan struct {
	Drum  string            `json:"drum"`
	Bass  []BassEv          `json:"bass"`
	Chord []ChordEv         `json:"chord"`
	Lay   map[string]string `json:"lay"`
	// Off: tiny timing offsets (thousandths of a step, -500..500) per line ("D" = drum line, or a layer name), only for recorded rhythms.
	Off map[string][]int `json:"off,omitempty"`
}
type Rhythm struct {
	ID        string               `json:"id"`
	Name      string               `json:"name"`
	Meter     string               `json:"meter"`
	Steps     string               `json:"steps"`
	B         string               `json:"b"`
	Spb       int                  `json:"spb"`
	Bpm       int                  `json:"bpm"`
	Family    string               `json:"family"`
	BassID    string               `json:"bassId"`
	ChordID   string               `json:"chordId"`
	Dg        float64              `json:"dg"`
	FillKind  string               `json:"fillKind"`
	Snd       map[string][]KitPart `json:"snd"`
	ClapModes bool                 `json:"clapModes"`
	Midi      string               `json:"midi"`
	Plans     map[string][]Plan    `json:"plans"`
	User      bool                 `json:"user"`
	Beats     int                  `json:"beats"`
	Bars      int                  `json:"bars"`
	// Full: the plan carries a fuller arrangement (soft pad, broken-chord anticipations) that also plays with the default tak chord pattern.
	Full bool `json:"full"`
}
type MidiSec struct {
	Bars int         `json:"bars"`
	H    [][]float64 `json:"h"`
	B    [][]float64 `json:"b"`
	C    [][]float64 `json:"c"`
	ix   *midiIx
}
type midiIx struct{ h, b, c [][][]float64 } // per 16th step: entries [frac, ...]
type MidiStyle struct {
	ID   string              `json:"id"`
	Name string              `json:"name"`
	Bpm  int                 `json:"bpm"`
	Info string              `json:"info"`
	Secs map[string]*MidiSec `json:"secs"`
}

var (
	Insts    []Inst
	Kits     []Kit
	Rhythms  []Rhythm
	Midis    = map[string]*MidiStyle{}
	LayerSnd map[string][]KitPart
)

type sampMeta struct {
	Bank map[string][]struct {
		File string    `json:"file"`
		Root float64   `json:"root"`
		Loop []float64 `json:"loop"`
	} `json:"bank"`
	Perc map[string]float64 `json:"perc"`
}

type Sample struct {
	Root         float64
	Buf          []float32
	HasLoop      bool
	LoopS, LoopE float64
}

var Bank = map[string][]Sample{}
var Perc = map[string][]float32{}

func readRaw(name string) []float32 {
	b, err := dataFS.ReadFile("data/samp/" + name + ".raw")
	if err != nil {
		return nil
	}
	out := make([]float32, len(b)/2)
	for i := range out {
		out[i] = float32(int16(uint16(b[2*i])|uint16(b[2*i+1])<<8)) / 32768
	}
	return out
}

func jl(name string, v interface{}) {
	b, err := dataFS.ReadFile("data/" + name)
	if err != nil {
		panic(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		panic(fmt.Sprintf("%s: %v", name, err))
	}
}

func init() {
	jl("insts.json", &Insts)
	jl("kits.json", &Kits)
	jl("rhythms.json", &Rhythms)
	jl("layersnd.json", &LayerSnd)
	var ms []*MidiStyle
	jl("midi.json", &ms)
	for _, m := range ms {
		Midis[m.ID] = m
	}
	var sm sampMeta
	jl("sampmeta.json", &sm)
	for k, list := range sm.Bank {
		for _, s := range list {
			b := readRaw(s.File)
			sp := Sample{Root: s.Root, Buf: b}
			if len(s.Loop) == 2 {
				sp.HasLoop = true
				sp.LoopS = s.Loop[0] * SR
				sp.LoopE = s.Loop[1] * SR
			}
			Bank[k] = append(Bank[k], sp)
		}
	}
	for n := range sm.Perc {
		Perc[n] = readRaw("p_" + n)
	}
	Perc["k808"] = makeK808()
}

func makeK808() []float32 {
	n := int(SR * 0.55)
	d := make([]float32, n)
	ph := 0.0
	seed := uint32(12345)
	for i := 0; i < n; i++ {
		tt := float64(i) / SR
		f := 46 + 110*expf(-tt/0.028)
		ph += 2 * 3.141592653589793 * f / SR
		seed = seed*1664525 + 1013904223
		nz := float64(seed)/4294967296*2 - 1
		v := sinf(ph) * expf(-tt/0.2)
		if i < 120 {
			v += 0.25 * (1 - float64(i)/120) * nz
		}
		e := 1.0
		if float64(i)/30 < 1 {
			e = float64(i) / 30
		}
		if i > n-400 {
			e *= float64(n-i) / 400
		}
		d[i] = float32(tanhf(1.8*v) * e)
	}
	return d
}

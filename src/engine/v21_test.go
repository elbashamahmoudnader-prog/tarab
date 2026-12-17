package engine

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

func TestImportAudioHealth(t *testing.T) {
	base := len(Rhythms)
	idx, _, err := ImportSTY(synthSTY(), "صحة")
	if err != nil {
		t.Fatal(err)
	}
	e := New()
	e.SetRhythm(idx)
	e.StartArranger(true, true)
	t0 := time.Now()
	var peak float64
	var over, n int
	var maxBlk time.Duration
	for e.now() < 16 {
		b := make([]float32, 2*128)
		s := time.Now()
		e.Render(b)
		if d := time.Since(s); d > maxBlk {
			maxBlk = d
		}
		for _, v := range b {
			a := math.Abs(float64(v))
			if a > peak {
				peak = a
			}
			if a > 0.9 {
				over++
			}
			n++
		}
	}
	fmt.Printf("render16s=%v maxblock=%v peak=%.3f over0.9=%.3f%%\n", time.Since(t0), maxBlk, peak, 100*float64(over)/float64(n))
	Rhythms = Rhythms[:base]
}

func denseRhythm() int {
	idx, _, _ := ImportSTY(synthSTY(), "كثيف")
	r := &Rhythms[idx]
	pl := r.Plans["A"][0]
	nn := len(pl.Drum)
	seed := 7
	for _, note := range []int{35, 36, 38, 40, 42, 44, 46, 41, 43, 45, 47, 49, 51, 54, 56, 69} {
		s := []byte(dots(nn))
		for c := 0; c < nn; c++ {
			seed = seed*1103515245 + 12345
			if (seed>>16)%3 != 0 || note == 42 {
				s[c] = rawVelCh(70 + (seed>>8)%58)
			}
		}
		pl.Lay["n"+itoa(note)] = string(s)
	}
	r.Plans["A"][0] = pl
	return idx
}

func TestDenseHealth(t *testing.T) {
	base := len(Rhythms)
	idx := denseRhythm()
	e := New()
	e.SetRhythm(idx)
	e.StartArranger(true, true)
	var peak float64
	var over, n, sat int
	var maxBlk time.Duration
	var hf, tot float64
	t0 := time.Now()
	for e.now() < 16 {
		b := make([]float32, 2*128)
		s := time.Now()
		e.Render(b)
		if d := time.Since(s); d > maxBlk {
			maxBlk = d
		}
		for _, v := range b {
			a := math.Abs(float64(v))
			if a > peak {
				peak = a
			}
			if a > 0.9 {
				over++
			}
			if a > 0.7 {
				sat++
			}
			n++
		}
		for i := 2; i < len(b); i += 2 {
			d := float64(b[i] - b[i-2])
			hf += d * d
			tot += float64(b[i]) * float64(b[i])
		}
	}
	fmt.Printf("HF/total=%.4f ", hf/tot)
	fmt.Printf("dense: render16s=%v maxblock=%v peak=%.3f >0.9=%.2f%% >0.7=%.2f%%\n", time.Since(t0), maxBlk, peak, 100*float64(over)/float64(n), 100*float64(sat)/float64(n))
	Rhythms = Rhythms[:base]
}

func synth4() []byte {
	var trk bytes.Buffer
	w := func(dt int, b ...byte) { trk.Write(vlq(dt)); trk.Write(b) }
	mk := func(dt int, s string) { w(dt, append([]byte{0xFF, 0x06, byte(len(s))}, []byte(s)...)...) }
	w(0, 0xFF, 0x58, 4, 4, 2, 24, 8)
	w(0, 0xFF, 0x51, 3, 0x07, 0xA1, 0x20)
	mk(0, "SFF1")
	for i, nm := range []string{"Main A", "Main B", "Main C", "Main D"} {
		note := []byte{36, 38, 42, 46}[i]
		mk(map[bool]int{true: 0, false: 0}[i == 0], nm)
		for b := 0; b < 4; b++ {
			w(0, 0x99, note, 100)
			w(480, 0x99, note, 0)
		}
		// filler to fill the bar: 4 beats * 480 = 1920 consumed already
	}
	mk(0, "Fill In AA")
	w(0, 0xFF, 0x2F, 0)
	var out bytes.Buffer
	out.WriteString("MThd")
	binary.Write(&out, binary.BigEndian, uint32(6))
	binary.Write(&out, binary.BigEndian, []uint16{0, 1, 480})
	out.WriteString("MTrk")
	binary.Write(&out, binary.BigEndian, uint32(trk.Len()))
	out.Write(trk.Bytes())
	return out.Bytes()
}

func TestFourSections(t *testing.T) {
	base := len(Rhythms)
	idx, rep, err := ImportSTY(synth4(), "أربعة")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println(rep)
	r := Rhythms[idx]
	for k, n := range map[string]string{"A": "n36", "B": "n38", "C": "n42", "D": "n46"} {
		p := r.Plans[k]
		if len(p) == 0 || strings.Trim(p[0].Lay[n], ".") == "" {
			t.Fatal("part missing", k)
		}
	}
	e := New()
	e.SetRhythm(idx)
	e.StartArranger(true, true)
	for _, v := range []string{"B", "C", "D", "A"} {
		e.SetVariation(v)
		rtime(e, e.now()+3.5)
		pl := e.sch.plan
		want := map[string]string{"A": "n36", "B": "n38", "C": "n42", "D": "n46"}[v]
		fmt.Println(v, e.St.Variation, e.sch.phase, e.St.AutoFill, strings.Trim(pl.Lay[want], "."), pl.Lay["n36"])
		if e.St.Variation != v || strings.Trim(pl.Lay[want], ".") == "" {
			t.Fatal("did not switch to", v)
		}
	}
	Rhythms = Rhythms[:base]
}

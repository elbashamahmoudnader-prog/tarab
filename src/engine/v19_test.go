package engine

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"testing"
)

func vlq(n int) []byte {
	b := []byte{byte(n & 0x7f)}
	n >>= 7
	for n > 0 {
		b = append([]byte{byte(n&0x7f) | 0x80}, b...)
		n >>= 7
	}
	return b
}

func synthSTY() []byte {
	type ev struct {
		tick int
		b    []byte
	}
	var evs []ev
	mark := func(t int, s string) {
		evs = append(evs, ev{t, append([]byte{0xFF, 0x06, byte(len(s))}, []byte(s)...)})
	}
	note := func(t, ch, n, v int) { evs = append(evs, ev{t, []byte{byte(0x90 | ch), byte(n), byte(v)}}) }
	evs = append(evs, ev{0, []byte{0xFF, 0x51, 3, 0x07, 0xA1, 0x20}})
	evs = append(evs, ev{0, []byte{0xFF, 0x58, 4, 4, 2, 24, 8}})
	mark(0, "SFF1")
	mark(0, "Main A")
	note(0, 9, 36, 110)
	note(480, 9, 48, 100)
	note(960, 9, 38, 100)
	note(1240, 9, 50, 90) // 40 ticks late of the 16th at 1200
	note(1440, 8, 42, 80)
	note(100, 10, 40, 90) // bass channel: ignored
	note(200, 9, 20, 90)  // unknown note
	mark(1920, "Main B")
	note(1920, 9, 36, 110)
	note(2880, 9, 38, 100)
	note(3840, 9, 50, 100)
	mark(5760, "Fill In AA")
	note(5760, 9, 38, 100)
	// sort by tick
	for i := range evs {
		for j := i + 1; j < len(evs); j++ {
			if evs[j].tick < evs[i].tick {
				evs[i], evs[j] = evs[j], evs[i]
			}
		}
	}
	var trk bytes.Buffer
	last := 0
	for _, e := range evs {
		trk.Write(vlq(e.tick - last))
		last = e.tick
		trk.Write(e.b)
	}
	trk.Write([]byte{0, 0xFF, 0x2F, 0})
	var out bytes.Buffer
	out.WriteString("MThd")
	binary.Write(&out, binary.BigEndian, uint32(6))
	binary.Write(&out, binary.BigEndian, []uint16{0, 1, 480})
	out.WriteString("MTrk")
	binary.Write(&out, binary.BigEndian, uint32(trk.Len()))
	out.Write(trk.Bytes())
	out.WriteString("CASM")
	binary.Write(&out, binary.BigEndian, uint32(4))
	out.Write([]byte{1, 2, 3, 4})
	return out.Bytes()
}

func TestSTY(t *testing.T) {
	base := len(Rhythms)
	idx, rep, err := ImportSTY(synthSTY(), "ستايل تجريبي")
	if err != nil {
		t.Fatal(err)
	}
	fmt.Println(rep)
	r := Rhythms[idx]
	if idx != base || r.Spb != 4 || r.Beats != 4 || r.Bars != 2 || r.Bpm != 120 {
		t.Fatal("shape", r.Spb, r.Beats, r.Bars, r.Bpm)
	}
	a := r.Plans["A"][0]
	// Main A is 1 bar tiled twice into the 2-bar loop
	nz := func(p Plan, k string, c int) bool { return len(p.Lay[k]) > c && p.Lay[k][c] != '.' }
	if !nz(a, "n48", 4) || !nz(a, "n36", 0) || !nz(a, "n38", 8) || !nz(a, "n42", 12) || !nz(a, "n20", 2) || !nz(a, "n36", 16) {
		t.Fatal("A plan", a.Lay)
	}
	if a.Lay["n50"][10] != rawVelCh(90) || a.Off["n50"][10] != 333 || !nz(a, "n50", 26) || a.Off["n50"][26] != 333 {
		t.Fatal("offset", a.Lay["n50"], a.Off)
	}
	if a.Lay["n36"][0] != rawVelCh(110) || a.Lay["n38"][8] != rawVelCh(100) {
		t.Fatal("velocity lost")
	}
	b := r.Plans["B"][0]
	if !nz(b, "n36", 0) || !nz(b, "n38", 8) || !nz(b, "n50", 16) {
		t.Fatal("B", b.Lay)
	}
	if !strings.Contains(rep, "خارج جدول") {
		t.Fatal("unmapped not reported", rep)
	}
	// every distinct note has a distinct voice
	seen := map[string]int{}
	for n := 24; n <= 90; n++ {
		bs, rt, _ := styVoice(n)
		k := fmt.Sprintf("%s/%.4f", bs, rt)
		if o, ok := seen[k]; ok {
			t.Fatal("same voice", n, o)
		}
		seen[k] = n
		if bs == "dum" || bs == "tak" || bs == "riq" || bs == "daff" || bs == "ka" {
			t.Fatal("oriental voice", n)
		}
		if _, ok := Perc[bs]; !ok && len(Perc) > 0 {
			t.Fatal("no sample", bs)
		}
	}
	if _, _, err := ImportSTY([]byte("junk"), "x"); err == nil {
		t.Fatal("junk accepted")
	}
	// plays without panic
	e := New()
	e.SetRhythm(idx)
	e.StartArranger(true, true)
	rtime(e, 8)
	// export wav
	w, err := RenderRhythmWAV(idx, 2)
	if err != nil || len(w) < 100000 || string(w[:4]) != "RIFF" {
		t.Fatal("wav", err, len(w))
	}
	fmt.Println("wav bytes", len(w))
	Rhythms = Rhythms[:base]
}

func TestExportImport(t *testing.T) {
	base := len(Rhythms)
	idx, _, _ := ImportSTY(synthSTY(), "للتصدير")
	js, err := ExportRhythmJSON(idx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ExportRhythmJSON(0); err == nil {
		t.Fatal("exported builtin")
	}
	names := ImportRhythms(js)
	if len(names) != 1 || names[0] != "للتصدير 2" {
		t.Fatal(names)
	}
	if Rhythms[idx+1].Plans["A"][0].Off["n50"][10] != 333 {
		t.Fatal("offsets lost")
	}
	if ImportRhythms([]byte("not json")) != nil {
		t.Fatal("bad import accepted")
	}
	Rhythms = Rhythms[:base]
}

func TestStepEditor(t *testing.T) {
	base := len(Rhythms)
	idx, _, _ := ImportSTY(synthSTY(), "تعديل")
	e := New()
	if e.SEStart(0, "A") == "" {
		t.Fatal("started builtin")
	}
	if m := e.SEStart(idx, "A"); m != "" {
		t.Fatal(m)
	}
	fmt.Println(e.SEMove(0))
	e.SEMove(10)
	fmt.Println(e.SEMove(0), "|", e.SENudge(-20), "|", e.SEHit("D", false))
	pl := &Rhythms[idx].Plans["A"][0]
	if pl.Drum[10] != 'D' {
		t.Fatal("hit", pl.Drum)
	}
	if e.SEHit("D", false); pl.Drum[10] != '.' {
		t.Fatal("toggle off")
	}
	e.SEJump(true)
	if e.SEHit("clap", true); pl.Lay["clap"][31] != 'X' {
		t.Fatal("clap")
	}
	fmt.Println(e.SEList())
	e.SEClear()
	if pl.Lay["clap"][31] != '.' {
		t.Fatal("clear")
	}
	e.SEPlay()
	rtime(e, 3)
	e.SEPlay()
	if e.SECancel(); Rhythms[idx].Plans["A"][0].Lay["n50"][10] != rawVelCh(90) {
		t.Fatal("cancel did not restore", Rhythms[idx].Plans["A"][0].Lay["n50"])
	}
	e.SEStart(idx, "A")
	e.SEMove(4)
	e.SEHit("T", false)
	e.SESave()
	if Rhythms[idx].Plans["A"][0].Drum[4] != 'T' || len(Rhythms[idx].Plans["A"][0].Bass) == 0 {
		t.Fatal("save")
	}
	Rhythms = Rhythms[:base]
}

func TestSTYDiagMultiBar(t *testing.T) {
	base := len(Rhythms)
	// Main A = 2 bars, Main B = 3 bars; drum notes on channel 12 (bank 127) and unknown high/low notes
	var trk bytes.Buffer
	w := func(dt int, b ...byte) { trk.Write(vlq(dt)); trk.Write(b) }
	mk := func(dt int, s string) { w(dt, append([]byte{0xFF, 0x06, byte(len(s))}, []byte(s)...)...) }
	w(0, 0xFF, 0x58, 4, 4, 2, 24, 8)
	w(0, 0xBB, 0, 127) // channel 12 -> drum kit
	mk(0, "Main A")
	w(0, 0x9B, 70, 100) // GM maracas? mapped sag
	w(0, 0x9B, 90, 100) // unknown high -> Tak
	w(960, 0x9B, 25, 100)
	w(960, 0x9B, 90, 100)
	mk(960, "Main B") // 1920 ticks = A is 1 bar? make A 2 bars: marker later
	trk.Reset()
	w(0, 0xFF, 0x58, 4, 4, 2, 24, 8)
	w(0, 0xBB, 0, 127)
	mk(0, "Main A")
	w(0, 0x9B, 90, 100)
	w(1920, 0x9B, 25, 100) // bar 2 of A
	w(1920, 0x9B, 90, 100)
	mk(0, "Main B") // tick 3840
	w(0, 0x9B, 90, 100)
	w(3840, 0x9B, 25, 100) // bar 3 of B (tick 7680)
	mk(1920, "End")
	w(0, 0xFF, 0x2F, 0)
	var out bytes.Buffer
	out.WriteString("MThd")
	binary.Write(&out, binary.BigEndian, uint32(6))
	binary.Write(&out, binary.BigEndian, []uint16{0, 1, 480})
	out.WriteString("MTrk")
	binary.Write(&out, binary.BigEndian, uint32(trk.Len()))
	out.Write(trk.Bytes())
	idx, rep, lg, err := ImportSTYDiag(out.Bytes(), "تعدد")
	if err != nil {
		t.Fatal(err, lg)
	}
	fmt.Println(rep)
	fmt.Println(lg)
	r := Rhythms[idx]
	if r.Bars != 5 && r.Bars != 3 {
		t.Fatal("bars", r.Bars)
	}
	for _, k := range []string{"قناة 12 [قناة درامز]", "90×3", "25×", "العلامات"} {
		if !strings.Contains(lg, k) {
			t.Fatal("log lacks", k)
		}
	}
	a := r.Plans["A"][0]
	if a.Lay["n90"][0] == '.' || a.Lay["n25"][16] == '.' || a.Lay["n90"][32] == '.' {
		t.Fatal(a.Lay["n90"], a.Lay["n25"])
	}
	Rhythms = Rhythms[:base]
}

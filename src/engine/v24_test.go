package engine

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func sineWAV(f float64, sec float64, rate int, ch int) []byte {
	n := int(sec * float64(rate))
	var d bytes.Buffer
	for i := 0; i < n; i++ {
		env := math.Exp(-float64(i) / float64(rate) * 2)
		v := int16(math.Sin(2*math.Pi*f*float64(i)/float64(rate)) * 20000 * env)
		for c := 0; c < ch; c++ {
			binary.Write(&d, binary.LittleEndian, v)
		}
	}
	var out bytes.Buffer
	out.WriteString("RIFF")
	binary.Write(&out, binary.LittleEndian, uint32(36+d.Len()))
	out.WriteString("WAVEfmt ")
	binary.Write(&out, binary.LittleEndian, uint32(16))
	binary.Write(&out, binary.LittleEndian, []uint16{1, uint16(ch)})
	binary.Write(&out, binary.LittleEndian, uint32(rate))
	binary.Write(&out, binary.LittleEndian, uint32(rate*ch*2))
	binary.Write(&out, binary.LittleEndian, []uint16{uint16(2 * ch), 16})
	out.WriteString("data")
	binary.Write(&out, binary.LittleEndian, uint32(d.Len()))
	out.Write(d.Bytes())
	return out.Bytes()
}

func TestSoundFolder(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "oud_A3.wav"), sineWAV(220, 1, 48000, 2), 0o644)
	os.WriteFile(filepath.Join(dir, "ney.wav"), sineWAV(440, 1, 44100, 1), 0o644)
	os.WriteFile(filepath.Join(dir, "bad.wav"), []byte("junk"), 0o644)
	n0 := len(Insts)
	names, lg := LoadSoundFolder(dir)
	t.Log(lg)
	if len(names) != 2 || len(Insts) != n0+2 {
		t.Fatal(names, len(Insts)-n0)
	}
	s := Bank["file:oud"]
	if len(s) != 1 || math.Abs(s[0].Root-220) > 0.5 {
		t.Fatal("named root", s[0].Root)
	}
	ney := Bank["file:ney"]
	if len(ney) != 1 || math.Abs(ney[0].Root-440)/440 > 0.03 {
		t.Fatal("detected root", ney[0].Root)
	}
	e := New()
	e.St.Inst = n0
	e.TestVoice(n0, 220, 0.05, 0.5)
	var pk float64
	for i := 0; i < 200; i++ {
		b := make([]float32, 256)
		e.Render(b)
		for _, v := range b {
			pk = math.Max(pk, math.Abs(float64(v)))
		}
	}
	if pk < 0.01 {
		t.Fatal("silent", pk)
	}
	Insts = Insts[:n0]
}

func TestMidiMap(t *testing.T) {
	e := New()
	e.SetRhythm(0)
	e.SetMidiMap(map[string]string{"cc66": "partC", "pc3": "partD", "cc67": "partPrev"})
	e.MidiEvent(0xB0, 66, 127)
	if e.St.Variation != "C" {
		t.Fatal("cc66", e.St.Variation)
	}
	e.MidiEvent(0xB0, 66, 127) // held: no repeat
	e.MidiEvent(0xC0, 3, 0)
	if e.St.Variation != "D" {
		t.Fatal("pc3", e.St.Variation)
	}
	got := make(chan string, 1)
	e.MidiLearn(func(k string) { got <- k })
	e.MidiEvent(0xB0, 64, 127)
	if k := <-got; k != "cc64" || e.St.Variation != "D" {
		t.Fatal("learn", k)
	}
	e.MidiEvent(0xB0, 66, 0)
	e.St.Chorus = 7
	b := make([]float32, 4096)
	e.Render(b)
}

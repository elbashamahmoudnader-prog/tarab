package engine

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func ck(id string, b []byte) []byte {
	var o bytes.Buffer
	o.WriteString(id)
	binary.Write(&o, binary.LittleEndian, uint32(len(b)))
	o.Write(b)
	if len(b)&1 == 1 {
		o.WriteByte(0)
	}
	return o.Bytes()
}
func lst(t string, parts ...[]byte) []byte {
	return ck("LIST", append([]byte(t), bytes.Join(parts, nil)...))
}
func nm(s string) []byte { b := make([]byte, 20); copy(b, s); return b }
func le16(v ...int) []byte {
	var o bytes.Buffer
	for _, x := range v {
		binary.Write(&o, binary.LittleEndian, uint16(x))
	}
	return o.Bytes()
}
func le32(v ...uint32) []byte {
	var o bytes.Buffer
	for _, x := range v {
		binary.Write(&o, binary.LittleEndian, x)
	}
	return o.Bytes()
}

func TestSF2(t *testing.T) {
	var smpl bytes.Buffer
	for i := 0; i < 22050; i++ {
		binary.Write(&smpl, binary.LittleEndian, int16(8000*math.Sin(2*math.Pi*440*float64(i)/22050)))
	}
	for i := 0; i < 46; i++ {
		binary.Write(&smpl, binary.LittleEndian, int16(0))
	}
	sdta := lst("sdta", ck("smpl", smpl.Bytes()))
	phdr := bytes.Join([][]byte{nm("Oud Test"), le16(24, 0, 0), le32(0, 0, 0), nm("EOP"), le16(0, 0, 1), le32(0, 0, 0)}, nil)
	pbag := bytes.Join([][]byte{le16(0, 0), le16(1, 0)}, nil)
	pgen := bytes.Join([][]byte{le16(41, 0), le16(0, 0)}, nil)
	inst := bytes.Join([][]byte{nm("OudI"), le16(0), nm("EOI"), le16(1)}, nil)
	ibag := bytes.Join([][]byte{le16(0, 0), le16(3, 0)}, nil)
	igen := bytes.Join([][]byte{le16(54, 1), le16(58, 69), le16(53, 0), le16(0, 0)}, nil)
	shdr := bytes.Join([][]byte{nm("s"), le32(0, 22050, 1000, 20000, 22050), {60, 0}, le16(0, 1), nm("EOS"), le32(0, 0, 0, 0, 0), {0, 0}, le16(0, 0)}, nil)
	pdta := lst("pdta", ck("phdr", phdr), ck("pbag", pbag), ck("pmod", make([]byte, 10)), ck("pgen", pgen), ck("inst", inst), ck("ibag", ibag), ck("imod", make([]byte, 10)), ck("igen", igen), ck("shdr", shdr))
	body := append([]byte("sfbk"), append(lst("INFO", ck("ifil", le16(2, 1))), append(sdta, pdta...)...)...)
	var f bytes.Buffer
	f.WriteString("RIFF")
	binary.Write(&f, binary.LittleEndian, uint32(len(body)))
	f.Write(body)
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "test.sf2"), f.Bytes(), 0o644)
	n0 := len(Insts)
	names, log := LoadSoundFonts(d)
	t.Log(log)
	if len(names) != 1 || names[0] != "Oud Test" || len(Insts) != n0+1 {
		t.Fatal(names, len(Insts)-n0)
	}
	key := Insts[len(Insts)-1].Samp
	if bankReady(key) {
		t.Fatal("should be lazy")
	}
	done := make(chan bool, 1)
	preloadKey(key, "x", func(string) { done <- true })
	<-done
	b := bankGet(key)
	if len(b) != 1 || !b[0].HasLoop || math.Abs(b[0].Root-440) > 1 || len(b[0].Buf) < 40000 {
		t.Fatalf("%+v %d", b[0].Root, len(b[0].Buf))
	}
	t.Log(b[0].Root, len(b[0].Buf), b[0].LoopS, b[0].LoopE)
}

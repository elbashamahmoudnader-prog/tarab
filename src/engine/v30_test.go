package engine

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func kr(lo, hi int) []byte { return le16(43, lo|hi<<8) }

func TestSF2Kit(t *testing.T) {
	var smpl bytes.Buffer
	for s := 0; s < 4; s++ {
		for i := 0; i < 4000; i++ {
			binary.Write(&smpl, binary.LittleEndian, int16(6000*math.Sin(2*math.Pi*float64(100+s*150)*float64(i)/22050)*math.Exp(-float64(i)/1500)))
		}
	}
	sdta := lst("sdta", ck("smpl", smpl.Bytes()))
	phdr := bytes.Join([][]byte{nm("Oriental Kit"), le16(0, 128, 0), le32(0, 0, 0), nm("EOP"), le16(0, 0, 1), le32(0, 0, 0)}, nil)
	pbag := bytes.Join([][]byte{le16(0, 0), le16(1, 0)}, nil)
	pgen := bytes.Join([][]byte{le16(41, 0), le16(0, 0)}, nil)
	inst := bytes.Join([][]byte{nm("KitI"), le16(0), nm("EOI"), le16(4)}, nil)
	ibag := bytes.Join([][]byte{le16(0, 0), le16(2, 0), le16(4, 0), le16(6, 0), le16(8, 0)}, nil)
	igen := bytes.Join([][]byte{kr(36, 36), le16(53, 0), kr(38, 38), le16(53, 1), kr(40, 40), le16(53, 2), kr(42, 42), le16(53, 3), le16(0, 0)}, nil)
	var sh [][]byte
	for i, n := range []string{"Doum", "Tak", "Ka soft", "Rim"} {
		sh = append(sh, nm(n), le32(uint32(i*4000), uint32(i*4000+4000), 0, 0, 22050), []byte{60, 0}, le16(0, 1))
	}
	sh = append(sh, nm("EOS"), le32(0, 0, 0, 0, 0), []byte{0, 0}, le16(0, 0))
	pdta := lst("pdta", ck("phdr", phdr), ck("pbag", pbag), ck("pmod", make([]byte, 10)), ck("pgen", pgen), ck("inst", inst), ck("ibag", ibag), ck("imod", make([]byte, 10)), ck("igen", igen), ck("shdr", bytes.Join(sh, nil)))
	body := append([]byte("sfbk"), append(lst("INFO", ck("ifil", le16(2, 1))), append(sdta, pdta...)...)...)
	var f bytes.Buffer
	f.WriteString("RIFF")
	binary.Write(&f, binary.LittleEndian, uint32(len(body)))
	f.Write(body)
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "kit.sf2"), f.Bytes(), 0o644)
	sfOnce = sync.Once{}
	nk := len(Kits)
	_, lg := LoadSoundFonts(d)
	t.Log(lg)
	if len(Kits) != nk+1 || len(SFKits) != 1 {
		t.Fatal(len(Kits)-nk, len(SFKits))
	}
	k := SFKits[0]
	t.Log(SFKitLabels(0), k.role)
	if k.role["D"] != 0 || k.role["T"] != 1 || k.role["t"] != 2 {
		t.Fatal(k.role)
	}
	kt := Kits[SFKitIndex(0)]
	if len(Perc[kt.D[0].N]) < 1000 || len(Perc[kt.T[0].N]) < 1000 {
		t.Fatal("perc not loaded")
	}
	SetSFKitRole(0, "k", 3)
	if SFKitRoleIndex(0, "k") != 3 {
		t.Fatal("remap")
	}
	e := New()
	e.St.Kit = SFKitIndex(0)
	e.Lock()
	e.AuditionSFKey(0, 1)
	e.Unlock()
	buf := make([]float32, 8192)
	e.Render(buf)
	if peakOf(buf) < 0.05 {
		t.Fatal("silent audition")
	}
}

func peakOf(b []float32) float64 {
	p := 0.0
	for _, v := range b {
		if a := math.Abs(float64(v)); a > p {
			p = a
		}
	}
	return p
}

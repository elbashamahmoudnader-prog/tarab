package engine

import (
	"os"
	"testing"
)

func TestRealSF2(t *testing.T) {
	p := os.Getenv("REALSF2")
	if p == "" {
		t.Skip()
	}
	sf, err := parseSF2(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Log(len(sf.presets), len(sf.insts), len(sf.hdrs))
	for i := 0; i < len(sf.presets) && i < 6; i++ {
		b := sf.build(i)
		t.Log(sf.presets[i].name, sf.presets[i].bank, sf.presets[i].prog, len(b))
		for j, s := range b {
			if j < 3 {
				t.Log("  root", s.Root, len(s.Buf), s.HasLoop)
			}
		}
	}
}

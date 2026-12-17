package engine

import (
	"sync"
	"os"
	"path/filepath"
	"testing"
)

func TestSFBadFiles(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "a.sf2"), []byte("RIFF\x04\x00\x00\x00sfbk"), 0o644)
	os.WriteFile(filepath.Join(d, "b.sf2"), []byte("junk"), 0o644)
	trunc := append([]byte("RIFF\xff\xff\xff\x7fsfbkLIST\xff\xff\xff\x7fpdta"), make([]byte, 50)...)
	os.WriteFile(filepath.Join(d, "c.sf2"), trunc, 0o644)
	sfOnce = sync.Once{}
	_, lg := LoadSoundFonts(d)
	t.Log(lg, SFSummary)
	if SFSummary == "" {
		t.Fatal("no summary")
	}
}

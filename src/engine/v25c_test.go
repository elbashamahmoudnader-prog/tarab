package engine

import (
	"sync"
	"testing"
)

func TestBundled(t *testing.T) {
	soundsOnce = sync.Once{}
	n, lg := LoadSoundFolder("../freesounds")
	t.Log(lg)
	if len(n) != 9 {
		t.Fatal(len(n))
	}
}

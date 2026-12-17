package engine

import (
	"strings"
	"testing"
)

func TestNowText(t *testing.T) {
	e := New()
	e.Lock()
	s := e.NowText()
	e.Unlock()
	if !strings.Contains(s, "الإيقاع") || !strings.Contains(s, "الجزء أ") || !strings.Contains(s, "المقام") {
		t.Fatal(s)
	}
	if len([]rune(s)) > 120 {
		t.Fatal("too long", len([]rune(s)))
	}
}

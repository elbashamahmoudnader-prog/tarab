package main

import (
	"fmt"
	"organ/engine"
)

func main() {
	e := engine.New()
	keys := []string{"KeyA", "KeyS", "KeyQ", "KeyZ", "Digit1", "Digit2", "Digit8", "Backquote", "Digit9", "Digit0", "Minus", "Equal", "Enter", "PageUp", "PageDown", "Home", "End", "Insert", "Period", "Delete", "Backslash", "Backspace", "ArrowLeft", "ArrowRight", "ArrowUp", "ArrowDown", "Space", "F9", "Digit5", "Digit9", "Digit0"}
	out := make([]float32, 44100/2*2)
	n := 0
	for pass := 0; pass < 3; pass++ {
		for _, shift := range []bool{false, true} {
			for _, k := range keys {
				e.KeyDown(k, shift, false)
				e.Render(out)
				e.KeyUp(k)
				n++
			}
		}
		e.Lock()
		e.St.Mode = "chromatic"
		e.St.ChordMode = "manual"
		e.Unlock()
		for _, k := range []string{"KeyZ", "KeyM", "KeyA"} {
			e.KeyDown(k, false, false)
			e.Render(out)
		}
	}
	drain := 0
	for len(e.Msgs) > 0 {
		m := <-e.Msgs
		if drain < 5 {
			fmt.Println(m)
		}
		drain++
	}
	fmt.Println("keys ok", n, "msgs", drain, "voices after:")
	for i := 0; i < 30; i++ {
		e.Render(out)
	}
	fmt.Println(e.StateText())
}

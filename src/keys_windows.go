package main

import (
	"syscall"

	"github.com/lxn/win"
)

var padCtrlFn func(string, bool) bool

// padAltFn gets Alt and Ctrl+Alt combos in play mode (code, shift, ctrl, repeat).
var padAltFn func(string, bool, bool, bool) bool

var scanCodes = map[uint32]string{
	0x10: "KeyQ", 0x11: "KeyW", 0x12: "KeyE", 0x13: "KeyR", 0x14: "KeyT", 0x15: "KeyY", 0x16: "KeyU", 0x17: "KeyI", 0x18: "KeyO", 0x19: "KeyP", 0x1A: "BracketLeft", 0x1B: "BracketRight",
	0x1E: "KeyA", 0x1F: "KeyS", 0x20: "KeyD", 0x21: "KeyF", 0x22: "KeyG", 0x23: "KeyH", 0x24: "KeyJ", 0x25: "KeyK", 0x26: "KeyL", 0x27: "Semicolon", 0x28: "Quote",
	0x2C: "KeyZ", 0x2D: "KeyX", 0x2E: "KeyC", 0x2F: "KeyV", 0x30: "KeyB", 0x31: "KeyN", 0x32: "KeyM", 0x33: "Comma", 0x34: "Period", 0x35: "Slash",
	0x02: "Digit1", 0x03: "Digit2", 0x04: "Digit3", 0x05: "Digit4", 0x06: "Digit5", 0x07: "Digit6", 0x08: "Digit7", 0x09: "Digit8", 0x0A: "Digit9", 0x0B: "Digit0",
	0x0C: "Minus", 0x0D: "Equal", 0x29: "Backquote", 0x2B: "Backslash",
}

var vkCodes = map[uint32]string{
	win.VK_TAB: "Tab", win.VK_F10: "F10", win.VK_F11: "F11", win.VK_F12: "F12", win.VK_NUMPAD0: "Numpad0", win.VK_NUMPAD1: "Numpad1", win.VK_NUMPAD2: "Numpad2", win.VK_NUMPAD3: "Numpad3", win.VK_NUMPAD4: "Numpad4", win.VK_ESCAPE: "Escape", win.VK_RETURN: "Enter", win.VK_SPACE: "Space", win.VK_BACK: "Backspace",
	win.VK_INSERT: "Insert", win.VK_DELETE: "Delete", win.VK_HOME: "Home", win.VK_END: "End",
	win.VK_PRIOR: "PageUp", win.VK_NEXT: "PageDown",
	win.VK_LEFT: "ArrowLeft", win.VK_RIGHT: "ArrowRight", win.VK_UP: "ArrowUp", win.VK_DOWN: "ArrowDown",
	win.VK_F1: "F1", win.VK_F2: "F2", win.VK_F3: "F3", win.VK_F4: "F4", win.VK_F5: "F5", win.VK_F6: "F6", win.VK_F7: "F7", win.VK_F8: "F8", win.VK_F9: "F9",
}

// codeFor maps a key message to the same physical-key names the web version used (layout independent via scan codes).
func codeFor(vk uint32, lparam uintptr) string {
	if vk == win.VK_SHIFT {
		if (lparam>>16)&0xFF == 0x36 {
			return "ShiftRight"
		}
		return "ShiftLeft"
	}
	if c, ok := vkCodes[vk]; ok {
		return c
	}
	scan := uint32(lparam>>16) & 0xFF
	if lparam&(1<<24) != 0 {
		return ""
	}
	return scanCodes[scan]
}

const (
	dlgcWantArrows = 0x0001
	dlgcWantTab    = 0x0002
	dlgcWantAll    = 0x0004
	dlgcWantChars  = 0x0080
)

// subclassPad turns a button into a raw keyboard catcher. onDown/onUp get key names; esc closes.
func subclassPad(hwnd win.HWND, onDown func(code string, shift, repeat bool) bool, onUp func(code string), onEsc func(), onBlur func()) {
	var old uintptr
	cb := syscall.NewCallback(func(h win.HWND, msg uint32, wp, lp uintptr) uintptr {
		switch msg {
		case win.WM_GETDLGCODE:
			return dlgcWantAll | dlgcWantChars | dlgcWantArrows | dlgcWantTab
		case win.WM_KEYDOWN, win.WM_SYSKEYDOWN:
			ctrl := win.GetKeyState(win.VK_CONTROL) < 0
			alt := (msg == win.WM_SYSKEYDOWN && uint32(wp) != win.VK_F10) || win.GetKeyState(win.VK_MENU) < 0
			if ctrl && !alt {
				if code := codeFor(uint32(wp), lp); code != "" && padCtrlFn(code, win.GetKeyState(win.VK_SHIFT) < 0) {
					return 0
				}
			}
			if alt && padAltFn != nil {
				if code := codeFor(uint32(wp), lp); code != "" && padAltFn(code, win.GetKeyState(win.VK_SHIFT) < 0, ctrl, lp&(1<<30) != 0) {
					return 0
				}
			}
			if ctrl || alt {
				break
			}
			code := codeFor(uint32(wp), lp)
			if code == "" {
				return 0
			}
			if code == "Escape" {
				onEsc()
				return 0
			}
			shift := win.GetKeyState(win.VK_SHIFT) < 0
			if shift && win.GetKeyState(win.VK_RSHIFT) < 0 && win.GetKeyState(win.VK_LSHIFT) >= 0 && rshiftIsWheel() {
				shift = false // the right Shift key is a wheel key, not a "flat" modifier
			}
			repeat := lp&(1<<30) != 0
			onDown(code, shift, repeat)
			return 0
		case win.WM_KEYUP, win.WM_SYSKEYUP:
			code := codeFor(uint32(wp), lp)
			if code != "" {
				onUp(code)
				return 0
			}
		case win.WM_CHAR, win.WM_SYSCHAR, win.WM_DEADCHAR:
			return 0
		case win.WM_KILLFOCUS:
			onBlur()
		}
		return win.CallWindowProc(old, h, msg, wp, lp)
	})
	old = uintptr(win.SetWindowLongPtr(hwnd, win.GWLP_WNDPROC, cb))
}

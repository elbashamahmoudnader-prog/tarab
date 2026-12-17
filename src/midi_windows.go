package main

import (
	"fmt"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	pInNum   = winmm.NewProc("midiInGetNumDevs")
	pInCaps  = winmm.NewProc("midiInGetDevCapsW")
	pInOpen  = winmm.NewProc("midiInOpen")
	pInStart = winmm.NewProc("midiInStart")
	pInStop  = winmm.NewProc("midiInStop")
	pInReset = winmm.NewProc("midiInReset")
	pInClose = winmm.NewProc("midiInClose")
)

type midiInCaps struct {
	Mid, Pid uint16
	Ver      uint32
	Name     [32]uint16
	Support  uint32
}

type midiMsg struct{ b0, b1, b2 byte }

var (
	midiMu      sync.Mutex
	midiHandle  uintptr
	midiOpenIdx = -1
	midiName    string
	midiCount   int64
	midiLog     []string
	midiShow    bool
	midiCh      = make(chan midiMsg, 1024)
	midiCbOnce  sync.Once
	midiCb      uintptr
	midiErrTxt  string
)

func midiDevices() []string {
	n, _, _ := pInNum.Call()
	var out []string
	for i := 0; i < int(n); i++ {
		var c midiInCaps
		r, _, _ := pInCaps.Call(uintptr(i), uintptr(unsafe.Pointer(&c)), unsafe.Sizeof(c))
		if r != 0 {
			out = append(out, fmt.Sprintf("جهاز %d (اسم غير متاح)", i+1))
			continue
		}
		out = append(out, syscall.UTF16ToString(c.Name[:]))
	}
	return out
}

func midiMsgText(m midiMsg) string {
	ch := int(m.b0&0x0F) + 1
	switch m.b0 & 0xF0 {
	case 0x90:
		if m.b2 == 0 {
			return fmt.Sprintf("قناة %d: نغمة %d اتفكّت", ch, m.b1)
		}
		return fmt.Sprintf("قناة %d: نغمة %d اتضغطت، شدة %d", ch, m.b1, m.b2)
	case 0x80:
		return fmt.Sprintf("قناة %d: نغمة %d اتفكّت", ch, m.b1)
	case 0xE0:
		return fmt.Sprintf("قناة %d: بيتش بند %d", ch, int(m.b1)|int(m.b2)<<7)
	case 0xB0:
		return fmt.Sprintf("قناة %d: كنترول %d قيمته %d", ch, m.b1, m.b2)
	case 0xC0:
		return fmt.Sprintf("قناة %d: تغيير صوت %d", ch, m.b1)
	}
	return fmt.Sprintf("رسالة %02X %02X %02X", m.b0, m.b1, m.b2)
}

func midiLoop() {
	for m := range midiCh {
		midiMu.Lock()
		midiCount++
		if midiShow {
			midiLog = append(midiLog, midiMsgText(m))
			if len(midiLog) > 15 {
				midiLog = midiLog[len(midiLog)-15:]
			}
		}
		midiMu.Unlock()
		eng.MidiEvent(m.b0, m.b1, m.b2)
	}
}

func midiClose() {
	midiMu.Lock()
	h := midiHandle
	midiHandle, midiOpenIdx, midiName = 0, -1, ""
	midiMu.Unlock()
	if h != 0 {
		pInStop.Call(h)
		pInReset.Call(h)
		pInClose.Call(h)
	}
	locked(func() { eng.MidiAllOff() })
}

// midiOpen opens device index idx. Returns an error text ("" = ok).
func midiOpen(idx int) string {
	midiClose()
	devs := midiDevices()
	if idx < 0 || idx >= len(devs) {
		return "الجهاز مش موجود"
	}
	midiCbOnce.Do(func() {
		midiCb = syscall.NewCallback(func(h, msg, inst, p1, p2 uintptr) uintptr {
			if msg == 0x3C3 { // MIM_DATA
				m := midiMsg{byte(p1), byte(p1 >> 8), byte(p1 >> 16)}
				if m.b0 >= 0xF0 && (m.b0 < 0xFA || m.b0 > 0xFC) { // clock, active sensing, other system messages
					return 0
				}
				select {
				case midiCh <- m:
				default:
				}
			}
			return 0
		})
		go midiLoop()
	})
	var h uintptr
	r, _, _ := pInOpen.Call(uintptr(unsafe.Pointer(&h)), uintptr(idx), midiCb, 0, 0x30000)
	if r != 0 {
		txt := fmt.Sprintf("ما قدرتش أفتح الجهاز (كود %d). غالبًا برنامج تاني فاتحه، أقفله وجرّب تاني.", r)
		if r == 4 {
			txt = "الجهاز مشغول: برنامج تاني فاتحه. أقفل البرنامج التاني وجرّب تاني."
		}
		return txt
	}
	if r, _, _ := pInStart.Call(h); r != 0 {
		pInClose.Call(h)
		return fmt.Sprintf("فتحت الجهاز بس ما قدرتش أبدأ الاستقبال (كود %d).", r)
	}
	midiMu.Lock()
	midiHandle, midiOpenIdx, midiName, midiCount = h, idx, devs[idx], 0
	midiLog = nil
	midiMu.Unlock()
	return ""
}

func midiStatusText() string {
	midiMu.Lock()
	defer midiMu.Unlock()
	if midiHandle == 0 {
		n := len(midiDevices())
		if n == 0 {
			return "مفيش أجهزة MIDI ظاهرة. وصّل الكيبورد بالـ USB وشغّله، وبعدين اضغط تحديث قايمة الأجهزة."
		}
		return fmt.Sprintf("MIDI مقفول. الأجهزة الظاهرة: %d. اختار جهاز من القايمة عشان يتفتح.", n)
	}
	return fmt.Sprintf("MIDI شغال على: %s. وصل %d رسالة.", midiName, midiCount)
}

func midiLogText() string {
	midiMu.Lock()
	defer midiMu.Unlock()
	if !midiShow {
		return "عرض الرسائل مقفول."
	}
	if len(midiLog) == 0 {
		return "لسه ما وصلتش رسائل. اضغط نغمة على الكيبورد."
	}
	return strings.Join(midiLog, "\r\n")
}

func midiWatch() {
	for range time.Tick(500 * time.Millisecond) {
		ui(func() { midiRefresh() })
	}
}

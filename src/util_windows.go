package main

import (
	"os"
	"syscall"
	"unsafe"
)

func unsafePtr(p *uint16) unsafe.Pointer { return unsafe.Pointer(p) }

var (
	k32         = syscall.NewLazyDLL("kernel32.dll")
	winmm       = syscall.NewLazyDLL("winmm.dll")
	pSetPrio    = k32.NewProc("SetPriorityClass")
	pGetCurProc = k32.NewProc("GetCurrentProcess")
	pTimeBegin  = winmm.NewProc("timeBeginPeriod")
)

// boostPriority: above-normal priority and 1 ms timer resolution, to keep audio refills on time.
func boostPriority() {
	h, _, _ := pGetCurProc.Call()
	pSetPrio.Call(h, 0x00008000) // ABOVE_NORMAL_PRIORITY_CLASS
	pTimeBegin.Call(1)
}

var pTerminate = k32.NewProc("TerminateProcess")

// hardKill ends the process at once with TerminateProcess. It skips DLL detach (audio, MIDI and NVDA DLLs
// can hang there and leave a zombie process in Task Manager). Falls back to os.Exit.
func hardKill() {
	h, _, _ := pGetCurProc.Call()
	pTerminate.Call(h, 0)
	os.Exit(0)
}

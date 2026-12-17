package main

import (
	"os"
	"path/filepath"
	"syscall"
)

var (
	nvdaSpeak  *syscall.LazyProc
	nvdaCancel *syscall.LazyProc
	nvdaTest   *syscall.LazyProc
	nvdaLoaded bool
)

func initSpeech() {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	dll := syscall.NewLazyDLL(filepath.Join(filepath.Dir(exe), "nvdaControllerClient.dll"))
	if dll.Load() != nil {
		return
	}
	nvdaSpeak = dll.NewProc("nvdaController_speakText")
	nvdaCancel = dll.NewProc("nvdaController_cancelSpeech")
	nvdaTest = dll.NewProc("nvdaController_testIfRunning")
	nvdaLoaded = nvdaSpeak.Find() == nil && nvdaCancel.Find() == nil && nvdaTest.Find() == nil
}

// speak sends text to NVDA (interrupting what it is saying). Returns false if NVDA is not reachable.
func speak(text string) bool {
	if !nvdaLoaded {
		return false
	}
	if r, _, _ := nvdaTest.Call(); r != 0 {
		return false
	}
	nvdaCancel.Call()
	p, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return false
	}
	nvdaSpeak.Call(uintptr(unsafePtr(p)))
	return true
}

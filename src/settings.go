package main

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"time"

	"organ/engine"
)

var (
	memories    [engine.NMem]engine.Memory
	memMu       sync.Mutex
	settingsDir string
	lastSaved   []byte
	lastSavedMu sync.Mutex // autosave, the memory dialogs and shutdown all reach lastSaved
)

func pickSettingsDir() string {
	exe, _ := os.Executable()
	d := filepath.Dir(exe)
	t := filepath.Join(d, ".w")
	if f, err := os.Create(t); err == nil {
		f.Close()
		os.Remove(t)
		return d
	}
	if ad := os.Getenv("APPDATA"); ad != "" {
		d = filepath.Join(ad, "Organa")
		os.MkdirAll(d, 0o755)
		return d
	}
	return ""
}

func settingsPath() string {
	if settingsDir == "" {
		return ""
	}
	return filepath.Join(settingsDir, "settings.json")
}

// loadSettings runs before the UI exists. Returns a note for the status field ("" if nothing).
func loadSettings() string {
	settingsDir = pickSettingsDir()
	p := settingsPath()
	if p == "" {
		return "ما لقيتش مكان أحفظ فيه الإعدادات."
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	s, ok := engine.ParseSaved(b)
	if !ok {
		os.Rename(p, p+".bad")
		return "ملف الإعدادات تالف، بدأت بالإعدادات الأصلية (ونسخت القديم settings.json.bad)."
	}
	eng.Apply(s.S)
	memMu.Lock()
	memories = s.Mem
	memMu.Unlock()
	lastSaved = b
	return "رجّعت إعداداتك المحفوظة."
}

func saveSettings() {
	p := settingsPath()
	if p == "" {
		return
	}
	memMu.Lock()
	m := memories
	memMu.Unlock()
	b := eng.SnapshotJSON(&m)
	lastSavedMu.Lock()
	same := bytes.Equal(b, lastSaved)
	lastSavedMu.Unlock()
	if same {
		return
	}
	tmp := p + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil && os.Rename(tmp, p) == nil {
		lastSavedMu.Lock()
		lastSaved = b
		lastSavedMu.Unlock()
	}
}

func autosaveLoop() {
	for range time.Tick(5 * time.Second) {
		saveSettings()
	}
}

func memSave(i int) {
	memMu.Lock()
	eng.MemSave(i, &memories)
	memMu.Unlock()
	saveSettings()
}

func memRecall(i int) {
	memMu.Lock()
	ok := eng.MemRecall(i, &memories)
	memCur = i
	memMu.Unlock()
	if ok {
		// the instrument group may have changed: rebuild the instrument list and the screen
		visIdx = engine.VisibleInsts()
		ui(func() {
			updating = true
			instList.SetModel(instNames())
			updating = false
			refreshAll()
		})
	}
}

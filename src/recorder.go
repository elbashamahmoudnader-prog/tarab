package main

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var (
	recMu   sync.Mutex
	recCh   chan []byte
	recDone chan struct{}
	recPath string
	recFr   int64
	recDrop int64
	recOn   bool
)

func recDir() string {
	if h, err := os.UserHomeDir(); err == nil {
		d := filepath.Join(h, "Documents", "Organa")
		if os.MkdirAll(d, 0o755) == nil {
			return d
		}
	}
	if settingsDir != "" {
		return settingsDir
	}
	exe, _ := os.Executable()
	return filepath.Dir(exe)
}

// recPush is called from the audio thread with 16-bit stereo little-endian bytes.
func recPush(b []byte) {
	recMu.Lock()
	ch := recCh
	recMu.Unlock()
	if ch == nil {
		return
	}
	c := make([]byte, len(b))
	copy(c, b)
	select {
	case ch <- c:
	default:
		recMu.Lock()
		recDrop++
		recMu.Unlock()
	}
}

func isRecording() bool { recMu.Lock(); defer recMu.Unlock(); return recOn }

func toggleRecord() {
	if isRecording() {
		stopRecord()
	} else {
		startRecord()
	}
}

// startRecordCountIn clicks four beats and then starts recording, so there is time to get ready.
func startRecordCountIn() {
	if isRecording() {
		eng.Say("التسجيل شغال. Ctrl+Shift+R يوقفه.")
		return
	}
	bpm := getst().Bpm
	if bpm < 30 {
		bpm = 100
	}
	beat := 60 / float64(bpm)
	for i := 0; i < 4; i++ {
		accent := i == 0
		d := time.Duration(float64(i) * beat * float64(time.Second))
		time.AfterFunc(d, func() { eng.ClickNow(accent) })
	}
	eng.Say("عد تنازلي أربع نبضات.")
	time.AfterFunc(time.Duration(4*beat*float64(time.Second)), startRecord)
}

func startRecord() {
	if isRecording() {
		return // a count-in and a key press can race; never open a second recorder
	}
	p := filepath.Join(recDir(), "Organa_"+time.Now().Format("2006-01-02_15-04-05")+".wav")
	f, err := os.Create(p)
	if err != nil {
		eng.Say("ما قدرتش أبدأ التسجيل: " + err.Error())
		return
	}
	hdr := make([]byte, 44)
	f.Write(hdr)
	ch := make(chan []byte, 4096)
	done := make(chan struct{})
	recMu.Lock()
	recCh, recDone, recPath, recFr, recDrop, recOn = ch, done, p, 0, 0, true
	recMu.Unlock()
	go func() {
		w := bufio.NewWriterSize(f, 1<<20)
		var n int64
		for b := range ch {
			w.Write(b)
			n += int64(len(b))
		}
		w.Flush()
		h := make([]byte, 44)
		copy(h[0:], "RIFF")
		binary.LittleEndian.PutUint32(h[4:], uint32(36+n))
		copy(h[8:], "WAVEfmt ")
		binary.LittleEndian.PutUint32(h[16:], 16)
		binary.LittleEndian.PutUint16(h[20:], 1)
		binary.LittleEndian.PutUint16(h[22:], 2)
		binary.LittleEndian.PutUint32(h[24:], 44100)
		binary.LittleEndian.PutUint32(h[28:], 44100*4)
		binary.LittleEndian.PutUint16(h[32:], 4)
		binary.LittleEndian.PutUint16(h[34:], 16)
		copy(h[36:], "data")
		binary.LittleEndian.PutUint32(h[40:], uint32(n))
		f.WriteAt(h, 0)
		f.Close()
		recMu.Lock()
		recFr = n / 4
		recMu.Unlock()
		close(done)
	}()
	eng.Say("بدأ تسجيل الأداء.")
}

func stopRecord() {
	recMu.Lock()
	ch, done, p := recCh, recDone, recPath
	recCh, recOn = nil, false
	recMu.Unlock()
	if ch == nil {
		return
	}
	close(ch)
	<-done
	recMu.Lock()
	secs, drop := recFr/44100, recDrop
	recMu.Unlock()
	m := fmt.Sprintf("التسجيل اتحفظ. المدة %d ثانية. الملف: %s", secs, p)
	if drop > 0 {
		m += fmt.Sprintf(". تنبيه: %d قطعة صوت ضاعت من التسجيل (الجهاز بطيء).", drop)
	}
	eng.Say(m)
	if !shuttingDown {
		ui(func() { setStatus(m) })
	}
}

var shuttingDown bool

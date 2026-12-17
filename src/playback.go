package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ebitengine/oto/v3"
)

var (
	recPlayer *oto.Player
	recPlayNm string
	recPlayOn bool
)

// recFiles lists our WAV recordings, newest first.
func recFiles() []string {
	fs, _ := filepath.Glob(filepath.Join(recDir(), "Organa_*.wav"))
	sort.Sort(sort.Reverse(sort.StringSlice(fs)))
	return fs
}

func wavPCM(b []byte) ([]byte, error) {
	if len(b) < 12 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WAVE" {
		return nil, fmt.Errorf("مش ملف WAV")
	}
	p := 12
	okFmt := false
	for p+8 <= len(b) {
		id := string(b[p : p+4])
		sz := int(binary.LittleEndian.Uint32(b[p+4:]))
		body := p + 8
		if id == "fmt " && body+16 <= len(b) {
			f := binary.LittleEndian.Uint16(b[body:])
			ch := binary.LittleEndian.Uint16(b[body+2:])
			sr := binary.LittleEndian.Uint32(b[body+4:])
			bits := binary.LittleEndian.Uint16(b[body+14:])
			if f != 1 || ch != 2 || sr != 44100 || bits != 16 {
				return nil, fmt.Errorf("الصيغة مش مدعومة (لازم ستيريو 44100 و16 بت)")
			}
			okFmt = true
		}
		if id == "data" {
			if !okFmt {
				return nil, fmt.Errorf("ملف WAV ناقص")
			}
			end := body + sz
			if sz == 0 || end > len(b) {
				end = len(b)
			}
			end = body + (end-body)/4*4
			return b[body:end], nil
		}
		p = body + sz + sz%2
	}
	return nil, fmt.Errorf("مفيش صوت في الملف")
}

func stopPlay() {
	if recPlayer != nil {
		recPlayer.Pause()
		recPlayer = nil
	}
	recPlayOn = false
}

func playFile(path string) {
	stopPlay()
	if theCtx == nil {
		eng.Say("الصوت مش شغال.")
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		eng.Say("ما قدرتش أفتح الملف: " + err.Error())
		return
	}
	pcm, err := wavPCM(b)
	if err != nil {
		eng.Say("ما قدرتش أشغّل الملف: " + err.Error())
		return
	}
	p := theCtx.NewPlayer(bytes.NewReader(pcm))
	recPlayer, recPlayNm, recPlayOn = p, filepath.Base(path), true
	p.Play()
	secs := len(pcm) / 4 / 44100
	eng.Say(fmt.Sprintf("بشغّل التسجيل. المدة %d ثانية. وقّفه بنفس الاختصار.", secs))
	go func(pl *oto.Player) {
		for range time.Tick(500 * time.Millisecond) {
			if recPlayer != pl {
				return
			}
			if !pl.IsPlaying() {
				recPlayOn = false
				eng.Say("خلص تشغيل التسجيل.")
				return
			}
		}
	}(p)
}

func togglePlayLast() {
	if isRecording() {
		eng.Say("وقّف التسجيل الأول.")
		return
	}
	if recPlayOn {
		stopPlay()
		eng.Say("وقفت التشغيل.")
		return
	}
	fs := recFiles()
	if len(fs) == 0 {
		eng.Say("مفيش تسجيلات محفوظة لسه.")
		return
	}
	playFile(fs[0])
}

func recLabel(p string) string {
	n := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(p), "Organa_"), ".wav")
	if st, err := os.Stat(p); err == nil {
		return fmt.Sprintf("%s (%d ثانية تقريبًا)", n, st.Size()/(44100*4))
	}
	return n
}

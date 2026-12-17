package engine

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ---------- full organ styles made of WAV sections (Documents\Organa\Loops\Styles\<style name>\*.wav) ----------
// File names: INTRO1..n, V1..V4 (variations), FILL1..n, END (or END1..n). Any count of intros and fills is fine.
// Sections are cut from one style, so they all share the tempo and the bar grid. Requests (variation, fill, ending) wait for the
// next bar line; intro and ending play once.

var reSection = regexp.MustCompile(`(?i)^(intro|fill|fillin|end|ending|v|var|variation|main)[\s_\-]*(\d*)$`)
var reStyleBpm = regexp.MustCompile(`(?i)(\d{2,3}(?:\.\d)?)\s?(?:bpm|dpm|dpn|dbm|bmp)`)

// secName is the internal part name: intro, intro2, intro3 ...; fill, fill2 ...; end, end2 ...
func secName(kind string, n int) string {
	if n <= 1 {
		return kind
	}
	return kind + strconv.Itoa(n)
}

// fillFor gives the fill number that leads into variation v (variation k uses fill k; wraps when the style has fewer fills).
func fillFor(ls *loopSet, v string) int {
	k := strings.Index("ABCD", v) + 1
	if k < 1 {
		k = 1
	}
	if ls.nFill < 1 {
		return 1
	}
	return (k-1)%ls.nFill + 1
}

func (lp *loopState) fillPartOr() string {
	if lp.fillPart != "" {
		return lp.fillPart
	}
	return "fill"
}

func (ls *loopSet) barLen(part string, buf []float32) float64 {
	n := ls.nbars[part]
	if n <= 0 || len(buf) < 2 {
		return 0
	}
	return float64(len(buf)-1) / float64(n)
}

func (ls *loopSet) goPart(lp *loopState, part string, once bool, carry float64) {
	lp.part, lp.once = part, once
	if carry < 0 {
		carry = 0
	}
	lp.pos, lp.bar = carry, 0
}

// varLabel: how a variation is spoken. Styles say "فارييشن 2", plain loops keep the old names.
func (e *Engine) varLabel(v string) string {
	if ls := e.loopSetNow(); ls != nil && ls.style {
		if k := strings.Index("ABCD", v) + 1; k > 0 {
			return "فارييشن " + itoa(k)
		}
	}
	return VarNames[v]
}

func (ls *loopSet) countSec(kind string) int {
	n := 0
	for k := 1; k <= 20; k++ {
		if ls.has(secName(kind, k)) {
			n = k
		} else {
			break
		}
	}
	return n
}

// StyleSummary says what a style has, for the announcement when it is chosen.
func (ls *loopSet) summary() string {
	var p []string
	if ls.nIntro > 0 {
		p = append(p, itoa(ls.nIntro)+" إنترو")
	}
	v := 0
	for _, x := range []string{"A", "B", "C", "D"} {
		if ls.has(x) {
			v++
		}
	}
	p = append(p, itoa(v)+" فارييشن")
	if ls.nFill > 0 {
		p = append(p, itoa(ls.nFill)+" فيل")
	}
	if ls.nEnd > 0 {
		p = append(p, "ختام")
	}
	return strings.Join(p, "، ")
}

func cleanStyleName(dir string) string {
	n := dir
	if i := strings.LastIndex(n, "--"); i >= 0 {
		n = n[i+2:]
	}
	n = reStyleBpm.ReplaceAllString(n, " ")
	n = strings.Trim(strings.Join(strings.Fields(n), " "), "+-_ ")
	if n == "" {
		n = dir
	}
	return n
}

// LoadStyleFolder reads every sub-folder of dir as one style.
func LoadStyleFolder(dir string) ([]string, string) {
	var names []string
	var lg strings.Builder
	ds, _ := os.ReadDir(dir)
	var folders []string
	for _, d := range ds {
		if d.IsDir() {
			folders = append(folders, d.Name())
		}
	}
	sort.Strings(folders)
	for _, fd := range folders {
		fs, _ := filepath.Glob(filepath.Join(dir, fd, "*"))
		ls := &loopSet{parts: map[string][]float32{}, bars: map[string]int{}, pbpm: map[string]float64{}, nbars: map[string]int{}, beats: 4, style: true}
		nm := cleanStyleName(fd)
		key := "style-" + strings.ToLower(nm)
		for _, f := range fs {
			if !strings.EqualFold(filepath.Ext(f), ".wav") {
				continue
			}
			base := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
			m := reSection.FindStringSubmatch(base)
			if m == nil {
				lg.WriteString(fd + "/" + filepath.Base(f) + ": اسم قسم مش معروف، اتخطى\n")
				continue
			}
			n := 1
			if m[2] != "" {
				n, _ = strconv.Atoi(m[2])
			}
			var part string
			switch strings.ToLower(m[1]) {
			case "intro":
				part = secName("intro", n)
			case "fill", "fillin":
				part = secName("fill", n)
			case "end", "ending":
				part = secName("end", n)
			default:
				if n < 1 || n > 4 {
					lg.WriteString(fd + "/" + filepath.Base(f) + ": فارييشن أكتر من 4، اتخطى\n")
					continue
				}
				part = string("ABCD"[n-1])
			}
			b, err := os.ReadFile(f)
			if err != nil || len(b) > 80<<20 {
				lg.WriteString(fd + "/" + filepath.Base(f) + ": ما قدرتش أقراه\n")
				continue
			}
			buf, err := DecodeWAV(b)
			if err != nil || len(buf) < int(SR)/2 {
				lg.WriteString(fd + "/" + filepath.Base(f) + ": ملف WAV مش سليم\n")
				continue
			}
			ls.parts[part] = buf
		}
		base := ls.parts["A"]
		if base == nil {
			for _, p := range []string{"B", "C", "D"} {
				if ls.parts[p] != nil {
					ls.parts["A"] = ls.parts[p]
					base = ls.parts["A"]
					break
				}
			}
		}
		if base == nil {
			lg.WriteString(nm + ": مفيش فارييشن (V1)، اتخطى\n")
			continue
		}
		// tempo: from the folder name (90dpm / 90bpm), else estimated from V1 as 4 bars
		bpm := 0.0
		if m := reStyleBpm.FindStringSubmatch(fd); m != nil {
			bpm, _ = strconv.ParseFloat(m[1], 64)
		}
		note := ""
		if bpm <= 0 {
			if f1 := ls.parts["fill"]; f1 != nil {
				bpm = math.Round(4 * 60 / (float64(len(f1)) / SR)) // a fill is one bar of 4 beats
			} else {
				bpm = math.Round(4 * 4 * 60 / (float64(len(base)) / SR))
			}
			ls.guess = true
			note = " (السرعة تقدير، اكتب 90dpm في اسم المجلد لضبطها)"
		}
		ls.bpm = bpm
		barSec := 4 * 60 / bpm
		// bars per part and one level for the whole style (V1 at the same loudness as the loops)
		if r := rmsOf(base); r > 1e-4 {
			f := float32(math.Min(0.25/r, 12))
			for _, p := range ls.parts {
				for i := range p {
					p[i] *= f
				}
			}
		}
		for p, buf := range ls.parts {
			nb := int(math.Round(float64(len(buf)) / SR / barSec))
			if nb < 1 {
				nb = 1
			}
			if d := math.Abs(float64(len(buf))/SR/barSec - float64(nb)); d > 0.06 {
				lg.WriteString(fmt.Sprintf("%s %s: الطول مش عدد بارات صحيح (%.2f بار)، هيتبدّل في نهاية القسم\n", nm, p, float64(len(buf))/SR/barSec))
				nb = 0
			}
			ls.nbars[p] = nb
			ls.pbpm[p] = bpm
			if p == "A" || p == "B" || p == "C" || p == "D" {
				ls.parts[p] = seamless(buf, 661)
			}
		}
		ls.nIntro, ls.nFill, ls.nEnd = ls.countSec("intro"), ls.countSec("fill"), ls.countSec("end")
		LoopSets["loop:"+key] = ls
		lgName[key] = nm
		r := Rhythm{ID: "loop:" + key, Name: loopDisplayName(key, nm, bpm), Meter: "4/4", Spb: 4, Bpm: int(math.Round(bpm)), Family: "loop", User: true, Beats: 4, Bars: 1}
		Rhythms = append(Rhythms, r)
		LoopInfo[key] = "ستايل كامل: " + ls.summary()
		names = append(names, nm)
		lg.WriteString(fmt.Sprintf("%s: %s، %d نبضة%s\n", nm, ls.summary(), int(bpm), note))
	}
	return names, lg.String()
}

func rmsOf(b []float32) float64 {
	var sum float64
	for _, v := range b {
		sum += float64(v) * float64(v)
	}
	return math.Sqrt(sum / float64(len(b)))
}

// CycleIntro (stopped, style with several intros) picks the next intro for the next start.
func (e *Engine) CycleIntro() {
	ls := e.loopSetNow()
	if ls == nil || ls.nIntro == 0 {
		e.say("الإيقاع ده مفيهوش إنترو بالاختيار.")
		return
	}
	if e.St.RhythmOn {
		e.say("اختيار الإنترو قبل ما تبدأ. وقّف الأول.")
		return
	}
	ls.introSel = (ls.introSel + 1) % ls.nIntro
	e.say("إنترو " + itoa(ls.introSel+1) + " من " + itoa(ls.nIntro) + ". ابدأ بـ PageUp.")
}

// CycleFill plays the next fill number (1, 2, 3 ...) on the next bar line, then returns to the playing variation.
func (e *Engine) CycleFill() {
	ls := e.loopSetNow()
	if ls == nil || ls.nFill == 0 {
		e.say("الإيقاع ده مفيهوش فيل.")
		return
	}
	if !e.St.RhythmOn {
		e.say("المرافقة مش شغالة.")
		return
	}
	ls.fillSel = ls.fillSel%ls.nFill + 1
	e.lp.pendFill, e.lp.fillPart = true, secName("fill", ls.fillSel)
	e.say("فيل " + itoa(ls.fillSel) + " من " + itoa(ls.nFill) + ".")
}

// requestStyleFill: the fill that matches the variation now playing (or the one requested).
func (e *Engine) requestStyleFill(ls *loopSet) {
	v := e.St.Variation
	if e.lp.pendVar != "" {
		v = e.lp.pendVar
	}
	k := fillFor(ls, v)
	e.lp.pendFill, e.lp.fillPart = true, secName("fill", k)
	e.say("فيل " + itoa(k) + " في البار الجاية.")
}

func (ls *loopSet) endPart() string {
	if ls.nEnd > 0 {
		return secName("end", ls.endSel%ls.nEnd+1)
	}
	return "end"
}

// CycleEnd picks the next ending (END, END2 ...) for the next ending request.
func (e *Engine) CycleEnd() {
	ls := e.loopSetNow()
	if ls == nil || ls.nEnd == 0 {
		e.say("الإيقاع ده مفيهوش ختام بالاختيار.")
		return
	}
	if ls.nEnd == 1 {
		e.say("فيه ختام واحد بس.")
		return
	}
	ls.endSel = (ls.endSel + 1) % ls.nEnd
	e.say("ختام " + itoa(ls.endSel+1) + " من " + itoa(ls.nEnd) + ". PageDown للتنفيذ.")
}

func (ls *loopSet) endLabel() string {
	if ls.nEnd > 1 {
		return itoa(ls.endSel%ls.nEnd+1) + " "
	}
	return ""
}

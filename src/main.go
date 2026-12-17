package main

import (
	"sync"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ebitengine/oto/v3"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"

	"organ/engine"
)

const appName = "طرب"
const appTagline = "أورج شرقي كامل"
const appVersion = "1.0"

var eng *engine.Engine

// ---------- audio ----------
type pcmReader struct {
	f    []float32
	b    []byte
	left []byte
}

var readCalls int64
var thePlayer *oto.Player
var theCtx *oto.Context
var audioMsg string

func (r *pcmReader) Read(p []byte) (int, error) {
	atomic.AddInt64(&readCalls, 1)
	defer func() {
		if rec := recover(); rec != nil {
			// the audio thread is the one place a panic used to end the program with no trace at all
			logCrash("audio", rec)
			panic(rec)
		}
	}()
	n := 0
	for n < len(p) {
		if len(r.left) > 0 {
			c := copy(p[n:], r.left)
			r.left = r.left[c:]
			n += c
			continue
		}
		frames := (len(p) - n) / 4
		if frames == 0 {
			frames = 1
		}
		if frames > 2048 {
			frames = 2048
		}
		if cap(r.f) < frames*2 {
			r.f = make([]float32, 2048*2)
		}
		buf := r.f[:frames*2]
		eng.Render(buf)
		b := r.b[:0]
		for _, v := range buf {
			x := int(v * 32767)
			if x > 32767 {
				x = 32767
			} else if x < -32768 {
				x = -32768
			}
			b = append(b, byte(x), byte(x>>8))
		}
		r.b = b
		recPush(b)
		c := copy(p[n:], b)
		n += c
		if c < len(b) {
			r.left = b[c:]
		}
	}
	return n, nil
}

var _ io.Reader = (*pcmReader)(nil)

func latencyMs() int {
	exe, _ := os.Executable()
	b, err := os.ReadFile(filepath.Join(filepath.Dir(exe), "latency.txt"))
	if err == nil {
		if v, e := strconv.Atoi(strings.TrimSpace(string(b))); e == nil && v >= 5 && v <= 500 {
			return v
		}
	}
	return 20
}

func startAudio(ms int) error {
	opts := &oto.NewContextOptions{SampleRate: 44100, ChannelCount: 2, Format: oto.FormatSignedInt16LE}
	opts.BufferSize = time.Duration(ms) * time.Millisecond
	ctx, ready, err := oto.NewContext(opts)
	if err != nil {
		return err
	}
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		return fmt.Errorf("جهاز الصوت ما ردّش في 5 ثواني")
	}
	theCtx = ctx
	newPlayer(ms)
	return nil
}

func newPlayer(ms int) {
	p := theCtx.NewPlayer(&pcmReader{})
	// oto's default player buffer is 0.5 s of read-ahead, which is the main delay. Keep it small.
	pb := 44100 * 4 * (ms * 3 / 2) / 1000
	pb = pb / 4 * 4
	if pb < 1764 {
		pb = 1764
	}
	p.SetBufferSize(pb)
	thePlayer = p // global: oto stops a player that becomes unreachable
	p.Play()
}

// audioWatch reports problems in the status field and through NVDA.
func audioWatch(initErr error, ms int) {
	report := func(m string) {
		audioMsg = m
		eng.Say(m)
		ui(func() { setStatus(m) })
	}
	if initErr != nil {
		report("مشكلة في تشغيل الصوت: " + initErr.Error())
		return
	}
	time.Sleep(2 * time.Second)
	if atomic.LoadInt64(&readCalls) == 0 {
		newPlayer(ms)
		time.Sleep(2 * time.Second)
		if atomic.LoadInt64(&readCalls) == 0 {
			report("الصوت ما بدأش: جهاز الصوت مش بيطلب بيانات من البرنامج. تأكد إن جهاز الصوت الافتراضي في ويندوز شغال، وجرّب تغيّر الرقم في latency.txt.")
			return
		}
	}
	ui(func() {
		setStatus("الصوت شغال. الـ buffer: " + latencyDesc(ms) + ". لو سمعت نغمة قصيرة عند الفتح يبقى الصوت تمام.")
	})
	testNote()
	var lastErr string
	var lastSlow int64 = -1
	for range time.Tick(time.Second) {
		if sb := atomic.LoadInt64(&engine.SlowBlocks); sb != lastSlow {
			lastSlow = sb
			_ = os.WriteFile(filepath.Join(recDir(), "Organa-audio-log.txt"), []byte(engine.AudioStats()+"\r\nالـ buffer: "+latencyDesc(ms)+"\r\n"), 0o644)
		}
		if err := theCtx.Err(); err != nil && err.Error() != lastErr {
			lastErr = err.Error()
			report("الصوت وقف بسبب خطأ في جهاز الصوت: " + lastErr)
		}
	}
}

func latencyDesc(ms int) string {
	return fmt.Sprintf("%d مللي", ms)
}

func main() {
	debug.SetGCPercent(800) // far fewer GC pauses; the audio path allocates almost nothing
	defer func() {
		if rec := recover(); rec != nil {
			logCrash("main", rec)
			os.Exit(1)
		}
	}()
	boostPriority()
	eng = engine.New()
	clockStart := time.Now()
	eng.Clock = func() float64 { return time.Since(clockStart).Seconds() }
	padCtrlFn = padCtrl
	padAltFn = padAlt
	loadUserRhythms()
	{
		sd := filepath.Join(recDir(), "Sounds")
		_ = os.MkdirAll(sd, 0o755)
		nfree := installFreeSounds(sd)
		sfd := filepath.Join(recDir(), "SoundFonts")
		_ = os.MkdirAll(sfd, 0o755)
		loadKitMap()
		sfNames, sflog := engine.LoadSoundFonts(sfd)
		hideBuiltinDecide(len(sfNames))
		_ = os.WriteFile(filepath.Join(recDir(), "Organa-soundfonts-log.txt"), []byte(strings.ReplaceAll(sflog, "\n", "\r\n")), 0o644)
		if strings.Contains(sflog, "ما قدرتش") || strings.Contains(sflog, "فشل") {
			soundsNote += " فيه ملف SF2 ما اتحمّلش: " + failNames(sflog) + ". التفاصيل في Organa-soundfonts-log.txt."
		}
		if nfree > 0 {
			soundsNote += "نزّلت " + itoa(nfree) + " صوت إيقاع حر في مجلد Sounds. "
		}
		nm, slog := engine.LoadSoundFolder(sd)
		_ = os.WriteFile(filepath.Join(recDir(), "Organa-sounds-log.txt"), []byte(strings.ReplaceAll(slog, "\n", "\r\n")), 0o644)
		if len(nm) > 0 {
			soundsNote += "حمّلت " + itoa(len(nm)) + " صوت من مجلد Sounds."
		}
	}
	{
		ld := filepath.Join(recDir(), "Loops")
		_ = os.MkdirAll(ld, 0o755)
		nc, nf := installBundledLoops()
		if nc > 0 {
			soundsNote += " نزّلت " + itoa(nc) + " ملف إيقاع في مجلد Loops."
		} else if nf == 0 {
			if es, _ := filepath.Glob(filepath.Join(ld, "*.wav")); len(es) == 0 {
				soundsNote += " مفيش ملفات إيقاع لوب. فك ضغط ملفات النسخة كلها في نفس المجلد وفيها مجلد Loops."
			}
		}
		loadLoopMeta()
		ln, llog := engine.LoadLoopFolder(ld)
		sn, slog := engine.LoadStyleFolder(filepath.Join(ld, "Styles"))
		ln = append(ln, sn...)
		llog += slog
		_ = os.WriteFile(filepath.Join(recDir(), "Organa-loops-log.txt"), []byte(strings.ReplaceAll(llog, "\n", "\r\n")), 0o644)
		if strings.Contains(llog, "ما قدرتش") || strings.Contains(llog, "فشل") {
			soundsNote += " فيه ملفات إيقاع ما اتحمّلتش: " + failNames(llog) + ". التفاصيل في Organa-loops-log.txt."
		}
		if len(ln) > 0 {
			soundsNote += " اتحمّل " + itoa(len(ln)) + " إيقاع لوب من مجلد Loops."
		}
	}
	loadHideRhy()
	loadStretch()
	loadNote = loadSettings()
	with(func(st *engine.State) {
		engine.SyncRhyGroup(st.Rhy)
		if engine.HasLoopRhythms() && !engine.RhyIsLoop(st.Rhy) {
			// loops and styles first: the built-in rhythms stay hidden until F9
			if f := engine.FirstInGroup(1); f >= 0 {
				engine.RhyGroup, st.Rhy = 1, f
			}
		}
		if st.Rhy < 0 || st.Rhy >= len(engine.Rhythms) || !engine.RhyVisible(st.Rhy) {
			st.Rhy = engine.StepRhy(0, 1)
			if engine.RhyVisible(0) {
				st.Rhy = 0
			}
		}
	})
	fixHiddenInst()
	if engine.SFSummary != "" && !strings.HasPrefix(engine.SFSummary, "مفيش") {
		soundsNote += " " + engine.SFSummary + " التبديل بين الأصلية وSF2: Ctrl+Shift+B."
	}
	if soundsNote != "" {
		loadNote += " " + soundsNote
	}
	loadMidiMap()
	eng.OnMemStep = stepMem
	go autosaveLoop()
	initSpeech()
	ms := latencyMs()
	err := startAudio(ms)
	audioInitErr = err
	audioMs = ms
	runUI()
	shutdownAndExit()
}

// stopWatchdog: whatever blocks while closing (audio device, MIDI driver, a lock), the process ends after 2 seconds.
func startExitWatchdog() {
	exitWatchOnce.Do(func() {
		go func() {
			time.Sleep(2 * time.Second)
			hardKill()
		}()
	})
}

var exitWatchOnce sync.Once

// within runs f but gives up after d, so one stuck call cannot keep the process alive.
func within(d time.Duration, f func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(d):
	}
}

func shutdownAndExit() {
	shuttingDown = true
	startExitWatchdog()
	within(800*time.Millisecond, saveSettings)
	within(500*time.Millisecond, stopRecord)
	within(500*time.Millisecond, midiClose)
	runtime.KeepAlive(thePlayer)
	hardKill()
}

var loadNote, soundsNote string
var audioInitErr error
var audioMs int

// ---------- UI ----------
var (
	mw         *walk.MainWindow
	statusTE   *walk.Label
	refreshers []func()
	updating   bool
)

func ui(f func()) {
	if mw == nil || shuttingDown {
		return // the window is gone (closing) or never opened: a late update must not crash the program
	}
	mw.Synchronize(f)
}

func setStatus(s string) {
	if statusTE != nil {
		statusTE.SetText(s)
	}
}

func refreshAll() {
	updating = true
	for _, f := range refreshers {
		f()
	}
	updating = false
}

func with(f func(st *engine.State)) {
	eng.Lock()
	f(&eng.St)
	eng.Unlock()
}
func getst() engine.State {
	eng.Lock()
	s := eng.St
	eng.Unlock()
	return s
}
func locked(f func()) {
	eng.Lock()
	f()
	eng.Unlock()
}

// runDlg shows a modal dialog, then puts the focus back where it was before the dialog
// opened, so he lands on the button he pressed instead of on the instrument list.
func runDlg(dlg *walk.Dialog) int {
	var back walk.Window
	ui(func() { back = walk.FocusedWindow() })
	r := dlg.Run()
	if back != nil {
		ui(func() {
			if !back.IsDisposed() {
				_ = back.SetFocus()
			}
		})
	}
	return r
}

// failNames pulls the file names out of a loader log, so the startup note says which
// file failed instead of only "some file".
func failNames(log string) string {
	var out []string
	for _, line := range strings.Split(log, "\n") {
		l := strings.TrimSpace(line)
		if l == "" || (!strings.Contains(l, "فشل") && !strings.Contains(l, "ما قدرتش")) {
			continue
		}
		if i := strings.Index(l, ":"); i > 0 && strings.Contains(l[:i], ".") {
			l = strings.TrimSpace(l[:i])
		}
		if r := []rune(l); len(r) > 40 {
			l = string(r[:40])
		}
		out = append(out, l)
		if len(out) == 2 {
			break
		}
	}
	return strings.Join(out, "، ")
}

func speechLoop() {
	for {
		select {
		case m := <-eng.Msgs:
			speak(m)
			mm := m
			ui(func() { setStatus(mm) })
		case n := <-eng.Notes:
			speak(n)
		}
	}
}

// ---- accessibility ----

// accNames remembers the spoken name of every control, so F8 can say what has focus.
var accNames = map[walk.Window]string{}

// accLabel shortens a visible label to the setting's own name: everything before the first " (".
func accLabel(s string) string {
	if i := strings.Index(s, " ("); i > 0 {
		return s[:i]
	}
	return s
}

// nameAcc gives a control an MSAA name (what NVDA reads) and remembers it for F8.
func nameAcc(w walk.Window, name string) {
	if w == nil || name == "" {
		return
	}
	accNames[w] = name
	if aw, ok := w.(interface{ Accessibility() *walk.Accessibility }); ok {
		_ = aw.Accessibility().SetName(name)
	}
}

// hookEsc makes Escape return to a known place from anywhere in the main window.
func hookEsc(w walk.Window) {
	if w == nil || mw == nil || w.Form() == nil {
		return
	}
	if w.Form().Handle() != mw.Handle() {
		return // only the main window has a "home" to go back to; dialogs keep their own Escape
	}
	w.KeyDown().Attach(func(k walk.Key) {
		if k == walk.KeyEscape && padClose == nil {
			goHome()
		}
	})
}

// goHome is the one way back: first tab, focus on the instrument list, and it says so.
func goHome() {
	if tw == nil {
		return
	}
	tw.SetCurrentIndex(0)
	if instList != nil {
		instList.SetFocus()
	}
	locked(func() { eng.Say("رجعت لأول تبويب، المقام والآلة. التركيز على قايمة الآلات.") })
}

// whereAmI names the section and the control that has focus (F8 starts with this).
func whereAmI() string {
	s := ""
	if tw != nil && tw.CurrentIndex() >= 0 && tw.CurrentIndex() < tw.Pages().Len() {
		s = "إنت في تبويب " + tw.Pages().At(tw.CurrentIndex()).Title() + "."
	}
	if w := walk.FocusedWindow(); w != nil {
		if n, ok := accNames[w]; ok && n != "" {
			s += " التركيز على: " + n + "."
		}
	}
	if s == "" {
		return "الشاشة الرئيسية."
	}
	return s
}

// ---- widget helpers ----
func row(parent walk.Container, label string) *walk.Composite {
	c, _ := walk.NewComposite(parent)
	l := walk.NewHBoxLayout()
	l.SetMargins(walk.Margins{})
	c.SetLayout(l)
	lb, _ := walk.NewLabel(c)
	lb.SetText(label)
	l.SetStretchFactor(lb, 2)
	return c
}

func combo(parent walk.Container, label string, items []string, get func(st *engine.State) int, set func(st *engine.State, i int)) *walk.ComboBox {
	c := row(parent, label)
	cb, _ := walk.NewComboBox(c)
	cb.SetModel(items)
	c.Layout().(*walk.BoxLayout).SetStretchFactor(cb, 3)
	refreshers = append(refreshers, func() {
		s := getst()
		if v := get(&s); v >= 0 && cb.CurrentIndex() != v {
			cb.SetCurrentIndex(v)
		}
	})
	nameAcc(cb, accLabel(label))
	hookEsc(cb)
	cb.CurrentIndexChanged().Attach(func() {
		if updating {
			return
		}
		i := cb.CurrentIndex()
		if i >= 0 {
			with(func(st *engine.State) { set(st, i) })
		}
	})
	return cb
}

func check(parent walk.Container, label string, get func(st *engine.State) bool, set func(st *engine.State, v bool)) *walk.CheckBox {
	cb, _ := walk.NewCheckBox(parent)
	cb.SetText(label)
	refreshers = append(refreshers, func() {
		s := getst()
		if v := get(&s); cb.Checked() != v {
			cb.SetChecked(v)
		}
	})
	nameAcc(cb, label)
	hookEsc(cb)
	cb.CheckedChanged().Attach(func() {
		if updating {
			return
		}
		v := cb.Checked()
		with(func(st *engine.State) { set(st, v) })
	})
	return cb
}

func slider(parent walk.Container, label string, min, max int, get func(st *engine.State) int, set func(st *engine.State, v int)) *walk.Slider {
	c := row(parent, label)
	sl, _ := walk.NewSlider(c)
	sl.SetRange(min, max)
	c.Layout().(*walk.BoxLayout).SetStretchFactor(sl, 3)
	refreshers = append(refreshers, func() {
		s := getst()
		if v := get(&s); sl.Value() != v {
			sl.SetValue(v)
		}
	})
	nameAcc(sl, accLabel(label))
	hookEsc(sl)
	sl.ValueChanged().Attach(func() {
		if updating {
			return
		}
		v := sl.Value()
		with(func(st *engine.State) { set(st, v) })
	})
	return sl
}

func button(parent walk.Container, text string, f func()) *walk.PushButton {
	b, _ := walk.NewPushButton(parent)
	b.SetText(text)
	nameAcc(b, text)
	hookEsc(b)
	b.Clicked().Attach(f)
	return b
}

func infoBox(parent walk.Container, label string, text func() string) *walk.TextEdit {
	c := row(parent, label)
	te, _ := walk.NewTextEdit(c)
	te.SetReadOnly(true)
	c.Layout().(*walk.BoxLayout).SetStretchFactor(te, 3)
	te.SetMinMaxSize(walk.Size{Width: 0, Height: 56}, walk.Size{Width: 0, Height: 90})
	nameAcc(te, label)
	hookEsc(te)
	refreshers = append(refreshers, func() {
		if t := text(); te.Text() != t {
			te.SetText(t)
		}
	})
	return te
}

// page makes one tab whose content scrolls vertically. The MIDI page alone has around twenty
// controls, more than the window is tall: without this the controls below the fold were laid out
// past the bottom edge (focusable by Tab, but off the page).
func page(tw *walk.TabWidget, title string) walk.Container {
	p, _ := walk.NewTabPage()
	p.SetTitle(title)
	p.SetLayout(walk.NewVBoxLayout())
	tw.Pages().Add(p)
	sv, err := walk.NewScrollView(p)
	if err != nil || sv == nil {
		return p
	}
	sv.SetScrollbars(false, true)
	sv.SetLayout(walk.NewVBoxLayout())
	return sv
}

func names(f func() []string) []string { return f() }

func instNames() []string {
	var o []string
	for k, i := range visIdx {
		o = append(o, fmt.Sprintf("%d. %s", k+1, engine.Insts[i].Name))
	}
	return o
}

func runUI() {
	var err error
	var memItems []MenuItem
	for i := 0; i < 9; i++ {
		i := i
		k := walk.Key(int(walk.KeyF1) + i)
		memItems = append(memItems, Action{Text: fmt.Sprintf("افتح الذاكرة %d\tCtrl+F%d", i+1, i+1), Shortcut: Shortcut{Modifiers: walk.ModControl, Key: k}, OnTriggered: func() { memRecall(i) }})
	}
	for i := 0; i < 9; i++ {
		i := i
		k := walk.Key(int(walk.KeyF1) + i)
		memItems = append(memItems, Action{Text: fmt.Sprintf("احفظ في الذاكرة %d\tCtrl+Shift+F%d", i+1, i+1), Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: k}, OnTriggered: func() { memSave(i) }})
	}
	err = MainWindow{
		AssignTo: &mw,
		Title:    appName + " - " + appTagline,
		MinSize:  Size{Width: 560, Height: 640},
		Size:     Size{Width: 600, Height: 700},
		Layout:   VBox{},
		MenuItems: []MenuItem{
			Menu{Text: "م&لف", Items: []MenuItem{
				Action{Text: "استيراد إيقاع أو ستايل ياماها (STY)\tCtrl+F", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyF}, OnTriggered: func() { importDialog() }},
				Action{Text: "استيراد مجلد ستايلات ياماها كله\tCtrl+W", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyW}, OnTriggered: func() { importFolderDialog() }},
				Action{Text: "تصدير إيقاع (ملف أو WAV)\tCtrl+S", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyS}, OnTriggered: func() { exportDialog() }},
				Action{Text: "مسح إيقاع من إيقاعاتك", OnTriggered: func() { deleteRhythmDialog() }},
				Action{Text: "دوّر على آلة بالاسم\tCtrl+Shift+F", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyF}, OnTriggered: func() { instFinder() }},
				Action{Text: "الأغاني (حفظ وفتح مجموعة الذاكرات)\tCtrl+Shift+S", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyS}, OnTriggered: func() { songsDialog() }},
				Action{Text: "دواسة وأزرار MIDI (ربط الأجزاء)", OnTriggered: func() { midiMapDialog() }},
				Action{Text: "فتح مجلد الأصوات (WAV)", OnTriggered: func() { openSoundsFolder() }},
				Action{Text: "مستوى الصوت (الآلة) أهدى\tCtrl+Shift+Z", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyZ}, OnTriggered: func() { sndStep(-5) }},
				Action{Text: "مستوى الصوت (الآلة) أعلى\tCtrl+Shift+X", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyX}, OnTriggered: func() { sndStep(5) }},
				Action{Text: "مستوى الإيقاع كله أهدى\tCtrl+Shift+C", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyC}, OnTriggered: func() { rhyStep(-5) }},
				Action{Text: "مستوى الإيقاع كله أعلى\tCtrl+Shift+V", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyV}, OnTriggered: func() { rhyStep(5) }},
				Action{Text: "رجّع مستوى الصوت والإيقاع للأصل\tCtrl+Shift+Q", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyQ}, OnTriggered: func() { balReset() }},
				Action{Text: "الذاكرات (16): حفظ وفتح وتسمية ومسح\tCtrl+Shift+K", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyK}, OnTriggered: func() { memoryDialog() }},
				Action{Text: "جملة المالتي باد الحالية: شغّلها\tCtrl+Shift+U", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyU}, OnTriggered: func() { locked(func() { eng.PadPlay(eng.PadCur) }) }},
				Action{Text: "جملة المالتي باد اللي بعدها\tCtrl+Shift+I", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyI}, OnTriggered: func() { locked(func() { eng.PadStep(1) }) }},
				Action{Text: "جملة المالتي باد اللي قبلها\tCtrl+Shift+E", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyE}, OnTriggered: func() { locked(func() { eng.PadStep(-1) }) }},
				Action{Text: "أوقف جملة المالتي باد\tCtrl+Shift+A", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyA}, OnTriggered: func() { locked(func() { eng.PadStop() }) }},
				Action{Text: "الشمال بيعمل إيه (كورد أو آلة أو الاتنين)\tCtrl+Shift+8", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.Key8}, OnTriggered: func() { eng.SplitModeStep(); refreshAll() }},
				Action{Text: "آلة الشمال اللي بعدها\tCtrl+Shift+9", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.Key9}, OnTriggered: func() { eng.SplitInstStep(1); refreshAll() }},
				Action{Text: "آلة الشمال اللي قبلها\tCtrl+Shift+0", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.Key0}, OnTriggered: func() { eng.SplitInstStep(-1); refreshAll() }},
				Action{Text: "نقطة تقسيم MIDI نغمة لتحت\tCtrl+Shift+,", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyOEMComma}, OnTriggered: func() { eng.SplitPointStep(-1); refreshAll() }},
				Action{Text: "نقطة تقسيم MIDI نغمة لفوق\tCtrl+Shift+.", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyOEMPeriod}, OnTriggered: func() { eng.SplitPointStep(1); refreshAll() }},
				Action{Text: "أوكتاف الشمال أوطى\tCtrl+Shift+[", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyOEM4}, OnTriggered: func() { eng.SplitOctStep(-1); refreshAll() }},
				Action{Text: "أوكتاف الشمال أعلى\tCtrl+Shift+]", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyOEM6}, OnTriggered: func() { eng.SplitOctStep(1); refreshAll() }},
				Action{Text: "جمل المالتي باد (قايمة)...", OnTriggered: func() { padDialog() }},
				Action{Text: "الإعدادات الشاملة\tCtrl+Shift+Y", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyY}, OnTriggered: func() { settingsDialog() }},
				Action{Text: "غيّر اسم إيقاع اللوب الحالي\tCtrl+Shift+N", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyN}, OnTriggered: func() { renameLoopDialog() }},
				Action{Text: "إخفاء الإيقاعات التقليدية (يفضل المهرجانات واللوب) أو إظهارها", OnTriggered: func() { toggleHideRhy() }},
				Action{Text: "حالة ملفات SF2 (كام ملف اتقرا وليه فشل اللي فشل)", OnTriggered: func() { eng.Say(engine.SFSummary + " التفاصيل في Documents\\Organa\\Organa-soundfonts-log.txt") }},
				Action{Text: "بدّل بين لوبات وستايلات WAV والإيقاعات المدمجة\tF9", Shortcut: Shortcut{Key: walk.KeyF9}, OnTriggered: func() { switchRhyGroup() }},
				Action{Text: "بدّل بين الآلات الأصلية ومجموعة SF2\tCtrl+Shift+B", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyB}, OnTriggered: func() { switchGroup() }},
				Action{Text: "كيت إيقاع من SF2 (دم وتك وكا)", OnTriggered: func() { sfKitDialog() }},
				Action{Text: "ذيل أصوات SF2 (عادي، قصير، قصير جدا، أصلي)", OnTriggered: func() { cycleTail() }},
				Action{Text: "إزاي أضيف مكتبة أصوات؟ (شرح)", OnTriggered: func() { soundsGuide() }},
				Action{Text: "فتح مجلد SoundFonts (SF2)", OnTriggered: func() { openSFFolder() }},
				Action{Text: "خروج\tAlt+F4", OnTriggered: func() { mw.Close() }},
			}},
			Menu{Text: "&عزف", Items: []MenuItem{
				Action{Text: "وضع العزف\tF2", Shortcut: Shortcut{Key: walk.KeyF2}, OnTriggered: func() { playMode() }},
				Action{Text: "تشغيل أو إيقاف المرافقة\tF5", Shortcut: Shortcut{Key: walk.KeyF5}, OnTriggered: func() { locked(func() { eng.ToggleArranger(false) }) }},
				Action{Text: "فيل إن\tF6", Shortcut: Shortcut{Key: walk.KeyF6}, OnTriggered: func() { locked(func() { eng.RequestFill() }) }},
				Action{Text: "ختام\tF7", Shortcut: Shortcut{Key: walk.KeyF7}, OnTriggered: func() { locked(func() { eng.RequestEnding() }) }},
				Action{Text: "الإيقاع السابق\tF3", Shortcut: Shortcut{Key: walk.KeyF3}, OnTriggered: func() { stepRhythm(-1) }},
				Action{Text: "الإيقاع التالي\tF4", Shortcut: Shortcut{Key: walk.KeyF4}, OnTriggered: func() { stepRhythm(1) }},
				Action{Text: "الجزء أ\tCtrl+Shift+1", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.Key1}, OnTriggered: func() { locked(func() { eng.SetVariation("A") }) }},
				Action{Text: "الجزء ب\tCtrl+Shift+2", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.Key2}, OnTriggered: func() { locked(func() { eng.SetVariation("B") }) }},
				Action{Text: "الجزء ج\tCtrl+Shift+3", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.Key3}, OnTriggered: func() { locked(func() { eng.SetVariation("C") }) }},
				Action{Text: "الجزء د\tCtrl+Shift+4", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.Key4}, OnTriggered: func() { locked(func() { eng.SetVariation("D") }) }},
				Action{Text: "فيل (الستايل): الفيل التالي بالترتيب\tCtrl+Shift+5", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.Key5}, OnTriggered: func() { locked(func() { eng.CycleFill() }) }},
				Action{Text: "ختام (الستايل): اختار الختام 1 أو 2\tCtrl+Shift+7", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.Key7}, OnTriggered: func() { locked(func() { eng.CycleEnd() }) }},
				Action{Text: "إنترو (الستايل): اختار الإنترو قبل البداية\tCtrl+Shift+6", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.Key6}, OnTriggered: func() { locked(func() { eng.CycleIntro() }) }},
				Action{Text: "ميترونوم\tCtrl+Shift+M", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyM}, OnTriggered: func() { locked(func() { eng.ToggleMetro() }) }},
				Action{Text: "اضبط السرعة بالنقر\tCtrl+Shift+Space", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeySpace}, OnTriggered: func() { locked(func() { eng.TapTempo(float64(time.Now().UnixNano()) / 1e9) }); refreshAll() }},
				Action{Text: "أسرع 5 نبضات\tCtrl+Shift+Up", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyUp}, OnTriggered: func() { stepTempo(5) }},
				Action{Text: "أبطأ 5 نبضات\tCtrl+Shift+Down", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyDown}, OnTriggered: func() { stepTempo(-5) }},
				Action{Text: "ترانسبوز نصف تون تحت\tCtrl+[", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyOEM4}, OnTriggered: func() { stepTrans(-1) }},
				Action{Text: "ترانسبوز نصف تون فوق\tCtrl+]", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyOEM6}, OnTriggered: func() { stepTrans(1) }},
				Action{Text: "لمسة بشرية شغالة أو مقفولة\tCtrl+H", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyH}, OnTriggered: func() { toggleHuman() }},
				Action{Text: "برطمنتو شغال أو مقفول\tCtrl+P", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyP}, OnTriggered: func() { togglePort() }},
				Action{Text: "اقرأ الحالة كاملة، ومكان التركيز\tF8", Shortcut: Shortcut{Key: walk.KeyF8}, OnTriggered: func() { locked(func() { eng.Say(whereAmI() + " " + eng.StateText()) }) }},
				Action{Text: "اقرأ نمط الإيقاع الحالي بالكلام\tNumpad3", OnTriggered: func() { speakRhythmPattern() }},
				Action{Text: "الذاكرة اللي بعدها\tCtrl+PageDown", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyNext}, OnTriggered: func() { stepMem(1) }},
				Action{Text: "الذاكرة اللي قبلها\tCtrl+PageUp", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyPrior}, OnTriggered: func() { stepMem(-1) }},
			}},
			Menu{Text: "&ضبط سريع", Items: []MenuItem{
				Action{Text: "الآلة السابقة\tCtrl+Up", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyUp}, OnTriggered: func() { stepInst(-1) }},
				Action{Text: "الآلة اللي بعدها\tCtrl+Down", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyDown}, OnTriggered: func() { stepInst(1) }},
				Action{Text: "المقام السابق\tCtrl+Left", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyLeft}, OnTriggered: func() { stepMaqam(-1) }},
				Action{Text: "المقام اللي بعده\tCtrl+Right", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyRight}, OnTriggered: func() { stepMaqam(1) }},
			}},
			Menu{Text: "&تسجيل وتحرير", Items: []MenuItem{
				Action{Text: "محرر الإيقاع المباشر\tCtrl+E", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyE}, OnTriggered: func() { goEditor() }},
				Action{Text: "تعديل ضربات إيقاع محفوظ", OnTriggered: func() { stepEditDialog() }},
				Action{Text: "تسجيل الأداء (ابدأ أو وقّف)\tCtrl+Shift+R", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyR}, OnTriggered: func() { toggleRecord() }},
				Action{Text: "تشغيل آخر تسجيل أو إيقافه\tCtrl+Shift+P", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyP}, OnTriggered: func() { togglePlayLast() }},
				Action{Text: "تسجيل الأداء بعد عد تنازلي أربع نبضات\tNumpad4", OnTriggered: func() { startRecordCountIn() }},
			}},
			Menu{Text: "&انتقال", Items: []MenuItem{
				Action{Text: "اذهب لقايمة الآلات\tCtrl+I", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyI}, OnTriggered: func() { gotoTab(0, instList) }},
				Action{Text: "دوّر على مقام بالاسم\tCtrl+Shift+H", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyH}, OnTriggered: func() { maqFinder() }},
				Action{Text: "اذهب للمقام\tCtrl+M", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyM}, OnTriggered: func() { gotoTab(0, maqCombo) }},
				Action{Text: "اذهب للإيقاع\tCtrl+R", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyR}, OnTriggered: func() { gotoTab(2, rhyCombo) }},
				Action{Text: "اذهب للسرعة\tCtrl+T", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.KeyT}, OnTriggered: func() { gotoTab(2, tempoNE) }},
				Action{Text: "تبويب المقام والآلة\tCtrl+1", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.Key1}, OnTriggered: func() { gotoTab(0, nil) }},
				Action{Text: "تبويب تسجيل الأرغن\tCtrl+2", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.Key2}, OnTriggered: func() { gotoTab(1, nil) }},
				Action{Text: "تبويب الإيقاع\tCtrl+3", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.Key3}, OnTriggered: func() { gotoTab(2, nil) }},
				Action{Text: "تبويب المرافقة\tCtrl+4", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.Key4}, OnTriggered: func() { gotoTab(3, nil) }},
				Action{Text: "تبويب الطبقات والمستويات\tCtrl+5", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.Key5}, OnTriggered: func() { gotoTab(4, nil) }},
				Action{Text: "تبويب الصوت والإعلانات\tCtrl+6", Shortcut: Shortcut{Modifiers: walk.ModControl, Key: walk.Key6}, OnTriggered: func() { gotoTab(5, nil) }},
			}},
			Menu{Text: "&ذاكرات الأداء", Items: memItems},
			Menu{Text: "ال&مستمع الذكي", Items: []MenuItem{
				Action{Text: "إيه المقام اللي بلعبه\tCtrl+Shift+D", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyD}, OnTriggered: func() { eng.SayMaqamGuess() }},
				Action{Text: "اضبط المقام على اللي اتعرف\tCtrl+Shift+J", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyJ}, OnTriggered: func() { eng.AdoptGuess(); ui(func() { refreshAll() }) }},
				Action{Text: "المستمع (مقفول، تلميحات، يتبعني)\tCtrl+Shift+L", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyL}, OnTriggered: func() { eng.CycleListener() }},
				Action{Text: "إرشاد للارتجال\tCtrl+Shift+G", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyG}, OnTriggered: func() { eng.Say(eng.GuideText()) }},
				Action{Text: "اضبط السرعة على عزفي\tCtrl+Shift+T", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyT}, OnTriggered: func() { eng.TempoFromPlaying(); ui(func() { refreshAll() }) }},
				Action{Text: "درون يتبع المقام (شغّل أو وقّف)\tCtrl+Shift+O", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyO}, OnTriggered: func() { toggleDrone() }},
			}},
			Menu{Text: "&مساعدة", Items: []MenuItem{
				Action{Text: "جولة سريعة (ترحيب)", OnTriggered: func() { locked(func() { eng.Say(tourText) }) }},
				Action{Text: "عن البرنامج", OnTriggered: func() { walk.MsgBox(mw, appName, aboutText(), walk.MsgBoxIconInformation) }},
				Action{Text: "تقرير فني (لو حصلت مشكلة، ابعته للمطور)", OnTriggered: func() { techReport() }},
				Action{Text: "دليل المساعدة\tF1", Shortcut: Shortcut{Key: walk.KeyF1}, OnTriggered: func() { showHelp(mw) }},
				Action{Text: "قايمة الاختصارات\tShift+F1", Shortcut: Shortcut{Modifiers: walk.ModShift, Key: walk.KeyF1}, OnTriggered: func() { showShortcuts(mw) }},
				Action{Text: "إيه الشغال دلوقتي\tCtrl+Shift+W", Shortcut: Shortcut{Modifiers: walk.ModControl | walk.ModShift, Key: walk.KeyW}, OnTriggered: func() { locked(func() { eng.Say(eng.NowText()) }) }},
			}},
		},
		StatusBarItems: []StatusBarItem{
			{AssignTo: &sbNow, Text: "طرب", Width: 520},
		},
	}.Create()
	if err != nil {
		walk.MsgBox(nil, appName, "ما قدرتش أفتح النافذة: "+err.Error(), walk.MsgBoxIconError)
		return
	}
	buildUI()
	applyFontSize(curFontSize())
	refreshers = append(refreshers, func() {
		eng.Lock()
		t := eng.NowText()
		eng.Unlock()
		if sbNow != nil && sbNow.Text() != t {
			sbNow.SetText(t)
		}
	})
	refreshAll()
	go speechLoop()
	go audioWatch(audioInitErr, audioMs)
	go midiWatch()
	go midiAutoOpen()
	go func() {
		var last string
		for range time.Tick(400 * time.Millisecond) {
			s := getst()
			sig := fmt.Sprint(s.RhythmOn, s.Variation, s.Rhy, s.Bpm, s.Sync, s.BassInst, s.ChordInst, s.ChordDeg)
			if sig != last {
				last = sig
				ui(func() { refreshAll() })
			}
		}
	}()
	if nvdaLoaded {
		// The greeting used to fire before the window was even up, so it talked over NVDA's
		// announcement of the first tab. Wait for that to finish, and stay quiet if he has
		// already moved somewhere else.
		go func() {
			time.Sleep(1200 * time.Millisecond)
			var base walk.Window
			ui(func() { base = walk.FocusedWindow() })
			if base == nil {
				return
			}
			time.Sleep(1300 * time.Millisecond)
			moved := false
			ui(func() { moved = walk.FocusedWindow() != base })
			if moved {
				return
			}
			locked(func() { eng.Say(startupMessage()) })
		}()
	}
	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		go shutdownAndExit()
	})
	mw.Run()
}

var sbNow *walk.StatusBarItem

var (
	tw       *walk.TabWidget
	instList *walk.ListBox
	maqCombo *walk.ComboBox
	rhyCombo *walk.ComboBox
	tempoNE  *walk.NumberEdit
)

func stepInst(d int) {
	locked(func() {
		eng.St.Inst = engine.StepVisible(eng.St.Inst, d)
		eng.Say(engine.Insts[eng.St.Inst].Name)
	})
	ui(func() { refreshAll() })
}

func stepMaqam(d int) {
	n := len(engine.Maqams)
	locked(func() {
		eng.St.Maqam = (eng.St.Maqam + n + d) % n
		eng.Say("المقام " + engine.Maqams[eng.St.Maqam].Name)
	})
	ui(func() { refreshAll() })
}

func stepTempo(d int) {
	locked(func() {
		b := eng.St.Bpm + d
		if b < 30 {
			b = 30
		}
		if b > 240 {
			b = 240
		}
		eng.St.Bpm = b
		eng.Say(fmt.Sprintf("السرعة %d", b))
	})
	ui(func() { refreshAll() })
}

var (
	padClose    func()
	pendingJump func()
)

// leavePlay closes play mode and then runs f in normal UI mode.
func leavePlay(f func()) {
	pendingJump = f
	if padClose != nil {
		padClose()
	}
}

var portLast = 4

func togglePort() {
	locked(func() {
		if eng.St.Port > 0 {
			portLast = eng.St.Port
			eng.St.Port = 0
			eng.Say("البرطمنتو: مقفول")
		} else {
			eng.St.Port = portLast
			eng.Say(fmt.Sprintf("البرطمنتو: شغال، مستوى %d", portLast))
		}
	})
	ui(func() { refreshAll() })
}

var humanLast = 4

func toggleHuman() {
	locked(func() {
		if eng.St.Human > 0 {
			humanLast = eng.St.Human
			eng.St.Human = 0
			eng.Say("اللمسة البشرية: مقفولة")
		} else {
			eng.St.Human = humanLast
			eng.Say(fmt.Sprintf("اللمسة البشرية: شغالة، مستوى %d", humanLast))
		}
	})
	ui(func() { refreshAll() })
}

func gotoTab(i int, w walk.Window) {
	if tw == nil || i < 0 || i >= tw.Pages().Len() {
		return
	}
	tw.SetCurrentIndex(i)
	if w != nil {
		w.SetFocus()
		return
	}
	// Ctrl+1..6 used to change the page and leave the focus behind on a hidden control, silently.
	// Focus the tab strip itself, so NVDA reads the new section and the keyboard is really there.
	tw.SetFocus()
}

// padCtrl: Ctrl combos inside play mode (letters stay free for playing).
func padCtrl(code string, shift bool) bool {
	switch code {
	case "ArrowUp":
		if shift {
			stepTempo(5)
		} else {
			stepInst(-1)
		}
	case "ArrowDown":
		if shift {
			stepTempo(-5)
		} else {
			stepInst(1)
		}
	case "ArrowLeft":
		stepMaqam(-1)
	case "ArrowRight":
		stepMaqam(1)
	case "Space":
		if shift {
			locked(func() { eng.TapTempo(float64(time.Now().UnixNano()) / 1e9) })
			ui(func() { refreshAll() })
			return true
		}
		locked(func() { eng.ToggleRhythmNoIntro() })
	case "KeyH":
		toggleHuman()
	case "KeyP":
		if shift {
			togglePlayLast()
			return true
		}
		togglePort()
	case "Digit1", "Digit2", "Digit3", "Digit4", "Digit5", "Digit6", "Digit7":
		n := int(code[5] - '1')
		if shift {
			if n < 4 {
				v := string(rune('A' + n))
				locked(func() { eng.SetVariation(v) })
			} else if n == 4 {
				locked(func() { eng.CycleFill() })
			} else if n == 5 {
				locked(func() { eng.CycleIntro() })
			} else if n == 6 {
				locked(func() { eng.CycleEnd() })
			}
			return true
		}
		leavePlay(func() { gotoTab(n, nil) })
	case "KeyI":
		if shift {
			locked(func() { eng.PadStep(1) })
			return true
		}
		leavePlay(func() { gotoTab(0, instList) })
	case "KeyM":
		if shift {
			locked(func() { eng.ToggleMetro() })
			return true
		}
		leavePlay(func() { gotoTab(0, maqCombo) })
	case "KeyE":
		if shift {
			locked(func() { eng.PadStep(-1) })
			return true
		}
		leavePlay(func() { openEditor() })
	case "KeyU":
		if !shift {
			return false
		}
		locked(func() { eng.PadPlay(eng.PadCur) })
	case "KeyA":
		if !shift {
			return false
		}
		locked(func() { eng.PadStop() })
	case "Digit8", "Digit9", "Digit0":
		if !shift {
			return false
		}
		switch code {
		case "Digit8":
			eng.SplitModeStep()
		case "Digit9":
			eng.SplitInstStep(1)
		default:
			eng.SplitInstStep(-1)
		}
		ui(func() { refreshAll() })
	case "Comma", "Period":
		if !shift {
			return false
		}
		d := -1
		if code == "Period" {
			d = 1
		}
		eng.SplitPointStep(d)
		ui(func() { refreshAll() })
	case "BracketLeft", "BracketRight":
		d := -1
		if code == "BracketRight" {
			d = 1
		}
		if shift {
			eng.SplitOctStep(d)
			return true
		}
		stepTrans(d)
	case "Backslash":
		with(func(st *engine.State) { st.Trans = 0 })
		eng.Say("الترانسبوز: صفر")
		ui(func() { refreshAll() })
	case "KeyR":
		if shift {
			toggleRecord()
			return true
		}
		leavePlay(func() { gotoTab(2, rhyCombo) })
	case "F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9":
		n := int(code[1] - '1')
		if shift {
			memSave(n)
		} else {
			memRecall(n)
		}
	case "KeyT":
		if shift {
			eng.TempoFromPlaying()
			ui(func() { refreshAll() })
			return true
		}
		leavePlay(func() { gotoTab(2, tempoNE) })
	case "KeyZ":
		if !shift {
			return false
		}
		sndStep(-5)
	case "KeyX":
		if !shift {
			return false
		}
		sndStep(5)
	case "KeyC":
		if !shift {
			return false
		}
		rhyStep(-5)
	case "KeyV":
		if !shift {
			return false
		}
		rhyStep(5)
	case "KeyQ":
		if !shift {
			return false
		}
		balReset()
	case "KeyK":
		if !shift {
			return false
		}
		leavePlay(memoryDialog)
	case "KeyY":
		if !shift {
			return false
		}
		leavePlay(settingsDialog)
	case "KeyN":
		if !shift {
			return false
		}
		leavePlay(renameLoopDialog)
	case "KeyB":
		if !shift {
			return false
		}
		switchGroup()
	case "KeyD":
		if !shift {
			return false
		}
		eng.SayMaqamGuess()
	case "KeyJ":
		if !shift {
			return false
		}
		eng.AdoptGuess()
		ui(func() { refreshAll() })
	case "KeyL":
		if !shift {
			return false
		}
		eng.CycleListener()
	case "KeyG":
		if !shift {
			return false
		}
		eng.Say(eng.GuideText())
	case "KeyO":
		if !shift {
			return false
		}
		toggleDrone()
	default:
		return false
	}
	return true
}

func goEditor() {
	if padClose != nil {
		leavePlay(openEditor)
	} else {
		openEditor()
	}
}

func stepTrans(d int) {
	locked(func() {
		t := eng.St.Trans + d
		if t < -12 {
			t = -12
		}
		if t > 12 {
			t = 12
		}
		eng.St.Trans = t
		eng.Say(fmt.Sprintf("الترانسبوز %d نصف تون", t))
	})
	ui(func() { refreshAll() })
}

func stepRhythm(d int) {
	locked(func() { eng.ChangeRhythm(engine.StepRhy(eng.St.Rhy, d)) })
}

func buildUI() {
	refreshers = append(refreshers, func() {
		if engine.RhyGroup != lastRhyG {
			lastRhyG = engine.RhyGroup
			refreshRhythmList()
		}
	})
	top, _ := walk.NewComposite(mw)
	top.SetLayout(walk.NewVBoxLayout())
	button(top, "وضع العزف (F2): الكيبورد بيعزف نغمات", playMode)
	tw, _ = walk.NewTabWidget(mw)
	nameAcc(tw, "تبويبات الشاشة الرئيسية")
	hookEsc(tw)

	// --- page 1: maqam and instrument
	p1 := page(tw, "المقام والآلة")
	var maq []string
	for i, m := range engine.Maqams {
		maq = append(maq, fmt.Sprintf("%d. %s", i+1, m.Name))
	}
	maqCombo = combo(p1, "المقام", maq, func(s *engine.State) int { return s.Maqam }, func(s *engine.State, i int) { s.Maqam = i })
	combo(p1, "النغمة الأساسية (القرار)", engine.StepNames, func(s *engine.State) int { return s.Tonic }, func(s *engine.State, i int) { s.Tonic = i })
	combo(p1, "الأوكتاف", []string{"تحت بأوكتافين", "تحت بأوكتاف", "عادي", "فوق بأوكتاف", "فوق بأوكتافين"}, func(s *engine.State) int { return s.Octave + 2 }, func(s *engine.State, i int) { s.Octave = i - 2 })
	combo(p1, "نظام الكيبورد", []string{"درجات المقام (الكيبورد بيتظبط على المقام)", "كروماتيك (بيانو نص تون، وShift ينزل ربع تون)"}, func(s *engine.State) int {
		if s.Mode == "maqam" {
			return 0
		}
		return 1
	}, func(s *engine.State, i int) {
		if i == 0 {
			s.Mode = "maqam"
		} else {
			s.Mode = "chromatic"
		}
	})
	{
		l, _ := walk.NewLabel(p1)
		l.SetText("قايمة الآلات (اتحرك بالأسهم، الآلة بتتفعّل فورًا، وبعدها F2 واعزف):")
		instList, _ = walk.NewListBox(p1)
		instList.SetModel(instNames())
		instList.SetMinMaxSize(walk.Size{Height: 120}, walk.Size{})
		nameAcc(instList, "قايمة الآلات")
		refreshers = append(refreshers, func() {
			s := getst()
			if s.Inst >= 0 && s.Inst < len(engine.Insts) && !engine.InstVisible(s.Inst) {
				fixHiddenInst()
				instList.SetModel(instNames())
			}
			if p := visPos(s.Inst); p >= 0 && instList.CurrentIndex() != p {
				instList.SetCurrentIndex(p)
			}
		})
		instList.CurrentIndexChanged().Attach(func() {
			if updating {
				return
			}
			if i := instList.CurrentIndex(); i >= 0 && i < len(visIdx) {
				with(func(st *engine.State) { st.Inst = visIdx[i] })
			}
		})
	}
	{
		s1 := slider(p1, "مستوى صوت الآلة (0 لـ 100)", 0, 100, func(s *engine.State) int { return s.Vol }, func(s *engine.State, v int) { s.Vol = v })
		s1.Accessibility().SetName("مستوى صوت الآلة")
		s2 := slider(p1, "مستوى الإيقاع كله (طقم وباص وكوردات، 0 لـ 100)", 0, 100, func(s *engine.State) int { return s.Rvol }, func(s *engine.State, v int) { s.Rvol = v })
		s2.Accessibility().SetName("مستوى الإيقاع كله")
		s1.SetLineSize(5)
		s2.SetLineSize(5)
		button(p1, "رجّع مستوى الصوت والإيقاع للأصل", balReset)
	}
	var hn []string
	for _, k := range engine.HarmOrder {
		hn = append(hn, engine.Harms[k].Name)
	}
	combo(p1, "هارموني مع النغمة (كوردات)", hn, func(s *engine.State) int { return idxOf(engine.HarmOrder, s.Harm) }, func(s *engine.State, i int) { s.Harm = engine.HarmOrder[i] })
	slider(p1, "برطمنتو: انزلاق النغمة بين النغمات (0 بدون، 10 أبطأ)", 0, 10, func(s *engine.State) int { return s.Port }, func(s *engine.State, v int) { s.Port = v })
	infoBox(p1, "نغمات المقام", func() string { return "نغمات المقام: " + eng.ScaleText() })
	button(p1, "نغمة تجربة", testNote)

	// --- page 2: organ registration
	p2 := page(tw, "تسجيل الأرغن")
	combo(p2, "تسجيل جاهز", engine.PresetNames, func(s *engine.State) int { return idxOf(engine.PresetOrder, s.Preset) }, func(s *engine.State, i int) {
		k := engine.PresetOrder[i]
		s.Preset = k
		if k != "custom" {
			s.Bars = engine.Presets[k]
		}
	})
	for i := range engine.DrawbarNames {
		i := i
		slider(p2, engine.DrawbarNames[i], 0, 8, func(s *engine.State) int { return s.Bars[i] }, func(s *engine.State, v int) { s.Bars[i] = v; s.Preset = "custom" })
	}
	check(p2, "اهتزاز للأرغن (فيبراتو)", func(s *engine.State) bool { return s.Vib }, func(s *engine.State, v bool) { s.Vib = v })

	// --- page 3: rhythm
	p3 := page(tw, "الإيقاع")
	rn := rhythmNames()
	rhyCombo = combo(p3, "الإيقاع (الستايل)", rn, func(s *engine.State) int { return rhyPos(s.Rhy) }, func(s *engine.State, i int) {
		if i < len(rhyVis) {
			eng.SetRhythm(rhyVis[i])
		}
	})
	infoBox(p3, "نمط الإيقاع", func() string {
		r := eng.Rhythm()
		return "نمط الإيقاع " + r.Name + " " + r.Meter + ": " + eng.RhythmWords(r) + "."
	})
	// tempo
	{
		c := row(p3, "السرعة (نبضة في الدقيقة)")
		ne, _ := walk.NewNumberEdit(c)
		tempoNE = ne
		nameAcc(ne, "السرعة")
		hookEsc(ne)
		ne.SetDecimals(0)
		ne.SetRange(30, 240)
		ne.SetValue(100)
		c.Layout().(*walk.BoxLayout).SetStretchFactor(ne, 3)
		refreshers = append(refreshers, func() {
			s := getst()
			if ne.Value() != float64(s.Bpm) {
				ne.SetValue(float64(s.Bpm))
			}
		})
		ne.ValueChanged().Attach(func() {
			if updating {
				return
			}
			v := int(ne.Value())
			with(func(st *engine.State) { st.Bpm = v })
		})
	}
	var kn []string
	for _, k := range engine.Kits {
		kn = append(kn, k.Name)
	}
	combo(p3, "آلة الإيقاع", kn, func(s *engine.State) int { return s.Kit }, func(s *engine.State, i int) { s.Kit = i })
	combo(p3, "شكل السقفة في المهرجانات", engine.ClapModes, func(s *engine.State) int { return s.ClapMode }, func(s *engine.State, i int) { s.ClapMode = i })
	slider(p3, "لمسة بشرية للإيقاع (0 بدون، 10 أقوى)", 0, 10, func(s *engine.State) int { return s.Human }, func(s *engine.State, v int) { s.Human = v })
	var accBtn *walk.PushButton
	accBtn = button(p3, "تشغيل المرافقة", func() { locked(func() { eng.ToggleArranger(false) }) })
	refreshers = append(refreshers, func() {
		s := getst()
		t := "تشغيل المرافقة"
		if s.RhythmOn {
			t = "إيقاف المرافقة"
		}
		if accBtn.Text() != t {
			accBtn.SetText(t)
		}
	})
	button(p3, "مقدمة وبدء", func() {
		locked(func() {
			if !eng.St.RhythmOn {
				eng.StartArranger(true, true)
				eng.Say("مقدمة ثم " + engine.VarNames[eng.St.Variation])
			}
		})
	})
	vb := map[string]*walk.PushButton{}
	vtxt := map[string]string{"A": "الجزء الرئيسي أ", "B": "الجزء الرئيسي ب", "C": "الجزء الرئيسي ج", "D": "الجزء الرئيسي د"}
	for _, v := range []string{"A", "B", "C", "D"} {
		v := v
		vb[v] = button(p3, vtxt[v], func() { locked(func() { eng.SetVariation(v) }) })
	}
	refreshers = append(refreshers, func() {
		s := getst()
		for k, b := range vb {
			t := vtxt[k]
			if s.Variation == k {
				t += " (الحالي)"
			}
			if b.Text() != t {
				b.SetText(t)
			}
		}
	})
	button(p3, "فيل إن", func() { locked(func() { eng.RequestFill() }) })
	button(p3, "ختام", func() { locked(func() { eng.RequestEnding() }) })

	// --- page 4: accompaniment
	p4 := page(tw, "المرافقة")
	check(p4, "بدء متزامن (المرافقة تبدأ مع أول نغمة)", func(s *engine.State) bool { return s.Sync }, func(s *engine.State, v bool) { s.Sync = v })
	combo(p4, "مصدر الكورد", engine.ChordModeList, func(s *engine.State) int { return idxOf(engine.ChordOrder, s.ChordMode) }, func(s *engine.State, i int) { s.ChordMode = engine.ChordOrder[i] })
	combo(p4, "نمط الكوردات", []string{"ضربة كورد على كل تك", "كورد ممدود"}, func(s *engine.State) int {
		if s.ChordPat == "tak" {
			return 0
		}
		return 1
	}, func(s *engine.State, i int) {
		if i == 0 {
			s.ChordPat = "tak"
		} else {
			s.ChordPat = "hold"
		}
	})
	var dn []string
	for _, n := range engine.Numerals {
		dn = append(dn, "الدرجة "+n)
	}
	combo(p4, "درجة الكورد الحالية", dn, func(s *engine.State) int { return s.ChordDeg - 1 }, func(s *engine.State, i int) { s.ChordDeg = i + 1 })
	check(p4, "إيقاع", func(s *engine.State) bool { return s.PDrums }, func(s *engine.State, v bool) { s.PDrums = v })
	check(p4, "باص", func(s *engine.State) bool { return s.PBass }, func(s *engine.State, v bool) { s.PBass = v })
	check(p4, "كوردات", func(s *engine.State) bool { return s.PChord }, func(s *engine.State, v bool) { s.PChord = v })
	combo(p4, "آلة الباص", allNames(), func(s *engine.State) int { return allPos(s.BassInst) }, func(s *engine.State, i int) {
		if i < len(engine.Insts) {
			s.BassInst = i
		}
	})
	combo(p4, "آلة الدرون", allNames(), func(s *engine.State) int { return allPos(s.DroneInst) }, func(s *engine.State, i int) {
		if i < len(engine.Insts) {
			s.DroneInst = i
		}
	})
	combo(p4, "آلة الكوردات", allNames(), func(s *engine.State) int { return allPos(s.ChordInst) }, func(s *engine.State, i int) {
		if i < len(engine.Insts) {
			s.ChordInst = i
		}
	})
	check(p4, "مقدمة عند البدء", func(s *engine.State) bool { return s.Intro }, func(s *engine.State, v bool) { s.Intro = v })
	check(p4, "فيل إن تلقائي عند تغيير الجزء", func(s *engine.State) bool { return s.AutoFill }, func(s *engine.State, v bool) { s.AutoFill = v })

	// --- page 5: layers and levels
	p5 := page(tw, "الطبقات والمستويات")
	for _, g := range engine.LayerGroups {
		g := g
		check(p5, g.Name, func(s *engine.State) bool { return s.GroupOn(g.ID) }, func(s *engine.State, v bool) { *s.GroupPtr(g.ID) = v })
	}

	// --- page 6: sound and announcements
	p6 := page(tw, "الصوت والإعلانات")
	slider(p6, "صدى (ريفيرب)", 0, 10, func(s *engine.State) int { return s.Rev }, func(s *engine.State, v int) { s.Rev = v })
	slider(p6, "درون (نغمة ممدودة بتتبع المقام)", 0, 10, func(s *engine.State) int { return s.Drone }, func(s *engine.State, v int) { s.Drone = v })
	slider(p6, "كورس (chorus)", 0, 10, func(s *engine.State) int { return s.Chorus }, func(s *engine.State, v int) { s.Chorus = v })
	combo(p6, "إعلان النغمات بالصوت", []string{"بدون", "اسم النغمة", "اسم النغمة ورقم الدرجة"}, func(s *engine.State) int {
		switch s.Ann {
		case "off":
			return 0
		case "name":
			return 1
		}
		return 2
	}, func(s *engine.State, i int) { s.Ann = []string{"off", "name", "degree"}[i] })
	button(p6, "نغمة تجربة بالصدى والكورس", testNote)

	// --- page 7: MIDI, recording, memories
	p7 := page(tw, "MIDI وتسجيل وذاكرات")
	buildMidiPage(p7)

	// status line
	l, _ := walk.NewLabel(mw)
	l.SetText("الحالة (آخر رسالة):")
	// A label, not a read-only text box: a text box took focus in the Tab order and NVDA re-read it on
	// every new message, on top of the message already being spoken.
	statusTE, _ = walk.NewLabel(mw)
	statusTE.SetText("جاهز. اضغط F2 لوضع العزف أو F1 للمساعدة.")
}

func idxOf(a []string, s string) int {
	for i, x := range a {
		if x == s {
			return i
		}
	}
	return 0
}

func testNote() {
	locked(func() {
		if r, ok := eng.St.ResolveKey("KeyA", false); ok {
			eng.StartKeyPublic("test", r)
		}
	})
	time.AfterFunc(700*time.Millisecond, func() { eng.KeyUp("test") })
}

// ---------- play mode ----------
// F-row in play mode: key -> action. Change only this table to remap.
var padFMap = map[string]string{
	"F1": "toggle", "F2": "intro1", "F3": "intro2", "F4": "intro3",
	"F5": "var1", "F6": "var2", "F7": "var3", "F8": "var4",
	"F9": "break", "F10": "end1", "F11": "end2", "F12": "end3",
}

func runPadAction(act string) {
	locked(func() {
		switch act {
		case "toggle":
			eng.ToggleRhythmNoIntro()
		case "intro1", "intro2", "intro3":
			eng.PlayIntro(int(act[5] - '0'))
		case "var1", "var2", "var3", "var4":
			eng.PlayVariation(int(act[3] - '0'))
		case "break":
			eng.BreakNow()
		case "end1", "end2", "end3":
			eng.PlayEnding(int(act[3] - '0'))
		}
	})
}

func playMode() {
	dlg, err := walk.NewDialog(mw)
	if err != nil {
		return
	}
	dlg.SetTitle("وضع العزف")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 420, Height: 160}, walk.Size{})
	pad, _ := walk.NewPushButton(dlg)
	pad.SetText("منطقة العزف. كل الحروف بتعزف نغمات. Escape للخروج. Backquote لسماع الحالة. Shift+F1 للمساعدة. F1 لـ F12 تحكم في الإيقاع.")
	eng.Lock()
	eng.StopAll()
	eng.Unlock()
	padClose = func() { win.PostMessage(dlg.Handle(), win.WM_CLOSE, 0, 0) }
	subclassPad(pad.Handle(), func(code string, shift, repeat bool) bool {
		// Two single numpad keys: hear the rhythm in words, and record after a count-in.
		switch code {
		case "Numpad3":
			if !repeat {
				speakRhythmPattern()
			}
			return true
		case "Numpad4":
			if !repeat {
				startRecordCountIn()
			}
			return true
		}
		// A key the user picked for the wheel keeps its wheel job, even where the F-row has a rhythm action.
		if isWheelKeyCode(code) {
			return eng.KeyDown(code, shift, repeat)
		}
		switch code {
		case "F1", "F2", "F3", "F4", "F5", "F6", "F7", "F8", "F9", "F10", "F11", "F12":
			if repeat {
				return true
			}
			if code == "F1" && shift {
				showHelp(dlg)
				pad.SetFocus()
			} else if act, ok := padFMap[code]; ok {
				runPadAction(act)
			}
			return true
		}
		return eng.KeyDown(code, shift, repeat)
	}, func(code string) { eng.KeyUp(code) },
		func() { win.PostMessage(dlg.Handle(), win.WM_CLOSE, 0, 0) },
		func() { locked(func() { eng.StopAll() }) })
	locked(func() { eng.Say("وضع العزف شغال. Escape للقوائم. Shift+F1 مساعدة.") })
	pad.SetFocus()
	runDlg(dlg)
	padClose = nil
	locked(func() {
		eng.StopAll()
		extra := ""
		if eng.St.RhythmOn {
			extra = " الإيقاع لسه شغال."
		}
		eng.Say("خرجت من وضع العزف." + extra + " دلوقتي في القوائم. F2 للرجوع للعزف.")
	})
	refreshAll()
	if f := pendingJump; f != nil {
		pendingJump = nil
		ui(f)
	}
}

// ---------- help ----------
func showHelp(owner walk.Form) {
	dlg, err := walk.NewDialog(owner)
	if err != nil {
		return
	}
	dlg.SetTitle("المساعدة")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 560, Height: 480}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("دليل المساعدة (اقرأه بالأسهم، Escape للإغلاق):")
	te, _ := walk.NewTextEditWithStyle(dlg, win.WS_VSCROLL)
	te.SetReadOnly(true)
	te.SetText(helpText)
	var cb *walk.PushButton
	cb, _ = walk.NewPushButton(dlg)
	cb.SetText("إغلاق")
	cb.Clicked().Attach(func() { dlg.Accept() })
	dlg.SetCancelButton(cb)
	dlg.SetDefaultButton(cb)
	te.SetFocus()
	runDlg(dlg)
}

// showShortcuts lists the shortcuts by menu, in a read-only box.
func showShortcuts(owner walk.Form) {
	var sb strings.Builder
	// Read from the real menu bar, so this list can never promise a shortcut that is not there or miss one that is.
	if m := mw.Menu(); m != nil {
		for _, line := range menuLines(m, 0) {
			sb.WriteString(line + "\r\n")
		}
	}
	sb.WriteString("\r\nفي وضع العزف: Escape للخروج للقوائم. باقي مفاتيح العزف في دليل المساعدة (F1).\r\n")
	dlg, err := walk.NewDialog(owner)
	if err != nil {
		return
	}
	dlg.SetTitle("قايمة الاختصارات")
	dlg.SetLayout(walk.NewVBoxLayout())
	dlg.SetMinMaxSize(walk.Size{Width: 560, Height: 480}, walk.Size{})
	l, _ := walk.NewLabel(dlg)
	l.SetText("الاختصارات (اقرأها بالأسهم، Escape للإغلاق):")
	te, _ := walk.NewTextEditWithStyle(dlg, win.WS_VSCROLL)
	te.SetReadOnly(true)
	te.SetText(sb.String())
	cb, _ := walk.NewPushButton(dlg)
	cb.SetText("إغلاق")
	cb.Clicked().Attach(func() { dlg.Accept() })
	dlg.SetCancelButton(cb)
	dlg.SetDefaultButton(cb)
	te.SetFocus()
	runDlg(dlg)
}



// menuLines walks the real menu bar and returns one line per item, indented under its menu.
func menuLines(m *walk.Menu, depth int) []string {
	if m == nil {
		return nil
	}
	var out []string
	pad := strings.Repeat("  ", depth)
	acts := m.Actions()
	for i := 0; i < acts.Len(); i++ {
		a := acts.At(i)
		if a == nil || a.IsSeparator() {
			continue
		}
		t := strings.ReplaceAll(a.Text(), "&", "")
		if t == "" {
			continue
		}
		if sub := a.Menu(); sub != nil {
			out = append(out, pad+t+":")
			out = append(out, menuLines(sub, depth+1)...)
			continue
		}
		out = append(out, pad+strings.ReplaceAll(t, "\t", "  :  "))
	}
	return out
}

// padAlt: Alt+1..8 play multi pad phrases, Alt+0 stops. (Bend, mod and sustain are plain keys: see WheelKeyName.)
func padAlt(code string, shift, ctrl, repeat bool) bool {
	if code == "Digit0" && !ctrl && !repeat {
		locked(func() { eng.PadStop() })
		return true
	}
	if len(code) == 6 && code[:5] == "Digit" && code[5] >= '1' && code[5] <= '8' && !ctrl {
		if !repeat {
			n := int(code[5] - '1')
			locked(func() { eng.PadPlay(n) })
		}
		return true
	}
	return false
}

func isWheelKeyCode(code string) bool {
	s := getst()
	for f := 0; f < 4; f++ {
		if s.WheelKeyName(f) == code {
			return true
		}
	}
	return false
}

func rshiftIsWheel() bool {
	s := getst()
	for f := 0; f < 4; f++ {
		if s.WheelKeyName(f) == "ShiftRight" {
			return true
		}
	}
	return false
}

// logCrash leaves evidence when something goes wrong only on the user's machine: the reason and a stack trace go next to
// the other logs, so the next report can name the cause instead of guessing.
func logCrash(where string, rec any) {
	p := filepath.Join(recDir(), "Organa-crash-log.txt")
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s  %s\r\n%v\r\n%s\r\n", time.Now().Format("2006-01-02 15:04:05"), where, rec, debug.Stack())
}

// techReport writes a short technical summary the user can send when asking for help.
func techReport() {
	p := filepath.Join(recDir(), "Organa-tech-report.txt")
	st := getst()
	lines := []string{
		appName + " " + appVersion,
		"التاريخ: " + time.Now().Format("2006-01-02 15:04"),
		"ملف الإعدادات: " + settingsPath(),
		"مجلد البيانات: " + recDir(),
		"الـ buffer: " + latencyDesc(audioMs),
		"حالة الصوت: " + audioMsg,
		engine.AudioStats(),
		"إيقاعات: " + itoa(len(engine.Rhythms)) + "، مقامات: " + itoa(len(engine.Maqams)) + "، آلات: " + itoa(len(engine.Insts)),
		"آلات SF2: " + engine.SFSummary,
		"الحالة: " + eng.MemDesc(&st),
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\r\n")+"\r\n"), 0o644); err != nil {
		eng.Say("ما قدرتش أكتب التقرير الفني: " + err.Error())
		return
	}
	eng.Say("التقرير الفني اتحفظ في مجلد أورجنا باسم أورجنا تيك ريبورت. ابعته لما تحتاج مساعدة.")
}

// speakRhythmPattern says the current rhythm in words (دم، تك، كا، سكتة) with its metre and tempo.
func speakRhythmPattern() {
	locked(func() {
		r := eng.Rhythm()
		eng.Say(r.Name + " " + r.Meter + "، " + itoa(eng.St.Bpm) + " نبضة: " + eng.RhythmWords(r) + ".")
	})
}

func aboutText() string {
	return appName + " " + appVersion + " - " + appTagline + "\r\nالنسخة " + appVersion + "\r\n\r\nأورج شرقي بالمقامات وأرباع الأصوات، بيتشغل بالكيبورد بس ومن غير ماوس، ومتصمم يشتغل مع قارئ الشاشة NVDA. شغال أوفلاين بملف واحد.\r\n\r\nمصادر الأصوات (Wikimedia Commons وCC0) والمكتبات وتراخيصها في ملف THIRD-PARTY-NOTICES."
}

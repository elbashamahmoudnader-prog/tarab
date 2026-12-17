package engine


// AccTrim lowers bass, chords and rhythm against the played instrument. Measured (offline) at the old
// defaults: rhythm sets rendered at about the same RMS as the organ and 3-4 times its peak; -7 dB brings
// the accompaniment under the played sound, like the balance on a Yamaha. The four level sliders still work on top.
const AccTrim = 0.45

// DrumTrim is the same for drums and loops: measured pre-limiter, rhythm sets ran at RMS 0.18-0.28 against 0.19 for a
// three-note organ chord, with peaks near 0.9 (the master limiter then squashes everything). 0.15 puts the rhythm about 8-10 dB under.
const DrumTrim = 0.27

// LevelStep changes the played-sound level ("snd") or the whole rhythm/style level ("rhy": drums, layers, bass and
// chords together, like STYLE on a Yamaha balance screen) by d points of 100 and says the new level. Lock held.
func (e *Engine) LevelStep(group string, d int) {
	cl := func(v int) int {
		if v < 0 {
			return 0
		}
		if v > 100 {
			return 100
		}
		return v
	}
	st := &e.St
	switch group {
	case "snd":
		st.Vol = cl(st.Vol + d)
		e.say("مستوى الصوت " + itoa(st.Vol))
	case "rhy":
		st.Rvol = cl(st.Rvol + d)
		e.say("مستوى الإيقاع " + itoa(st.Rvol))
	}
}

// BalanceReset puts the sound and rhythm levels back to the defaults.
func (e *Engine) BalanceReset() {
	d := NewState()
	e.St.Vol, e.St.Rvol, e.St.Avol, e.St.Bvol, e.St.Lvol = d.Vol, d.Rvol, d.Avol, d.Bvol, d.Lvol
	e.say("رجّعت مستوى الصوت ومستوى الإيقاع للأصل.")
}

// OutTrim raises the whole output by about 5 dB over the old master curve (the limiter after the mix keeps it safe).
const OutTrim = 1.78

// InstTrim: automatic level of each built-in instrument (by ID), measured offline so the built-in instruments
// sit at about the same loudness. Filled by TestMeasureInsts output (see v35_data.go).
var InstTrim = map[string]float64{}

func (e *Engine) instGain(i int) float64 {
	if t, ok := InstTrim[Insts[i].ID]; ok && t > 0 {
		return t
	}
	return 1
}

// rhyScale: one level for the whole style (drums, layers, bass, chords) as a ratio of the default (Rvol 70). The old per-part
// sliders (Avol, Bvol, Lvol) are not used any more, so the balance inside the style stays as designed.
func rhyScale(st *State) float64 {
	r := float64(st.Rvol) / 70
	return r * r
}

// LoopGain: loops are RMS-normalized at load; this is the extra gain.
var LoopGain = 1.0

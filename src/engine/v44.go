package engine

// RhyGroup: 0 = built-in rhythms (generated, plus imported STY and recorded ones), 1 = WAV loops and styles.
var RhyGroup int

func RhyIsLoop(i int) bool { return i >= 0 && i < len(Rhythms) && isLoop(&Rhythms[i]) }

func rhyGroupOf(i int) int {
	if RhyIsLoop(i) {
		return 1
	}
	return 0
}

// SyncRhyGroup puts the group in line with rhythm i.
func SyncRhyGroup(i int) {
	if i >= 0 && i < len(Rhythms) {
		RhyGroup = rhyGroupOf(i)
	}
}

func HasLoopRhythms() bool {
	for i := range Rhythms {
		if isLoop(&Rhythms[i]) {
			return true
		}
	}
	return false
}

// firstInGroup: first visible rhythm of group g, or -1.
func FirstInGroup(g int) int {
	old := RhyGroup
	RhyGroup = g
	v := VisibleRhythms()
	RhyGroup = old
	if len(v) == 0 {
		return -1
	}
	return v[0]
}

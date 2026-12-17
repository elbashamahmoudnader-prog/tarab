package engine

// Built-in instruments stay in the engine (accompaniment, rhythms and old saved settings point at them),
// but they can be hidden from every list the user sees and from the instrument keys.

var BuiltinCount int
var HideBuiltin bool

// HiddenIDs are instrument IDs hidden from every list (set by the program at startup).
var HiddenIDs = map[string]bool{}

func init() { BuiltinCount = len(Insts) }

// InstGroup: 0 = built-in instruments, 1 = the user's own (SF2 presets and WAV files).
var InstGroup int

func InstIsMine(i int) bool { return i >= BuiltinCount }

func InstVisible(i int) bool { return InstIsMine(i) == (InstGroup == 1) }

// VisibleInsts lists the indexes of the instruments the user can choose.
func VisibleInsts() []int {
	var v []int
	for i := range Insts {
		if InstVisible(i) {
			v = append(v, i)
		}
	}
	return v
}

// StepVisible moves d steps (+1 or -1) through the visible instruments, wrapping.
func StepVisible(cur, d int) int {
	v := VisibleInsts()
	if len(v) == 0 {
		return cur
	}
	pos := -1
	for k, i := range v {
		if i == cur {
			pos = k
		}
	}
	if pos < 0 {
		if d > 0 {
			return v[0]
		}
		return v[len(v)-1]
	}
	return v[(pos+len(v)+d)%len(v)]
}

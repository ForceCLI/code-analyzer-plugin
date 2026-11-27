package codepath

// MakeDotArrows returns the arrows of the DOT graph of a code path, as
// ESLint's debug-helpers makeDotArrows does. ESLint's code path tests
// compare this text with the expected graphs of their fixtures.
func MakeDotArrows(cp *CodePath) string {
	type item struct {
		segment *CodePathSegment
		index   int
	}
	initial := cp.InitialSegment()
	stack := []item{{initial, 0}}
	done := map[string]bool{}
	lastID := initial.ID
	text := "initial->" + initial.ID

	for len(stack) > 0 {
		it := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		segment, index := it.segment, it.index

		if done[segment.ID] && index == 0 {
			continue
		}
		done[segment.ID] = true

		if index >= len(segment.AllNextSegments) {
			continue
		}
		next := segment.AllNextSegments[index]

		if lastID == segment.ID {
			text += "->" + next.ID
		} else {
			text += ";\n" + segment.ID + "->" + next.ID
		}
		lastID = next.ID

		stack = append([]item{{segment, index + 1}}, stack...)
		stack = append(stack, item{next, 0})
	}

	for _, s := range cp.ReturnedSegments() {
		if lastID == s.ID {
			text += "->final"
		} else {
			text += ";\n" + s.ID + "->final"
		}
		lastID = ""
	}
	for _, s := range cp.ThrownSegments() {
		if lastID == s.ID {
			text += "->thrown"
		} else {
			text += ";\n" + s.ID + "->thrown"
		}
		lastID = ""
	}
	return text + ";"
}

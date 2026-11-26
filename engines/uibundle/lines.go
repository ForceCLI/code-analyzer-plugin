package uibundle

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsstr"
)

// textLines holds the lines of text.split("\n") and indexes them in UTF-16
// code units, as JavaScript string operations do.  The UTF-16 form of a
// non-ASCII line is computed once, on first use.
type textLines struct {
	lines []string
	units [][]uint16
	state []byte
}

const (
	lineUnknown byte = iota
	lineASCII
	lineWide
)

func splitLines(text string) *textLines {
	lines := strings.Split(text, "\n")
	return &textLines{lines: lines, units: make([][]uint16, len(lines)), state: make([]byte, len(lines))}
}

func (t *textLines) count() int64 {
	return int64(len(t.lines))
}

func (t *textLines) prepare(i int64) {
	if t.state[i] != lineUnknown {
		return
	}
	if jsstr.IsASCII(t.lines[i]) {
		t.state[i] = lineASCII
		return
	}
	t.units[i] = jsstr.ToUTF16(t.lines[i])
	t.state[i] = lineWide
}

// length returns the UTF-16 length of line i.
func (t *textLines) length(i int64) int64 {
	t.prepare(i)
	if t.state[i] == lineASCII {
		return int64(len(t.lines[i]))
	}
	return int64(len(t.units[i]))
}

// charAt returns lines[i].charAt(col).
func (t *textLines) charAt(i, col int64) string {
	t.prepare(i)
	if col < 0 {
		return ""
	}
	if t.state[i] == lineASCII {
		if col >= int64(len(t.lines[i])) {
			return ""
		}
		return t.lines[i][col : col+1]
	}
	if col >= int64(len(t.units[i])) {
		return ""
	}
	return jsstr.FromUTF16(t.units[i][col : col+1])
}

// unitAt returns the UTF-16 code unit at col of line i, or -1 when col is
// out of range.
func (t *textLines) unitAt(i, col int64) int {
	t.prepare(i)
	if col < 0 {
		return -1
	}
	if t.state[i] == lineASCII {
		if col >= int64(len(t.lines[i])) {
			return -1
		}
		return int(t.lines[i][col])
	}
	if col >= int64(len(t.units[i])) {
		return -1
	}
	return int(t.units[i][col])
}

// sliceFrom returns lines[i].slice(col).
func (t *textLines) sliceFrom(i, col int64) string {
	t.prepare(i)
	if t.state[i] == lineASCII {
		return jsstr.SliceFrom(t.lines[i], col)
	}
	n := int64(len(t.units[i]))
	if col < 0 {
		col = max(n+col, 0)
	}
	col = min(col, n)
	return jsstr.FromUTF16(t.units[i][col:])
}

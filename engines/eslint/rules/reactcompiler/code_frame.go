package reactcompiler

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// CodeFramePosition is a position given to codeFrameColumns: a 1-based line
// and a 1-based column.
type CodeFramePosition struct {
	Line   int
	Column int
}

// CodeFrameOptions are the options the compiler gives codeFrameColumns.
// The compiler never sets highlightCode, so the frame has no colours.
type CodeFrameOptions struct {
	Message    string
	LinesAbove int
	LinesBelow int
}

// CodeFrameFunc is @babel/code-frame's codeFrameColumns(rawLines, {start,
// end}, {message, linesAbove, linesBelow}) without highlighting. It returns
// an error where codeFrameColumns would throw.
type CodeFrameFunc func(source string, start, end CodeFramePosition, opts CodeFrameOptions) (string, error)

// CodeFrameColumns prints the code frames of error messages:
// babel.CodeFrameColumns, which does not reproduce the marker lines that
// @babel/code-frame gives the middle lines of a location of three or more
// lines (decision 8 of CHECKLIST.md). Tests may replace it.
var CodeFrameColumns CodeFrameFunc = babelCodeFrameColumns

func babelCodeFrameColumns(source string, start, end CodeFramePosition, opts CodeFrameOptions) (string, error) {
	return babel.CodeFrameColumns(source,
		babel.CodeFrameLocation{
			Start: &babel.CodeFramePosition{Line: babel.IntPtr(start.Line), Column: babel.IntPtr(start.Column)},
			End:   &babel.CodeFramePosition{Line: babel.IntPtr(end.Line), Column: babel.IntPtr(end.Column)},
		},
		babel.CodeFrameOptions{LinesAbove: babel.IntPtr(opts.LinesAbove), LinesBelow: babel.IntPtr(opts.LinesBelow), Message: opts.Message})
}

const (
	codeFrameLinesAbove = 2
	codeFrameLinesBelow = 3
	// codeFrameMaxLines is the number of lines of a location from which
	// the frame is shortened.
	codeFrameMaxLines = 10
	// codeFrameAbbreviatedSourceLines is the number of lines of the
	// location kept at each end of a shortened frame.
	codeFrameAbbreviatedSourceLines = 5
)

// printCodeFrame is CompilerError.ts's printCodeFrame. ok is false where
// upstream's codeFrameColumns throws.
func printCodeFrame(source string, loc *SourceLocation, message string) (string, bool) {
	printed, err := CodeFrameColumns(source,
		CodeFramePosition{Line: loc.Start.Line, Column: loc.Start.Column + 1},
		CodeFramePosition{Line: loc.End.Line, Column: loc.End.Column + 1},
		CodeFrameOptions{Message: message, LinesAbove: codeFrameLinesAbove, LinesBelow: codeFrameLinesBelow})
	if err != nil {
		return "", false
	}
	if loc.End.Line-loc.Start.Line < codeFrameMaxLines {
		return printed, true
	}
	lines := splitCRLF(printed)
	pipeIndex := strings.Index(lines[0], "|")
	if pipeIndex < 0 {
		// ' '.repeat(-1) throws a RangeError, which printErrorMessage
		// catches as it catches errors of codeFrameColumns.
		return "", false
	}
	head := jsSlice(lines, 0, codeFrameLinesAbove+codeFrameAbbreviatedSourceLines)
	tail := jsSlice(lines, -(codeFrameLinesBelow + codeFrameAbbreviatedSourceLines), len(lines))
	out := make([]string, 0, len(head)+1+len(tail))
	out = append(out, head...)
	out = append(out, strings.Repeat(" ", pipeIndex)+"…")
	out = append(out, tail...)
	return strings.Join(out, "\n"), true
}

// splitCRLF is s.split(/\r?\n/).
func splitCRLF(s string) []string {
	parts := strings.Split(s, "\n")
	for i := 0; i < len(parts)-1; i++ {
		parts[i] = strings.TrimSuffix(parts[i], "\r")
	}
	return parts
}

// jsSlice is Array.prototype.slice(start, end) with negative indices
// counted from the end.
func jsSlice[T any](a []T, start, end int) []T {
	n := len(a)
	clamp := func(i int) int {
		if i < 0 {
			i += n
			if i < 0 {
				i = 0
			}
		}
		if i > n {
			i = n
		}
		return i
	}
	s, e := clamp(start), clamp(end)
	if s >= e {
		return nil
	}
	return a[s:e]
}

package babel

import (
	"strconv"
	"strings"
)

// CodeFramePosition is a position for CodeFrameColumns: a 1-based line and
// a 1-based column in UTF-16 code units. A nil *int stands for a property
// that is absent.
type CodeFramePosition struct {
	Line   *int
	Column *int
}

// CodeFrameLocation is the location argument of codeFrameColumns. Start or
// End is nil when absent.
type CodeFrameLocation struct {
	Start *CodeFramePosition
	End   *CodeFramePosition
}

// CodeFrameOptions are the options of codeFrameColumns that the compiler
// uses. A nil LinesAbove or LinesBelow takes the default (2 and 3). An
// empty Message prints no message.
type CodeFrameOptions struct {
	LinesAbove *int
	LinesBelow *int
	Message    string
}

// CodeFrameError is the JavaScript error that codeFrameColumns throws for
// some locations outside the source.
type CodeFrameError struct {
	Message string
}

func (e *CodeFrameError) Error() string { return e.Message }

// IntPtr returns a pointer to v, for the optional fields of the code-frame
// types.
func IntPtr(v int) *int { return &v }

// CodeFrameColumns is codeFrameColumns of the copy of @babel/code-frame in
// the bundle of eslint-plugin-react-hooks 7.1.1, without highlighting
// (CompilerError.ts does not set highlightCode).
//
// Upstream gives the marker line of each line strictly between the first
// and the last line of a multi-line location the length of the line after
// the first line, because getMarkerLines reads source[lineNumber - i],
// which is source[startLine] for every i, where it means
// source[lineNumber - 1]. CodeFrameColumns uses the length of the line
// itself.
func CodeFrameColumns(rawLines string, loc CodeFrameLocation, opts CodeFrameOptions) (string, error) {
	return codeFrameColumns(rawLines, loc, opts, false)
}

// codeFrameMarker is an entry of markerLines: whole is true for a line
// marked without columns; otherwise the marker starts at column and is
// count columns long.
type codeFrameMarker struct {
	whole  bool
	column int
	count  int
}

func splitCodeFrameLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); {
		switch {
		case s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n':
			lines = append(lines, s[start:i])
			i += 2
			start = i
		case s[i] == '\n' || s[i] == '\r':
			lines = append(lines, s[start:i])
			i++
			start = i
		case strings.HasPrefix(s[i:], " ") || strings.HasPrefix(s[i:], " "):
			lines = append(lines, s[start:i])
			i += 3
			start = i
		default:
			i++
		}
	}
	return append(lines, s[start:])
}

func codeFrameColumns(rawLines string, loc CodeFrameLocation, opts CodeFrameOptions, middleLineFromStart bool) (string, error) {
	lines := splitCodeFrameLines(rawLines)

	// getMarkerLines: startLoc is {column: 0, line: -1, ...loc.start} and
	// endLoc is {...startLoc, ...loc.end}.
	startLine, startColumn := -1, 0
	if loc.Start != nil {
		if loc.Start.Line != nil {
			startLine = *loc.Start.Line
		}
		if loc.Start.Column != nil {
			startColumn = *loc.Start.Column
		}
	}
	endLine, endColumn := startLine, startColumn
	if loc.End != nil {
		if loc.End.Line != nil {
			endLine = *loc.End.Line
		}
		if loc.End.Column != nil {
			endColumn = *loc.End.Column
		}
	}
	linesAbove, linesBelow := 2, 3
	if opts.LinesAbove != nil {
		linesAbove = *opts.LinesAbove
	}
	if opts.LinesBelow != nil {
		linesBelow = *opts.LinesBelow
	}
	start := max(startLine-(linesAbove+1), 0)
	end := min(len(lines), endLine+linesBelow)
	if startLine == -1 {
		start = 0
	}
	if endLine == -1 {
		end = len(lines)
	}
	lineLength := func(lineNumber int) (int, error) {
		if lineNumber < 1 || lineNumber > len(lines) {
			return 0, &CodeFrameError{Message: "TypeError: Cannot read properties of undefined (reading 'length')"}
		}
		return UTF16Length(lines[lineNumber-1]), nil
	}
	markers := map[int]codeFrameMarker{}
	lineDiff := endLine - startLine
	if lineDiff != 0 {
		for i := 0; i <= lineDiff; i++ {
			lineNumber := i + startLine
			switch {
			case startColumn == 0:
				markers[lineNumber] = codeFrameMarker{whole: true}
			case i == 0:
				n, err := lineLength(lineNumber)
				if err != nil {
					return "", err
				}
				markers[lineNumber] = codeFrameMarker{column: startColumn, count: n - startColumn + 1}
			case i == lineDiff:
				markers[lineNumber] = codeFrameMarker{column: 0, count: endColumn}
			default:
				lengthOf := lineNumber
				if middleLineFromStart {
					lengthOf = lineNumber - i + 1
				}
				n, err := lineLength(lengthOf)
				if err != nil {
					return "", err
				}
				markers[lineNumber] = codeFrameMarker{column: 0, count: n}
			}
		}
	} else if startColumn == endColumn {
		if startColumn != 0 {
			markers[startLine] = codeFrameMarker{column: startColumn, count: 0}
		} else {
			markers[startLine] = codeFrameMarker{whole: true}
		}
	} else {
		markers[startLine] = codeFrameMarker{column: startColumn, count: endColumn - startColumn}
	}

	hasColumns := loc.Start != nil && loc.Start.Column != nil
	numberMaxWidth := len(strconv.Itoa(end))
	var frame []string
	if start < end {
		for index, line := range lines[start:end] {
			number := start + 1 + index
			padded := " " + strconv.Itoa(number)
			if len(padded) > numberMaxWidth {
				padded = padded[len(padded)-numberMaxWidth:]
			}
			gutter := " " + padded + " |"
			text := ""
			if line != "" {
				text = " " + line
			}
			marker, hasMarker := markers[number]
			if !hasMarker {
				frame = append(frame, " "+gutter+text)
				continue
			}
			_, nextMarked := markers[number+1]
			markerLine := ""
			if !marker.whole {
				count := marker.count
				if count == 0 {
					count = 1
				}
				if count < 0 {
					return "", &CodeFrameError{Message: "RangeError: Invalid count value: " + strconv.Itoa(count)}
				}
				var b strings.Builder
				b.WriteString("\n ")
				b.WriteString(strings.Map(func(r rune) rune {
					if r >= '0' && r <= '9' {
						return ' '
					}
					return r
				}, gutter))
				b.WriteString(" ")
				units := UTF16(line)
				for _, u := range units[:min(max(marker.column-1, 0), len(units))] {
					if u == '\t' {
						b.WriteByte('\t')
					} else {
						b.WriteByte(' ')
					}
				}
				b.WriteString(strings.Repeat("^", count))
				if !nextMarked && opts.Message != "" {
					b.WriteString(" " + opts.Message)
				}
				markerLine = b.String()
			}
			frame = append(frame, ">"+gutter+text+markerLine)
		}
	}
	result := strings.Join(frame, "\n")
	if opts.Message != "" && !hasColumns {
		result = strings.Repeat(" ", numberMaxWidth+1) + opts.Message + "\n" + result
	}
	return result, nil
}

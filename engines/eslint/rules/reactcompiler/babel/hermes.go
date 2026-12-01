package babel

import (
	"strings"
	"unicode/utf8"

	"github.com/octoberswimmer/skyfire/estree"
)

// parseHermes returns the File node that hermes-parser 0.25.1 gives for a
// JavaScript file with {babel: true, enableExperimentalComponentSyntax:
// true, sourceFilename: filename, sourceType: 'module'}.
//
// The file is parsed with skyfire as code analyzer's ESLint parses it
// (@babel/eslint-parser's options: a module, with JSX). A file that this
// parse rejects gets no diagnostics from any rule, so its error is
// returned. A file that hermes-parser rejects and skyfire accepts is
// recognised by hermesReject. Flow syntax, which hermes-parser reads and
// removes, is not handled: code analyzer's parser rejects it.
func parseHermes(source, filename string) (*Node, error) {
	toParse := source
	shebang := ""
	if strings.HasPrefix(source, "#!") {
		end := strings.IndexAny(source, "\n\r  ")
		if end < 0 {
			end = len(source)
		}
		shebang = source[:end]
		// The linter turns a #! line into a line comment before parsing.
		toParse = "//" + source[2:]
	}
	program, err := estree.Parse(toParse, estree.Options{JSX: true, Flavor: estree.FlavorBabel, SourceType: "module"})
	if err != nil {
		return nil, &ParseError{Message: err.Error()}
	}
	if msg := hermesReject(program, source); msg != "" {
		return nil, &ParseError{Message: msg}
	}
	c := newHermesConv(source, filename)
	return c.file(program, shebang), nil
}

// hermesLines maps UTF-16 offsets to hermes-parser's lines and columns.
// hermes-parser ends a line only at "\n": a lone "\r", U+2028 and U+2029
// do not start a new line. Columns count UTF-16 code units.
type hermesLines struct {
	// starts holds the UTF-16 offset of the start of each line.
	starts []int
}

func newHermesLines(units []uint16) *hermesLines {
	l := &hermesLines{starts: []int{0}}
	for i, u := range units {
		if u == '\n' {
			l.starts = append(l.starts, i+1)
		}
	}
	return l
}

func (l *hermesLines) position(offset int) Position {
	lo, hi := 0, len(l.starts)-1
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if l.starts[mid] <= offset {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return Position{Line: lo + 1, Column: offset - l.starts[lo]}
}

// sourceText holds a source with the byte offset of each UTF-16 offset, to
// slice it by the UTF-16 ranges of skyfire's nodes.
type sourceText struct {
	text   string
	units  []uint16
	byte16 []int
}

func newSourceText(text string) *sourceText {
	s := &sourceText{text: text, units: UTF16(text)}
	s.byte16 = make([]int, 0, len(s.units)+1)
	for i := 0; i < len(text); {
		if _, ok := wtf8Surrogate(text[i:]); ok {
			s.byte16 = append(s.byte16, i)
			i += 3
			continue
		}
		r, size := utf8.DecodeRuneInString(text[i:])
		s.byte16 = append(s.byte16, i)
		if r >= 0x10000 {
			s.byte16 = append(s.byte16, i)
		}
		i += size
	}
	s.byte16 = append(s.byte16, len(text))
	return s
}

// slice returns the text between two UTF-16 offsets.
func (s *sourceText) slice(start, end int) string {
	if start < 0 {
		start = 0
	}
	if end > len(s.units) {
		end = len(s.units)
	}
	if start >= end {
		return ""
	}
	return s.text[s.byte16[start]:s.byte16[end]]
}

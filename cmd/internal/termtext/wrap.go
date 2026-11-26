package termtext

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// WrapOptions are wrap-ansi's options. The zero value is not wrap-ansi's
// default; use DefaultWrapOptions for that.
type WrapOptions struct {
	// Hard breaks words longer than the column count across lines.
	Hard bool
	// Trim removes leading and trailing whitespace from each wrapped line.
	Trim bool
	// WordWrap breaks lines at spaces. When false, lines are filled to the
	// column count and words are split wherever the limit is reached.
	WordWrap bool
}

// DefaultWrapOptions returns wrap-ansi's defaults: Hard false, Trim true,
// WordWrap true.
func DefaultWrapOptions() WrapOptions {
	return WrapOptions{Hard: false, Trim: true, WordWrap: true}
}

const (
	ansiEscapeBell = "\a"
	ansiEscapeLink = "]8;;"
	ansiEndCode    = 39
)

func isEscapeIntroducer(r rune) bool {
	return r == '\x1b' || r == '\u009b'
}

func wrapAnsiCode(code int) string {
	return "\x1b[" + strconv.Itoa(code) + "m"
}

func wrapAnsiHyperlink(url string) string {
	return "\x1b" + ansiEscapeLink + url + ansiEscapeBell
}

// WrapANSI wraps s to the given number of columns, as wrap-ansi 9.0.2 does.
// ANSI escape codes do not count toward the width, and styles and hyperlinks
// that are open at a line break are closed before it and reopened after it.
func WrapANSI(s string, columns int, opts WrapOptions) string {
	s = norm.NFC.String(s)
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = wrapLine(line, columns, opts)
	}
	return strings.Join(lines, "\n")
}

type rowList struct {
	rows []string
}

func (l *rowList) last() string {
	return l.rows[len(l.rows)-1]
}

func (l *rowList) setLast(s string) {
	l.rows[len(l.rows)-1] = s
}

func (l *rowList) push(s string) {
	l.rows = append(l.rows, s)
}

// wrapWord appends a word that is too long for one row, splitting it across
// rows. Characters inside escape sequences are not counted as visible.
func wrapWord(l *rowList, word string, columns int) {
	characters := []rune(word)
	isInsideEscape := false
	isInsideLinkEscape := false
	visible := stringWidth7(StripANSI(l.last()))

	for index, character := range characters {
		characterLength := runeWidth7(character)

		if visible+characterLength <= columns {
			l.setLast(l.last() + string(character))
		} else {
			l.push(string(character))
			visible = 0
		}

		if isEscapeIntroducer(character) {
			isInsideEscape = true
			end := min(index+1+len(ansiEscapeLink), len(characters))
			isInsideLinkEscape = string(characters[index+1:end]) == ansiEscapeLink
		}

		if isInsideEscape {
			if isInsideLinkEscape {
				if character == '\a' {
					isInsideEscape = false
					isInsideLinkEscape = false
				}
			} else if character == 'm' {
				isInsideEscape = false
			}
			continue
		}

		visible += characterLength

		if visible == columns && index < len(characters)-1 {
			l.push("")
			visible = 0
		}
	}

	// The last row may hold only escape codes; move them to the previous row.
	if visible == 0 && len(l.last()) > 0 && len(l.rows) > 1 {
		popped := l.last()
		l.rows = l.rows[:len(l.rows)-1]
		l.setLast(l.last() + popped)
	}
}

// trimVisibleSpacesRight removes trailing spaces, also removing the spaces
// between trailing words that have no visible width (such as escape codes),
// and keeps those invisible words.
func trimVisibleSpacesRight(s string) string {
	words := strings.Split(s, " ")
	last := len(words)
	for last > 0 {
		if stringWidth7(words[last-1]) > 0 {
			break
		}
		last--
	}
	if last == len(words) {
		return s
	}
	return strings.Join(words[:last], " ") + strings.Join(words[last:], "")
}

func wrapLine(s string, columns int, opts WrapOptions) string {
	if opts.Trim && strings.TrimFunc(s, isJSWhitespace) == "" {
		return ""
	}

	words := strings.Split(s, " ")
	lengths := make([]int, len(words))
	for i, word := range words {
		lengths[i] = stringWidth7(word)
	}
	l := &rowList{rows: []string{""}}

	for index, word := range words {
		if opts.Trim {
			l.setLast(strings.TrimLeftFunc(l.last(), isJSWhitespace))
		}

		rowLength := stringWidth7(l.last())

		if index != 0 {
			if rowLength >= columns && (!opts.WordWrap || !opts.Trim) {
				l.push("")
				rowLength = 0
			}
			if rowLength > 0 || !opts.Trim {
				l.setLast(l.last() + " ")
				rowLength++
			}
		}

		length := lengths[index]

		if opts.Hard && length > columns {
			// Float division reproduces JavaScript's results when columns is 0.
			remainingColumns := float64(columns - rowLength)
			breaksStartingThisLine := 1 + math.Floor((float64(length)-remainingColumns-1)/float64(columns))
			breaksStartingNextLine := math.Floor(float64(length-1) / float64(columns))
			if breaksStartingNextLine < breaksStartingThisLine {
				l.push("")
			}
			wrapWord(l, word, columns)
			continue
		}

		if rowLength+length > columns && rowLength > 0 && length > 0 {
			if !opts.WordWrap && rowLength < columns {
				wrapWord(l, word, columns)
				continue
			}
			l.push("")
		}

		if rowLength+length > columns && !opts.WordWrap {
			wrapWord(l, word, columns)
			continue
		}

		l.setLast(l.last() + word)
	}

	rows := l.rows
	if opts.Trim {
		for i, row := range rows {
			rows[i] = trimVisibleSpacesRight(row)
		}
	}

	pre := strings.Join(rows, "\n")
	var out strings.Builder
	// escapeCode is the last SGR code seen, or noEscapeCode after a 39 (or
	// before any code).
	escapeCode := noEscapeCode
	escapeURL := ""

	for i, character := range pre {
		out.WriteRune(character)

		if isEscapeIntroducer(character) {
			if code, uri, kind := findEscape(pre[i:]); kind == escapeKindCode {
				if code == ansiEndCode {
					escapeCode = noEscapeCode
				} else {
					escapeCode = code
				}
			} else if kind == escapeKindLink {
				escapeURL = uri
			}
		}

		closeCode, hasCloseCode := ansiStyleCloseCodes[escapeCode]
		reopen := escapeCode != noEscapeCode && escapeCode != 0 && hasCloseCode && closeCode != 0

		next, _ := utf8.DecodeRuneInString(pre[i+utf8.RuneLen(character):])
		if i+utf8.RuneLen(character) < len(pre) && next == '\n' {
			if escapeURL != "" {
				out.WriteString(wrapAnsiHyperlink(""))
			}
			if reopen {
				out.WriteString(wrapAnsiCode(closeCode))
			}
		} else if character == '\n' {
			if reopen {
				out.WriteString(wrapAnsiCode(escapeCode))
			}
			if escapeURL != "" {
				out.WriteString(wrapAnsiHyperlink(escapeURL))
			}
		}
	}

	return out.String()
}

const (
	noEscapeCode = -1
	// largeEscapeCode stands for an SGR number too large to be a style code.
	largeEscapeCode = math.MaxInt32
)

const (
	escapeKindNone = iota
	escapeKindCode
	escapeKindLink
)

// findEscape reproduces wrap-ansi's unanchored search for
// /(?:\[(?<code>\d+)m|\]8;;(?<uri>.*)\u0007)/ in s. The match may start
// anywhere in s, not only at its first character, and .* matches greedily up
// to the last BEL before the next line terminator.
func findEscape(s string) (code int, uri string, kind int) {
	for p := 0; p < len(s); p++ {
		switch s[p] {
		case '[':
			j := p + 1
			for j < len(s) && s[j] >= '0' && s[j] <= '9' {
				j++
			}
			if j > p+1 && j < len(s) && s[j] == 'm' {
				return parseEscapeCode(s[p+1 : j]), "", escapeKindCode
			}
		case ']':
			if !strings.HasPrefix(s[p:], ansiEscapeLink) {
				continue
			}
			rest := s[p+len(ansiEscapeLink):]
			if eol := strings.IndexFunc(rest, isJSLineTerminator); eol >= 0 {
				rest = rest[:eol]
			}
			if bell := strings.LastIndexByte(rest, '\a'); bell >= 0 {
				return 0, rest[:bell], escapeKindLink
			}
		}
	}
	return 0, "", escapeKindNone
}

func parseEscapeCode(digits string) int {
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		return 0
	}
	if len(digits) > 9 {
		return largeEscapeCode
	}
	n, _ := strconv.Atoi(digits)
	return n
}

// Package msgfmt formats PMD rule messages as PMD's RuleContext does, with
// java.text.MessageFormat and rule property variables.
package msgfmt

import (
	"errors"
	"strconv"
	"strings"
)

// MakeMessage is RuleContext.makeMessage: the rule's message formatted as
// a java.text.MessageFormat pattern with the arguments, then each
// "${name}" replaced by the value of the rule property of that name.
// "${" is escaped before formatting so that MessageFormat keeps it.
//
// The port treats one case differently from MessageFormat; see
// Format.
func MakeMessage(message string, args []string, property func(name string) (string, bool)) (string, error) {
	escaped := strings.ReplaceAll(message, "${", "$'{'")
	formatted, err := Format(escaped, args)
	if err != nil {
		return "", err
	}
	return expandVariables(formatted, property), nil
}

// expandVariables is RuleContext.expandVariables.  A variable without a
// property of its name is left as it is.
func expandVariables(message string, property func(name string) (string, bool)) string {
	if !strings.Contains(message, "${") {
		return message
	}
	buf := message
	start := -1
	for {
		i := strings.Index(buf[start+1:], "${")
		if i < 0 {
			break
		}
		start += 1 + i
		end := strings.Index(buf[start:], "}")
		if end < 0 {
			continue
		}
		end += start
		name := buf[start+2 : end]
		if value, ok := property(name); ok {
			buf = buf[:start] + value + buf[end+1:]
		}
	}
	return buf
}

var errUnmatchedBraces = errors.New("IllegalArgumentException: Unmatched braces in the pattern.")

// Format formats a MessageFormat pattern whose arguments are
// strings: "{n}" is replaced by argument n ("null" when there is none), a
// pair of single quotes stands for one, and a single quote starts a quoted
// section that a single quote ends, whose text is copied unchanged.
//
// MessageFormat removes every single quote that is not doubled.  Many of
// PMD's rule messages use single quotes as apostrophes or quotation marks
// ("Avoid empty 'if' statements", "This Queueable doesn't attach a
// Finalizer"), and PMD prints them without the quotes.  A quoted section
// only has a purpose when it contains a brace, so the port keeps a single
// quote as written when the section it would start contains no brace.
func Format(pattern string, args []string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch c {
		case '\'':
			if i+1 < len(pattern) && pattern[i+1] == '\'' {
				b.WriteByte('\'')
				i++
				continue
			}
			text, end := quotedSection(pattern, i+1)
			if !strings.ContainsAny(text, "{}") {
				b.WriteByte('\'')
				continue
			}
			b.WriteString(text)
			i = end
		case '{':
			end := strings.IndexByte(pattern[i:], '}')
			if end < 0 {
				return "", errUnmatchedBraces
			}
			element := pattern[i+1 : i+end]
			index := element
			if comma := strings.IndexByte(element, ','); comma >= 0 {
				index = element[:comma]
			}
			n, err := strconv.Atoi(strings.TrimSpace(index))
			if err != nil || n < 0 {
				return "", errors.New("IllegalArgumentException: can't parse argument number: " + index)
			}
			if n < len(args) {
				b.WriteString(args[n])
			} else {
				b.WriteString("{" + strconv.Itoa(n) + "}")
			}
			i += end
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), nil
}

// quotedSection returns the text of a quoted section that starts at
// start, with doubled quotes made single, and the index of the closing
// quote (the end of the pattern when there is none).
func quotedSection(pattern string, start int) (string, int) {
	var b strings.Builder
	i := start
	for ; i < len(pattern); i++ {
		if pattern[i] == '\'' {
			if i+1 < len(pattern) && pattern[i+1] == '\'' {
				b.WriteByte('\'')
				i++
				continue
			}
			return b.String(), i
		}
		b.WriteByte(pattern[i])
	}
	return b.String(), i
}

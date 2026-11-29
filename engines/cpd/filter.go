package cpd

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// suppressionFilter is the CPD-OFF and CPD-ON handling of BaseTokenFilter:
// the comments between a token and the token before it are read from the
// nearest one backwards, and the first that contains CPD-OFF or CPD-ON
// starts or ends a section whose tokens are left out.
type suppressionFilter struct {
	discarding bool
}

// keep processes the comments that precede a token, given in source
// order, and reports whether the token is kept.
func (f *suppressionFilter) keep(comments []string) bool {
	for i := len(comments) - 1; i >= 0; i-- {
		if strings.Contains(comments[i], "CPD-OFF") {
			f.discarding = true
			break
		}
		if strings.Contains(comments[i], "CPD-ON") {
			f.discarding = false
			break
		}
	}
	return !f.discarding
}

// javaLowerCase is Java's String.toLowerCase(Locale.ROOT): it differs from
// strings.ToLower in the dotted capital I, which becomes i followed by a
// combining dot, and in a capital sigma at the end of a word, which
// becomes the final sigma.
func javaLowerCase(s string) string {
	ascii := true
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return strings.ToLower(s)
	}
	runes := []rune(s)
	var b strings.Builder
	b.Grow(len(s))
	for i, r := range runes {
		switch {
		case r == 0x130:
			b.WriteString("i̇")
		case r == 0x3A3 && isFinalSigma(runes, i):
			b.WriteRune(0x3C2)
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// isFinalSigma reports whether the sigma at index i follows a letter and
// is not followed by one, the condition of Java's final sigma rule
// (ignoring case-ignorable characters).
func isFinalSigma(runes []rune, i int) bool {
	before := false
	for j := i - 1; j >= 0; j-- {
		if unicode.Is(unicode.Mn, runes[j]) {
			continue
		}
		before = unicode.IsLetter(runes[j])
		break
	}
	if !before {
		return false
	}
	for j := i + 1; j < len(runes); j++ {
		if unicode.Is(unicode.Mn, runes[j]) {
			continue
		}
		return !unicode.IsLetter(runes[j])
	}
	return true
}

// errorDisplay is Lexer.getErrorDisplay of ANTLR's Java runtime: line
// breaks and tabs are written as escapes.
func errorDisplay(s string) string {
	r := strings.NewReplacer("\n", `\n`, "\t", `\t`, "\r", `\r`)
	return r.Replace(s)
}

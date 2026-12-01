package importplugin

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// This file ports minimatch.makeRe of minimatch 3.1.5 with its default
// options, and the brace-expansion 1.1.16 and balanced-match 1.0.2
// packages it expands braces with. makeRe compiles a pattern to one
// regular expression over the whole path, which differs from
// minimatch(): a "*" segment matches an empty name before a slash, and
// "**" stands for any text without a "/." (so "a/**/**" does not match
// "a/b").

const (
	mm3Qmark        = `[^/]`
	mm3Star         = mm3Qmark + `*?`
	mm3TwoStarNoDot = `(?:(?!(?:\/|^)\.).)*?`
	mm3ReSpecials   = `().*{}+?[]^$\!`
)

// The placeholders of escaped characters during brace expansion.
const (
	mm3EscSlash  = "\x00SLASH\x00"
	mm3EscOpen   = "\x00OPEN\x00"
	mm3EscClose  = "\x00CLOSE\x00"
	mm3EscComma  = "\x00COMMA\x00"
	mm3EscPeriod = "\x00PERIOD\x00"
)

// mm3Balanced ports balanced-match: the first balanced pair of a and b.
func mm3Balanced(a, b, str string) (pre, body, post string, ok bool) {
	start, end, found := mm3Range(a, b, str)
	if !found {
		return "", "", "", false
	}
	return str[:start], str[start+len(a) : end], str[end+len(b):], true
}

func mm3IndexFrom(s, sub string, from int) int {
	if from < 0 {
		from = 0
	}
	if from > len(s) {
		return -1
	}
	i := strings.Index(s[from:], sub)
	if i < 0 {
		return -1
	}
	return i + from
}

// mm3Range ports range of balanced-match.
func mm3Range(a, b, str string) (int, int, bool) {
	ai := strings.Index(str, a)
	bi := mm3IndexFrom(str, b, ai+1)
	i := ai
	if !(ai >= 0 && bi > 0) {
		return 0, 0, false
	}
	var begs []int
	left, right := len(str), 0
	var result []int
	for i >= 0 && result == nil {
		if i == ai {
			begs = append(begs, i)
			ai = mm3IndexFrom(str, a, i+1)
		} else if len(begs) == 1 {
			result = []int{begs[0], bi}
			begs = begs[:0]
		} else {
			beg := begs[len(begs)-1]
			begs = begs[:len(begs)-1]
			if beg < left {
				left = beg
				right = bi
			}
			bi = mm3IndexFrom(str, b, i+1)
		}
		if ai < bi && ai >= 0 {
			i = ai
		} else {
			i = bi
		}
	}
	if len(begs) > 0 {
		result = []int{left, right}
	}
	if result == nil {
		return 0, 0, false
	}
	return result[0], result[1], true
}

func mm3ParseCommaParts(str string) []string {
	if str == "" {
		return []string{""}
	}
	pre, body, post, ok := mm3Balanced("{", "}", str)
	if !ok {
		return strings.Split(str, ",")
	}
	p := strings.Split(pre, ",")
	p[len(p)-1] += "{" + body + "}"
	postParts := mm3ParseCommaParts(post)
	if post != "" {
		p[len(p)-1] += postParts[0]
		p = append(p, postParts[1:]...)
	}
	return p
}

var (
	mm3NumericSequence = regexp.MustCompile(`^-?\d+\.\.-?\d+(?:\.\.-?\d+)?$`)
	mm3AlphaSequence   = regexp.MustCompile(`^[a-zA-Z]\.\.[a-zA-Z](?:\.\.-?\d+)?$`)
	mm3CommaAfter      = regexp.MustCompile(`,.*\}`)
	mm3Padded          = regexp.MustCompile(`^-?0\d`)
)

// mm3Numeric ports numeric: the number of a string that is one, else
// its first code unit.
func mm3Numeric(s string) int {
	if n, err := strconv.Atoi(s); err == nil {
		return n
	}
	if s == "" {
		return 0
	}
	return int(s[0])
}

// mm3Expand ports expand of brace-expansion.
func mm3Expand(str string, isTop bool) []string {
	for {
		pre, body, post, ok := mm3Balanced("{", "}", str)
		if !ok || strings.HasSuffix(pre, "$") {
			return []string{str}
		}
		isNumeric := mm3NumericSequence.MatchString(body)
		isAlpha := mm3AlphaSequence.MatchString(body)
		isSequence := isNumeric || isAlpha
		isOptions := strings.Contains(body, ",")
		if !isSequence && !isOptions {
			// {a},b}: /,(?!,).*\}/ is a comma that some text not starting
			// with a comma, then a "}", follows.
			if mm3CommaNotFollowedByComma(post) {
				str = pre + "{" + body + mm3EscClose + post
				isTop = true
				continue
			}
			return []string{str}
		}
		var n []string
		if isSequence {
			n = strings.Split(body, "..")
		} else {
			n = mm3ParseCommaParts(body)
			if len(n) == 1 {
				var embraced []string
				for _, e := range mm3Expand(n[0], false) {
					embraced = append(embraced, "{"+e+"}")
				}
				n = embraced
				if len(n) == 1 {
					posts := []string{""}
					if post != "" {
						posts = mm3Expand(post, false)
					}
					var out []string
					for _, p := range posts {
						out = append(out, pre+n[0]+p)
					}
					return out
				}
			}
		}
		posts := []string{""}
		if post != "" {
			posts = mm3Expand(post, false)
		}
		var values []string
		if isSequence {
			x, y := mm3Numeric(n[0]), mm3Numeric(n[1])
			width := max(len(n[0]), len(n[1]))
			incr := 1
			if len(n) == 3 {
				incr = max(int(math.Abs(float64(mm3Numeric(n[2])))), 1)
			}
			reverse := y < x
			if reverse {
				incr = -incr
			}
			pad := false
			for _, e := range n {
				if mm3Padded.MatchString(e) {
					pad = true
				}
			}
			for i := x; (!reverse && i <= y) || (reverse && i >= y); i += incr {
				var c string
				if isAlpha {
					c = string(rune(i))
					if c == `\` {
						c = ""
					}
				} else {
					c = strconv.Itoa(i)
					if pad {
						if need := width - len(c); need > 0 {
							z := strings.Repeat("0", need)
							if i < 0 {
								c = "-" + z + c[1:]
							} else {
								c = z + c
							}
						}
					}
				}
				values = append(values, c)
			}
		} else {
			for _, e := range n {
				values = append(values, mm3Expand(e, false)...)
			}
		}
		var expansions []string
		for _, v := range values {
			for _, p := range posts {
				expansion := pre + v + p
				if !isTop || isSequence || expansion != "" {
					expansions = append(expansions, expansion)
				}
			}
		}
		return expansions
	}
}

// mm3CommaNotFollowedByComma ports /,(?!,).*\}/.test(s), with "." not
// matching line terminators.
func mm3CommaNotFollowedByComma(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != ',' || (i+1 < len(s) && s[i+1] == ',') {
			continue
		}
		rest := s[i+1:]
		for j := 0; j < len(rest); j++ {
			switch rest[j] {
			case '}':
				return true
			case '\n', '\r':
				j = len(rest)
			}
		}
	}
	return false
}

// mm3BraceExpand ports braceExpand of minimatch 3 with expandTop of
// brace-expansion.
func mm3BraceExpand(pattern string) []string {
	if !mm3HasBraceSet(pattern) {
		return []string{pattern}
	}
	if strings.HasPrefix(pattern, "{}") {
		pattern = `\{\}` + pattern[2:]
	}
	escaped := strings.NewReplacer(`\\`, mm3EscSlash, `\{`, mm3EscOpen, `\}`, mm3EscClose, `\,`, mm3EscComma, `\.`, mm3EscPeriod).Replace(pattern)
	unescape := strings.NewReplacer(mm3EscSlash, `\`, mm3EscOpen, "{", mm3EscClose, "}", mm3EscComma, ",", mm3EscPeriod, ".")
	var out []string
	for _, e := range mm3Expand(escaped, true) {
		out = append(out, unescape.Replace(e))
	}
	return out
}

// mm3HasBraceSet ports /\{(?:(?!\{).)*\}/.test(pattern).
func mm3HasBraceSet(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '{' {
			continue
		}
		for j := i + 1; j < len(s); j++ {
			if s[j] == '}' {
				return true
			}
			if s[j] == '{' || s[j] == '\n' || s[j] == '\r' {
				break
			}
		}
	}
	return false
}

type mm3PatternList struct {
	kind         byte
	reStart      int
	reEnd        int
	open, close_ string
}

var mm3PlTypes = map[byte][2]string{
	'!': {`(?:(?!(?:`, `))[^/]*?)`},
	'?': {`(?:`, `)?`},
	'+': {`(?:`, `)+`},
	'*': {`(?:`, `)*`},
	'@': {`(?:`, `)`},
}

var mm3PipeEscape = regexp.MustCompile(`((?:\\{2}){0,64})(\\?)\|`)

// mm3Parse ports parse of minimatch 3 for one path segment that is not
// "**": the regular expression source and whether it has magic.
func mm3Parse(pattern string, isSub bool) (string, bool) {
	if pattern == "" {
		return "", false
	}
	re := ""
	hasMagic := false
	escaping := false
	var patternListStack, negativeLists []*mm3PatternList
	var stateChar byte
	inClass := false
	reClassStart, classStart := -1, -1
	patternStart := `(?!\.)`
	if pattern[0] == '.' {
		patternStart = ""
	}
	clearStateChar := func() {
		switch stateChar {
		case 0:
			return
		case '*':
			re += mm3Star
			hasMagic = true
		case '?':
			re += mm3Qmark
			hasMagic = true
		default:
			re += `\` + string(stateChar)
		}
		stateChar = 0
	}
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if escaping && strings.IndexByte(mm3ReSpecials, c) >= 0 {
			re += `\` + string(c)
			escaping = false
			continue
		}
		switch c {
		case '\\':
			clearStateChar()
			escaping = true
			continue
		case '?', '*', '+', '@', '!':
			if inClass {
				if c == '!' && i == classStart+1 {
					c = '^'
				}
				re += string(c)
				continue
			}
			if c == '*' && stateChar == '*' {
				continue
			}
			clearStateChar()
			stateChar = c
			continue
		case '(':
			if inClass {
				re += "("
				continue
			}
			if stateChar == 0 {
				re += `\(`
				continue
			}
			types := mm3PlTypes[stateChar]
			patternListStack = append(patternListStack, &mm3PatternList{kind: stateChar, reStart: len(re), open: types[0], close_: types[1]})
			if stateChar == '!' {
				re += `(?:(?!(?:`
			} else {
				re += `(?:`
			}
			stateChar = 0
			continue
		case ')':
			if inClass || len(patternListStack) == 0 {
				re += `\)`
				continue
			}
			clearStateChar()
			hasMagic = true
			pl := patternListStack[len(patternListStack)-1]
			patternListStack = patternListStack[:len(patternListStack)-1]
			re += pl.close_
			if pl.kind == '!' {
				negativeLists = append(negativeLists, pl)
			}
			pl.reEnd = len(re)
			continue
		case '|':
			if inClass || len(patternListStack) == 0 || escaping {
				re += `\|`
				escaping = false
				continue
			}
			clearStateChar()
			re += "|"
			continue
		case '[':
			clearStateChar()
			if inClass {
				re += `\[`
				continue
			}
			inClass = true
			classStart = i
			reClassStart = len(re)
			re += "["
			continue
		case ']':
			if i == classStart+1 || !inClass {
				re += `\]`
				escaping = false
				continue
			}
			cs := pattern[classStart+1 : i]
			if _, err := jsregex.New("["+cs+"]", ""); err != nil {
				sp, spMagic := mm3Parse(cs, true)
				re = re[:reClassStart] + `\[` + sp + `\]`
				hasMagic = hasMagic || spMagic
				inClass = false
				continue
			}
			hasMagic = true
			inClass = false
			re += "]"
			continue
		default:
			clearStateChar()
			if escaping {
				escaping = false
			} else if strings.IndexByte(mm3ReSpecials, c) >= 0 && !(c == '^' && inClass) {
				re += `\`
			}
			re += string(c)
		}
	}
	if inClass {
		cs := pattern[classStart+1:]
		sp, spMagic := mm3Parse(cs, true)
		re = re[:reClassStart] + `\[` + sp
		hasMagic = hasMagic || spMagic
	}
	for len(patternListStack) > 0 {
		pl := patternListStack[len(patternListStack)-1]
		patternListStack = patternListStack[:len(patternListStack)-1]
		tail := re[pl.reStart+len(pl.open):]
		tail = mm3PipeEscape.ReplaceAllStringFunc(tail, func(m string) string {
			sub := mm3PipeEscape.FindStringSubmatch(m)
			slashes, escape := sub[1], sub[2]
			if escape == "" {
				escape = `\`
			}
			return slashes + slashes + escape + "|"
		})
		t := `\` + string(pl.kind)
		switch pl.kind {
		case '*':
			t = mm3Star
		case '?':
			t = mm3Qmark
		}
		hasMagic = true
		re = re[:pl.reStart] + t + `\(` + tail
	}
	clearStateChar()
	if escaping {
		re += `\\`
	}
	addPatternStart := false
	if re != "" {
		switch re[0] {
		case '[', '.', '(':
			addPatternStart = true
		}
	}
	for n := len(negativeLists) - 1; n > -1; n-- {
		nl := negativeLists[n]
		nlBefore := re[:nl.reStart]
		nlFirst := re[nl.reStart : nl.reEnd-8]
		nlLast := re[nl.reEnd-8 : nl.reEnd]
		nlAfter := re[nl.reEnd:]
		nlLast += nlAfter
		openParensBefore := strings.Count(nlBefore, "(")
		cleanAfter := nlAfter
		for i := 0; i < openParensBefore; i++ {
			if loc := regexp.MustCompile(`\)[+*?]?`).FindStringIndex(cleanAfter); loc != nil {
				cleanAfter = cleanAfter[:loc[0]] + cleanAfter[loc[1]:]
			}
		}
		nlAfter = cleanAfter
		dollar := ""
		if nlAfter == "" && !isSub {
			dollar = "$"
		}
		re = nlBefore + nlFirst + nlAfter + dollar + nlLast
	}
	if re != "" && hasMagic {
		re = "(?=.)" + re
	}
	if addPatternStart {
		re = patternStart + re
	}
	return re, hasMagic
}

var mm3RegExpEscape = regexp.MustCompile(`[-\[\]{}()*+?.,\\^$|#\s]`)

var mm3GlobUnescape = regexp.MustCompile(`\\(.)`)

// minimatchMakeRe ports minimatch.makeRe(pattern) of minimatch 3.1.5 with
// default options. It returns nil where makeRe returns false: for a
// comment or an empty pattern, and for a regular expression that does
// not compile.
func minimatchMakeRe(pattern string) *jsregex.RegExp {
	pattern = jsTrim(pattern)
	if strings.HasPrefix(pattern, "#") || pattern == "" {
		return nil
	}
	negate := false
	offset := 0
	for offset < len(pattern) && pattern[offset] == '!' {
		negate = !negate
		offset++
	}
	pattern = pattern[offset:]
	var alternatives []string
	for _, expanded := range mm3BraceExpand(pattern) {
		var parts []string
		for _, segment := range regexp.MustCompile(`/+`).Split(expanded, -1) {
			if segment == "**" {
				parts = append(parts, mm3TwoStarNoDot)
				continue
			}
			src, magic := mm3Parse(segment, false)
			if !magic {
				parts = append(parts, mm3RegExpEscape.ReplaceAllString(mm3GlobUnescape.ReplaceAllString(segment, "$1"), `\$0`))
				continue
			}
			if _, err := jsregex.New("^"+src+"$", ""); err != nil {
				// minimatch uses new RegExp('$.') then, whose _src is
				// undefined.
				src = "undefined"
			}
			parts = append(parts, src)
		}
		alternatives = append(alternatives, strings.Join(parts, `\/`))
	}
	if len(alternatives) == 0 {
		return nil
	}
	re := "^(?:" + strings.Join(alternatives, "|") + ")$"
	if negate {
		re = "^(?!" + re + ").*$"
	}
	compiled, err := jsregex.New(re, "")
	if err != nil {
		return nil
	}
	return compiled
}

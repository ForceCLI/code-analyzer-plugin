package reactjsx

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/dlclark/regexp2"
)

// compileJSRegExp compiles a JavaScript regular expression built from rule
// options. An invalid pattern throws a SyntaxError, as new RegExp does.
func compileJSRegExp(source, flags string) *regexp2.Regexp {
	options := regexp2.RegexOptions(regexp2.ECMAScript)
	for _, f := range flags {
		switch f {
		case 'i':
			options |= regexp2.IgnoreCase
		case 'm':
			options |= regexp2.Multiline
		case 's':
			options |= regexp2.Singleline
		}
	}
	re, err := regexp2.Compile(source, options)
	if err != nil {
		panic(linter.SyntaxError("Invalid regular expression: /" + source + "/" + flags + ": " + err.Error()))
	}
	return re
}

func jsTest(re *regexp2.Regexp, s string) bool {
	ok, err := re.MatchString(s)
	return err == nil && ok
}

// jsWhitespace is the character class of JavaScript's \s.
const jsWhitespace = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

var allWhitespace = regexp.MustCompile(`[` + jsWhitespace + `]+`)

// reactutilTruthy converts an option value to a boolean as JavaScript
// does.
func reactutilTruthy(v any) bool {
	switch x := v.(type) {
	case nil, jsvalue.UndefinedType:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && x == x
	case string:
		return x != ""
	}
	return true
}

func compileHandlerRegexes(handlerPrefix string, hasHandlerPrefix bool, propPrefix string, hasPropPrefix bool) (*regexp2.Regexp, *regexp2.Regexp) {
	var handler, prop *regexp2.Regexp
	if hasHandlerPrefix {
		handler = compileJSRegExp(`^((props\.`+propPrefix+`)|((.*\.)?`+handlerPrefix+`))[0-9]*[A-Z].*$`, "")
	}
	if hasPropPrefix {
		prop = compileJSRegExp(`^(`+propPrefix+`[A-Z].*|ref)$`, "")
	}
	return handler, prop
}

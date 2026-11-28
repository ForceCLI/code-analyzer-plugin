package reactjsx

import (
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/minimatch"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-pascal-case"] = jsxPascalCase
}

// The tests of characters work on UTF-16 code units, as the upstream
// functions do on the characters of JavaScript strings; a surrogate has
// no case.

func isDigitUnit(c uint16) bool { return c >= '0' && c <= '9' }

func caseOf(c uint16) (upper, lower rune) {
	if c >= 0xD800 && c <= 0xDFFF {
		return rune(c), rune(c)
	}
	return unicode.ToUpper(rune(c)), unicode.ToLower(rune(c))
}

func isUpperUnit(c uint16) bool {
	upper, lower := caseOf(c)
	return rune(c) == upper && upper != lower
}

func isLowerUnit(c uint16) bool {
	upper, lower := caseOf(c)
	return rune(c) == lower && lower != upper
}

func testPascalCase(name []uint16) bool {
	if len(name) == 0 || !isUpperUnit(name[0]) {
		return false
	}
	rest := name[1:]
	for _, c := range rest {
		upper, lower := caseOf(c)
		if upper == lower && !isDigitUnit(c) {
			return false
		}
	}
	for _, c := range rest {
		if isLowerUnit(c) || isDigitUnit(c) {
			return true
		}
	}
	return false
}

func testAllCaps(name []uint16) bool {
	if len(name) == 0 {
		return false
	}
	if !(isUpperUnit(name[0]) || isDigitUnit(name[0])) {
		return false
	}
	for i := 1; i < len(name)-1; i++ {
		c := name[i]
		if !(isUpperUnit(c) || isDigitUnit(c) || c == '_') {
			return false
		}
	}
	last := name[len(name)-1]
	return isUpperUnit(last) || isDigitUnit(last)
}

// jsxPascalCase ports jsx-pascal-case: user-defined component names (each
// part of a namespaced or member name) that are not PascalCase, or with
// allowAllCaps SCREAMING_SNAKE_CASE.
func jsxPascalCase(ctx *linter.RuleContext) linter.Listeners {
	configuration := ctx.ObjectOption(0)
	allowAllCaps := reactutilTruthy(configuration["allowAllCaps"])
	allowLeadingUnderscore := reactutilTruthy(configuration["allowLeadingUnderscore"])
	allowNamespace := reactutilTruthy(configuration["allowNamespace"])
	var ignore []string
	if list, ok := configuration["ignore"].([]any); ok {
		for _, x := range list {
			ignore = append(ignore, jsvalue.ToString(x))
		}
	}
	ignoreCheck := func(name string) bool {
		for _, entry := range ignore {
			if name == entry || minimatch.Match(name, strings.ReplaceAll(entry, "**", "*"), minimatch.Options{}) {
				return true
			}
		}
		return false
	}
	messageID := "usePascalCase"
	if allowAllCaps {
		messageID = "usePascalOrSnakeCase"
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			if reactutil.IsDOMComponent(n) {
				return
			}
			name := jsxastutils.ElementType(n)
			checkNames := []string{name}
			if strings.Contains(name, ":") {
				checkNames = strings.Split(name, ":")
			} else if strings.Contains(name, ".") {
				checkNames = strings.Split(name, ".")
			}
			for index := 0; index < len(checkNames); index++ {
				splitName := checkNames[index]
				units := utf16.Encode([]rune(splitName))
				if len(units) == 1 {
					return
				}
				isIgnored := ignoreCheck(splitName)
				checkName := units
				if allowLeadingUnderscore && strings.HasPrefix(splitName, "_") {
					checkName = units[1:]
				}
				isPascalCase := testPascalCase(checkName)
				isAllowedAllCaps := allowAllCaps && testAllCaps(checkName)
				if !isPascalCase && !isAllowedAllCaps && !isIgnored {
					ctx.Report(linter.ReportDescriptor{Node: n, MessageID: messageID, Data: map[string]any{"name": splitName}})
					return
				}
				if allowNamespace {
					return
				}
			}
		},
	}
}

package jest

import (
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-lowercase-title", preferLowercaseTitle) }

// preferLowercaseTitleIgnores ports populateIgnores.
func preferLowercaseTitleIgnores(ignore []string) map[string]bool {
	ignores := map[string]bool{}
	for _, name := range ignore {
		switch name {
		case "describe":
			ignores["describe"], ignores["fdescribe"], ignores["xdescribe"] = true, true, true
		case "test":
			ignores["test"], ignores["xtest"] = true, true
		case "it":
			ignores["fit"], ignores["it"], ignores["xit"] = true, true, true
		}
	}
	return ignores
}

// preferLowercaseTitleLower is toLowerCase of one UTF-16 code unit of the
// Basic Multilingual Plane: Unicode's lowercase mapping, in which İ is the
// two characters i and U+0307.
func preferLowercaseTitleLower(r rune) string {
	if r == 0x130 {
		return "i̇"
	}
	return string(unicode.ToLower(r))
}

// preferLowercaseTitleLineContinuation returns the length of the line
// continuation at the start of the raw text of a string literal, or 0.
func preferLowercaseTitleLineContinuation(raw string) int {
	if !strings.HasPrefix(raw, `\`) {
		return 0
	}
	for _, terminator := range []string{"\r\n", "\n", "\r", " ", " "} {
		if strings.HasPrefix(raw[1:], terminator) {
			return 1 + len(terminator)
		}
	}
	return 0
}

// preferLowercaseTitleFirstCharacterLength returns the number of bytes of
// the raw text of a string literal (without its quotes) that give the
// first character of its value: a character, or an escape sequence,
// after any line continuations.
func preferLowercaseTitleFirstCharacterLength(raw string) int {
	start := 0
	for {
		n := preferLowercaseTitleLineContinuation(raw[start:])
		if n == 0 {
			break
		}
		start += n
	}
	rest := raw[start:]
	if rest == "" {
		return start
	}
	if rest[0] != '\\' || len(rest) < 2 {
		_, size := utf8.DecodeRuneInString(rest)
		return start + size
	}
	switch c := rest[1]; {
	case c == 'x':
		return start + 4
	case c == 'u' && len(rest) > 2 && rest[2] == '{':
		return start + strings.IndexByte(rest, '}') + 1
	case c == 'u':
		return start + 6
	case c >= '0' && c <= '7':
		maxDigits := 3
		if c > '3' {
			maxDigits = 2
		}
		n := 1
		for n < maxDigits && 1+n < len(rest) && rest[1+n] >= '0' && rest[1+n] <= '7' {
			n++
		}
		return start + 1 + n
	}
	_, size := utf8.DecodeRuneInString(rest[1:])
	return start + 1 + size
}

// preferLowercaseTitle ports prefer-lowercase-title.
func preferLowercaseTitle(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	option := ctx.ObjectOption(0)
	ignores := preferLowercaseTitleIgnores(stringsOption(option, "ignore", nil))
	allowedPrefixes := stringsOption(option, "allowedPrefixes", nil)
	ignoreTopLevelDescribe, _ := option["ignoreTopLevelDescribe"].(bool)
	ignoreTodos, _ := option["ignoreTodos"].(bool)
	numberOfDescribeBlocks := 0
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			call := p.parse(node)
			if call == nil || len(node.Arguments) == 0 || !isStringNode(node.Arguments[0], nil) {
				return
			}
			if call.kind == "describe" {
				numberOfDescribeBlocks++
				if ignoreTopLevelDescribe && numberOfDescribeBlocks == 1 {
					return
				}
			} else if call.kind != "test" {
				return
			}
			if ignoreTodos {
				for _, member := range call.members {
					if getAccessorValue(member) == "todo" {
						return
					}
				}
			}
			firstArg := node.Arguments[0]
			description := getStringValue(firstArg)
			for _, prefix := range allowedPrefixes {
				if strings.HasPrefix(description, prefix) {
					return
				}
			}
			if description == "" || ignores[call.name] {
				return
			}
			// charAt(0) is a UTF-16 code unit: half of a character
			// outside the Basic Multilingual Plane, which toLowerCase
			// leaves unchanged.
			first := []rune(string(utf16.Decode(utf16.Encode([]rune(description))[:1])))[0]
			if first == utf8.RuneError || preferLowercaseTitleLower(first) == string(first) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				MessageID: "unexpectedCase",
				Node:      firstArg,
				Data:      map[string]any{"method": call.name},
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					r := firstArg.GetRange()
					inner := ast.Range{r[0] + 1, r[1] - 1}
					rest := description[utf8.RuneLen(first):]
					if lit, ok := firstArg.(*ast.Literal); ok {
						// Upstream writes the rest of the value, in which
						// the escape sequences of the literal are
						// replaced by the characters they stand for; the
						// port keeps the literal's source text.
						raw := lit.Raw[1 : len(lit.Raw)-1]
						rest = raw[preferLowercaseTitleFirstCharacterLength(raw):]
					}
					return linter.Fixes(fixer.ReplaceTextRange(inner, preferLowercaseTitleLower(first)+rest))
				},
			})
		},
		"CallExpression:exit": func(n ast.Node) {
			if p.isType(n, "describe") {
				numberOfDescribeBlocks--
			}
		},
	}
}

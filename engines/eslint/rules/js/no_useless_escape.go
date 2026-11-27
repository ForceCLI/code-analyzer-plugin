package js

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils/regexpp"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

const (
	validStringEscapes                    = "\\nrvtbfux\r\n\u2028\u2029"
	regexGeneralEscapes                   = "\\bcdDfnpPrsStvwWxu0123456789]"
	regexNonCharclassEscapes              = regexGeneralEscapes + "^/.$*+?[{}|()Bk"
	regexClassSetCharacterEscapes         = regexGeneralEscapes + "q/[{}|()-"
	regexClassSetReservedDoublePunctuator = "!#$%&*+,.:;<=>?@^`~"
)

var uselessEscapePattern = regexp.MustCompile(`\\\D`)

// containsChar reports whether set, a string of characters, contains the
// single character c.
func containsChar(set, c string) bool {
	if c == "" || len([]rune(c)) != 1 {
		return false
	}
	return strings.Contains(set, c)
}

// unitAt returns the UTF-16 code unit at i as a string, or "" out of
// range.
func unitAt(units []uint16, i int) string {
	if i < 0 || i >= len(units) {
		return ""
	}
	return regexpp.FromUTF16(units[i : i+1])
}

// noUselessEscape ports no-useless-escape.
func noUselessEscape(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	var options struct {
		AllowRegexCharacters []string `json:"allowRegexCharacters"`
	}
	_ = ctx.DecodeOption(0, &options)
	parser := regexpp.NewParser(regexpp.Options{})

	report := func(node ast.Node, startOffset int, character string, disableEscapeBackslashSuggest bool) {
		rangeStart := node.GetRange()[0] + startOffset
		r := ast.Range{rangeStart, rangeStart + 1}
		start := sc.GetLocFromIndex(rangeStart)
		messageID := "removeEscape"
		if astutils.IsDirective(node.GetParent()) {
			// Removing a \ in a directive can change its meaning.
			messageID = "removeEscapeDoNotKeepSemantics"
		}
		suggest := []linter.SuggestionDescriptor{{
			MessageID: messageID,
			Fix:       func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.RemoveRange(r)) },
		}}
		if !disableEscapeBackslashSuggest {
			suggest = append(suggest, linter.SuggestionDescriptor{
				MessageID: "escapeBackslash",
				Fix:       func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.InsertTextBeforeRange(r, "\\")) },
			})
		}
		end := ast.Position{Line: start.Line, Column: start.Column + 1}
		ctx.Report(linter.ReportDescriptor{
			Node:      node.(linter.Locatable),
			Loc:       &linter.ReportLoc{Start: start, End: &end},
			MessageID: "unnecessaryEscape",
			Data:      map[string]any{"character": character},
			Suggest:   suggest,
		})
	}

	validateString := func(node ast.Node, value string, units []uint16, byteIndex int, match string) {
		_, isTemplateElement := node.(*ast.TemplateElement)
		index := len(regexpp.ToUTF16(value[:byteIndex]))
		escapedChar := unitAt(units, index+1)
		isUnnecessaryEscape := !containsChar(validStringEscapes, escapedChar)
		var isQuoteEscape bool
		if isTemplateElement {
			isQuoteEscape = escapedChar == "`"
			if escapedChar == "$" {
				// \$ is needed only before {.
				isUnnecessaryEscape = unitAt(units, index+2) != "{"
			} else if escapedChar == "{" {
				// \{ is needed only after $.
				isUnnecessaryEscape = unitAt(units, index-1) != "$"
			}
		} else {
			isQuoteEscape = escapedChar == node.(*ast.Literal).Raw[:1]
		}
		if isUnnecessaryEscape && !isQuoteEscape {
			report(node, index, match[1:], false)
		}
	}

	validateRegExp := func(node *ast.Literal) {
		pattern, flags := node.Regex.Pattern, node.Regex.Flags
		unicodeSets := strings.Contains(flags, "v")
		patternNode, err := parser.ParsePattern(pattern, &regexpp.PatternFlags{Unicode: strings.Contains(flags, "u"), UnicodeSets: unicodeSets})
		if err != nil {
			return
		}
		patternUnits := regexpp.ToUTF16(pattern)
		var characterClassStack []*regexpp.Node
		push := func(n *regexpp.Node) { characterClassStack = append([]*regexpp.Node{n}, characterClassStack...) }
		shift := func(*regexpp.Node) { characterClassStack = characterClassStack[1:] }
		regexpp.Visit(patternNode, regexpp.Handlers{
			OnCharacterClassEnter:           push,
			OnCharacterClassLeave:           shift,
			OnExpressionCharacterClassEnter: push,
			OnExpressionCharacterClassLeave: shift,
			OnCharacterEnter: func(characterNode *regexpp.Node) {
				if !strings.HasPrefix(characterNode.Raw, "\\") {
					return
				}
				escapedChar := characterNode.Raw[1:]
				if escapedChar != regexpp.FromCodePoint(characterNode.Value) {
					return
				}
				for _, c := range options.AllowRegexCharacters {
					if c == escapedChar {
						return
					}
				}
				allowedEscapes := regexNonCharclassEscapes
				if len(characterClassStack) > 0 {
					allowedEscapes = regexGeneralEscapes
					if unicodeSets {
						allowedEscapes = regexClassSetCharacterEscapes
					}
				}
				if containsChar(allowedEscapes, escapedChar) {
					return
				}
				reportedIndex := characterNode.Start + 1
				disableEscapeBackslashSuggest := false
				if len(characterClassStack) > 0 {
					characterClassNode := characterClassStack[0]
					if escapedChar == "^" {
						// A ^ at the start of a class would negate it.
						if characterClassNode.Start+1 == characterNode.Start {
							return
						}
					}
					if !unicodeSets {
						if escapedChar == "-" {
							// A - between two characters would form a range.
							if characterClassNode.Start+1 != characterNode.Start && characterNode.End != characterClassNode.End-1 {
								return
							}
						}
					} else {
						if containsChar(regexClassSetReservedDoublePunctuator, escapedChar) {
							// The escape is needed when the character is
							// doubled (a ClassSetReservedDoublePunctuator).
							if unitAt(patternUnits, characterNode.End) == escapedChar {
								return
							}
							if unitAt(patternUnits, characterNode.Start-1) == escapedChar {
								if escapedChar != "^" {
									return
								}
								// After the negating ^ of the class, the
								// escape of ^ is not needed.
								if !characterClassNode.Negate {
									return
								}
								if characterClassNode.Start+1 < characterNode.Start-1 {
									return
								}
							}
						}
						if p := characterNode.Parent.Type; p == regexpp.TypeClassIntersection || p == regexpp.TypeClassSubtraction {
							disableEscapeBackslashSuggest = true
						}
					}
				}
				report(node, reportedIndex, escapedChar, disableEscapeBackslashSuggest)
			},
		})
	}

	check := func(node ast.Node) {
		te, isTemplateElement := node.(*ast.TemplateElement)
		if isTemplateElement {
			parent := te.GetParent()
			if parent != nil {
				if tagged, ok := parent.GetParent().(*ast.TaggedTemplateExpression); ok && tagged.Quasi == parent {
					// The tag function can read the backslash.
					return
				}
			}
		}
		lit, isLiteral := node.(*ast.Literal)
		isString := false
		if isLiteral {
			_, isString = lit.Value.(string)
		}
		if isString || isTemplateElement {
			// In JSX, a backslash is a character of its own.
			switch node.GetParent().Type() {
			case "JSXAttribute", "JSXElement", "JSXFragment":
				return
			}
			value := ""
			if isTemplateElement {
				value = sc.GetText(node)
			} else {
				value = lit.Raw
			}
			units := regexpp.ToUTF16(value)
			for _, m := range uselessEscapePattern.FindAllStringIndex(value, -1) {
				validateString(node, value, units, m[0], value[m[0]:m[1]])
			}
		} else if isLiteral && lit.Regex != nil {
			validateRegExp(lit)
		}
	}
	return linter.Listeners{
		"Literal":         check,
		"TemplateElement": check,
	}
}

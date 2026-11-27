package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// es3Keywords are the keywords and future reserved words of ECMAScript 3
// (lib/rules/utils/keywords.js).
var es3Keywords = map[string]bool{}

func init() {
	for _, k := range []string{"abstract", "boolean", "break", "byte", "case", "catch", "char", "class", "const", "continue", "debugger", "default", "delete", "do", "double", "else", "enum", "export", "extends", "false", "final", "finally", "float", "for", "function", "goto", "if", "implements", "import", "in", "instanceof", "int", "interface", "long", "native", "new", "null", "package", "private", "protected", "public", "return", "short", "static", "super", "switch", "synchronized", "this", "throw", "throws", "transient", "true", "try", "typeof", "var", "void", "volatile", "while", "with"} {
		es3Keywords[k] = true
	}
}

var validIdentifierPattern = regexp.MustCompile(`^[a-zA-Z_$][\w$]*$`)

// dotNotation ports dot-notation.
func dotNotation(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allowKeywords := optionBool(options, "allowKeywords", true)
	var allowPattern *jsregex.RegExp
	if p, _ := options["allowPattern"].(string); p != "" {
		allowPattern = optionRegExp(p, "u")
	}
	sc := ctx.SourceCode

	checkComputedProperty := func(node *ast.MemberExpression, value any) {
		text := jsvalue.ToString(value)
		if !validIdentifierPattern.MatchString(text) || (!allowKeywords && es3Keywords[text]) || (allowPattern != nil && jsTest(allowPattern, text)) {
			return
		}
		formatted := "`" + text + "`"
		if node.Property.Type() == "Literal" {
			formatted = text
			if _, isString := value.(string); isString {
				formatted = `"` + text + `"`
			}
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      node.Property,
			MessageID: "useDot",
			Data:      map[string]any{"key": formatted},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				leftBracket := sc.GetTokenAfter(node.Object, linter.Filter(astutils.IsOpeningBracketToken))
				rightBracket := sc.GetLastToken(node)
				nextToken := sc.GetTokenAfter(node)
				// Comments inside the brackets would be lost.
				if sc.CommentsExistBetween(leftBracket, rightBracket) {
					return nil
				}
				var fixes []linter.Fix
				if !node.Optional {
					dot := "."
					if astutils.IsDecimalInteger(node.Object) {
						dot = " ."
					}
					fixes = append(fixes, f.InsertTextBefore(leftBracket, dot))
				}
				fixes = append(fixes, f.ReplaceTextRange(ast.Range{leftBracket.Range[0], rightBracket.Range[1]}, text))
				if nextToken != nil && rightBracket.Range[1] == nextToken.Range[0] {
					// text is an identifier name, which espree tokenizes as one
					// Identifier, Keyword, Boolean or Null token; these types
					// are alike to CanTokensBeAdjacent.
					left := astutils.AdjacentToken{Type: "Identifier", Value: text}
					if !astutils.CanTokensBeAdjacent(left, astutils.TokenOf(nextToken)) {
						fixes = append(fixes, f.InsertTextAfter(node, " "))
					}
				}
				return fixes
			},
		})
	}

	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			if lit, ok := node.Property.(*ast.Literal); ok && node.Computed {
				switch lit.Value.(type) {
				case string, bool:
					checkComputedProperty(node, lit.Value)
				default:
					if astutils.IsNullLiteral(lit) {
						checkComputedProperty(node, nil)
					}
				}
			}
			if node.Computed && astutils.IsStaticTemplateLiteral(node.Property) {
				q := node.Property.(*ast.TemplateLiteral).Quasis[0].(*ast.TemplateElement)
				var cooked any
				if q.Value.Cooked != nil {
					cooked = *q.Value.Cooked
				}
				checkComputedProperty(node, cooked)
			}
			prop, ok := node.Property.(*ast.Identifier)
			if allowKeywords || node.Computed || !ok || !es3Keywords[prop.Name] {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      prop,
				MessageID: "useBrackets",
				Data:      map[string]any{"key": prop.Name},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					dotToken := sc.GetTokenBefore(prop)
					// let[ would start a let declaration.
					if astutils.IsSpecificID(node.Object, "let") && !node.Optional {
						return nil
					}
					if sc.CommentsExistBetween(dotToken, prop) {
						return nil
					}
					var fixes []linter.Fix
					if !node.Optional {
						fixes = append(fixes, f.Remove(dotToken))
					}
					return append(fixes, f.ReplaceText(prop, `["`+prop.Name+`"]`))
				},
			})
		},
	}
}

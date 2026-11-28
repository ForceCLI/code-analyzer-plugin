package reactlayout

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-newline"] = jsxNewline
}

var (
	emptyLinePattern        = jsRegexp(`\n\s*\n`)
	blockCommentInCurlyText = jsRegexp(`^\s*\{/\*`)
)

// jsxNewline ports jsx-newline: an empty line between element and
// expression children ("prevent" to disallow it, "allowMultilines" to
// require it around multiline children only).
func jsxNewline(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	var parents []ast.Node
	seen := map[ast.Node]bool{}
	isBlockCommentInCurlyBraces := func(n ast.Node) bool {
		return blockCommentInCurlyText.MatchString(sc.GetText(n))
	}
	isNonBlockComment := func(n ast.Node) bool {
		return !isBlockCommentInCurlyBraces(n) && (n.Type() == "JSXElement" || n.Type() == "JSXExpressionContainer")
	}
	isMultilined := func(n ast.Node) bool {
		return n != nil && n.GetLoc().Start.Line != n.GetLoc().End.Line
	}
	report := func(messageID string, node, text ast.Node, sep, replacement string) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Fix: func(f *linter.RuleFixer) []linter.Fix {
			return linter.Fixes(f.ReplaceText(text, replaceLastNewlines(sc.GetText(text), sep, replacement)))
		}})
	}
	return linter.Listeners{
		":matches(JSXElement, JSXFragment) > :matches(JSXElement, JSXExpressionContainer)": func(n ast.Node) {
			if p := n.GetParent(); !seen[p] {
				seen[p] = true
				parents = append(parents, p)
			}
		},
		"Program:exit": func(ast.Node) {
			configuration := ctx.ObjectOption(0)
			prevent := truthy(configuration["prevent"])
			allowMultilines := truthy(configuration["allowMultilines"])
			for _, parent := range parents {
				var elements []ast.Node
				switch x := parent.(type) {
				case *ast.JSXElement:
					elements = x.Children
				case *ast.JSXFragment:
					elements = x.Children
				}
				for index, element := range elements {
					if element.Type() != "JSXElement" && element.Type() != "JSXExpressionContainer" {
						continue
					}
					if index+2 >= len(elements) {
						continue
					}
					first, second := elements[index+1], elements[index+2]
					if first.Type() != "Literal" && first.Type() != "JSXText" {
						continue
					}
					isWithoutNewLine := !emptyLinePattern.MatchString(textValue(first))
					if isBlockCommentInCurlyBraces(element) {
						continue
					}
					if allowMultilines {
						var next ast.Node
						for _, e := range elements[index+2:] {
							if isNonBlockComment(e) {
								next = e
								break
							}
						}
						if isMultilined(element) || isMultilined(next) {
							if isWithoutNewLine {
								report("allowMultilines", second, first, "\n", "\n\n")
							}
							continue
						}
					}
					if isWithoutNewLine == prevent {
						continue
					}
					if prevent {
						report("prevent", second, first, "\n\n", "\n")
					} else {
						report("require", second, first, "\n", "\n\n")
					}
				}
			}
		},
	}
}

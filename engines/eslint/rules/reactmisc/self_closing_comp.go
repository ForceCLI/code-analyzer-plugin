package reactmisc

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/self-closing-comp"] = selfClosingComp
}

// whitespaceButNBSP matches JavaScript's \s other than U+00A0.
var whitespaceButNBSP = regexp.MustCompile(`[\t\n\v\f\r \x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]`)

// selfClosingComp ports self-closing-comp.
func selfClosingComp(ctx *linter.RuleContext) linter.Listeners {
	component, html := true, true
	option := ctx.ObjectOption(0)
	if v, ok := option["component"]; ok {
		component = truthy(v)
	}
	if v, ok := option["html"]; ok {
		html = truthy(v)
	}
	isComponent := func(n *ast.JSXOpeningElement) bool {
		return n.Name != nil && (n.Name.Type() == "JSXIdentifier" || n.Name.Type() == "JSXMemberExpression") && !reactutil.IsDOMComponent(n)
	}
	childrenAreEmptyOrMultilineSpaces := func(n *ast.JSXOpeningElement) bool {
		children := n.GetParent().(*ast.JSXElement).Children
		if len(children) == 0 {
			return true
		}
		if len(children) != 1 {
			return false
		}
		text, ok := children[0].(*ast.JSXText)
		if !ok {
			return false
		}
		return regexp.MustCompile("\n").MatchString(text.Value) && whitespaceButNBSP.ReplaceAllString(text.Value, "") == ""
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			opening := n.(*ast.JSXOpeningElement)
			if !((component && isComponent(opening)) || (html && reactutil.IsDOMComponent(opening))) {
				return
			}
			if opening.SelfClosing || !childrenAreEmptyOrMultilineSpaces(opening) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      n,
				MessageID: "notSelfClosing",
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					closing := n.GetParent().(*ast.JSXElement).ClosingElement
					return linter.Fixes(fixer.ReplaceTextRange(ast.Range{opening.Range[1] - 1, closing.GetRange()[1]}, " />"))
				},
			})
		},
	}
}

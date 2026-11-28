package reactmisc

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-adjacent-inline-elements"] = noAdjacentInlineElements
}

var inlineNames = map[string]bool{
	"a": true, "b": true, "big": true, "i": true, "small": true, "tt": true, "abbr": true, "acronym": true,
	"cite": true, "code": true, "dfn": true, "em": true, "kbd": true, "strong": true, "samp": true, "time": true,
	"var": true, "bdo": true, "br": true, "img": true, "map": true, "object": true, "q": true, "script": true,
	"span": true, "sub": true, "sup": true, "button": true, "input": true, "label": true, "select": true, "textarea": true,
}

var leadingOrTrailingWhitespace = regexp.MustCompile(`(?:^[` + jsSpace + `]|[` + jsSpace + `]$)`)

const jsSpace = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

// isInline is no-adjacent-inline-elements' isInline. Upstream throws for
// a hole of a children array and for a call without arguments among the
// children; the port treats them as not inline.
func isInline(node ast.Node) bool {
	switch n := node.(type) {
	case nil:
		return false
	case *ast.Literal:
		return !leadingOrTrailingWhitespace.MatchString(jsvalue.ToString(literalValue(n)))
	case *ast.JSXElement:
		name, ok := n.OpeningElement.(*ast.JSXOpeningElement).Name.(*ast.JSXIdentifier)
		return ok && inlineNames[name.Name]
	case *ast.CallExpression:
		if len(n.Arguments) == 0 {
			return false
		}
		s, ok := stringValue(n.Arguments[0])
		return ok && inlineNames[s]
	}
	return false
}

// noAdjacentInlineElements ports no-adjacent-inline-elements.
func noAdjacentInlineElements(ctx *linter.RuleContext) linter.Listeners {
	validate := func(n ast.Node, children []ast.Node) {
		previous := false
		for _, child := range children {
			current := isInline(child)
			if previous && current {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "inlineElement"})
				return
			}
			previous = current
		}
	}
	return linter.Listeners{
		"JSXElement": func(n ast.Node) {
			validate(n, n.(*ast.JSXElement).Children)
		},
		"CallExpression": func(n ast.Node) {
			if !reactutil.IsCreateElement(ctx, n) {
				return
			}
			call := n.(*ast.CallExpression)
			if len(call.Arguments) < 3 {
				return
			}
			if arr, ok := call.Arguments[2].(*ast.ArrayExpression); ok {
				validate(n, arr.Elements)
			}
		},
	}
}

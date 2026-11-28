package reactjsx

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-max-depth"] = jsxMaxDepth
}

// jsxMaxDepth ports jsx-max-depth: JSX nested deeper than max (2), also
// through variables that hold JSX and are used as children.
func jsxMaxDepth(ctx *linter.RuleContext) linter.Listeners {
	var maxDepth any = float64(2)
	if v, ok := ctx.ObjectOption(0)["max"]; ok {
		maxDepth = v
	}
	maxNumber, _ := maxDepth.(float64)

	isExpression := func(n ast.Node) bool { return reactutil.Is(n, "JSXExpressionContainer") }
	hasJSX := func(n ast.Node) bool {
		return reactutil.IsJSX(n) || (isExpression(n) && reactutil.IsJSX(reactutil.Child(n, "expression")))
	}
	isLeaf := func(n ast.Node) bool {
		for _, child := range reactutil.Children(n, "children") {
			if hasJSX(child) {
				return false
			}
		}
		return true
	}
	getDepth := func(n ast.Node) int {
		count := 0
		for reactutil.IsJSX(n.GetParent()) || isExpression(n.GetParent()) {
			n = n.GetParent()
			if reactutil.IsJSX(n) {
				count++
			}
		}
		return count
	}
	report := func(n ast.Node, depth int) {
		ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "wrongDepth", Data: map[string]any{"found": float64(depth), "needed": maxDepth}})
	}

	var findJSXElementOrFragment func(startNode ast.Node, name string, previous []*scope.Reference) ast.Node
	findJSXElementOrFragment = func(startNode ast.Node, name string, previous []*scope.Reference) ast.Node {
		variable := reactutil.GetVariableFromContext(ctx, startNode, name)
		if variable == nil {
			return nil
		}
		for _, ref := range previous {
			for _, r := range variable.References {
				if r == ref {
					return nil
				}
			}
		}
		refs := variable.References
		prevRefs := append(append([]*scope.Reference{}, previous...), refs...)
		for i := len(refs) - 1; i >= 0; i-- {
			if !refs[i].IsWrite() {
				continue
			}
			writeExpr := refs[i].WriteExpr
			if reactutil.IsJSX(writeExpr) {
				return writeExpr
			}
			if id, ok := writeExpr.(*ast.Identifier); ok {
				return findJSXElementOrFragment(startNode, id.Name, prevRefs)
			}
			return nil
		}
		return nil
	}

	var checkDescendant func(baseDepth int, children []ast.Node)
	checkDescendant = func(baseDepth int, children []ast.Node) {
		baseDepth++
		for _, n := range children {
			if !hasJSX(n) {
				continue
			}
			if float64(baseDepth) > maxNumber {
				report(n, baseDepth)
			} else if !isLeaf(n) {
				checkDescendant(baseDepth, reactutil.Children(n, "children"))
			}
		}
	}

	handleJSX := func(n ast.Node) {
		if !isLeaf(n) {
			return
		}
		if depth := getDepth(n); float64(depth) > maxNumber {
			report(n, depth)
		}
	}

	return linter.Listeners{
		"JSXElement":  handleJSX,
		"JSXFragment": handleJSX,
		"JSXExpressionContainer": func(n ast.Node) {
			id, ok := n.(*ast.JSXExpressionContainer).Expression.(*ast.Identifier)
			if !ok {
				return
			}
			if element := findJSXElementOrFragment(n, id.Name, nil); element != nil {
				checkDescendant(getDepth(n), reactutil.Children(element, "children"))
			}
		},
	}
}

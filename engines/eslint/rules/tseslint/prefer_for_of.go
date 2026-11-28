package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-for-of", preferForOf) }

// preferForOf ports prefer-for-of.
func preferForOf(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	isLiteral := func(node ast.Node, value float64) bool {
		lit, ok := node.(*ast.Literal)
		if !ok || lit.Regex != nil || lit.Bigint != "" {
			return false
		}
		f, ok := lit.Value.(float64)
		return ok && f == value
	}
	isMatchingIdentifier := func(node ast.Node, name string) bool {
		id, ok := node.(*ast.Identifier)
		return ok && id.Name == name
	}
	isLessThanLengthExpression := func(node ast.Node, name string) ast.Node {
		b, ok := node.(*ast.BinaryExpression)
		if !ok || b.Operator != "<" || !isMatchingIdentifier(b.Left, name) {
			return nil
		}
		m, ok := b.Right.(*ast.MemberExpression)
		if !ok || !isMatchingIdentifier(m.Property, "length") {
			return nil
		}
		return m.Object
	}
	isIncrement := func(node ast.Node, name string) bool {
		switch n := node.(type) {
		case *ast.UpdateExpression:
			return n.Operator == "++" && isMatchingIdentifier(n.Argument, name)
		case *ast.AssignmentExpression:
			if !isMatchingIdentifier(n.Left, name) {
				return false
			}
			if n.Operator == "+=" {
				return isLiteral(n.Right, 1)
			}
			if n.Operator == "=" {
				expr, ok := n.Right.(*ast.BinaryExpression)
				return ok && expr.Operator == "+" &&
					((isMatchingIdentifier(expr.Left, name) && isLiteral(expr.Right, 1)) ||
						(isLiteral(expr.Left, 1) && isMatchingIdentifier(expr.Right, name)))
			}
		}
		return false
	}
	contains := func(outer, inner ast.Node) bool {
		o, i := outer.GetRange(), inner.GetRange()
		return o[0] <= i[0] && o[1] >= i[1]
	}
	return linter.Listeners{
		"ForStatement:exit": func(n ast.Node) {
			node := n.(*ast.ForStatement)
			decl, ok := node.Init.(*ast.VariableDeclaration)
			if !ok || decl.Kind == "const" || len(decl.Declarations) != 1 {
				return
			}
			declarator, ok := decl.Declarations[0].(*ast.VariableDeclarator)
			if !ok || declarator.Init == nil || !isLiteral(declarator.Init, 0) {
				return
			}
			id, ok := declarator.ID.(*ast.Identifier)
			if !ok {
				return
			}
			arrayExpression := isLessThanLengthExpression(node.Test, id.Name)
			if arrayExpression == nil {
				return
			}
			variables := sc.GetDeclaredVariables(decl)
			if len(variables) == 0 || !isIncrement(node.Update, id.Name) {
				return
			}
			arrayText := sc.GetText(arrayExpression)
			for _, ref := range variables[0].References {
				refID := ref.Identifier
				if !contains(node.Body, refID) {
					continue
				}
				m, ok := refID.GetParent().(*ast.MemberExpression)
				if !ok || m.Object.Type() == "ThisExpression" || m.Property != refID || sc.GetText(m.Object) != arrayText || tsutil.IsAssignee(m) {
					return
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "preferForOf"})
		},
	}
}

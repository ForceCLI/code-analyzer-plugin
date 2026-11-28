package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-literal-enum-member", preferLiteralEnumMember) }

// preferLiteralEnumMember ports prefer-literal-enum-member.
func preferLiteralEnumMember(ctx *linter.RuleContext) linter.Listeners {
	allowBitwiseExpressions := optionBool(ctx.ObjectOption(0), "allowBitwiseExpressions")
	isIdentifierWithName := func(node ast.Node, name string) bool {
		id, ok := node.(*ast.Identifier)
		return ok && id.Name == name
	}
	hasEnumMember := func(decl *ast.TSEnumDeclaration, name string) bool {
		for _, m := range decl.Body.(*ast.TSEnumBody).Members {
			id := m.(*ast.TSEnumMember).ID
			if isIdentifierWithName(id, name) {
				return true
			}
			if id.Type() == "Literal" {
				if s, ok := tsutil.GetStaticStringValue(id); ok && s == name {
					return true
				}
			}
		}
		return false
	}
	isSelfEnumMember := func(decl *ast.TSEnumDeclaration, node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Identifier:
			return hasEnumMember(decl, n.Name)
		case *ast.MemberExpression:
			declID, _ := decl.ID.(*ast.Identifier)
			if declID == nil || !isIdentifierWithName(n.Object, declID.Name) {
				return false
			}
			if p, ok := n.Property.(*ast.Identifier); ok {
				return hasEnumMember(decl, p.Name)
			}
			if n.Computed {
				if name, ok := tsutil.GetStaticStringValue(n.Property); ok && name != "" {
					return hasEnumMember(decl, name)
				}
			}
		}
		return false
	}
	return linter.Listeners{
		"TSEnumMember": func(n ast.Node) {
			node := n.(*ast.TSEnumMember)
			if node.Initializer == nil {
				return
			}
			declaration, ok := node.GetParent().GetParent().(*ast.TSEnumDeclaration)
			if !ok {
				return
			}
			var isAllowed func(node ast.Node, bitwise bool) bool
			isAllowed = func(node ast.Node, bitwise bool) bool {
				if bitwise && isSelfEnumMember(declaration, node) {
					return true
				}
				switch n := node.(type) {
				case *ast.Literal:
					return true
				case *ast.TemplateLiteral:
					return len(n.Expressions) == 0
				case *ast.UnaryExpression:
					if n.Operator == "-" || n.Operator == "+" {
						return isAllowed(n.Argument, bitwise)
					}
					if allowBitwiseExpressions {
						return n.Operator == "~" && isAllowed(n.Argument, true)
					}
					return false
				case *ast.BinaryExpression:
					if allowBitwiseExpressions {
						return slices.Contains([]string{"&", "^", "<<", ">>", ">>>", "|"}, n.Operator) &&
							isAllowed(n.Left, true) && isAllowed(n.Right, true)
					}
					return false
				}
				return false
			}
			if isAllowed(node.Initializer, false) {
				return
			}
			messageID := "notLiteral"
			if allowBitwiseExpressions {
				messageID = "notLiteralOrBitwiseExpression"
			}
			ctx.Report(linter.ReportDescriptor{Node: node.ID, MessageID: messageID})
		},
	}
}

package tseslint

import (
	"math"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-duplicate-enum-values", noDuplicateEnumValues) }

// noDuplicateEnumValues ports no-duplicate-enum-values. Member values are
// strings or float64 numbers; nil is undefined.
func noDuplicateEnumValues(ctx *linter.RuleContext) linter.Listeners {
	var memberValue func(initializer ast.Node) any
	memberValue = func(initializer ast.Node) any {
		switch n := initializer.(type) {
		case *ast.Literal:
			switch v := n.Value.(type) {
			case string:
				return v
			case float64:
				return v
			}
		case *ast.UnaryExpression:
			if n.Operator != "-" && n.Operator != "+" {
				return nil
			}
			inner := math.NaN()
			if v := memberValue(n.Argument); v != nil {
				inner = jsvalue.ToNumber(v)
			}
			if math.IsNaN(inner) {
				return nil
			}
			if n.Operator == "-" {
				return -inner
			}
			return inner
		case *ast.TemplateLiteral:
			if len(n.Expressions) == 0 && len(n.Quasis) == 1 {
				if q, ok := n.Quasis[0].(*ast.TemplateElement); ok && q.Value.Cooked != nil {
					return *q.Value.Cooked
				}
			}
		}
		return nil
	}
	// sameValue is Object.is.
	sameValue := func(a, b any) bool {
		switch x := a.(type) {
		case string:
			y, ok := b.(string)
			return ok && x == y
		case float64:
			y, ok := b.(float64)
			if !ok {
				return false
			}
			if math.IsNaN(x) && math.IsNaN(y) {
				return true
			}
			return x == y && math.Signbit(x) == math.Signbit(y)
		}
		return false
	}
	return linter.Listeners{
		"TSEnumDeclaration": func(n ast.Node) {
			body, ok := n.(*ast.TSEnumDeclaration).Body.(*ast.TSEnumBody)
			if !ok {
				return
			}
			var seen []any
			for _, m := range body.Members {
				member := m.(*ast.TSEnumMember)
				if member.Initializer == nil {
					continue
				}
				value := memberValue(member.Initializer)
				if value == nil {
					continue
				}
				present := false
				for _, s := range seen {
					if sameValue(s, value) {
						present = true
						break
					}
				}
				if present {
					ctx.Report(linter.ReportDescriptor{Node: member, MessageID: "duplicateValue", Data: map[string]any{"value": value}})
				} else {
					seen = append(seen, value)
				}
			}
		},
	}
}

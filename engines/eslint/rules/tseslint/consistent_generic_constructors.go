package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("consistent-generic-constructors", consistentGenericConstructors) }

var genericConstructorBuiltInArrays = map[string]bool{
	"Float32Array": true, "Float64Array": true, "Int16Array": true, "Int32Array": true, "Int8Array": true,
	"Uint16Array": true, "Uint32Array": true, "Uint8Array": true, "Uint8ClampedArray": true,
}

// consistentGenericConstructors ports consistent-generic-constructors.
func consistentGenericConstructors(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	mode, _ := ctx.Option(0).(string)
	check := func(node ast.Node) {
		var lhsName, rhs ast.Node
		switch n := node.(type) {
		case *ast.VariableDeclarator:
			lhsName, rhs = n.ID, n.Init
		case *ast.PropertyDefinition:
			lhsName, rhs = n, n.Value
		case *ast.AccessorProperty:
			lhsName, rhs = n, n.Value
		case *ast.AssignmentPattern:
			lhsName, rhs = n.Left, n.Right
		default:
			panic(linter.TypeError("Unhandled node type: " + node.Type()))
		}
		var lhs ast.Node
		if v, _ := lhsName.Prop("typeAnnotation"); v != nil {
			if ta, ok := v.(*ast.TSTypeAnnotation); ok && ta != nil {
				lhs = ta.TypeAnnotation
			}
		}
		newExpr, ok := rhs.(*ast.NewExpression)
		if !ok {
			return
		}
		callee, ok := newExpr.Callee.(*ast.Identifier)
		if !ok {
			return
		}
		var lhsRef *ast.TSTypeReference
		if lhs != nil {
			ref, ok := lhs.(*ast.TSTypeReference)
			if !ok {
				return
			}
			typeName, ok := ref.TypeName.(*ast.Identifier)
			if !ok || typeName.Name != callee.Name {
				return
			}
			if genericConstructorBuiltInArrays[typeName.Name] && tsutil.IsReferenceToGlobalFunction(typeName.Name, typeName, sc) {
				return
			}
			lhsRef = ref
		}
		if mode == "type-annotation" {
			if lhs == nil && newExpr.TypeArguments != nil {
				typeArguments := newExpr.TypeArguments
				typeAnnotation := sc.GetText(callee) + sc.GetText(typeArguments)
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "preferTypeAnnotation",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						var target linter.Ranged = lhsName
						if node.Type() == "PropertyDefinition" || node.Type() == "AccessorProperty" {
							key := tsutil.MemberKey(node)
							target = key
							if tsutil.IsComputed(node) {
								target = sc.GetTokenAfter(key)
							}
							// An optional property's annotation goes after the `?`.
							if optional, _ := boolPropOK(node, "optional"); optional {
								target = sc.GetTokenAfter(target)
							}
						}
						return linter.Fixes(f.Remove(typeArguments), f.InsertTextAfter(target, ": "+typeAnnotation))
					},
				})
			}
			return
		}
		isolatedDeclarations, _ := ctx.ParserOptions["isolatedDeclarations"].(bool)
		if !isolatedDeclarations && lhsRef != nil && lhsRef.TypeArguments != nil && newExpr.TypeArguments == nil {
			after := sc.GetTokenAfter(callee)
			hasParens := after != nil && after.Value == "("
			annotation := lhsRef.Parent
			inside := map[*linter.Token]bool{}
			for _, c := range sc.GetCommentsInside(lhsRef.TypeArguments) {
				inside[c] = true
			}
			var extraComments []*linter.Token
			for _, c := range sc.GetCommentsInside(annotation) {
				if !inside[c] {
					extraComments = append(extraComments, c)
				}
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "preferConstructor",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					fixes := []linter.Fix{f.Remove(annotation)}
					for _, c := range extraComments {
						// A line comment needs a line break to keep the type
						// arguments inserted after it out of the comment.
						text := sc.GetText(c)
						if c.Type == "Line" {
							text += "\n"
						}
						fixes = append(fixes, f.InsertTextAfter(callee, text))
					}
					fixes = append(fixes, f.InsertTextAfter(callee, sc.GetText(lhsRef.TypeArguments)))
					if !hasParens {
						fixes = append(fixes, f.InsertTextAfter(callee, "()"))
					}
					return fixes
				},
			})
		}
	}
	return linter.Listeners{
		"VariableDeclarator,PropertyDefinition,AccessorProperty,:matches(FunctionDeclaration,FunctionExpression) > AssignmentPattern": check,
	}
}

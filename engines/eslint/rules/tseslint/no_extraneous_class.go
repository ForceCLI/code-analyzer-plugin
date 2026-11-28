package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-extraneous-class", noExtraneousClass) }

// noExtraneousClass ports no-extraneous-class.
func noExtraneousClass(ctx *linter.RuleContext) linter.Listeners {
	option := ctx.ObjectOption(0)
	allowConstructorOnly := option["allowConstructorOnly"] == true
	allowEmpty := option["allowEmpty"] == true
	allowStaticOnly := option["allowStaticOnly"] == true
	allowWithDecorator := option["allowWithDecorator"] == true
	return linter.Listeners{
		"ClassBody": func(n ast.Node) {
			node := n.(*ast.ClassBody)
			parent := node.GetParent()
			if nodeProp(parent, "superClass") != nil || allowWithDecorator && len(tsutil.Decorators(parent)) != 0 {
				return
			}
			var reportNode ast.Node = parent
			if decl, ok := parent.(*ast.ClassDeclaration); ok && decl.ID != nil {
				reportNode = decl.ID
			}
			if len(node.Body) == 0 {
				if !allowEmpty {
					ctx.Report(linter.ReportDescriptor{Node: reportNode, MessageID: "empty"})
				}
				return
			}
			onlyStatic, onlyConstructor := true, true
			for _, prop := range node.Body {
				if m, ok := prop.(*ast.MethodDefinition); ok && m.Kind == "constructor" {
					for _, p := range nodesProp(m.Value, "params") {
						if p.Type() == "TSParameterProperty" {
							onlyConstructor, onlyStatic = false, false
						}
					}
				} else {
					onlyConstructor = false
					switch prop.Type() {
					case "PropertyDefinition", "MethodDefinition", "AccessorProperty":
						if static, _ := boolPropOK(prop, "static"); !static {
							onlyStatic = false
						}
					case "TSIndexSignature", "TSAbstractPropertyDefinition", "TSAbstractMethodDefinition", "TSAbstractAccessorProperty":
						onlyStatic = false
					}
				}
				if !(onlyStatic || onlyConstructor) {
					break
				}
			}
			if onlyConstructor {
				if !allowConstructorOnly {
					ctx.Report(linter.ReportDescriptor{Node: reportNode, MessageID: "onlyConstructor"})
				}
				return
			}
			if onlyStatic && !allowStaticOnly {
				ctx.Report(linter.ReportDescriptor{Node: reportNode, MessageID: "onlyStatic"})
			}
		},
	}
}

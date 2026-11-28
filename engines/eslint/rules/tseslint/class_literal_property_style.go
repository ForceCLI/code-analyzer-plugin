package tseslint

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("class-literal-property-style", classLiteralPropertyStyle) }

func printNodeModifiers(node ast.Node, final string) string {
	text := stringProp(node, "accessibility")
	if static, _ := boolPropOK(node, "static"); static {
		text += " static"
	}
	return strings.TrimLeftFunc(text+" "+final+" ", jsvalue.IsWhiteSpaceOrLineTerminator)
}

func isSupportedLiteral(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.Literal:
		return true
	case *ast.TaggedTemplateExpression:
		q, ok := n.Quasi.(*ast.TemplateLiteral)
		return ok && len(q.Quasis) == 1
	case *ast.TemplateLiteral:
		return len(n.Quasis) == 1
	}
	return false
}

type classLiteralPropertiesInfo struct {
	excludeSet map[string]bool
	properties []*ast.PropertyDefinition
}

// classLiteralPropertyStyle ports class-literal-property-style.
func classLiteralPropertyStyle(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	style, _ := ctx.Option(0).(string)
	listeners := linter.Listeners{}
	if style == "fields" {
		listeners["MethodDefinition"] = func(n ast.Node) {
			node := n.(*ast.MethodDefinition)
			if node.Kind != "get" || node.Override {
				return
			}
			getterBody, _ := nodeProp(node.Value, "body").(*ast.BlockStatement)
			if getterBody == nil || len(getterBody.Body) == 0 {
				return
			}
			statement, ok := getterBody.Body[0].(*ast.ReturnStatement)
			if !ok {
				return
			}
			argument := statement.Argument
			if argument == nil || !isSupportedLiteral(argument) {
				return
			}
			if name, ok := tsutil.GetStaticMemberAccessValue(node, sc); ok && name != "" {
				for _, element := range node.GetParent().(*ast.ClassBody).Body {
					if m, ok := element.(*ast.MethodDefinition); ok && m.Kind == "set" && tsutil.IsStaticMemberAccessOfValue(m, sc, name) {
						return
					}
				}
			}
			descriptor := linter.ReportDescriptor{Node: node.Key, MessageID: "preferFieldStyle"}
			if len(node.Decorators) == 0 {
				descriptor.Suggest = []linter.SuggestionDescriptor{{
					MessageID: "preferFieldStyleSuggestion",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						name := sc.GetText(node.Key)
						before := nodeProp(node.Value, "returnType")
						if before == nil {
							before = getterBody
						}
						closingParen := sc.GetTokenBefore(before)
						text := printNodeModifiers(node, "readonly")
						if node.Computed {
							text += "[" + name + "]"
						} else {
							text += name
						}
						text += sc.Slice(closingParen.Range[1], getterBody.Range[0])
						text += "= " + sc.GetText(argument) + ";"
						return linter.Fixes(f.ReplaceText(node, text))
					},
				}}
			}
			ctx.Report(descriptor)
		}
	}
	if style == "getters" {
		var stack []*classLiteralPropertiesInfo
		listeners["ClassBody"] = func(ast.Node) {
			stack = append(stack, &classLiteralPropertiesInfo{excludeSet: map[string]bool{}})
		}
		listeners["ClassBody:exit"] = func(ast.Node) {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, node := range top.properties {
				value := node.Value
				if value == nil || !isSupportedLiteral(value) {
					continue
				}
				if name, ok := tsutil.GetStaticMemberAccessValue(node, sc); ok && name != "" && top.excludeSet[name] {
					continue
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      node.Key,
					MessageID: "preferGetterStyle",
					Suggest: []linter.SuggestionDescriptor{{
						MessageID: "preferGetterStyleSuggestion",
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							name := sc.GetText(node.Key)
							text := printNodeModifiers(node, "get")
							if node.Computed {
								text += "[" + name + "]"
							} else {
								text += name
							}
							text += "() { return " + sc.GetText(value) + "; }"
							return linter.Fixes(f.ReplaceText(node, text))
						},
					}},
				})
			}
		}
		listeners[`MethodDefinition[kind="constructor"] ThisExpression`] = func(node ast.Node) {
			member, ok := node.GetParent().(*ast.MemberExpression)
			if !ok {
				return
			}
			parent := ast.Node(member)
			for !tsutil.IsFunction(parent) {
				parent = parent.GetParent()
			}
			if m, ok := parent.GetParent().(*ast.MethodDefinition); ok && m.Kind == "constructor" && tsutil.IsAssignee(member) {
				if name, ok := tsutil.GetStaticMemberAccessValue(member, sc); ok && name != "" {
					stack[len(stack)-1].excludeSet[name] = true
				}
			}
		}
		listeners["PropertyDefinition"] = func(n ast.Node) {
			node := n.(*ast.PropertyDefinition)
			if !node.Readonly || node.Declare || node.Override {
				return
			}
			top := stack[len(stack)-1]
			top.properties = append(top.properties, node)
		}
	}
	return listeners
}

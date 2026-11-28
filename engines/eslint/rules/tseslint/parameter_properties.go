package tseslint

import (
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("parameter-properties", parameterProperties) }

type parameterPropertyNodes struct {
	classProperty         *ast.PropertyDefinition
	constructorAssignment ast.Node
	constructorParameter  *ast.Identifier
}

// propertyNodesByName is a map of names to nodes that keeps the order in
// which the names were added, as a JavaScript Map does.
type propertyNodesByName struct {
	names []string
	nodes map[string]*parameterPropertyNodes
}

// parameterProperties ports parameter-properties.
func parameterProperties(ctx *linter.RuleContext) linter.Listeners {
	option := ctx.ObjectOption(0)
	var allow []string
	if list, ok := option["allow"].([]any); ok {
		for _, a := range list {
			if s, ok := a.(string); ok {
				allow = append(allow, s)
			}
		}
	}
	prefer := "class-property"
	if p, ok := option["prefer"].(string); ok {
		prefer = p
	}
	getModifiers := func(node ast.Node) string {
		var modifiers []string
		if a := stringProp(node, "accessibility"); a != "" {
			modifiers = append(modifiers, a)
		}
		if readonly, _ := boolPropOK(node, "readonly"); readonly {
			modifiers = append(modifiers, "readonly")
		}
		return strings.Join(modifiers, " ")
	}
	if prefer == "class-property" {
		return linter.Listeners{
			"TSParameterProperty": func(n ast.Node) {
				node := n.(*ast.TSParameterProperty)
				if slices.Contains(allow, getModifiers(node)) {
					return
				}
				var name string
				switch p := node.Parameter.(type) {
				case *ast.Identifier:
					name = p.Name
				case *ast.AssignmentPattern:
					if id, ok := p.Left.(*ast.Identifier); ok {
						name = id.Name
					}
				}
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "preferClassProperty", Data: map[string]any{"parameter": name}})
			},
		}
	}
	var stack []*propertyNodesByName
	getNodesByName := func(name string) *parameterPropertyNodes {
		top := stack[len(stack)-1]
		if existing, ok := top.nodes[name]; ok {
			return existing
		}
		created := &parameterPropertyNodes{}
		top.names = append(top.names, name)
		top.nodes[name] = created
		return created
	}
	typeAnnotationsMatch := func(classProperty *ast.PropertyDefinition, parameter *ast.Identifier) bool {
		if classProperty.TypeAnnotation == nil || parameter.TypeAnnotation == nil {
			return classProperty.TypeAnnotation == nil && parameter.TypeAnnotation == nil
		}
		return ctx.SourceCode.GetText(classProperty.TypeAnnotation) == ctx.SourceCode.GetText(parameter.TypeAnnotation)
	}
	return linter.Listeners{
		":matches(ClassDeclaration, ClassExpression):exit": func(ast.Node) {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, name := range top.names {
				nodes := top.nodes[name]
				if nodes.classProperty != nil && nodes.constructorAssignment != nil && nodes.constructorParameter != nil && typeAnnotationsMatch(nodes.classProperty, nodes.constructorParameter) {
					ctx.Report(linter.ReportDescriptor{Node: nodes.classProperty, MessageID: "preferParameterProperty", Data: map[string]any{"parameter": name}})
				}
			}
		},
		"ClassBody": func(n ast.Node) {
			for _, element := range n.(*ast.ClassBody).Body {
				if p, ok := element.(*ast.PropertyDefinition); ok && p.Value == nil && !slices.Contains(allow, getModifiers(p)) {
					if key, ok := p.Key.(*ast.Identifier); ok {
						getNodesByName(key.Name).classProperty = p
					}
				}
			}
		},
		"ClassDeclaration, ClassExpression": func(ast.Node) {
			stack = append(stack, &propertyNodesByName{nodes: map[string]*parameterPropertyNodes{}})
		},
		`MethodDefinition[kind="constructor"]`: func(n ast.Node) {
			value := n.(*ast.MethodDefinition).Value
			for _, parameter := range nodesProp(value, "params") {
				if id, ok := parameter.(*ast.Identifier); ok {
					getNodesByName(id.Name).constructorParameter = id
				}
			}
			body, _ := nodeProp(value, "body").(*ast.BlockStatement)
			if body == nil {
				return
			}
			for _, statement := range body.Body {
				es, ok := statement.(*ast.ExpressionStatement)
				if !ok {
					break
				}
				assign, ok := es.Expression.(*ast.AssignmentExpression)
				if !ok {
					break
				}
				left, ok := assign.Left.(*ast.MemberExpression)
				if !ok || left.Object.Type() != "ThisExpression" || left.Property.Type() != "Identifier" {
					break
				}
				right, ok := assign.Right.(*ast.Identifier)
				if !ok {
					break
				}
				getNodesByName(right.Name).constructorAssignment = assign
			}
		},
	}
}

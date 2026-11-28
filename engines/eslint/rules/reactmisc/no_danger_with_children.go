package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-danger-with-children"] = noDangerWithChildren
}

// noDangerWithChildren ports no-danger-with-children.
func noDangerWithChildren(ctx *linter.RuleContext) linter.Listeners {
	findSpreadVariable := func(node ast.Node, argument ast.Node) *scope.Variable {
		name, ok := reactutil.Name(argument)
		if !ok {
			return nil
		}
		return reactutil.GetVariableFromContext(ctx, node, name)
	}
	initOf := func(v *scope.Variable) ast.Node {
		if v == nil || len(v.Defs) == 0 || v.Defs[0].Node == nil {
			return nil
		}
		return reactutil.Child(v.Defs[0].Node, "init")
	}
	var findObjectProp func(node ast.Node, propName string, seenProps []string) bool
	findObjectProp = func(node ast.Node, propName string, seenProps []string) bool {
		properties, ok := node.Prop("properties")
		if !ok {
			return false
		}
		list, _ := properties.([]ast.Node)
		for _, prop := range list {
			switch p := prop.(type) {
			case *ast.Property:
				if reactutil.NameIs(p.Key, propName) {
					return true
				}
			case *ast.SpreadElement:
				init := initOf(findSpreadVariable(node, p.Argument))
				if init == nil {
					continue
				}
				name, hasName := reactutil.Name(p.Argument)
				if hasName && contains(seenProps, name) {
					continue
				}
				next := append([]string{}, seenProps...)
				if hasName && name != "" {
					next = append(next, name)
				}
				if findObjectProp(init, propName, next) {
					return true
				}
			}
		}
		return false
	}
	findJSXProp := func(node *ast.JSXElement, propName string) bool {
		for _, attribute := range node.OpeningElement.(*ast.JSXOpeningElement).Attributes {
			if spread, ok := attribute.(*ast.JSXSpreadAttribute); ok {
				if init := initOf(findSpreadVariable(node, spread.Argument)); init != nil {
					if findObjectProp(init, propName, nil) {
						return true
					}
					continue
				}
				continue
			}
			if reactutil.NameIs(attribute.(*ast.JSXAttribute).Name, propName) {
				return true
			}
		}
		return false
	}
	isLineBreak := func(node ast.Node) bool {
		var value any
		switch x := node.(type) {
		case *ast.Literal:
			value = x.Value
		case *ast.JSXText:
			value = x.Value
		default:
			return false
		}
		loc := node.GetLoc()
		return loc.Start.Line != loc.End.Line && reactutil.IsWhiteSpaces(value)
	}
	return linter.Listeners{
		"JSXElement": func(n ast.Node) {
			node := n.(*ast.JSXElement)
			hasChildren := false
			if len(node.Children) > 0 && !isLineBreak(node.Children[0]) {
				hasChildren = true
			} else if findJSXProp(node, "children") {
				hasChildren = true
			}
			if hasChildren && findJSXProp(node, "dangerouslySetInnerHTML") {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "dangerWithChildren"})
			}
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := node.Callee.(*ast.MemberExpression)
			if !ok || !reactutil.NameIs(callee.Property, "createElement") || len(node.Arguments) <= 1 {
				return
			}
			hasChildren := false
			props := node.Arguments[1]
			if id, ok := props.(*ast.Identifier); ok {
				if init := initOf(reactutil.GetVariableFromContext(ctx, node, id.Name)); init != nil {
					props = init
				}
			}
			dangerously := findObjectProp(props, "dangerouslySetInnerHTML", nil)
			if len(node.Arguments) == 2 {
				if findObjectProp(props, "children", nil) {
					hasChildren = true
				}
			} else {
				hasChildren = true
			}
			if dangerously && hasChildren {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "dangerWithChildren"})
			}
		},
	}
}

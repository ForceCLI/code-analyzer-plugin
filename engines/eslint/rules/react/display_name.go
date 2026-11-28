package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/display-name"] = detect(displayName)
}

func boolOption(ctx *linter.RuleContext, name string) bool {
	return truthy(ctx.ObjectOption(0)[name])
}

func markDisplayName(comps *components, node ast.Node) {
	comps.set(node, nil, func(c *component) { c.setExtra("hasDisplayName", true) })
}

type contextObject struct {
	node           ast.Node
	hasDisplayName bool
}

// displayName ports display-name.
func displayName(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	ignoreTranspilerName := boolOption(ctx, "ignoreTranspilerName")
	checkContextObjects := boolOption(ctx, "checkContextObjects") && reactutil.TestReactVersion(ctx, ">= 16.3.0")
	contextObjects := newOrderedMap[*contextObject]()

	isNestedMemo := func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpression)
		return ok && len(call.Arguments) > 0 && reactutil.IsCallExpression(call.Arguments[0]) && d.isPragmaComponentWrapper(node)
	}
	hasTranspilerName := func(node ast.Node) bool {
		parent := node.GetParent()
		var grand ast.Node
		if parent != nil {
			grand = parent.GetParent()
		}
		if node.Type() == "ObjectExpression" && grand != nil {
			if a, ok := grand.(*ast.AssignmentExpression); ok {
				object := reactutil.Child(a.Left, "object")
				if object == nil || !reactutil.NameIs(object, "module") || !reactutil.NameIs(reactutil.Child(a.Left, "property"), "exports") {
					return true
				}
			}
			if grand.Type() == "VariableDeclarator" {
				return true
			}
		}
		if reactutil.IsClass(node) || node.Type() == "FunctionDeclaration" || node.Type() == "FunctionExpression" {
			if name, ok := reactutil.Name(reactutil.Child(node, "id")); ok && name != "" {
				return true
			}
		}
		if reactutil.IsFunctionLikeExpression(node) && parent != nil {
			method, _ := parent.Prop("method")
			if parent.Type() == "VariableDeclarator" || parent.Type() == "Property" || method == true {
				if grand == nil || !reactutil.IsES5Component(ctx, grand) {
					return true
				}
			}
		}
		return false
	}
	return linter.Listeners{
		"ExpressionStatement": func(n ast.Node) {
			if checkContextObjects && reactutil.IsCreateContext(n) {
				left := n.(*ast.ExpressionStatement).Expression.(*ast.AssignmentExpression).Left
				contextObjects.set(keyOfName(left), &contextObject{node: n})
			}
		},
		"VariableDeclarator": func(n ast.Node) {
			if checkContextObjects && reactutil.IsCreateContext(n) {
				contextObjects.set(keyOfName(n.(*ast.VariableDeclarator).ID), &contextObject{node: n})
			}
		},
		"ClassProperty, PropertyDefinition": func(n ast.Node) {
			if reactutil.IsDisplayNameDeclaration(n) {
				markDisplayName(comps, n)
			}
		},
		"MemberExpression": func(n ast.Node) {
			m := n.(*ast.MemberExpression)
			if !reactutil.IsDisplayNameDeclaration(m.Property) {
				return
			}
			if checkContextObjects && m.Object != nil {
				if name, ok := reactutil.Name(m.Object); ok && name != "" {
					if obj, ok := contextObjects.get(name); ok {
						obj.hasDisplayName = true
					}
				}
			}
			comp := d.getRelatedComponent(n)
			if comp == nil {
				return
			}
			markDisplayName(comps, reactutil.UnwrapTSAsExpression(comp.node))
		},
		"FunctionExpression, FunctionDeclaration, ArrowFunctionExpression": func(n ast.Node) {
			if ignoreTranspilerName || !hasTranspilerName(n) {
				return
			}
			if comps.get(n) != nil {
				markDisplayName(comps, n)
			}
		},
		"MethodDefinition": func(n ast.Node) {
			if reactutil.IsDisplayNameDeclaration(n.(*ast.MethodDefinition).Key) {
				markDisplayName(comps, n)
			}
		},
		"ClassExpression, ClassDeclaration": func(n ast.Node) {
			if ignoreTranspilerName || !hasTranspilerName(n) {
				return
			}
			markDisplayName(comps, n)
		},
		"ObjectExpression": func(n ast.Node) {
			if !reactutil.IsES5Component(ctx, n) {
				return
			}
			if ignoreTranspilerName || !hasTranspilerName(n) {
				for _, property := range n.(*ast.ObjectExpression).Properties {
					key := reactutil.Child(property, "key")
					if key == nil || !reactutil.IsDisplayNameDeclaration(key) {
						continue
					}
					markDisplayName(comps, n)
				}
				return
			}
			markDisplayName(comps, n)
		},
		"CallExpression": func(n ast.Node) {
			if !d.isPragmaComponentWrapper(n) {
				return
			}
			call := n.(*ast.CallExpression)
			if len(call.Arguments) > 0 && reactutil.IsFunctionLikeExpression(call.Arguments[0]) {
				wrapped := d.getPragmaComponentWrapper(n)
				if wrapped == nil && (ignoreTranspilerName || !hasTranspilerName(call.Arguments[0])) {
					return
				}
				if comps.get(n) != nil {
					markDisplayName(comps, n)
				}
			}
		},
		"Program:exit": func(ast.Node) {
			for _, comp := range comps.list() {
				if comp.flag("hasDisplayName") {
					continue
				}
				if reactutil.TestReactVersion(ctx, "^0.14.10 || ^15.7.0 || >= 16.12.0") && isNestedMemo(comp.node) {
					continue
				}
				ctx.Report(linter.ReportDescriptor{Node: comp.node, MessageID: "noDisplayName"})
			}
			if checkContextObjects {
				for _, key := range contextObjects.keys {
					obj, _ := contextObjects.get(key)
					if !obj.hasDisplayName {
						ctx.Report(linter.ReportDescriptor{Node: obj.node, MessageID: "noContextDisplayName"})
					}
				}
			}
		},
	}
}

// keyOfName is the Map key of a node's name: its string name, or
// "undefined".
func keyOfName(n ast.Node) string {
	if name, ok := reactutil.Name(n); ok {
		return name
	}
	return "undefined"
}

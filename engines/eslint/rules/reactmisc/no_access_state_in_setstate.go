package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-access-state-in-setstate"] = noAccessStateInSetState
}

// optionalName is a name that may be undefined, compared as upstream
// compares names with ===.
type optionalName struct {
	name    string
	defined bool
}

func nameProperty(n ast.Node) optionalName {
	name, ok := reactutil.Name(n)
	return optionalName{name, ok}
}

// noAccessStateInSetState ports no-access-state-in-setstate.
func noAccessStateInSetState(ctx *linter.RuleContext) linter.Listeners {
	isSetStateCall := func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpression)
		if !ok {
			return false
		}
		m, ok := call.Callee.(*ast.MemberExpression)
		return ok && m.Property != nil && reactutil.NameIs(m.Property, "setState") && reactutil.Is(m.Object, "ThisExpression")
	}
	isFirstArgumentInSetStateCall := func(current, node ast.Node) bool {
		if !isSetStateCall(current) {
			return false
		}
		for node != nil && node.GetParent() != current {
			node = node.GetParent()
		}
		args := current.(*ast.CallExpression).Arguments
		return len(args) > 0 && args[0] == node
	}
	isClassComponent := func(n ast.Node) bool {
		return reactutil.GetParentES6Component(ctx, n) != nil || reactutil.GetParentES5Component(ctx, n) != nil
	}
	type method struct {
		methodName optionalName
		node       ast.Node
	}
	type variable struct {
		node         ast.Node
		scope        *scope.Scope
		variableName optionalName
	}
	var methods []method
	var vars []variable
	report := func(n ast.Node) {
		ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "useCallback"})
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			if !isClassComponent(n) {
				return
			}
			callee := n.(*ast.CallExpression).Callee
			calleeName := nameProperty(callee)
			count := len(methods)
			for i := 0; i < count; i++ {
				if !calleeName.defined || calleeName != methods[i].methodName {
					continue
				}
				for current := n.GetParent(); current.Type() != "Program"; current = current.GetParent() {
					if md, ok := current.(*ast.MethodDefinition); ok {
						methods = append(methods, method{nameProperty(md.Key), methods[i].node})
						break
					}
				}
			}
			for current := n.GetParent(); current.Type() != "Program"; current = current.GetParent() {
				if isFirstArgumentInSetStateCall(current, n) {
					for _, m := range methods {
						if m.methodName == calleeName {
							report(m.node)
						}
					}
					break
				}
			}
		},
		"MemberExpression": func(n ast.Node) {
			m := n.(*ast.MemberExpression)
			if !reactutil.NameIs(m.Property, "state") || !reactutil.Is(m.Object, "ThisExpression") || !isClassComponent(n) {
				return
			}
			for current := n; current.Type() != "Program"; current = current.GetParent() {
				if isFirstArgumentInSetStateCall(current, n) {
					report(n)
					break
				}
				if md, ok := current.(*ast.MethodDefinition); ok {
					methods = append(methods, method{nameProperty(md.Key), n})
					break
				}
				if current.Type() == "FunctionExpression" {
					if key := reactutil.Child(current.GetParent(), "key"); key != nil {
						methods = append(methods, method{nameProperty(key), n})
						break
					}
				}
				if d, ok := current.(*ast.VariableDeclarator); ok {
					vars = append(vars, variable{n, ctx.SourceCode.GetScope(n), nameProperty(d.ID)})
					break
				}
			}
		},
		"Identifier": func(n ast.Node) {
			current := n
			for current.GetParent().Type() == "BinaryExpression" {
				current = current.GetParent()
			}
			parent := current.GetParent()
			if reactutil.Child(parent, "value") != current && reactutil.Child(parent, "object") != current {
				return
			}
			name := nameProperty(n)
			for ; current.Type() != "Program"; current = current.GetParent() {
				if !isFirstArgumentInSetStateCall(current, n) {
					continue
				}
				nodeScope := ctx.SourceCode.GetScope(n)
				for _, v := range vars {
					if v.scope == nodeScope && v.variableName == name {
						report(v.node)
					}
				}
			}
		},
		"ObjectPattern": func(n ast.Node) {
			init := reactutil.Child(n.GetParent(), "init")
			isDerivedFromThis := init != nil && init.Type() == "ThisExpression"
			for _, p := range n.(*ast.ObjectPattern).Properties {
				key := reactutil.Child(p, "key")
				if key == nil || !reactutil.NameIs(key, "state") || !isDerivedFromThis {
					continue
				}
				vars = append(vars, variable{key, ctx.SourceCode.GetScope(n), optionalName{"state", true}})
			}
		},
	}
}

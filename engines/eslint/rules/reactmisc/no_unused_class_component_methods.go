package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-unused-class-component-methods"] = noUnusedClassComponentMethods
}

var componentLifecycleMethods = map[string]bool{
	"constructor": true, "componentDidCatch": true, "componentDidMount": true, "componentDidUpdate": true,
	"componentWillMount": true, "componentWillReceiveProps": true, "componentWillUnmount": true,
	"componentWillUpdate": true, "getChildContext": true, "getSnapshotBeforeUpdate": true, "render": true,
	"shouldComponentUpdate": true, "UNSAFE_componentWillMount": true, "UNSAFE_componentWillReceiveProps": true,
	"UNSAFE_componentWillUpdate": true,
}

var es5LifecycleMethods = map[string]bool{"getInitialState": true, "getDefaultProps": true, "mixins": true}

// isKeyLiteralLike reports whether a key is a literal, a template literal
// without expressions, or an identifier of a node that is not computed.
func isKeyLiteralLike(node, property ast.Node) bool {
	switch p := property.(type) {
	case *ast.Literal:
		return true
	case *ast.TemplateLiteral:
		return len(p.Expressions) == 0
	case *ast.Identifier:
		computed, _ := node.Prop("computed")
		return computed == false
	}
	return false
}

// noUnusedClassComponentMethods ports no-unused-class-component-methods.
func noUnusedClassComponentMethods(ctx *linter.RuleContext) linter.Listeners {
	type classInfo struct {
		classNode      ast.Node
		isClass        bool
		properties     []ast.Node
		usedProperties map[string]bool
		inStatic       bool
	}
	var info *classInfo
	addUsedProperty := func(n ast.Node) {
		if name, ok := stateName(n); ok && name != "" {
			info.usedProperties[name] = true
		}
	}
	reportUnused := func() {
		seen := map[ast.Node]bool{}
		for _, n := range info.properties {
			if seen[n] {
				continue
			}
			seen[n] = true
			name, _ := stateName(n)
			if info.usedProperties[name] || componentLifecycleMethods[name] {
				continue
			}
			if info.isClass && name == "state" || !info.isClass && es5LifecycleMethods[name] {
				continue
			}
			className, _ := reactutil.Name(reactutil.Child(info.classNode, "id"))
			if className != "" {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "unusedWithClass", Data: map[string]any{"name": name, "className": className}})
			} else {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "unused", Data: map[string]any{"name": name, "className": className}})
			}
		}
	}
	exitMethod := func(ast.Node) {
		if info != nil && info.inStatic {
			info.inStatic = false
		}
	}
	member := func(n ast.Node) {
		if info == nil {
			return
		}
		if static, _ := n.Prop("static"); static == true {
			info.inStatic = true
			return
		}
		key := reactutil.Child(n, "key")
		if isKeyLiteralLike(n, key) {
			info.properties = append(info.properties, key)
		}
	}
	return linter.Listeners{
		"ClassDeclaration": func(n ast.Node) {
			if reactutil.IsES6Component(ctx, n) {
				info = &classInfo{classNode: n, isClass: true, usedProperties: map[string]bool{}}
			}
		},
		"ObjectExpression": func(n ast.Node) {
			if reactutil.IsES5Component(ctx, n) {
				info = &classInfo{classNode: n, usedProperties: map[string]bool{}}
			}
		},
		"ClassDeclaration:exit": func(ast.Node) {
			if info == nil {
				return
			}
			reportUnused()
			info = nil
		},
		"ObjectExpression:exit": func(n ast.Node) {
			if info == nil || info.classNode != n {
				return
			}
			reportUnused()
			info = nil
		},
		"Property": func(n ast.Node) {
			if info == nil || info.classNode != n.GetParent() {
				return
			}
			key := n.(*ast.Property).Key
			if isKeyLiteralLike(n, key) {
				info.properties = append(info.properties, key)
			}
		},
		"ClassProperty, MethodDefinition, PropertyDefinition": member,
		"ClassProperty:exit":      exitMethod,
		"MethodDefinition:exit":   exitMethod,
		"PropertyDefinition:exit": exitMethod,
		"MemberExpression": func(n ast.Node) {
			if info == nil || info.inStatic {
				return
			}
			m := n.(*ast.MemberExpression)
			if !reactutil.Is(uncast(m.Object), "ThisExpression") || !isKeyLiteralLike(n, m.Property) {
				return
			}
			if a, ok := n.GetParent().(*ast.AssignmentExpression); ok && a.Left == n {
				info.properties = append(info.properties, m.Property)
			} else {
				addUsedProperty(m.Property)
			}
		},
		"VariableDeclarator": func(n ast.Node) {
			if info == nil || info.inStatic {
				return
			}
			d := n.(*ast.VariableDeclarator)
			pattern, ok := d.ID.(*ast.ObjectPattern)
			if d.Init == nil || !reactutil.Is(uncast(d.Init), "ThisExpression") || !ok {
				return
			}
			for _, p := range pattern.Properties {
				if prop, ok := p.(*ast.Property); ok && isKeyLiteralLike(prop, prop.Key) {
					addUsedProperty(prop.Key)
				}
			}
		},
	}
}

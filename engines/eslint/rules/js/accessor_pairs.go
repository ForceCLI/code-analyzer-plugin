package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// accessorKey is the key of an accessor: its static name, or the tokens
// of its computed key.
type accessorKey struct {
	name     string
	isStatic bool
	tokens   []*linter.Token
}

func (k accessorKey) equal(o accessorKey) bool {
	if k.isStatic || o.isStatic {
		return k.isStatic && o.isStatic && k.name == o.name
	}
	if len(k.tokens) != len(o.tokens) {
		return false
	}
	for i := range k.tokens {
		if k.tokens[i].Type != o.tokens[i].Type || k.tokens[i].Value != o.tokens[i].Value {
			return false
		}
	}
	return true
}

type accessorGroup struct {
	key              accessorKey
	getters, setters []ast.Node
}

func accessorKind(node ast.Node) string {
	v, _ := node.Prop("kind")
	s, _ := v.(string)
	return s
}

// groupAccessors groups the getters and setters of nodes by key.
func groupAccessors(sc *linter.SourceCode, nodes []ast.Node) []*accessorGroup {
	var groups []*accessorGroup
	for _, node := range nodes {
		kind := accessorKind(node)
		if kind != "get" && kind != "set" {
			continue
		}
		var key accessorKey
		if name, ok := astutils.GetStaticPropertyName(node); ok {
			key = accessorKey{name: name, isStatic: true}
		} else {
			key = accessorKey{tokens: sc.GetTokens(propNodeOf(node, "key"))}
		}
		var group *accessorGroup
		for _, g := range groups {
			if g.key.equal(key) {
				group = g
				break
			}
		}
		if group == nil {
			group = &accessorGroup{key: key}
			groups = append(groups, group)
		}
		if kind == "get" {
			group.getters = append(group.getters, node)
		} else {
			group.setters = append(group.setters, node)
		}
	}
	return groups
}

// accessorFunction returns the function of an accessor: the value of a
// property or method, or a TSMethodSignature itself.
func accessorFunction(node ast.Node) ast.Node {
	if node.Type() == "TSMethodSignature" {
		return node
	}
	return propNodeOf(node, "value")
}

func isArgumentOfMethodCall(node ast.Node, index int, object, property string) bool {
	call, ok := node.GetParent().(*ast.CallExpression)
	return ok && astutils.IsSpecificMemberAccess(call.Callee, object, property) && index < len(call.Arguments) && call.Arguments[index] == node
}

// accessorPairs ports accessor-pairs.
func accessorPairs(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	checkGetWithoutSet := optionBool(options, "getWithoutSet", false)
	checkSetWithoutGet := optionBool(options, "setWithoutGet", true)
	enforceForClassMembers := optionBool(options, "enforceForClassMembers", true)
	enforceForTSTypes := optionBool(options, "enforceForTSTypes", false)
	sc := ctx.SourceCode
	report := func(node ast.Node, kind string) {
		switch node.Type() {
		case "Property", "MethodDefinition", "TSMethodSignature":
			suffix := map[string]string{"Property": "InObjectLiteral", "MethodDefinition": "InClass", "TSMethodSignature": "InType"}[node.Type()]
			fn := accessorFunction(node)
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: kind + suffix, Loc: linter.LocOf(astutils.GetFunctionHeadLoc(fn, sc)), Data: map[string]any{"name": astutils.GetFunctionNameWithKind(fn)}})
		default:
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: kind + "InPropertyDescriptor"})
		}
	}
	checkList := func(nodes []ast.Node) {
		for _, g := range groupAccessors(sc, nodes) {
			if checkSetWithoutGet && len(g.setters) > 0 && len(g.getters) == 0 {
				for _, n := range g.setters {
					report(n, "missingGetter")
				}
			}
			if checkGetWithoutSet && len(g.getters) > 0 && len(g.setters) == 0 {
				for _, n := range g.getters {
					report(n, "missingSetter")
				}
			}
		}
	}
	isPropertyDescriptor := func(node ast.Node) bool {
		if isArgumentOfMethodCall(node, 2, "Object", "defineProperty") || isArgumentOfMethodCall(node, 2, "Reflect", "defineProperty") {
			return true
		}
		// The value of a property of the second argument of
		// Object.create or Object.defineProperties.
		parent := node.GetParent()
		if parent == nil || parent.GetParent() == nil {
			return false
		}
		grandparent := parent.GetParent()
		return grandparent.Type() == "ObjectExpression" &&
			(isArgumentOfMethodCall(grandparent, 1, "Object", "create") || isArgumentOfMethodCall(grandparent, 1, "Object", "defineProperties"))
	}
	listeners := linter.Listeners{}
	if !checkSetWithoutGet && !checkGetWithoutSet {
		return listeners
	}
	listeners["ObjectExpression"] = func(n ast.Node) {
		node := n.(*ast.ObjectExpression)
		var properties []ast.Node
		for _, p := range node.Properties {
			if p.Type() == "Property" {
				properties = append(properties, p)
			}
		}
		checkList(properties)
		if !isPropertyDescriptor(node) {
			return
		}
		names := map[string]bool{}
		for _, p := range properties {
			prop := p.(*ast.Property)
			if prop.Kind == "init" && !prop.Computed {
				if id, ok := prop.Key.(*ast.Identifier); ok {
					names[id.Name] = true
				}
			}
		}
		if checkSetWithoutGet && names["set"] && !names["get"] {
			report(node, "missingGetter")
		}
		if checkGetWithoutSet && names["get"] && !names["set"] {
			report(node, "missingSetter")
		}
	}
	if enforceForClassMembers {
		listeners["ClassBody"] = func(n ast.Node) {
			var static, nonStatic []ast.Node
			for _, m := range n.(*ast.ClassBody).Body {
				if md, ok := m.(*ast.MethodDefinition); ok {
					if md.Static {
						static = append(static, m)
					} else {
						nonStatic = append(nonStatic, m)
					}
				}
			}
			checkList(static)
			checkList(nonStatic)
		}
	}
	if enforceForTSTypes {
		listeners["TSTypeLiteral, TSInterfaceBody"] = func(n ast.Node) {
			checkList(tsMethodSignatures(n))
		}
	}
	return listeners
}

func tsMethodSignatures(node ast.Node) []ast.Node {
	key := "body"
	if node.Type() == "TSTypeLiteral" {
		key = "members"
	}
	v, _ := node.Prop(key)
	members, _ := v.([]ast.Node)
	var result []ast.Node
	for _, m := range members {
		if m.Type() == "TSMethodSignature" {
			result = append(result, m)
		}
	}
	return result
}

// groupedAccessorPairs ports grouped-accessor-pairs.
func groupedAccessorPairs(ctx *linter.RuleContext) linter.Listeners {
	order, _ := ctx.Option(0).(string)
	enforceForTSTypes := optionBool(ctx.ObjectOption(1), "enforceForTSTypes", false)
	sc := ctx.SourceCode
	report := func(messageID string, former, latter ast.Node) {
		ctx.Report(linter.ReportDescriptor{
			Node:      latter,
			MessageID: messageID,
			Loc:       linter.LocOf(astutils.GetFunctionHeadLoc(accessorFunction(latter), sc)),
			Data:      map[string]any{"formerName": astutils.GetFunctionNameWithKind(accessorFunction(former)), "latterName": astutils.GetFunctionNameWithKind(accessorFunction(latter))},
		})
	}
	indexOf := func(nodes []ast.Node, n ast.Node) int {
		for i, x := range nodes {
			if x == n {
				return i
			}
		}
		return -1
	}
	checkList := func(nodes []ast.Node, shouldCheck func(ast.Node) bool) {
		var checked []ast.Node
		for _, n := range nodes {
			if shouldCheck(n) {
				checked = append(checked, n)
			}
		}
		for _, g := range groupAccessors(sc, checked) {
			if len(g.getters) != 1 || len(g.setters) != 1 {
				continue
			}
			getter, setter := g.getters[0], g.setters[0]
			getterIndex, setterIndex := indexOf(nodes, getter), indexOf(nodes, setter)
			former, latter := setter, getter
			if getterIndex < setterIndex {
				former, latter = getter, setter
			}
			distance := getterIndex - setterIndex
			if distance < 0 {
				distance = -distance
			}
			if distance > 1 {
				report("notGrouped", former, latter)
			} else if (order == "getBeforeSet" && getterIndex > setterIndex) || (order == "setBeforeGet" && getterIndex < setterIndex) {
				report("invalidOrder", former, latter)
			}
		}
	}
	isMethod := func(static bool) func(ast.Node) bool {
		return func(n ast.Node) bool {
			md, ok := n.(*ast.MethodDefinition)
			return ok && md.Static == static
		}
	}
	return linter.Listeners{
		"ObjectExpression": func(n ast.Node) {
			checkList(n.(*ast.ObjectExpression).Properties, func(p ast.Node) bool { return p.Type() == "Property" })
		},
		"ClassBody": func(n ast.Node) {
			body := n.(*ast.ClassBody).Body
			checkList(body, isMethod(false))
			checkList(body, isMethod(true))
		},
		"TSTypeLiteral, TSInterfaceBody": func(n ast.Node) {
			if !enforceForTSTypes {
				return
			}
			key := "body"
			if n.Type() == "TSTypeLiteral" {
				key = "members"
			}
			v, _ := n.Prop(key)
			members, _ := v.([]ast.Node)
			checkList(members, func(m ast.Node) bool { return m.Type() == "TSMethodSignature" })
		},
	}
}

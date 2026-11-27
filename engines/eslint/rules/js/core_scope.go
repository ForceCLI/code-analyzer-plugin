package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noDupeArgs ports no-dupe-args.
func noDupeArgs(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	check := func(node ast.Node) {
		for _, variable := range sc.GetDeclaredVariables(node) {
			count := 0
			for _, def := range variable.Defs {
				if def.Type == scope.DefParameter {
					count++
				}
			}
			start := astutils.GetOpeningParenOfParams(node, sc).Loc.Start
			end := sc.GetTokenBefore(astutils.FunctionBody(node)).Loc.End
			if count >= 2 {
				ctx.Report(linter.ReportDescriptor{
					Loc:       &linter.ReportLoc{Start: start, End: &end},
					MessageID: "unexpected",
					Data:      map[string]any{"name": variable.Name},
				})
			}
		}
	}
	return linter.Listeners{"FunctionDeclaration": check, "FunctionExpression": check}
}

// noDupeClassMembers ports no-dupe-class-members.
func noDupeClassMembers(ctx *linter.RuleContext) linter.Listeners {
	type state struct{ init, get, set bool }
	type names map[string]*[2]state
	var stack []names
	getState := func(name string, isStatic bool) *state {
		m := stack[len(stack)-1]
		entry := m[name]
		if entry == nil {
			entry = &[2]state{}
			m[name] = entry
		}
		if isStatic {
			return &entry[1]
		}
		return &entry[0]
	}
	return linter.Listeners{
		"Program":        func(ast.Node) { stack = nil },
		"ClassBody":      func(ast.Node) { stack = append(stack, names{}) },
		"ClassBody:exit": func(ast.Node) { stack = stack[:len(stack)-1] },
		"MethodDefinition, PropertyDefinition": func(node ast.Node) {
			var value, key ast.Node
			kind, static := "field", false
			switch n := node.(type) {
			case *ast.MethodDefinition:
				value, key, kind, static = n.Value, n.Key, n.Kind, n.Static
			case *ast.PropertyDefinition:
				value, key, static = n.Value, n.Key, n.Static
			}
			if value != nil && value.Type() == "TSEmptyBodyFunctionExpression" {
				return
			}
			name, ok := astutils.GetStaticPropertyName(node)
			if !ok || kind == "constructor" {
				return
			}
			s := getState(name, static)
			var isDuplicate bool
			switch kind {
			case "get":
				isDuplicate = s.init || s.get
				s.get = true
			case "set":
				isDuplicate = s.init || s.set
				s.set = true
			default:
				isDuplicate = s.init || s.get || s.set
				s.init = true
			}
			if isDuplicate {
				ctx.Report(linter.ReportDescriptor{Loc: linter.LocOf(key.GetLoc()), MessageID: "unexpected", Data: map[string]any{"name": name}})
			}
		},
	}
}

// noDuplicateCase ports no-duplicate-case.
func noDuplicateCase(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"SwitchStatement": func(n ast.Node) {
			var previousTests []ast.Node
			for _, c := range n.(*ast.SwitchStatement).Cases {
				switchCase := c.(*ast.SwitchCase)
				test := switchCase.Test
				if test == nil {
					continue
				}
				duplicate := false
				for _, previous := range previousTests {
					if previous.Type() == test.Type() && astutils.EqualTokens(previous, test, sc) {
						duplicate = true
						break
					}
				}
				if duplicate {
					ctx.Report(linter.ReportDescriptor{Node: switchCase, MessageID: "unexpected"})
				} else {
					previousTests = append(previousTests, test)
				}
			}
		},
	}
}

// jsWhitespace matches JavaScript's \s+.
var jsWhitespace = regexp.MustCompile(`[\t\n\v\f\r \x{00a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)

// noSelfAssign ports no-self-assign.
func noSelfAssign(ctx *linter.RuleContext) linter.Listeners {
	props := true
	if v, ok := ctx.ObjectOption(0)["props"].(bool); ok {
		props = v
	}
	sc := ctx.SourceCode
	report := func(node ast.Node) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "selfAssignment", Data: map[string]any{"name": jsWhitespace.ReplaceAllString(sc.GetText(node), "")}})
	}
	var each func(left, right ast.Node)
	each = func(left, right ast.Node) {
		if left == nil || right == nil {
			return
		}
		switch l := left.(type) {
		case *ast.Identifier:
			if r, ok := right.(*ast.Identifier); ok && l.Name == r.Name {
				report(right)
				return
			}
		case *ast.ArrayPattern:
			if r, ok := right.(*ast.ArrayExpression); ok {
				end := min(len(l.Elements), len(r.Elements))
				for i := 0; i < end; i++ {
					leftElement, rightElement := l.Elements[i], r.Elements[i]
					if leftElement != nil && leftElement.Type() == "RestElement" && i < len(r.Elements)-1 {
						break
					}
					each(leftElement, rightElement)
					if rightElement != nil && rightElement.Type() == "SpreadElement" {
						break
					}
				}
				return
			}
		case *ast.RestElement:
			if r, ok := right.(*ast.SpreadElement); ok {
				each(l.Argument, r.Argument)
				return
			}
		case *ast.ObjectPattern:
			if r, ok := right.(*ast.ObjectExpression); ok && len(r.Properties) >= 1 {
				// Properties before the last spread may be overwritten by
				// it, so only the ones after it are compared.
				startJ := 0
				for i := len(r.Properties) - 1; i >= 0; i-- {
					if t := r.Properties[i].Type(); t == "SpreadElement" || t == "ExperimentalSpreadProperty" {
						startJ = i + 1
						break
					}
				}
				for i := range l.Properties {
					for j := startJ; j < len(r.Properties); j++ {
						each(l.Properties[i], r.Properties[j])
					}
				}
				return
			}
		case *ast.Property:
			if r, ok := right.(*ast.Property); ok && r.Kind == "init" && !r.Method {
				leftName, okL := astutils.GetStaticPropertyName(l)
				rightName, okR := astutils.GetStaticPropertyName(r)
				if okL && okR && leftName == rightName {
					each(l.Value, r.Value)
				}
				return
			}
		}
		if props && astutils.SkipChainExpression(left).Type() == "MemberExpression" &&
			astutils.SkipChainExpression(right).Type() == "MemberExpression" &&
			astutils.IsSameReference(left, right, false) {
			report(right)
		}
	}
	return linter.Listeners{
		"AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			switch node.Operator {
			case "=", "&&=", "||=", "??=":
				each(node.Left, node.Right)
			}
		},
	}
}

// isArgumentOfGlobalMethodCall reports whether node is the argument at
// index of a call of the global objectName.methodName.
func isArgumentOfGlobalMethodCall(node ast.Node, sc *linter.SourceCode, objectName, methodName string, index int) bool {
	call, ok := node.GetParent().(*ast.CallExpression)
	if !ok || index >= len(call.Arguments) || call.Arguments[index] != node || !astutils.IsSpecificMemberAccess(call.Callee, objectName, methodName) {
		return false
	}
	return sc.IsGlobalReference(astutils.SkipChainExpression(call.Callee).(*ast.MemberExpression).Object)
}

func isPropertyDescriptor(node ast.Node, sc *linter.SourceCode) bool {
	if isArgumentOfGlobalMethodCall(node, sc, "Object", "defineProperty", 2) || isArgumentOfGlobalMethodCall(node, sc, "Reflect", "defineProperty", 2) {
		return true
	}
	if p, ok := node.GetParent().(*ast.Property); ok && p.Value == node {
		grandparent := p.GetParent()
		if grandparent.Type() == "ObjectExpression" &&
			(isArgumentOfGlobalMethodCall(grandparent, sc, "Object", "create", 1) || isArgumentOfGlobalMethodCall(grandparent, sc, "Object", "defineProperties", 1)) {
			return true
		}
	}
	return false
}

func isSetter(node ast.Node, sc *linter.SourceCode) bool {
	switch p := node.GetParent().(type) {
	case *ast.MethodDefinition:
		return p.Kind == "set" && p.Value == node
	case *ast.Property:
		if p.Kind == "set" && p.Value == node {
			return true
		}
		name, ok := astutils.GetStaticPropertyName(p)
		return p.Value == node && ok && name == "set" && p.GetParent().Type() == "ObjectExpression" && isPropertyDescriptor(p.GetParent(), sc)
	}
	return false
}

// noSetterReturn ports no-setter-return.
func noSetterReturn(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	type funcInfo struct {
		upper    *funcInfo
		isSetter bool
	}
	var info *funcInfo
	enter := func(node ast.Node) {
		info = &funcInfo{upper: info, isSetter: isSetter(node, sc)}
	}
	exit := func(ast.Node) { info = info.upper }
	report := func(node ast.Node) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "returnsValue"})
	}
	return linter.Listeners{
		"FunctionDeclaration": enter,
		"FunctionExpression":  enter,
		"ArrowFunctionExpression": func(n ast.Node) {
			enter(n)
			node := n.(*ast.ArrowFunctionExpression)
			if info.isSetter && node.Expression {
				report(node.Body)
			}
		},
		"FunctionDeclaration:exit":     exit,
		"FunctionExpression:exit":      exit,
		"ArrowFunctionExpression:exit": exit,
		"ReturnStatement": func(n ast.Node) {
			if info != nil && info.isSetter && n.(*ast.ReturnStatement).Argument != nil {
				report(n)
			}
		},
	}
}

// noShadowRestrictedNames ports no-shadow-restricted-names.
func noShadowRestrictedNames(ctx *linter.RuleContext) linter.Listeners {
	restricted := map[string]bool{"undefined": true, "NaN": true, "Infinity": true, "arguments": true, "eval": true}
	if v, _ := ctx.ObjectOption(0)["reportGlobalThis"].(bool); v {
		restricted["globalThis"] = true
	}
	safelyShadowsUndefined := func(v *scope.Variable) bool {
		if v.Name != "undefined" {
			return false
		}
		for _, ref := range v.References {
			if ref.IsWrite() {
				return false
			}
		}
		for _, def := range v.Defs {
			d, ok := def.Node.(*ast.VariableDeclarator)
			if !ok || d.Init != nil {
				return false
			}
		}
		return true
	}
	reported := map[ast.Node]bool{}
	return linter.Listeners{
		"VariableDeclaration, :function, CatchClause, ImportDeclaration, ClassDeclaration, ClassExpression": func(node ast.Node) {
			for _, variable := range ctx.SourceCode.GetDeclaredVariables(node) {
				if len(variable.Defs) == 0 || !restricted[variable.Name] || safelyShadowsUndefined(variable) {
					continue
				}
				for _, def := range variable.Defs {
					if reported[def.Name] {
						continue
					}
					reported[def.Name] = true
					ctx.Report(linter.ReportDescriptor{Node: def.Name, MessageID: "shadowingRestrictedName", Data: map[string]any{"name": variable.Name}})
				}
			}
		},
	}
}

// preferRestParams ports prefer-rest-params.
func preferRestParams(ctx *linter.RuleContext) linter.Listeners {
	isNotNormalMemberAccess := func(ref *scope.Reference) bool {
		id := ref.Identifier
		m, ok := id.GetParent().(*ast.MemberExpression)
		return !(ok && m.Object == id && !m.Computed)
	}
	check := func(node ast.Node) {
		var argumentsVar *scope.Variable
		for _, v := range ctx.SourceCode.GetScope(node).Variables {
			if v.Name == "arguments" {
				// A declared variable named arguments is not the
				// arguments object.
				if len(v.Identifiers) == 0 {
					argumentsVar = v
				}
				break
			}
		}
		if argumentsVar == nil {
			return
		}
		for _, ref := range argumentsVar.References {
			if isNotNormalMemberAccess(ref) {
				ctx.Report(linter.ReportDescriptor{Node: ref.Identifier, MessageID: "preferRestParams"})
			}
		}
	}
	return linter.Listeners{"FunctionDeclaration:exit": check, "FunctionExpression:exit": check}
}

// preferSpread ports prefer-spread.
func preferSpread(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if !astutils.IsSpecificMemberAccess(node.Callee, "", "apply") || len(node.Arguments) != 2 {
				return
			}
			if t := node.Arguments[1].Type(); t == "ArrayExpression" || t == "SpreadElement" {
				return
			}
			applied := astutils.SkipChainExpression(astutils.SkipChainExpression(node.Callee).(*ast.MemberExpression).Object)
			thisArg := node.Arguments[0]
			valid := false
			if m, ok := applied.(*ast.MemberExpression); ok {
				valid = astutils.EqualTokens(m.Object, thisArg, sc)
			} else {
				valid = astutils.IsNullOrUndefined(thisArg)
			}
			if valid {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "preferSpread"})
			}
		},
	}
}

// validTypeof ports valid-typeof.
func validTypeof(ctx *linter.RuleContext) linter.Listeners {
	validTypes := map[string]bool{"symbol": true, "undefined": true, "object": true, "boolean": true, "number": true, "string": true, "function": true, "bigint": true}
	operators := map[string]bool{"==": true, "===": true, "!=": true, "!==": true}
	requireStringLiterals, _ := ctx.ObjectOption(0)["requireStringLiterals"].(bool)
	var globalScope *scope.Scope
	isReferenceToGlobalVariable := func(node *ast.Identifier) bool {
		v := globalScope.Set[node.Name]
		if v == nil || len(v.Defs) != 0 {
			return false
		}
		for _, ref := range v.References {
			if ref.Identifier == ast.Node(node) {
				return true
			}
		}
		return false
	}
	isTypeofExpression := func(node ast.Node) bool {
		u, ok := node.(*ast.UnaryExpression)
		return ok && u.Operator == "typeof"
	}
	return linter.Listeners{
		"Program": func(node ast.Node) { globalScope = ctx.SourceCode.GetScope(node) },
		"UnaryExpression": func(node ast.Node) {
			if !isTypeofExpression(node) {
				return
			}
			parent, ok := node.GetParent().(*ast.BinaryExpression)
			if !ok || !operators[parent.Operator] {
				return
			}
			sibling := parent.Left
			if parent.Left == node {
				sibling = parent.Right
			}
			if lit, ok := sibling.(*ast.Literal); ok || astutils.IsStaticTemplateLiteral(sibling) {
				var value any
				if ok {
					value = lit.Value
				} else if q := sibling.(*ast.TemplateLiteral).Quasis[0].(*ast.TemplateElement); q.Value.Cooked != nil {
					value = *q.Value.Cooked
				}
				if s, isString := value.(string); !isString || !validTypes[s] {
					ctx.Report(linter.ReportDescriptor{Node: sibling, MessageID: "invalidValue"})
				}
				return
			}
			if id, ok := sibling.(*ast.Identifier); ok && id.Name == "undefined" && isReferenceToGlobalVariable(id) {
				messageID := "invalidValue"
				if requireStringLiterals {
					messageID = "notString"
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      sibling,
					MessageID: messageID,
					Suggest: []linter.SuggestionDescriptor{{
						MessageID: "suggestString",
						Data:      map[string]any{"type": "undefined"},
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(f.ReplaceText(sibling, `"undefined"`))
						},
					}},
				})
				return
			}
			if requireStringLiterals && !isTypeofExpression(sibling) {
				ctx.Report(linter.ReportDescriptor{Node: sibling, MessageID: "notString"})
			}
		},
	}
}

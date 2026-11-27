package js

import (
	"unicode"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// isESIdentifier reports whether name is an identifier that is not a
// reserved word in non-strict code, as esutils' isIdentifierES5 (es6
// false) and isIdentifierES6 (es6 true) do. Identifier characters are
// taken from Go's Unicode tables. Other_ID_Start counts only for ES6, as
// in esutils, whose ES5 tables do not have those characters (such as
// U+1885) as identifier starts.
func isESIdentifier(name string, es6 bool) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		start := r == '$' || r == '_' || unicode.IsLetter(r) || unicode.Is(unicode.Nl, r) || (es6 && unicode.Is(unicode.Other_ID_Start, r))
		part := start || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r) || unicode.Is(unicode.Nd, r) || unicode.Is(unicode.Pc, r) || r == '‌' || r == '‍'
		if (i == 0 && !start) || !part {
			return false
		}
	}
	switch name {
	case "null", "true", "false", "if", "in", "do", "var", "for", "new", "try", "this", "else", "case", "void", "with", "enum",
		"while", "break", "catch", "throw", "const", "class", "super", "return", "typeof", "delete", "switch", "export", "import",
		"default", "finally", "extends", "function", "continue", "debugger", "instanceof":
		return false
	case "yield":
		return !es6
	}
	return true
}

func isModuleExports(pattern ast.Node) bool {
	m, ok := pattern.(*ast.MemberExpression)
	if !ok || !astutils.IsSpecificID(m.Object, "module") {
		return false
	}
	if astutils.IsSpecificID(m.Property, "exports") {
		return true
	}
	lit, ok := m.Property.(*ast.Literal)
	return ok && lit.Value == "exports"
}

// funcNameMatching ports func-name-matching.
func funcNameMatching(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	if _, ok := ctx.Option(0).(map[string]any); !ok {
		options = ctx.ObjectOption(1)
	}
	nameMatches := "always"
	if s, ok := ctx.Option(0).(string); ok {
		nameMatches = s
	}
	considerPropertyDescriptor, _ := options["considerPropertyDescriptor"].(bool)
	includeModuleExports, _ := options["includeCommonJSModuleExports"].(bool)
	ecmaVersion := ctx.LanguageOptions.EcmaVersion
	isPropertyCall := func(objName, funcName string, node ast.Node) bool {
		call, ok := node.(*ast.CallExpression)
		return ok && astutils.IsSpecificMemberAccess(call.Callee, objName, funcName)
	}
	shouldWarn := func(x, y string) bool {
		return (nameMatches == "always" && x != y) || (nameMatches == "never" && x == y)
	}
	report := func(node ast.Node, name, funcName string, isProp bool) {
		var messageID string
		switch {
		case nameMatches == "always" && isProp:
			messageID = "matchProperty"
		case nameMatches == "always":
			messageID = "matchVariable"
		case isProp:
			messageID = "notMatchProperty"
		default:
			messageID = "notMatchVariable"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"name": name, "funcName": funcName}})
	}
	functionName := func(node ast.Node) (string, bool) {
		f, ok := node.(*ast.FunctionExpression)
		if !ok || f.ID == nil {
			return "", false
		}
		return f.ID.(*ast.Identifier).Name, true
	}
	stringLiteral := func(node ast.Node) (string, bool) {
		lit, ok := node.(*ast.Literal)
		if !ok {
			return "", false
		}
		s, ok := lit.Value.(string)
		return s, ok
	}
	keyName := func(node ast.Node) (string, bool) {
		p, ok := node.(*ast.Property)
		if !ok || p.Computed {
			return "", false
		}
		id, ok := p.Key.(*ast.Identifier)
		if !ok {
			return "", false
		}
		return id.Name, true
	}
	ancestor := func(node ast.Node, levels int) ast.Node {
		for ; node != nil && levels > 0; levels-- {
			node = node.GetParent()
		}
		return node
	}
	return linter.Listeners{
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			id, ok := node.ID.(*ast.Identifier)
			if node.Init == nil || !ok {
				return
			}
			if fn, ok := functionName(node.Init); ok && shouldWarn(id.Name, fn) {
				report(node, id.Name, fn, false)
			}
		},
		"AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			fn, hasName := functionName(node.Right)
			if node.Right.Type() != "FunctionExpression" {
				return
			}
			member, isProp := node.Left.(*ast.MemberExpression)
			if isProp && member.Computed && member.Property.Type() != "Literal" {
				return
			}
			if (!includeModuleExports && isModuleExports(node.Left)) || (node.Left.Type() != "Identifier" && !isProp) {
				return
			}
			var name string
			if isProp {
				name, _ = astutils.GetStaticPropertyName(member)
			} else {
				name = node.Left.(*ast.Identifier).Name
			}
			// ESLint checks this name without the ECMAScript version, so
			// with the ES5 rules.
			if hasName && name != "" && isESIdentifier(name, false) && shouldWarn(name, fn) {
				report(node, name, fn, isProp)
			}
		},
		"Property, PropertyDefinition[value]": func(node ast.Node) {
			var key, value ast.Node
			computed := false
			switch p := node.(type) {
			case *ast.Property:
				key, value, computed = p.Key, p.Value, p.Computed
			case *ast.PropertyDefinition:
				key, value, computed = p.Key, p.Value, p.Computed
			}
			fn, ok := functionName(value)
			if !ok {
				return
			}
			if id, ok := key.(*ast.Identifier); ok && !computed {
				propertyName := id.Name
				parent := node.GetParent()
				if considerPropertyDescriptor && propertyName == "value" && parent.Type() == "ObjectExpression" {
					grandparent := parent.GetParent()
					switch {
					case isPropertyCall("Object", "defineProperty", grandparent) || isPropertyCall("Reflect", "defineProperty", grandparent):
						args := grandparent.(*ast.CallExpression).Arguments
						if len(args) > 1 {
							if s, ok := stringLiteral(args[1]); ok && shouldWarn(s, fn) {
								report(node, s, fn, true)
							}
						}
					case isPropertyCall("Object", "defineProperties", ancestor(grandparent, 2)) || isPropertyCall("Object", "create", ancestor(grandparent, 2)):
						if name, ok := keyName(grandparent); ok && shouldWarn(name, fn) {
							report(node, name, fn, true)
						}
					default:
						if shouldWarn(propertyName, fn) {
							report(node, propertyName, fn, true)
						}
					}
				} else if shouldWarn(propertyName, fn) {
					report(node, propertyName, fn, true)
				}
				return
			}
			if s, ok := stringLiteral(key); ok && isESIdentifier(s, ecmaVersion >= 2015) && shouldWarn(s, fn) {
				report(node, s, fn, true)
			}
		},
	}
}

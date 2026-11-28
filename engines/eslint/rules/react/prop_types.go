package react

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/prop-types"] = detect(propTypesRule)
}

func stringsOption(ctx *linter.RuleContext, name string) []string {
	var out []string
	if list, ok := ctx.ObjectOption(0)[name].([]any); ok {
		for _, v := range list {
			out = append(out, jsvalue.ToString(v))
		}
	}
	return out
}

// lookupDeclared looks up a key in declared prop types as JavaScript
// reads a property of a plain object: the names of Object.prototype give
// a function (no type, no children), and __proto__ gives an object
// without a type.
func lookupDeclared(declared *propMap, key string) (t *propType, found, prototypeFunction bool) {
	if declared != nil {
		if t, ok := declared.get(key); ok {
			return t, true, false
		}
	}
	if key == "__proto__" {
		return &propType{}, true, false
	}
	if objectPrototypeKeys[key] {
		return nil, true, true
	}
	return nil, false, false
}

// isDeclaredIn is prop-types' internalIsDeclaredInComponent.
func isDeclaredIn(declared *propMap, keyList []string) bool {
	for i, key := range keyList {
		t, found, prototypeFunction := lookupDeclared(declared, key)
		if !found {
			t, found, prototypeFunction = lookupDeclared(declared, "__ANY_KEY__")
		}
		if !found {
			return key == computedProp
		}
		if prototypeFunction {
			declared = nil
			continue
		}
		if t.typ == "" {
			return true
		}
		if t.typ == "union" {
			if i+1 >= len(keyList) {
				return true
			}
			for _, u := range t.unionChildren {
				m := newOrderedMap[*propType]()
				m.set(key, u)
				if isDeclaredIn(m, keyList[i:]) {
					return true
				}
			}
			return false
		}
		declared = t.children
	}
	return true
}

// propTypesRule ports prop-types.
func propTypesRule(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	ignored := stringsOption(ctx, "ignore")
	skipUndeclared := boolOption(ctx, "skipUndeclared")
	mustBeValidated := func(c *component) bool {
		if c == nil {
			return false
		}
		return c.hasUsedPropTypes && !c.ignorePropsValidation && !(skipUndeclared && c.declaredPropTypes == nil)
	}
	isDeclaredInComponent := func(node ast.Node, names []string) bool {
		for ; node != nil; node = node.GetParent() {
			c := comps.get(node)
			if c != nil && c.confidence >= 2 && isDeclaredIn(c.declaredPropTypes, names) {
				return true
			}
		}
		return false
	}
	checkNestedComponent := func(c *component, list []*component) bool {
		call, ok := c.node.(*ast.CallExpression)
		if !ok || !isCalleeNamed(call, "memo") || len(call.Arguments) == 0 {
			return false
		}
		arg, ok := call.Arguments[0].(*ast.CallExpression)
		if !ok || !isCalleeNamed(arg, "forwardRef") {
			return false
		}
		for _, inner := range list {
			if inner.node.GetRange()[0] == arg.GetRange()[0] {
				return inner.ignorePropsValidation || mustBeValidated(inner)
			}
		}
		return false
	}
	return linter.Listeners{
		"Program:exit": func(ast.Node) {
			list := comps.list()
			for _, c := range list {
				if !mustBeValidated(c) || checkNestedComponent(c, list) {
					continue
				}
				for _, p := range c.used() {
					if p.node == nil || len(p.allNames) == 0 || contains(ignored, p.allNames[0]) || isDeclaredInComponent(c.node, p.allNames) {
						continue
					}
					name := strings.ReplaceAll(strings.Join(p.allNames, "."), "."+computedProp, "[]")
					ctx.Report(linter.ReportDescriptor{Node: p.node, MessageID: "missingPropType", Data: map[string]any{"name": name}})
				}
			}
		},
	}
}

func isCalleeNamed(call *ast.CallExpression, name string) bool {
	n, ok := call.Callee.(*ast.Identifier)
	return ok && n.Name == name
}

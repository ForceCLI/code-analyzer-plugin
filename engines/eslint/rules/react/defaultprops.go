package react

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var quotesRegex = regexp.MustCompile(`^["']|["']$`)

type defaultPropsState struct {
	ctx   *linter.RuleContext
	comps *components
	d     *detector
}

func (s *defaultPropsState) resolveNodeValue(node ast.Node) ast.Node {
	if node == nil {
		return nil
	}
	if id, ok := node.(*ast.Identifier); ok {
		return reactutil.FindVariableByName(s.ctx, node, id.Name)
	}
	if call, ok := node.(*ast.CallExpression); ok {
		if name, ok := reactutil.Name(call.Callee); ok && reactutil.IsPropWrapperFunction(s.ctx, name) && len(call.Arguments) > 0 {
			return s.resolveNodeValue(call.Arguments[0])
		}
	}
	return node
}

// defaultPropsOf returns the default props of an object expression, or
// false when it has a spread (upstream's 'unresolved').
func (s *defaultPropsState) defaultPropsOf(obj *ast.ObjectExpression) ([]*defaultProp, bool) {
	for _, p := range obj.Properties {
		if p.Type() == "SpreadElement" {
			return nil, false
		}
	}
	var out []*defaultProp
	for _, p := range obj.Properties {
		key := reactutil.Child(p, "key")
		out = append(out, &defaultProp{name: quotesRegex.ReplaceAllString(s.ctx.SourceCode.GetText(key), ""), node: p})
	}
	return out, true
}

func (s *defaultPropsState) markUnresolved(comp *component) {
	s.comps.set(comp.node, nil, func(c *component) {
		c.defaultPropsUnresolved = true
		c.defaultProps = nil
	})
}

func (s *defaultPropsState) add(comp *component, props []*defaultProp, resolved bool) {
	if comp.defaultPropsUnresolved {
		return
	}
	if !resolved {
		s.markUnresolved(comp)
		return
	}
	merged := newOrderedMap[*defaultProp]()
	if comp.defaultProps != nil {
		for _, k := range comp.defaultProps.orderedKeys() {
			v, _ := comp.defaultProps.get(k)
			merged.set(k, v)
		}
	}
	for _, p := range props {
		merged.set(p.name, p)
	}
	s.comps.set(comp.node, nil, func(c *component) { c.defaultProps = merged })
}

func defaultPropsInstructions(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	s := &defaultPropsState{ctx: ctx, comps: comps, d: d}
	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			if !reactutil.IsDefaultPropsDeclaration(n) {
				return
			}
			comp := d.getRelatedComponent(n)
			if comp == nil {
				return
			}
			switch parent := n.GetParent().(type) {
			case *ast.AssignmentExpression:
				expression := s.resolveNodeValue(parent.Right)
				obj, ok := expression.(*ast.ObjectExpression)
				if !ok {
					s.markUnresolved(comp)
					return
				}
				props, resolved := s.defaultPropsOf(obj)
				s.add(comp, props, resolved)
			case *ast.MemberExpression:
				if a, ok := parent.GetParent().(*ast.AssignmentExpression); ok {
					s.add(comp, []*defaultProp{{name: nameOf(parent.Property), node: a}}, true)
				}
			}
		},
		"MethodDefinition": func(n ast.Node) {
			m := n.(*ast.MethodDefinition)
			if !m.Static || m.Kind != "get" || !reactutil.IsDefaultPropsDeclaration(n) {
				return
			}
			comp := comps.get(reactutil.GetParentES6Component(ctx, n))
			if comp == nil {
				return
			}
			ret, ok := reactutil.FindReturnStatement(n).(*ast.ReturnStatement)
			if !ok || ret == nil {
				return
			}
			if obj, ok := s.resolveNodeValue(ret.Argument).(*ast.ObjectExpression); ok {
				props, resolved := s.defaultPropsOf(obj)
				s.add(comp, props, resolved)
			}
		},
		"ClassProperty, PropertyDefinition": func(n ast.Node) {
			p, ok := n.(*ast.PropertyDefinition)
			if !ok || !p.Static || p.Value == nil {
				return
			}
			name := reactutil.GetPropertyName(n)
			if name != "defaultProps" && name != "getDefaultProps" {
				return
			}
			comp := comps.get(reactutil.GetParentES6Component(ctx, n))
			if comp == nil {
				return
			}
			if obj, ok := s.resolveNodeValue(p.Value).(*ast.ObjectExpression); ok {
				props, resolved := s.defaultPropsOf(obj)
				s.add(comp, props, resolved)
			}
		},
		"ObjectExpression": func(n ast.Node) {
			if !reactutil.IsES5Component(ctx, n) {
				return
			}
			comp := comps.get(n)
			if comp == nil {
				return
			}
			for _, property := range n.(*ast.ObjectExpression).Properties {
				if property.Type() == "SpreadElement" {
					continue
				}
				if reactutil.IsDefaultPropsDeclaration(property) && reactutil.Is(reactutil.Child(property, "value"), "FunctionExpression") {
					ret, ok := reactutil.FindReturnStatement(property).(*ast.ReturnStatement)
					if !ok || ret == nil {
						return
					}
					obj, ok := ret.Argument.(*ast.ObjectExpression)
					if !ok {
						return
					}
					props, resolved := s.defaultPropsOf(obj)
					s.add(comp, props, resolved)
				}
			}
		},
	}
}

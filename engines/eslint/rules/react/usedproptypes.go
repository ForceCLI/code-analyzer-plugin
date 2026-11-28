package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var lifeCycleMethods = []string{"componentWillReceiveProps", "shouldComponentUpdate", "componentWillUpdate", "componentDidUpdate"}

var asyncSafeLifeCycleMethods = []string{"getDerivedStateFromProps", "getSnapshotBeforeUpdate", "UNSAFE_componentWillReceiveProps", "UNSAFE_componentWillUpdate"}

// objectPrototypeKeys are the properties of Object.prototype.
var objectPrototypeKeys = map[string]bool{
	"constructor": true, "__defineGetter__": true, "__defineSetter__": true, "hasOwnProperty": true,
	"__lookupGetter__": true, "__lookupSetter__": true, "isPrototypeOf": true, "propertyIsEnumerable": true,
	"toString": true, "valueOf": true, "__proto__": true, "toLocaleString": true,
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// propVariables is createPropVariables: the variables that hold props,
// by name, with the path of props they hold, in a stack of function
// scopes. As upstream, a scope copies the map on each write until a scope
// below it is popped.
type propVariables struct {
	vars           map[string][]string
	hasBeenWritten bool
	stack          []*propVariablesFrame
}

type propVariablesFrame struct {
	vars           map[string][]string
	hasBeenWritten bool
}

func newPropVariables() *propVariables {
	p := &propVariables{vars: map[string][]string{}}
	p.stack = []*propVariablesFrame{{vars: p.vars}}
	return p
}

func (p *propVariables) pushScope() {
	p.stack = append(p.stack, &propVariablesFrame{vars: p.vars})
}

func (p *propVariables) popScope() {
	p.stack = p.stack[:len(p.stack)-1]
	top := p.stack[len(p.stack)-1]
	p.vars = top.vars
	p.hasBeenWritten = top.hasBeenWritten
}

func (p *propVariables) set(name string, allNames []string) {
	if !p.hasBeenWritten {
		copied := make(map[string][]string, len(p.vars)+1)
		for k, v := range p.vars {
			copied[k] = v
		}
		p.vars = copied
		top := p.stack[len(p.stack)-1]
		top.vars = copied
		top.hasBeenWritten = true
	}
	if allNames == nil {
		allNames = []string{}
	}
	p.vars[name] = allNames
}

func (p *propVariables) get(name string) ([]string, bool) {
	v, ok := p.vars[name]
	return v, ok
}

func isCommonVariableNameForProps(name string) bool {
	return name == "props" || name == "nextProps" || name == "prevProps"
}

func inLifeCycleMethod(ctx *linter.RuleContext, node ast.Node, checkAsyncSafe bool) bool {
	for s := ctx.SourceCode.GetScope(node); s != nil; s = s.Upper {
		if s.Block == nil || s.Block.GetParent() == nil {
			continue
		}
		key := reactutil.Child(s.Block.GetParent(), "key")
		if key == nil {
			continue
		}
		name, _ := reactutil.Name(key)
		if contains(lifeCycleMethods, name) {
			return true
		}
		if checkAsyncSafe && contains(asyncSafeLifeCycleMethods, name) {
			return true
		}
	}
	return false
}

func isNodeALifeCycleMethod(node ast.Node, checkAsyncSafe bool) bool {
	key := reactutil.Child(node, "key")
	if key == nil {
		return false
	}
	if kind, ok := node.Prop("kind"); ok && kind == "constructor" {
		return true
	}
	name, ok := reactutil.Name(key)
	if !ok {
		return false
	}
	if contains(lifeCycleMethods, name) {
		return true
	}
	return checkAsyncSafe && contains(asyncSafeLifeCycleMethods, name)
}

func isInLifeCycleMethod(node ast.Node, checkAsyncSafe bool) bool {
	for n := node; n != nil; n = n.GetParent() {
		if (n.Type() == "MethodDefinition" || n.Type() == "Property") && isNodeALifeCycleMethod(n, checkAsyncSafe) {
			return true
		}
	}
	return false
}

func isSetStateUpdater(node ast.Node) bool {
	call, ok := node.GetParent().(*ast.CallExpression)
	if !ok {
		return false
	}
	callee := reactutil.UnwrapTSAsExpression(call.Callee)
	property := reactutil.Child(callee, "property")
	return property != nil && reactutil.NameIs(property, "setState") && len(call.Arguments) > 0 && call.Arguments[0] == node
}

func isPropArgumentInSetStateUpdater(ctx *linter.RuleContext, node ast.Node, name string, nameOK bool) bool {
	if !nameOK {
		return false
	}
	for s := ctx.SourceCode.GetScope(node); s != nil; s = s.Upper {
		if s.Block == nil {
			continue
		}
		call, ok := s.Block.GetParent().(*ast.CallExpression)
		if !ok {
			continue
		}
		callee := reactutil.UnwrapTSAsExpression(call.Callee)
		property := reactutil.Child(callee, "property")
		if property != nil && reactutil.NameIs(property, "setState") && len(call.Arguments) > 0 &&
			call.Arguments[0].GetRange()[0] == s.Block.GetRange()[0] {
			params := reactutil.Children(call.Arguments[0], "params")
			if len(params) > 1 {
				return reactutil.NameIs(params[1], name)
			}
		}
	}
	return false
}

func isInClassComponent(ctx *linter.RuleContext, node ast.Node) bool {
	return reactutil.GetParentES6Component(ctx, node) != nil || reactutil.GetParentES5Component(ctx, node) != nil
}

func isThisDotProps(node ast.Node) bool {
	m, ok := node.(*ast.MemberExpression)
	return ok && reactutil.UnwrapTSAsExpression(m.Object).Type() == "ThisExpression" && reactutil.NameIs(m.Property, "props")
}

func hasSpreadOperator(ctx *linter.RuleContext, node ast.Node) bool {
	tokens := ctx.SourceCode.GetTokens(node)
	return len(tokens) > 0 && tokens[0].Value == "..."
}

func isPropTypesUsageByMemberExpression(ctx *linter.RuleContext, node ast.Node, checkAsyncSafe bool) bool {
	object := reactutil.UnwrapTSAsExpression(reactutil.Child(node, "object"))
	objectName, objectNameOK := reactutil.Name(object)
	if isInClassComponent(ctx, node) {
		if isThisDotProps(object) {
			return true
		}
		if isCommonVariableNameForProps(objectName) && (inLifeCycleMethod(ctx, node, checkAsyncSafe) || reactutil.InConstructor(ctx.SourceCode, node)) {
			return true
		}
		return isPropArgumentInSetStateUpdater(ctx, node, objectName, objectNameOK)
	}
	return objectNameOK && objectName == "props" && !reactutil.IsAssignmentLHS(node)
}

const computedProp = "__COMPUTED_PROP__"

// usedPropertyName is usedPropTypes.js getPropertyName; it returns false
// for upstream's undefined.
func usedPropertyName(ctx *linter.RuleContext, node ast.Node, checkAsyncSafe bool) (string, bool) {
	m, ok := node.(*ast.MemberExpression)
	if !ok || m.Property == nil {
		return "", false
	}
	switch p := m.Property.(type) {
	case *ast.Identifier:
		if m.Computed {
			return computedProp, true
		}
		return p.Name, true
	case *ast.MemberExpression:
		return "", false
	case *ast.Literal:
		if s, ok := p.Value.(string); ok {
			return s, true
		}
		if _, ok := p.Value.(float64); ok && p.Regex == nil && p.Bigint == "" {
			if isPropTypesUsageByMemberExpression(ctx, node, checkAsyncSafe) {
				return p.Raw, true
			}
		}
	}
	if m.Computed {
		return computedProp, true
	}
	return "", false
}

type usedPropTypesState struct {
	ctx            *linter.RuleContext
	comps          *components
	d              *detector
	checkAsyncSafe bool
	vars           *propVariables
}

func (s *usedPropTypesState) markPropTypesAsUsed(node ast.Node, parentNames []string) {
	var typ string
	var name string
	var allNames []string
	var properties []ast.Node
	switch n := node.(type) {
	case *ast.MemberExpression:
		var ok bool
		name, ok = usedPropertyName(s.ctx, node, s.checkAsyncSafe)
		if ok && name != "" {
			allNames = append(append([]string{}, parentNames...), name)
			if parent, isMember := n.GetParent().(*ast.MemberExpression); isMember && parent.Object == node {
				s.markPropTypesAsUsed(parent, allNames)
			}
			if decl, isDecl := n.GetParent().(*ast.VariableDeclarator); isDecl {
				if decl.ID.Type() == "ObjectPattern" {
					s.markPropTypesAsUsed(decl.ID, allNames)
				}
				if id, isID := decl.ID.(*ast.Identifier); isID {
					s.vars.set(id.Name, allNames)
				}
			}
			if name != computedProp {
				typ = "direct"
			}
		}
	case *ast.ArrowFunctionExpression, *ast.FunctionDeclaration, *ast.FunctionExpression:
		params := reactutil.Children(node, "params")
		if len(params) == 0 {
			break
		}
		typ = "destructuring"
		propParam := params[0]
		if isSetStateUpdater(node) {
			if len(params) < 2 {
				// params[1] is undefined; upstream reads its type.
				typ = ""
				break
			}
			propParam = params[1]
		}
		if a, ok := propParam.(*ast.AssignmentPattern); ok {
			properties = reactutil.Children(a.Left, "properties")
		} else {
			properties = reactutil.Children(propParam, "properties")
		}
	case *ast.ObjectPattern:
		typ = "destructuring"
		properties = n.Properties
	}
	comp := s.comps.get(s.d.getParentComponent(node))
	used := &usedList{}
	ignoreUnused := false
	if comp != nil {
		if comp.usedPropTypes != nil {
			used = comp.usedPropTypes
		}
		ignoreUnused = comp.ignoreUnusedPropTypesValidation
	}
	switch typ {
	case "direct":
		if objectPrototypeKeys[name] {
			break
		}
		used.props = append(used.props, &usedProp{name: name, allNames: allNames, node: reactutil.Child(node, "property")})
	case "destructuring":
		for _, property := range properties {
			computed, _ := property.Prop("computed")
			if hasSpreadOperator(s.ctx, property) || computed == true {
				ignoreUnused = true
				break
			}
			key, keyOK := reactutil.GetKeyValue(s.ctx.SourceCode, property)
			if !keyOK || !truthy(key) || property.Type() != "Property" {
				break
			}
			propName := keyString(key, keyOK)
			names := append(append([]string{}, parentNames...), propName)
			used.props = append(used.props, &usedProp{allNames: names, name: propName, node: property})
			value := property.(*ast.Property).Value
			if value.Type() == "ObjectPattern" {
				s.markPropTypesAsUsed(value, names)
			} else if id, ok := value.(*ast.Identifier); ok {
				s.vars.set(id.Name, names)
			}
		}
	}
	target := node
	if comp != nil {
		target = comp.node
	}
	s.comps.set(target, used.props, func(c *component) {
		c.ignoreUnusedPropTypesValidation = ignoreUnused
	})
}

func (s *usedPropTypesState) markDestructuredFunctionArgumentsAsUsed(node ast.Node) {
	params := reactutil.Children(node, "params")
	var param ast.Node
	if isSetStateUpdater(node) {
		if len(params) > 1 {
			param = params[1]
		}
	} else if len(params) > 0 {
		param = params[0]
	}
	destructuring := false
	if param != nil {
		if param.Type() == "ObjectPattern" {
			destructuring = true
		} else if a, ok := param.(*ast.AssignmentPattern); ok && a.Left.Type() == "ObjectPattern" {
			destructuring = true
		}
	}
	if destructuring && (s.comps.get(node) != nil || s.comps.get(node.GetParent()) != nil) {
		s.markPropTypesAsUsed(node, nil)
	}
}

func usedPropTypesInstructions(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	s := &usedPropTypesState{
		ctx:            ctx,
		comps:          comps,
		d:              d,
		checkAsyncSafe: reactutil.TestReactVersion(ctx, ">= 16.3.0"),
		vars:           newPropVariables(),
	}
	handleFunctionLikeExpressions := func(node ast.Node) {
		s.vars.pushScope()
		if params := reactutil.Children(node, "params"); len(params) >= 2 && isSetStateUpdater(node) {
			s.markPropTypesAsUsed(node, nil)
		}
		s.markDestructuredFunctionArgumentsAsUsed(node)
	}
	popScope := func(ast.Node) { s.vars.popScope() }
	return linter.Listeners{
		"VariableDeclarator": func(n ast.Node) {
			decl := n.(*ast.VariableDeclarator)
			init := reactutil.UnwrapTSAsExpression(decl.Init)
			if isThisDotProps(init) && isInClassComponent(ctx, n) && decl.ID.Type() == "Identifier" {
				s.vars.set(nameOf(decl.ID), []string{})
			}
			pattern, ok := decl.ID.(*ast.ObjectPattern)
			if !ok || init == nil {
				return
			}
			var propsProperty *ast.Property
			for _, p := range pattern.Properties {
				prop, ok := p.(*ast.Property)
				if !ok || prop.Key == nil {
					continue
				}
				if reactutil.NameIs(prop.Key, "props") {
					propsProperty = prop
					break
				}
				if lit, ok := prop.Key.(*ast.Literal); ok && lit.Value == any("props") {
					propsProperty = prop
					break
				}
			}
			if init.Type() == "ThisExpression" && propsProperty != nil && propsProperty.Value.Type() == "ObjectPattern" {
				s.markPropTypesAsUsed(propsProperty.Value, nil)
				return
			}
			if init.Type() == "ThisExpression" && propsProperty != nil && reactutil.NameIs(propsProperty.Value, "props") {
				s.vars.set("props", []string{})
				return
			}
			initName, initNameOK := reactutil.Name(init)
			if initNameOK && isCommonVariableNameForProps(initName) &&
				(d.getParentStatelessComponent(n) != nil || isInLifeCycleMethod(n, s.checkAsyncSafe)) {
				s.markPropTypesAsUsed(decl.ID, nil)
				return
			}
			if isThisDotProps(init) && isInClassComponent(ctx, n) {
				s.markPropTypesAsUsed(decl.ID, nil)
				return
			}
			if initNameOK {
				if names, ok := s.vars.get(initName); ok {
					s.markPropTypesAsUsed(decl.ID, names)
				}
			}
		},
		"FunctionDeclaration":          handleFunctionLikeExpressions,
		"ArrowFunctionExpression":      handleFunctionLikeExpressions,
		"FunctionExpression":           handleFunctionLikeExpressions,
		"FunctionDeclaration:exit":     popScope,
		"ArrowFunctionExpression:exit": popScope,
		"FunctionExpression:exit":      popScope,
		"JSXSpreadAttribute": func(n ast.Node) {
			comp := comps.get(d.getParentComponent(n))
			target := n
			if comp != nil {
				target = comp.node
			}
			ignore := n.(*ast.JSXSpreadAttribute).Argument.Type() != "ObjectExpression"
			comps.set(target, nil, func(c *component) { c.ignoreUnusedPropTypesValidation = ignore })
		},
		"MemberExpression, OptionalMemberExpression": func(n ast.Node) {
			if isPropTypesUsageByMemberExpression(ctx, n, s.checkAsyncSafe) {
				s.markPropTypesAsUsed(n, nil)
				return
			}
			name, ok := reactutil.Name(reactutil.UnwrapTSAsExpression(reactutil.Child(n, "object")))
			if !ok {
				return
			}
			if names, ok := s.vars.get(name); ok {
				s.markPropTypesAsUsed(n, names)
			}
		},
		"ObjectPattern": func(n ast.Node) {
			parent := n.GetParent()
			if parent == nil || len(n.(*ast.ObjectPattern).Properties) == 0 {
				return
			}
			if isNodeALifeCycleMethod(parent.GetParent(), s.checkAsyncSafe) {
				s.markPropTypesAsUsed(parent, nil)
			}
		},
		"Program:exit": func(ast.Node) {
			for _, comp := range comps.list() {
				if comp.ignorePropsValidation || comp.declaredPropTypes == nil {
					continue
				}
				for _, key := range comp.declaredPropTypes.orderedKeys() {
					t, _ := comp.declaredPropTypes.get(key)
					if t.node == nil {
						continue
					}
					if value := reactutil.Child(t.node, "value"); value != nil && reactutil.IsFunctionLikeExpression(value) {
						s.markPropTypesAsUsed(value, nil)
					}
				}
			}
		},
	}
}

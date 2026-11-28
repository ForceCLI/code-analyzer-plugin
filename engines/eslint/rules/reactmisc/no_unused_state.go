package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-unused-state"] = noUnusedState
}

func uncast(n ast.Node) ast.Node {
	for n != nil && n.Type() == "TypeCastExpression" {
		n = reactutil.Child(n, "expression")
	}
	return n
}

// stateName is no-unused-state's getName: the name of an identifier, the
// string value of a literal or the text of a template literal without
// expressions; false for other nodes (upstream's null).
func stateName(n ast.Node) (string, bool) {
	n = uncast(n)
	switch x := n.(type) {
	case *ast.Identifier:
		return x.Name, true
	case *ast.Literal:
		return jsvalue.ToString(literalValue(x)), true
	case *ast.TemplateLiteral:
		if len(x.Expressions) == 0 {
			return x.Quasis[0].(*ast.TemplateElement).Value.Raw, true
		}
	}
	return "", false
}

func isThisExpression(n ast.Node) bool {
	return reactutil.Is(reactutil.UnwrapTSAsExpression(uncast(n)), "ThisExpression")
}

func isSetStateCallNode(n ast.Node) bool {
	call, ok := n.(*ast.CallExpression)
	if !ok {
		return false
	}
	m, ok := reactutil.UnwrapTSAsExpression(call.Callee).(*ast.MemberExpression)
	if !ok || !isThisExpression(m.Object) {
		return false
	}
	name, ok := stateName(m.Property)
	return ok && name == "setState"
}

type stateClassInfo struct {
	stateFields     []ast.Node
	usedStateFields map[string]bool
	// aliases is nil where upstream's aliases is null.
	aliases map[string]bool
}

var stateParameterMethods = []string{"shouldComponentUpdate", "componentWillUpdate", "UNSAFE_componentWillUpdate", "getSnapshotBeforeUpdate", "componentDidUpdate"}

// noUnusedState ports no-unused-state. Upstream throws for a
// getInitialState function of a createReactClass component whose body is
// empty or ends with a return statement without an argument; the port
// adds no state fields for it.
func noUnusedState(ctx *linter.RuleContext) linter.Listeners {
	var classInfo *stateClassInfo
	newClassInfo := func() *stateClassInfo {
		return &stateClassInfo{usedStateFields: map[string]bool{}}
	}
	isStateParameterReference := func(n ast.Node) bool {
		nodeName := nameProperty(n)
		for s := ctx.SourceCode.GetScope(n); s != nil; s = s.Upper {
			if s.Block == nil {
				continue
			}
			parent, ok := s.Block.GetParent().(*ast.MethodDefinition)
			if !ok {
				continue
			}
			keyName, _ := reactutil.Name(parent.Key)
			if !((parent.Static && keyName == "getDerivedStateFromProps") || contains(stateParameterMethods, keyName)) {
				continue
			}
			fn, ok := parent.Value.(*ast.FunctionExpression)
			if !ok || len(fn.Params) < 2 {
				continue
			}
			if nameProperty(fn.Params[1]) == nodeName {
				return true
			}
		}
		return false
	}
	isStateReference := func(n ast.Node) bool {
		n = uncast(n)
		if m, ok := n.(*ast.MemberExpression); ok && isThisExpression(m.Object) && reactutil.NameIs(m.Property, "state") {
			return true
		}
		if id, ok := n.(*ast.Identifier); ok && classInfo.aliases != nil && classInfo.aliases[id.Name] {
			return true
		}
		return isStateParameterReference(n)
	}
	addStateFields := func(n *ast.ObjectExpression) {
		for _, p := range n.Properties {
			prop, ok := p.(*ast.Property)
			if !ok {
				continue
			}
			switch key := prop.Key.(type) {
			case *ast.Literal:
			case *ast.TemplateLiteral:
				if len(key.Expressions) != 0 {
					continue
				}
			case *ast.Identifier:
				if prop.Computed {
					continue
				}
			default:
				continue
			}
			if _, ok := stateName(prop.Key); ok {
				classInfo.stateFields = append(classInfo.stateFields, prop)
			}
		}
	}
	addUsedStateField := func(n ast.Node) {
		if classInfo == nil {
			return
		}
		if name, ok := stateName(n); ok && name != "" {
			classInfo.usedStateFields[name] = true
		}
	}
	addAlias := func(n ast.Node) {
		if name, ok := stateName(n); ok {
			classInfo.aliases[name] = true
		}
	}
	handleStateDestructuring := func(n *ast.ObjectPattern) {
		for _, p := range n.Properties {
			switch prop := p.(type) {
			case *ast.Property:
				addUsedStateField(prop.Key)
			case *ast.RestElement:
				if classInfo.aliases != nil {
					addAlias(prop.Argument)
				}
			}
		}
	}
	handleAssignment := func(left, right ast.Node) {
		right = reactutil.UnwrapTSAsExpression(right)
		switch l := left.(type) {
		case *ast.Identifier:
			if isStateReference(right) && classInfo.aliases != nil {
				classInfo.aliases[l.Name] = true
			}
		case *ast.ObjectPattern:
			if isStateReference(right) {
				handleStateDestructuring(l)
			} else if isThisExpression(right) && classInfo.aliases != nil {
				for _, p := range l.Properties {
					prop, ok := p.(*ast.Property)
					if !ok {
						continue
					}
					if name, ok := stateName(prop.Key); !ok || name != "state" {
						continue
					}
					if name, ok := stateName(prop.Value); ok && name != "" {
						classInfo.aliases[name] = true
					} else if pattern, ok := prop.Value.(*ast.ObjectPattern); ok {
						handleStateDestructuring(pattern)
					}
				}
			}
		}
	}
	reportUnusedFields := func() {
		for _, n := range classInfo.stateFields {
			name, _ := stateName(n.(*ast.Property).Key)
			if !classInfo.usedStateFields[name] {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "unusedStateField", Data: map[string]any{"name": name}})
			}
		}
	}
	enterClass := func(n ast.Node) {
		if reactutil.IsES6Component(ctx, n) {
			classInfo = newClassInfo()
		}
	}
	exitClass := func(ast.Node) {
		if classInfo == nil {
			return
		}
		reportUnusedFields()
		classInfo = nil
	}
	isGDSFP := func(n ast.Node) bool {
		name, ok := stateName(reactutil.Child(n, "key"))
		static, _ := n.Prop("static")
		if static != true || !ok || name != "getDerivedStateFromProps" {
			return false
		}
		return len(reactutil.Children(reactutil.Child(n, "value"), "params")) >= 2
	}
	isStaticNode := func(n ast.Node) bool {
		static, _ := n.Prop("static")
		return static == true
	}
	isArrowValue := func(n ast.Node) bool {
		return reactutil.Is(reactutil.Child(n, "value"), "ArrowFunctionExpression")
	}
	classProperty := func(n ast.Node) {
		if classInfo == nil {
			return
		}
		value := reactutil.UnwrapTSAsExpression(reactutil.Child(n, "value"))
		name, ok := stateName(reactutil.Child(n, "key"))
		if ok && name == "state" && !isStaticNode(n) {
			if obj, ok := value.(*ast.ObjectExpression); ok {
				addStateFields(obj)
			}
		}
		if !isStaticNode(n) && reactutil.Is(value, "ArrowFunctionExpression") {
			classInfo.aliases = map[string]bool{}
		}
	}
	gdsfpProperty := func(n ast.Node) {
		if !isGDSFP(n) {
			return
		}
		value := reactutil.Child(n, "value")
		var childScope = ctx.SourceCode.GetScope(n)
		found := false
		for _, c := range childScope.ChildScopes {
			if c.Block == value {
				childScope, found = c, true
				break
			}
		}
		if !found {
			return
		}
		var fnScope = childScope.VariableScope
		found = false
		for _, c := range fnScope.ChildScopes {
			if c.Block == value {
				fnScope, found = c, true
				break
			}
		}
		if !found {
			return
		}
		stateArg := reactutil.Children(value, "params")[1]
		argName := nameProperty(stateArg)
		for _, v := range fnScope.Variables {
			if !argName.defined || v.Name != argName.name {
				continue
			}
			for _, ref := range v.References {
				if m, ok := ref.Identifier.GetParent().(*ast.MemberExpression); ok {
					addUsedStateField(m.Property)
				}
			}
			break
		}
	}
	memberExpression := func(n ast.Node) {
		if classInfo == nil {
			return
		}
		m := n.(*ast.MemberExpression)
		if isStateReference(reactutil.UnwrapTSAsExpression(m.Object)) {
			if m.Computed && m.Property.Type() != "Literal" {
				classInfo = nil
				return
			}
			addUsedStateField(m.Property)
		} else if isStateReference(n) && reactutil.IsCallExpression(n.GetParent()) {
			classInfo = nil
		}
	}
	spread := func(n ast.Node) {
		if classInfo != nil && isStateReference(reactutil.Child(n, "argument")) {
			classInfo = nil
		}
	}
	return linter.Listeners{
		"ClassDeclaration":      enterClass,
		"ClassDeclaration:exit": exitClass,
		"ClassExpression":       enterClass,
		"ClassExpression:exit":  exitClass,
		"ObjectExpression": func(n ast.Node) {
			if reactutil.IsES5Component(ctx, n) {
				classInfo = newClassInfo()
			}
		},
		"ObjectExpression:exit": func(n ast.Node) {
			if classInfo == nil {
				return
			}
			if reactutil.IsES5Component(ctx, n) {
				reportUnusedFields()
				classInfo = nil
			}
		},
		"CallExpression": func(n ast.Node) {
			if classInfo == nil {
				return
			}
			call := n.(*ast.CallExpression)
			if !isSetStateCallNode(call) || len(call.Arguments) == 0 {
				return
			}
			switch arg := reactutil.UnwrapTSAsExpression(call.Arguments[0]).(type) {
			case *ast.ObjectExpression:
				addStateFields(arg)
			case *ast.ArrowFunctionExpression:
				if body, ok := reactutil.UnwrapTSAsExpression(arg.Body).(*ast.ObjectExpression); ok {
					addStateFields(body)
				}
				if len(arg.Params) > 0 && classInfo.aliases != nil {
					if pattern, ok := arg.Params[0].(*ast.ObjectPattern); ok {
						handleStateDestructuring(pattern)
					} else {
						addAlias(arg.Params[0])
					}
				}
			}
		},
		"ClassProperty, PropertyDefinition": classProperty,
		"PropertyDefinition, ClassProperty": gdsfpProperty,
		"ClassProperty:exit": func(n ast.Node) {
			if classInfo != nil && !isStaticNode(n) && isArrowValue(n) {
				classInfo.aliases = nil
			}
		},
		"PropertyDefinition:exit": func(n ast.Node) {
			if classInfo != nil && !isStaticNode(n) && isArrowValue(n) && !isGDSFP(n) {
				classInfo.aliases = nil
			}
		},
		"MethodDefinition": func(ast.Node) {
			if classInfo != nil {
				classInfo.aliases = map[string]bool{}
			}
		},
		"MethodDefinition:exit": func(ast.Node) {
			if classInfo != nil {
				classInfo.aliases = nil
			}
		},
		"FunctionExpression": func(n ast.Node) {
			if classInfo == nil {
				return
			}
			parent := n.GetParent()
			if !reactutil.IsES5Component(ctx, parent.GetParent()) {
				return
			}
			if reactutil.NameIs(reactutil.Child(parent, "key"), "getInitialState") {
				body := n.(*ast.FunctionExpression).Body.(*ast.BlockStatement).Body
				if len(body) == 0 {
					return
				}
				if ret, ok := body[len(body)-1].(*ast.ReturnStatement); ok {
					if obj, ok := ret.Argument.(*ast.ObjectExpression); ok {
						addStateFields(obj)
					}
				}
			} else {
				classInfo.aliases = map[string]bool{}
			}
		},
		"AssignmentExpression": func(n ast.Node) {
			if classInfo == nil {
				return
			}
			a := n.(*ast.AssignmentExpression)
			left := reactutil.UnwrapTSAsExpression(a.Left)
			right := reactutil.UnwrapTSAsExpression(a.Right)
			if m, ok := left.(*ast.MemberExpression); ok && isThisExpression(m.Object) {
				if name, ok := stateName(m.Property); ok && name == "state" {
					if obj, ok := right.(*ast.ObjectExpression); ok {
						fn := n
						for fn.Type() != "FunctionExpression" && fn.GetParent() != nil {
							fn = fn.GetParent()
						}
						if md, ok := fn.GetParent().(*ast.MethodDefinition); ok && md.Kind == "constructor" {
							addStateFields(obj)
						}
						return
					}
				}
			}
			handleAssignment(left, right)
		},
		"VariableDeclarator": func(n ast.Node) {
			d := n.(*ast.VariableDeclarator)
			if classInfo == nil || d.Init == nil {
				return
			}
			handleAssignment(d.ID, d.Init)
		},
		"MemberExpression":   memberExpression,
		"JSXSpreadAttribute": spread,
		"SpreadElement":      spread,
	}
}

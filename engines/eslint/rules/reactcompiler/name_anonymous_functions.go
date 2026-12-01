package reactcompiler

// This file is Transform/NameAnonymousFunctions.ts.

// NameAnonymousFunctions gives each anonymous function expression of a
// named function a name hint that says where it is used: the variable it
// is stored in, the call it is passed to or the JSX attribute it is the
// value of, prefixed with the names of the enclosing functions, such as
// `Component[onClick]` or `Component[useEffect()]`.
func NameAnonymousFunctions(fn *HIRFunction) {
	if fn.Id == nil {
		return
	}
	parentName := *fn.Id
	functions := nameAnonymousFunctionsImpl(fn)
	var visit func(node *anonymousFunctionNode, prefix string)
	visit = func(node *anonymousFunctionNode, prefix string) {
		if node.generatedName != nil && node.fn.NameHint == nil {
			// Functions that already had a name get none, so only anonymous
			// functions get the prefix, at any depth.
			name := prefix + *node.generatedName + "]"
			node.fn.NameHint = &name
			hint := name
			node.fn.LoweredFunc.Func.NameHint = &hint
		}
		// The nested functions get names whether or not this one got one.
		segment := "<anonymous>"
		if node.generatedName != nil {
			segment = *node.generatedName
		} else if node.fn.Name != nil {
			segment = *node.fn.Name
		}
		nextPrefix := prefix + segment + " > "
		for _, inner := range node.inner {
			visit(inner, nextPrefix)
		}
	}
	for _, node := range functions {
		visit(node, parentName+"[")
	}
}

type anonymousFunctionNode struct {
	fn *FunctionExpression
	// generatedName is nil for null.
	generatedName *string
	inner         []*anonymousFunctionNode
}

func nameAnonymousFunctionsImpl(fn *HIRFunction) []*anonymousFunctionNode {
	// The functions to generate names for.
	functions := NewJSMap[IdentifierId, *anonymousFunctionNode]()
	// The temporaries that read variables, globals and properties.
	names := NewJSMap[IdentifierId, string]()
	// Every function node, to return for the naming of nested functions.
	var nodes []*anonymousFunctionNode
	for _, block := range fn.Body.Blocks.All() {
		for _, instr := range block.Instructions {
			lvalue := instr.Lvalue
			switch value := instr.Value.(type) {
			case *LoadGlobal:
				names.Set(lvalue.Identifier.Id, value.Binding.Name)
			case *LoadContext:
				nameAnonymousFunctionsLoad(value.Place, lvalue, names, functions)
			case *LoadLocal:
				nameAnonymousFunctionsLoad(value.Place, lvalue, names, functions)
			case *PropertyLoad:
				if objectName, ok := names.Get(value.Object.Identifier.Id); ok {
					names.Set(lvalue.Identifier.Id, objectName+"."+value.Property.Text())
				}
			case *FunctionExpression:
				inner := nameAnonymousFunctionsImpl(value.LoweredFunc.Func)
				node := &anonymousFunctionNode{fn: value, inner: inner}
				// Every function is returned, named or not, so that its
				// anonymous inner functions get names.
				nodes = append(nodes, node)
				if value.Name == nil {
					functions.Set(lvalue.Identifier.Id, node)
				}
			case *StoreContext:
				nameAnonymousFunctionsStore(value.Value, value.Lvalue.Place, functions)
			case *StoreLocal:
				nameAnonymousFunctionsStore(value.Value, value.Lvalue.Place, functions)
			case *CallExpression:
				nameAnonymousFunctionsCall(fn.Env, value.Callee, value.Args, names, functions)
			case *MethodCall:
				nameAnonymousFunctionsCall(fn.Env, value.Property, value.Args, names, functions)
			case *JsxExpression:
				for _, attr := range value.Props {
					if attr.Kind == "JsxSpreadAttribute" {
						continue
					}
					node, ok := functions.Get(attr.Place.Identifier.Id)
					if !ok || node.generatedName != nil {
						continue
					}
					var elementName *string
					switch tag := value.Tag.(type) {
					case *BuiltinTag:
						elementName = &tag.Name
					case *Place:
						if name, ok := names.Get(tag.Identifier.Id); ok {
							elementName = &name
						}
					}
					propName := attr.Name
					if elementName != nil {
						propName = "<" + *elementName + ">." + attr.Name
					}
					node.generatedName = &propName
					functions.Delete(attr.Place.Identifier.Id)
				}
			}
		}
	}
	return nodes
}

func nameAnonymousFunctionsLoad(place, lvalue *Place, names *JSMap[IdentifierId, string], functions *JSMap[IdentifierId, *anonymousFunctionNode]) {
	if name := place.Identifier.Name; name != nil && name.Kind == "named" {
		names.Set(lvalue.Identifier.Id, name.Value)
	}
	if fn, ok := functions.Get(place.Identifier.Id); ok {
		functions.Set(lvalue.Identifier.Id, fn)
	}
}

func nameAnonymousFunctionsStore(value, target *Place, functions *JSMap[IdentifierId, *anonymousFunctionNode]) {
	node, ok := functions.Get(value.Identifier.Id)
	variableName := target.Identifier.Name
	if ok && node.generatedName == nil && variableName != nil && variableName.Kind == "named" {
		name := variableName.Value
		node.generatedName = &name
		functions.Delete(value.Identifier.Id)
	}
}

func nameAnonymousFunctionsCall(env *Environment, callee *Place, args []Argument, names *JSMap[IdentifierId, string], functions *JSMap[IdentifierId, *anonymousFunctionNode]) {
	hookKind := GetHookKind(env, callee.Identifier)
	var calleeName string
	if hookKind != "" && hookKind != HookKindCustom {
		calleeName = string(hookKind)
	} else if name, ok := names.Get(callee.Identifier.Id); ok {
		calleeName = name
	} else {
		calleeName = "(anonymous)"
	}
	fnArgCount := 0
	for _, arg := range args {
		if place, ok := arg.(*Place); ok && functions.Has(place.Identifier.Id) {
			fnArgCount++
		}
	}
	for i, arg := range args {
		place, ok := arg.(*Place)
		if !ok {
			continue
		}
		node, ok := functions.Get(place.Identifier.Id)
		if ok && node.generatedName == nil {
			generatedName := calleeName + "()"
			if fnArgCount > 1 {
				generatedName = calleeName + "(arg" + itoa(i) + ")"
			}
			node.generatedName = &generatedName
			functions.Delete(place.Identifier.Id)
		}
	}
}

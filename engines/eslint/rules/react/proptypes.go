package react

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// propType is a declared prop type (propTypes.js): the type of a shape,
// exact, object (arrayOf, objectOf) or union declaration, with its
// children, or an empty type that accepts everything.
type propType struct {
	typ string
	// children are the children of a shape, exact or object type.
	children *propMap
	// unionChildren are the children of a union type.
	unionChildren []*propType

	fullName   string
	name       string
	node       ast.Node
	isRequired bool
}

type propMap = orderedMap[*propType]

// keyString converts a key of iterateProperties to a property key.
func keyString(key any, ok bool) string {
	if !ok {
		return "undefined"
	}
	return jsvalue.ToString(key)
}

// iterateProperties calls fn with the key, value and node of each
// property.
func iterateProperties(ctx *linter.RuleContext, properties []ast.Node, fn func(key any, keyOK bool, value ast.Node, node ast.Node)) {
	for _, node := range properties {
		key, ok := reactutil.GetKeyValue(ctx.SourceCode, node)
		fn(key, ok, reactutil.Child(node, "value"), node)
	}
}

func isInsideClassBody(node ast.Node) bool {
	for p := node.GetParent(); p != nil; p = p.GetParent() {
		if p.Type() == "ClassBody" {
			return true
		}
	}
	return false
}

func startWithCapitalizedLetter(node ast.Node) bool {
	decl, ok := node.GetParent().(*ast.VariableDeclarator)
	return ok && !firstLetterCapitalized(decl.ID)
}

func isFunctionType(node ast.Node) bool {
	return reactutil.Is(node, "FunctionDeclaration") || reactutil.Is(node, "FunctionExpression") || reactutil.Is(node, "ArrowFunctionExpression")
}

func isSuperTypeParameterPropsDeclaration(node ast.Node) bool {
	if reactutil.IsClass(node) {
		if params := reactutil.GetSuperTypeArguments(node); params != nil && len(reactutil.Children(params, "params")) > 0 {
			return true
		}
	}
	return false
}

var allowedGenericTypes = map[string]bool{
	"ComponentProps": true, "ComponentPropsWithRef": true, "ComponentPropsWithoutRef": true, "forwardRef": true,
	"ForwardRefRenderFunction": true, "VFC": true, "VoidFunctionComponent": true, "PropsWithChildren": true,
	"SFC": true, "StatelessComponent": true, "FunctionComponent": true, "FC": true,
}

var genericTypeParamIndexWherePropsArePresent = map[string]int{
	"ComponentProps": 0, "ComponentPropsWithRef": 0, "ComponentPropsWithoutRef": 0, "ForwardRefRenderFunction": 1,
	"forwardRef": 1, "VoidFunctionComponent": 0, "VFC": 0, "PropsWithChildren": 0, "SFC": 0,
	"StatelessComponent": 0, "FunctionComponent": 0, "FC": 0,
}

// maxRecursion bounds markPropTypesAsDeclared's recursion, where
// JavaScript exceeds its call stack (RangeError).
const maxRecursion = 5000

// propTypesState is the state of propTypesInstructions. The Flow
// branches of propTypes.js are left out: no parser of code analyzer
// produces Flow type annotations.
type propTypesState struct {
	ctx                     *linter.RuleContext
	comps                   *components
	d                       *detector
	customValidators        []string
	genericReactTypesImport map[string]bool
	localToImportedMap      map[string]string
	depth                   int
	// expanding holds the variable initializers that
	// buildReactDeclarationTypes is expanding, for declarations other than
	// assignments to Component.propTypes (stopAtCycles).
	expanding    map[ast.Node]bool
	stopAtCycles bool
}

func (s *propTypesState) hasCustomValidator(name string) bool {
	for _, v := range s.customValidators {
		if v == name {
			return true
		}
	}
	return false
}

// resolveValueForIdentifierNode calls callback with the initializer of the
// last definition of an identifier in the variable scope of rootNode.
func (s *propTypesState) resolveValueForIdentifierNode(node, rootNode ast.Node, callback func(ast.Node)) {
	id, ok := node.(*ast.Identifier)
	if rootNode == nil || !ok {
		return
	}
	sc := s.ctx.SourceCode.GetScope(rootNode)
	for _, v := range sc.VariableScope.Variables {
		if v.Name == id.Name {
			def := v.Defs[len(v.Defs)-1]
			callback(reactutil.Child(def.Node, "init"))
			return
		}
	}
}

// buildReactDeclarationTypes is buildReactDeclarationTypes: the
// representation of a PropTypes declaration value.
func (s *propTypesState) buildReactDeclarationTypes(value ast.Node, parentName string, rootNode ast.Node) *propType {
	s.depth++
	defer func() { s.depth-- }()
	if s.depth > maxRecursion {
		// A prop type that refers to itself (const t = shape({c: t}))
		// recurses until JavaScript's call stack is exceeded.
		panic(linter.RangeError("Maximum call stack size exceeded"))
	}
	if value != nil {
		if callee := reactutil.Child(value, "callee"); callee != nil {
			if object := reactutil.Child(callee, "object"); object != nil {
				if name, ok := reactutil.Name(object); ok && s.hasCustomValidator(name) {
					return &propType{}
				}
			}
		}
	}
	identNodeResolved := false
	var resolved ast.Node
	s.resolveValueForIdentifierNode(value, rootNode, func(v ast.Node) {
		identNodeResolved = true
		value = v
		resolved = v
	})
	if m, ok := value.(*ast.MemberExpression); ok && m.Property != nil && reactutil.NameIs(m.Property, "isRequired") {
		value = m.Object
	}
	if !identNodeResolved {
		s.resolveValueForIdentifierNode(value, rootNode, func(v ast.Node) {
			value = v
			resolved = v
		})
	}
	if s.stopAtCycles && resolved != nil {
		// A prop type that refers to itself: upstream recurses until it
		// exceeds the call stack. The reference is declared without
		// further analysis.
		if s.expanding[resolved] {
			return &propType{}
		}
		s.expanding[resolved] = true
		defer delete(s.expanding, resolved)
	}
	call, ok := value.(*ast.CallExpression)
	if !ok || call.Callee == nil {
		return &propType{}
	}
	property := reactutil.Child(call.Callee, "property")
	callName, hasName := reactutil.Name(property)
	if property == nil || !hasName || callName == "" || len(call.Arguments) == 0 {
		return &propType{}
	}
	argument := call.Arguments[0]
	switch callName {
	case "shape", "exact":
		obj, ok := argument.(*ast.ObjectExpression)
		if !ok {
			return &propType{}
		}
		def := &propType{typ: callName, children: newOrderedMap[*propType]()}
		iterateProperties(s.ctx, obj.Properties, func(key any, keyOK bool, childValue, propNode ast.Node) {
			if childValue == nil {
				return
			}
			childKey := keyString(key, keyOK)
			fullName := parentName + "." + childKey
			types := s.buildReactDeclarationTypes(childValue, fullName, rootNode)
			types.fullName = fullName
			types.name = childKey
			types.node = propNode
			def.children.set(childKey, types)
		})
		return def
	case "arrayOf", "objectOf":
		fullName := parentName + ".*"
		child := s.buildReactDeclarationTypes(argument, fullName, rootNode)
		child.fullName = fullName
		child.name = "__ANY_KEY__"
		child.node = argument
		children := newOrderedMap[*propType]()
		children.set("__ANY_KEY__", child)
		return &propType{typ: "object", children: children}
	case "oneOfType":
		arr, ok := argument.(*ast.ArrayExpression)
		if !ok || len(arr.Elements) == 0 {
			return &propType{}
		}
		def := &propType{typ: "union"}
		for _, e := range arr.Elements {
			def.unionChildren = append(def.unionChildren, s.buildReactDeclarationTypes(e, parentName, rootNode))
		}
		return def
	}
	return &propType{}
}

func (s *propTypesState) isValidReactGenericTypeAnnotation(annotation ast.Node) bool {
	typeName := reactutil.Child(annotation, "typeName")
	if typeName == nil {
		return true
	}
	if name, ok := reactutil.Name(typeName); ok && name != "" {
		return s.genericReactTypesImport[name]
	}
	if q, ok := typeName.(*ast.TSQualifiedName); ok {
		if right, ok := reactutil.Name(q.Right); ok && right != "" {
			left, _ := reactutil.Name(q.Left)
			return s.genericReactTypesImport[left] && allowedGenericTypes[right]
		}
	}
	return true
}

func getLeftMostTypeName(node ast.Node) (string, bool) {
	if name, ok := reactutil.Name(node); ok && name != "" {
		return name, true
	}
	if left := reactutil.Child(node, "left"); left != nil {
		return getLeftMostTypeName(left)
	}
	return "", false
}

func getRightMostTypeName(node ast.Node) (string, bool) {
	if name, ok := reactutil.Name(node); ok && name != "" {
		return name, true
	}
	if right := reactutil.Child(node, "right"); right != nil {
		return getRightMostTypeName(right)
	}
	return "", false
}

// tsDeclaration is DeclarePropTypesForTSTypeAnnotation: the props declared
// by a TypeScript type.
type tsDeclaration struct {
	s                                 *propTypesState
	declaredPropTypes                 *propMap
	foundDeclaredPropertiesList       []ast.Node
	referenceNameMap                  map[string]bool
	shouldIgnorePropTypes             bool
	shouldSpecifyOptionalChildrenProp bool
	shouldSpecifyClassNameProp        bool
	rootNode                          ast.Node
}

func (s *propTypesState) declareTSTypeAnnotation(propTypes ast.Node, declared *propMap, rootNode ast.Node) *tsDeclaration {
	t := &tsDeclaration{s: s, declaredPropTypes: declared, referenceNameMap: map[string]bool{}, rootNode: rootNode}
	t.visitTSNode(propTypes)
	t.endAndStructDeclaredPropTypes()
	return t
}

func (t *tsDeclaration) visitTSNode(node ast.Node) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.TSTypeAnnotation:
		t.visitTSNode(n.TypeAnnotation)
	case *ast.TSTypeReference:
		t.searchDeclarationByName(node)
	case *ast.TSInterfaceHeritage:
		t.searchDeclarationByName(node)
	case *ast.TSTypeLiteral:
		t.foundDeclaredPropertiesList = append(t.foundDeclaredPropertiesList, n.Members...)
	case *ast.TSIntersectionType:
		for _, x := range n.Types {
			t.visitTSNode(x)
		}
	case *ast.TSTypeAliasDeclaration:
		t.visitTSNode(n.TypeAnnotation)
	case *ast.TSTypeParameterInstantiation:
		for _, x := range n.Params {
			t.visitTSNode(x)
		}
	default:
		t.shouldIgnorePropTypes = true
	}
}

func (t *tsDeclaration) searchDeclarationByName(node ast.Node) {
	typeName := ""
	switch n := node.(type) {
	case *ast.TSTypeReference:
		typeName, _ = reactutil.Name(n.TypeName)
		leftMostName, leftOK := getLeftMostTypeName(n.TypeName)
		shouldTraverseTypeParams := leftOK && t.s.genericReactTypesImport[leftMostName]
		typeArguments := reactutil.GetTypeArguments(node)
		if shouldTraverseTypeParams && typeArguments != nil {
			t.shouldSpecifyOptionalChildrenProp = true
			rightMostName, _ := getRightMostTypeName(n.TypeName)
			if leftMostName == "React" && (rightMostName == "HTMLAttributes" || rightMostName == "HTMLElement" || rightMostName == "HTMLProps") {
				t.shouldSpecifyClassNameProp = true
			}
			key := rightMostName
			if leftMostName == rightMostName {
				key = t.s.localToImportedMap[rightMostName]
			}
			idx, ok := genericTypeParamIndexWherePropsArePresent[key]
			params := reactutil.Children(typeArguments, "params")
			if ok && idx < len(params) {
				t.visitTSNode(params[idx])
			}
			return
		}
	case *ast.TSInterfaceHeritage:
		if n.Expression == nil {
			typeName, _ = reactutil.Name(reactutil.Child(node, "id"))
		} else {
			typeName, _ = reactutil.Name(n.Expression)
		}
	}
	if typeName == "" {
		t.shouldIgnorePropTypes = true
		return
	}
	if typeName == "ReturnType" {
		t.convertReturnTypeToPropTypes(node, t.rootNode)
		return
	}
	if t.referenceNameMap[typeName] {
		t.shouldIgnorePropTypes = true
		return
	}
	t.referenceNameMap[typeName] = true

	var interfaceDeclarations []ast.Node
	for _, item := range t.s.ctx.SourceCode.AST.Body {
		if !reactutil.IsTSInterfaceDeclaration(item) && !reactutil.IsTSTypeAliasDeclaration(item) {
			continue
		}
		matches := reactutil.NameIs(reactutil.Child(item, "id"), typeName)
		if decl := reactutil.Child(item, "declaration"); !matches && decl != nil {
			matches = reactutil.NameIs(reactutil.Child(decl, "id"), typeName)
		}
		if !matches {
			continue
		}
		if decl := reactutil.Child(item, "declaration"); decl != nil {
			item = decl
		}
		interfaceDeclarations = append(interfaceDeclarations, item)
	}
	if len(interfaceDeclarations) == 0 {
		t.shouldIgnorePropTypes = true
		return
	}
	for _, decl := range interfaceDeclarations {
		t.traverseDeclaredInterfaceOrTypeAlias(decl)
	}
}

func (t *tsDeclaration) traverseDeclaredInterfaceOrTypeAlias(node ast.Node) {
	if iface, ok := node.(*ast.TSInterfaceDeclaration); ok {
		t.foundDeclaredPropertiesList = append(t.foundDeclaredPropertiesList, iface.Body.(*ast.TSInterfaceBody).Body...)
		for _, x := range iface.Extends {
			t.visitTSNode(x)
		}
	}
	if alias, ok := node.(*ast.TSTypeAliasDeclaration); ok {
		t.visitTSNode(alias.TypeAnnotation)
	}
}

func (t *tsDeclaration) convertReturnTypeToPropTypes(node, rootNode ast.Node) {
	typeArguments := reactutil.GetTypeArguments(node)
	if typeArguments != nil {
		params := reactutil.Children(typeArguments, "params")
		if len(params) == 1 {
			returnType := params[0]
			if ref, ok := returnType.(*ast.TSTypeReference); ok {
				returnType = ref.TypeName
			}
			if query, ok := returnType.(*ast.TSTypeQuery); ok {
				exprName, _ := reactutil.Name(query.ExprName)
				var functions []ast.Node
				for _, item := range t.s.ctx.SourceCode.AST.Body {
					decl, ok := item.(*ast.VariableDeclaration)
					if !ok {
						continue
					}
					found := false
					for _, dec := range decl.Declarations {
						if n, ok := reactutil.Name(reactutil.Child(dec, "id")); ok && n == exprName {
							found = true
						}
					}
					if found {
						for _, dec := range decl.Declarations {
							functions = append(functions, reactutil.Child(dec, "init"))
						}
					}
				}
				if len(functions) == 0 {
					t.shouldIgnorePropTypes = true
					return
				}
				for _, fn := range functions {
					if !isFunctionType(fn) {
						continue
					}
					res := reactutil.Child(fn, "body")
					if res.Type() == "BlockStatement" {
						ret := reactutil.FindReturnStatement(fn)
						if ret == nil {
							// res.type of false is undefined.
							continue
						}
						res = ret.(*ast.ReturnStatement).Argument
						if res == nil {
							// Upstream reads the type of the null argument of
							// "return;" and throws; there is nothing to declare.
							continue
						}
					}
					switch r := res.(type) {
					case *ast.ObjectExpression:
						iterateProperties(t.s.ctx, r.Properties, func(key any, keyOK bool, value, propNode ast.Node) {
							if arg := reactutil.Child(propNode, "argument"); propNode != nil && reactutil.IsCallExpression(arg) {
								if ta := reactutil.GetTypeArguments(arg); ta != nil {
									t.visitTSNode(ta)
								} else {
									t.shouldIgnorePropTypes = true
									return
								}
							}
							if value == nil {
								t.shouldIgnorePropTypes = true
								return
							}
							k := keyString(key, keyOK)
							types := t.s.buildReactDeclarationTypes(value, k, rootNode)
							types.fullName = k
							types.name = k
							types.node = propNode
							types.isRequired = reactutil.IsRequiredPropType(value)
							t.declaredPropTypes.set(k, types)
						})
					case *ast.CallExpression:
						if ta := reactutil.GetTypeArguments(r); ta != nil {
							t.visitTSNode(ta)
						} else {
							t.shouldIgnorePropTypes = true
						}
					}
				}
				return
			}
			if fnType, ok := returnType.(*ast.TSFunctionType); ok {
				if reactutil.IsTSTypeAnnotation(fnType.ReturnType) {
					t.visitTSNode(fnType.ReturnType)
					return
				}
			}
		}
	}
	t.shouldIgnorePropTypes = true
}

func (t *tsDeclaration) endAndStructDeclaredPropTypes() {
	if t.shouldSpecifyOptionalChildrenProp {
		t.declaredPropTypes.set("children", &propType{fullName: "children", name: "children"})
	}
	if t.shouldSpecifyClassNameProp {
		t.declaredPropTypes.set("className", &propType{fullName: "className", name: "className"})
	}
	for _, member := range t.foundDeclaredPropertiesList {
		var key ast.Node
		optional := false
		switch m := member.(type) {
		case *ast.TSPropertySignature:
			key, optional = m.Key, m.Optional
		case *ast.TSMethodSignature:
			key, optional = m.Key, m.Optional
		default:
			continue
		}
		name := "undefined"
		if lit, ok := key.(*ast.Literal); ok {
			if _, isNumber := lit.Value.(float64); isNumber {
				name = lit.Raw
			} else {
				name = jsvalue.ToString(literalValue(lit))
			}
		} else if n, ok := reactutil.Name(key); ok {
			name = n
		}
		t.declaredPropTypes.set(name, &propType{fullName: name, name: name, node: member, isRequired: !optional})
	}
}

// literalValue is the value of a Literal, with regular expressions and
// BigInts as their source.
func literalValue(lit *ast.Literal) any {
	if lit.Regex != nil {
		return &jsvalue.RegExp{Pattern: lit.Regex.Pattern, Flags: lit.Regex.Flags}
	}
	if lit.Bigint != "" {
		return lit.Bigint
	}
	return lit.Value
}

// markPropTypesAsDeclared records the prop types that propTypes declares
// for the component of node. undefined distinguishes upstream's undefined
// (which makes the component ignore props validation) from null.
// mark calls markPropTypesAsDeclared for a declaration that a listener
// finds, other than an assignment to Component.propTypes. For a prop type
// that refers to itself upstream recurses until it exceeds the call stack
// and throws the RangeError; the port declares the reference to itself
// without further analysis (PORT_NOTES.md, Upstream Rule Errors the Port
// Does Not Reproduce). A RangeError of a deeper recursion leaves the
// declaration unfinished, as for an assignment to Component.propTypes.
func (s *propTypesState) mark(node, propTypes ast.Node, undefined bool, rootNode ast.Node) {
	s.stopAtCycles = true
	s.expanding = map[ast.Node]bool{}
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(linter.RangeError); !ok {
				panic(r)
			}
		}
	}()
	s.markPropTypesAsDeclared(node, propTypes, undefined, rootNode)
}

func (s *propTypesState) markPropTypesAsDeclared(node, propTypes ast.Node, undefined bool, rootNode ast.Node) {
	s.depth++
	defer func() { s.depth-- }()
	if s.depth > maxRecursion {
		panic(linter.RangeError("Maximum call stack size exceeded"))
	}
	componentNode := node
	for componentNode != nil && s.comps.get(componentNode) == nil {
		componentNode = componentNode.GetParent()
	}
	comp := s.comps.get(componentNode)
	var declared *propMap
	ignorePropsValidation := false
	if comp != nil {
		declared = comp.declaredPropTypes
		ignorePropsValidation = comp.ignorePropsValidation
	}
	if declared == nil {
		declared = newOrderedMap[*propType]()
	}
	switch {
	case undefined:
		ignorePropsValidation = true
	case propTypes == nil:
	default:
		switch p := propTypes.(type) {
		case *ast.ObjectExpression:
			iterateProperties(s.ctx, p.Properties, func(key any, keyOK bool, value, propNode ast.Node) {
				if value == nil {
					ignorePropsValidation = true
					return
				}
				k := keyString(key, keyOK)
				types := s.buildReactDeclarationTypes(value, k, rootNode)
				types.fullName = k
				types.name = k
				types.node = propNode
				types.isRequired = reactutil.IsRequiredPropType(value)
				declared.set(k, types)
			})
		case *ast.MemberExpression:
			var current ast.Node = p
			cur := declared
			for current != nil && current.GetParent() != nil && current.GetParent().Type() != "AssignmentExpression" &&
				reactutil.Child(current, "property") != nil && cur != nil {
				propName, _ := reactutil.Name(reactutil.Child(current, "property"))
				if t, ok := cur.get(propName); ok {
					cur = t.children
					current = current.GetParent()
				} else {
					current = nil
				}
			}
			if current != nil && current.GetParent() != nil && reactutil.Child(current, "property") != nil {
				assign, isAssign := current.GetParent().(*ast.AssignmentExpression)
				var leftObject ast.Node
				if isAssign && assign.Left == current {
					leftObject = reactutil.Child(assign.Left, "object")
				}
				if leftObject == nil {
					ignorePropsValidation = true
					break
				}
				parentProp := regexp.MustCompile(`^.*\.propTypes\.`).ReplaceAllString(s.ctx.SourceCode.GetText(leftObject), "")
				propertyName, _ := reactutil.Name(reactutil.Child(current, "property"))
				types := s.buildReactDeclarationTypes(assign.Right, parentProp, rootNode)
				types.name = propertyName
				types.fullName = parentProp + "." + propertyName
				types.node = assign
				types.isRequired = reactutil.IsRequiredPropType(assign.Right)
				if cur != nil {
					cur.set(propertyName, types)
				}
			} else {
				isUsedInPropTypes := false
				for n := current; n != nil; n = n.GetParent() {
					if a, ok := n.(*ast.AssignmentExpression); ok && reactutil.IsPropTypesDeclaration(a.Left) {
						isUsedInPropTypes = true
						break
					}
					if (n.Type() == "PropertyDefinition" || n.Type() == "Property") && reactutil.IsPropTypesDeclaration(n) {
						isUsedInPropTypes = true
						break
					}
				}
				if !isUsedInPropTypes {
					ignorePropsValidation = true
				}
			}
		case *ast.Identifier:
			if v := reactutil.GetVariableFromContext(s.ctx, node, p.Name); v != nil {
				def := v.Defs[len(v.Defs)-1]
				if def.Node == nil {
					s.markPropTypesAsDeclared(node, nil, true, rootNode)
					return
				}
				init, hasInit := def.Node.Prop("init")
				initNode, _ := init.(ast.Node)
				s.markPropTypesAsDeclared(node, initNode, !hasInit, rootNode)
				return
			}
			ignorePropsValidation = true
		case *ast.CallExpression:
			if reactutil.IsPropWrapperFunction(s.ctx, s.ctx.SourceCode.GetText(p.Callee)) && len(p.Arguments) > 0 {
				s.markPropTypesAsDeclared(node, p.Arguments[0], false, rootNode)
				return
			}
		case *ast.TSTypeReference, *ast.TSTypeAnnotation:
			t := s.declareTSTypeAnnotation(propTypes, declared, rootNode)
			ignorePropsValidation = t.shouldIgnorePropTypes
		default:
			ignorePropsValidation = true
		}
	}
	s.comps.set(node, nil, func(c *component) {
		c.declaredPropTypes = declared
		c.ignorePropsValidation = ignorePropsValidation
	})
}

// resolveTypeAnnotation returns the type annotation of a node (of the
// left side of an assignment pattern), or the node.
func resolveTypeAnnotation(node ast.Node) ast.Node {
	if left := reactutil.Child(node, "left"); left != nil {
		if a := reactutil.Child(left, "typeAnnotation"); a != nil {
			return a
		}
	}
	if a := reactutil.Child(node, "typeAnnotation"); a != nil {
		return a
	}
	return node
}

func (s *propTypesState) markAnnotatedFunctionArgumentsAsDeclared(node, rootNode ast.Node) {
	params := reactutil.Children(node, "params")
	if len(params) == 0 {
		return
	}
	parent := node.GetParent()
	var propTypesArguments ast.Node
	if parent != nil {
		propTypesArguments = reactutil.GetTypeArguments(parent)
	}
	if callee := reactutil.Child(parent, "callee"); callee != nil && propTypesArguments != nil {
		isForwardRef := reactutil.NameIs(callee, "forwardRef")
		if m, ok := callee.(*ast.MemberExpression); ok && m.Object != nil && m.Property != nil &&
			reactutil.NameIs(m.Object, "React") && reactutil.NameIs(m.Property, "forwardRef") {
			isForwardRef = true
		}
		if isForwardRef {
			declared := newOrderedMap[*propType]()
			var second ast.Node
			if ps := reactutil.Children(propTypesArguments, "params"); len(ps) > 1 {
				second = ps[1]
			}
			t := s.declareTSTypeAnnotation(second, declared, rootNode)
			s.comps.set(node, nil, func(c *component) {
				c.declaredPropTypes = t.declaredPropTypes
				c.ignorePropsValidation = t.shouldIgnorePropTypes
			})
			return
		}
	}
	siblingIdentifier := reactutil.Child(parent, "id")
	siblingHasTypeAnnotation := siblingIdentifier != nil && reactutil.Child(siblingIdentifier, "typeAnnotation") != nil
	isNodeAnnotated := reactutil.IsAnnotatedFunctionPropsDeclaration(s.ctx, node)
	if !isNodeAnnotated && !siblingHasTypeAnnotation {
		return
	}
	if isInsideClassBody(node) && !reactutil.IsFunction(node) {
		return
	}
	if !s.d.isReturningJSXOrNull(node, false) || startWithCapitalizedLetter(node) {
		return
	}
	if isNodeAnnotated {
		s.markPropTypesAsDeclared(node, resolveTypeAnnotation(params[0]), false, rootNode)
		return
	}
	annotation := reactutil.Child(reactutil.Child(siblingIdentifier, "typeAnnotation"), "typeAnnotation")
	if annotation != nil && annotation.Type() != "TSTypeReference" && reactutil.GetTypeArguments(annotation) == nil {
		return
	}
	if annotation != nil && !s.isValidReactGenericTypeAnnotation(annotation) {
		return
	}
	s.markPropTypesAsDeclared(node, resolveTypeAnnotation(siblingIdentifier), false, rootNode)
}

func (s *propTypesState) resolveSuperParameterPropsType(node ast.Node) ast.Node {
	params := reactutil.Children(reactutil.GetSuperTypeArguments(node), "params")
	position := 1
	if react := reactutil.ReactSettings(s.ctx); react != nil && truthy(react["flowVersion"]) {
		if reactutil.TestFlowVersion(s.ctx, ">= 0.53.0") {
			position = 0
		}
	} else if len(params) <= 2 {
		position = 0
	}
	if position < len(params) {
		return params[position]
	}
	return nil
}

func (s *propTypesState) isAnnotatedClassPropsDeclaration(node ast.Node) bool {
	if node.Type() != "PropertyDefinition" {
		return false
	}
	tokens := s.ctx.SourceCode.GetFirstTokens(node, linter.Count(2))
	return reactutil.Child(node, "typeAnnotation") != nil &&
		((len(tokens) > 0 && tokens[0].Value == "props") || (len(tokens) > 1 && tokens[1].Value == "props"))
}

// customValidatorsOption reads the customValidators option of a rule.
func customValidatorsOption(ctx *linter.RuleContext) []string {
	var out []string
	if list, ok := ctx.ObjectOption(0)["customValidators"].([]any); ok {
		for _, v := range list {
			out = append(out, jsvalue.ToString(v))
		}
	}
	return out
}

func propTypesInstructions(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	s := &propTypesState{
		ctx:                     ctx,
		comps:                   comps,
		d:                       d,
		customValidators:        customValidatorsOption(ctx),
		genericReactTypesImport: map[string]bool{},
		localToImportedMap:      map[string]string{},
	}
	var classExpressions []ast.Node
	markAnnotated := func(n ast.Node) { s.markAnnotatedFunctionArgumentsAsDeclared(n, n) }
	return linter.Listeners{
		"ClassExpression": func(n ast.Node) {
			classExpressions = append(classExpressions, n)
		},
		"ClassDeclaration": func(n ast.Node) {
			if isSuperTypeParameterPropsDeclaration(n) {
				super := s.resolveSuperParameterPropsType(n)
				s.mark(n, super, super == nil, n)
			}
		},
		"ClassProperty, PropertyDefinition": func(n ast.Node) {
			if s.isAnnotatedClassPropsDeclaration(n) {
				s.mark(n, resolveTypeAnnotation(n), false, n)
			} else if reactutil.IsPropTypesDeclaration(n) {
				s.mark(n, reactutil.Child(n, "value"), false, n)
			}
		},
		"ObjectExpression": func(n ast.Node) {
			for _, property := range n.(*ast.ObjectExpression).Properties {
				if !reactutil.IsPropTypesDeclaration(property) {
					continue
				}
				s.mark(n, reactutil.Child(property, "value"), false, n)
			}
		},
		"FunctionExpression": func(n ast.Node) {
			if n.GetParent().Type() != "MethodDefinition" {
				s.markAnnotatedFunctionArgumentsAsDeclared(n, n)
			}
		},
		"ImportDeclaration": func(n ast.Node) {
			imp := n.(*ast.ImportDeclaration)
			if lit, ok := imp.Source.(*ast.Literal); !ok || lit.Value != any("react") {
				return
			}
			for _, spec := range imp.Specifiers {
				switch sp := spec.(type) {
				case *ast.ImportNamespaceSpecifier:
					s.genericReactTypesImport[nameOf(sp.Local)] = true
				case *ast.ImportDefaultSpecifier:
					s.genericReactTypesImport[nameOf(sp.Local)] = true
				case *ast.ImportSpecifier:
					imported := nameOf(sp.Imported)
					if allowedGenericTypes[imported] {
						s.genericReactTypesImport[nameOf(sp.Local)] = true
						s.localToImportedMap[nameOf(sp.Local)] = imported
					}
				}
			}
		},
		"FunctionDeclaration":     markAnnotated,
		"ArrowFunctionExpression": markAnnotated,
		"MemberExpression": func(n ast.Node) {
			if !reactutil.IsPropTypesDeclaration(n) {
				return
			}
			comp := d.getRelatedComponent(n)
			if comp == nil {
				return
			}
			target := reactutil.Child(n.GetParent(), "right")
			if target == nil {
				target = n.GetParent()
			}
			// Upstream catches the RangeError of a prop type that refers
			// to itself here and leaves the declaration unfinished.
			func() {
				defer func() {
					if r := recover(); r != nil {
						if _, ok := r.(linter.RangeError); !ok {
							panic(r)
						}
					}
				}()
				s.stopAtCycles = false
				s.markPropTypesAsDeclared(comp.node, target, false, n)
			}()
		},
		"MethodDefinition": func(n ast.Node) {
			m := n.(*ast.MethodDefinition)
			if !m.Static || m.Kind != "get" || !reactutil.IsPropTypesDeclaration(n) {
				return
			}
			body, ok := reactutil.Child(m.Value, "body").(*ast.BlockStatement)
			if !ok {
				return
			}
			for i := len(body.Body) - 1; i >= 0; i-- {
				if ret, ok := body.Body[i].(*ast.ReturnStatement); ok {
					s.mark(n, ret.Argument, false, n)
					return
				}
			}
		},
		"Program:exit": func(ast.Node) {
			for _, n := range classExpressions {
				if isSuperTypeParameterPropsDeclaration(n) {
					super := s.resolveSuperParameterPropsType(n)
					s.mark(n, super, super == nil, n)
				}
			}
		},
	}
}

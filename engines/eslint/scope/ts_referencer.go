package scope

import (
	"strings"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// tsReferencer ports the Referencer of @typescript-eslint/scope-manager.
// Its visitors (ClassVisitor, TypeVisitor, ExportVisitor, ImportVisitor)
// are the ts*Visitor types below.
type tsReferencer struct {
	keyVisitor
	sm                              *ScopeManager
	hasReferencedJsxFactory         bool
	hasReferencedJsxFragmentFactory bool
	jsxPragma                       string
	jsxFragmentName                 string
	lib                             []string
}

func newTSReferencer(sm *ScopeManager) *tsReferencer {
	return &tsReferencer{
		keyVisitor:      keyVisitor{keys: sm.tsOptions.ChildVisitorKeys},
		sm:              sm,
		jsxPragma:       *sm.tsOptions.JSXPragma,
		jsxFragmentName: sm.tsOptions.JSXFragmentName,
		lib:             sm.tsOptions.Lib,
	}
}

// eachChildExcept calls f for the children of node, skipping the
// properties in exclude (VisitorBase#visitChildren).
func (kv keyVisitor) eachChildExcept(node ast.Node, exclude []string, f func(ast.Node)) {
	keys, ok := kv.keys[node.Type()]
	if !ok {
		node.EachChild(f)
		return
	}
	eachChildOfKeys(node, keys, exclude, f)
}

func (r *tsReferencer) currentScope() *Scope {
	if r.sm.currentScope == nil {
		panic(&analysisError{"Expected currentScope to exist. This usually happens when analyze() is called with an incomplete AST node instead of a complete Program node."})
	}
	return r.sm.currentScope
}

func (r *tsReferencer) close(node ast.Node) {
	for r.sm.currentScope != nil && node == r.sm.currentScope.Block {
		r.sm.currentScope = r.sm.currentScope.close()
	}
}

func (r *tsReferencer) visitChildren(node ast.Node, exclude ...string) {
	if node == nil {
		return
	}
	r.eachChildExcept(node, exclude, r.visit)
}

func (r *tsReferencer) visitPattern(node ast.Node, processRightHandNodes bool, callback func(ast.Node, patternInfo)) {
	if node == nil {
		return
	}
	visitor := &patternVisitor{keyVisitor: r.keyVisitor, ts: true, rootPattern: node, callback: callback}
	visitor.visit(node)
	if processRightHandNodes {
		for _, n := range visitor.rightHandNodes {
			r.visit(n)
		}
	}
}

func (r *tsReferencer) referencingDefaultValue(pattern ast.Node, assignments []ast.Node, maybeImplicitGlobal *implicitGlobalInfo, init bool) {
	for _, assignment := range assignments {
		r.currentScope().referenceValue(pattern, Write, childNode(assignment, "right"), maybeImplicitGlobal, init)
	}
}

func (r *tsReferencer) populateGlobalsFromLib(globalScope *Scope) {
	libs, err := resolveTSLibs(r.lib)
	if err != nil {
		panic(&analysisError{err.Error()})
	}
	// A name that one lib declares as a type and another as a value is
	// both (typescript-eslint 8.74.0); the variables keep the order of each
	// name's first declaration.
	type libVariable struct {
		name            string
		isType, isValue bool
	}
	var variables []*libVariable
	byName := map[string]*libVariable{}
	for _, lib := range libs {
		for _, v := range lib.variables {
			isType, isValue := v.kind != tsValue, v.kind != tsType
			if existing := byName[v.name]; existing != nil {
				existing.isType = existing.isType || isType
				existing.isValue = existing.isValue || isValue
				continue
			}
			variable := &libVariable{name: v.name, isType: isType, isValue: isValue}
			byName[v.name] = variable
			variables = append(variables, variable)
		}
	}
	for _, v := range variables {
		globalScope.defineImplicitLibVariable(v.name, v.isType, v.isValue)
	}
	globalScope.defineImplicitLibVariable("const", true, false)
}

func (r *tsReferencer) referenceInSomeUpperScope(name string) bool {
	for s := r.sm.currentScope; s != nil; s = s.Upper {
		variable := s.Set[name]
		if variable == nil {
			continue
		}
		var id ast.Node
		if len(variable.Identifiers) > 0 {
			id = variable.Identifiers[0]
		}
		s.referenceValue(id, Read, nil, nil, false)
		return true
	}
	return false
}

func (r *tsReferencer) referenceJsxFragment() {
	if r.jsxFragmentName == "" || r.hasReferencedJsxFragmentFactory {
		return
	}
	r.hasReferencedJsxFragmentFactory = r.referenceInSomeUpperScope(r.jsxFragmentName)
}

func (r *tsReferencer) referenceJsxPragma() {
	if r.jsxPragma == "" || r.hasReferencedJsxFactory {
		return
	}
	r.hasReferencedJsxFactory = r.referenceInSomeUpperScope(r.jsxPragma)
}

func (r *tsReferencer) visitType(node ast.Node) {
	if node == nil {
		return
	}
	(&tsTypeVisitor{r: r}).visit(node)
}

func (r *tsReferencer) visitTypeAssertion(expression, typeAnnotation ast.Node) {
	r.visit(expression)
	r.visitType(typeAnnotation)
}

func (r *tsReferencer) visitFunctionParameterTypeAnnotation(node ast.Node) {
	switch n := node.(type) {
	case *ast.AssignmentPattern:
		r.visitType(childNode(n.Left, "typeAnnotation"))
	case *ast.TSParameterProperty:
		r.visitFunctionParameterTypeAnnotation(n.Parameter)
	default:
		r.visitType(childNode(node, "typeAnnotation"))
	}
}

func (r *tsReferencer) visitFunction(node ast.Node) {
	id, params, body := functionParts(node)
	if node.Type() == "FunctionExpression" {
		if id != nil {
			r.sm.nestFunctionExpressionNameScope(node)
		}
	} else if id != nil {
		r.currentScope().defineIdentifier(id, newDefinition(DefFunctionName, id, node, nil, -1, ""))
	}
	r.sm.nestFunctionScope(node, false)
	for _, param := range params {
		r.visitPattern(param, true, func(pattern ast.Node, info patternInfo) {
			r.currentScope().defineIdentifier(pattern, newParameterDefinition(pattern, node, -1, info.rest))
			r.referencingDefaultValue(pattern, info.assignments, nil, true)
		})
		r.visitFunctionParameterTypeAnnotation(param)
		for _, d := range childNodes(param, "decorators") {
			r.visit(d)
		}
	}
	r.visitType(childNode(node, "returnType"))
	r.visitType(childNode(node, "typeParameters"))
	if body != nil {
		if body.Type() == "BlockStatement" {
			r.visitChildren(body)
		} else {
			r.visit(body)
		}
	}
	r.close(node)
}

func (r *tsReferencer) visitForIn(node, left, right, body ast.Node) {
	decl, isDecl := left.(*ast.VariableDeclaration)
	if isDecl && decl.Kind != "var" {
		r.sm.nestForScope(node)
	}
	if isDecl {
		r.visit(left)
		var id ast.Node
		if len(decl.Declarations) > 0 {
			id = childNode(decl.Declarations[0], "id")
		}
		r.visitPattern(id, false, func(pattern ast.Node, _ patternInfo) {
			r.currentScope().referenceValue(pattern, Write, right, nil, true)
		})
	} else {
		r.visitPattern(left, true, func(pattern ast.Node, info patternInfo) {
			var maybeImplicitGlobal *implicitGlobalInfo
			if !r.currentScope().IsStrict {
				maybeImplicitGlobal = &implicitGlobalInfo{pattern: pattern, node: node}
			}
			r.referencingDefaultValue(pattern, info.assignments, maybeImplicitGlobal, false)
			r.currentScope().referenceValue(pattern, Write, right, maybeImplicitGlobal, false)
		})
	}
	r.visit(right)
	r.visit(body)
	r.close(node)
}

func (r *tsReferencer) visitJSXElement(name ast.Node) {
	if id, ok := name.(*ast.JSXIdentifier); ok {
		first := firstChar(id.Name)
		if strings.ToUpper(first) == first || id.Name == "this" {
			r.visit(name)
		}
		return
	}
	r.visit(name)
}

// visitExpressionTarget returns the assignment target inside a type
// assertion or non-null assertion, after visiting the asserted type.
func (r *tsReferencer) visitExpressionTarget(left ast.Node) ast.Node {
	switch n := left.(type) {
	case *ast.TSAsExpression:
		r.visitType(n.TypeAnnotation)
		return n.Expression
	case *ast.TSTypeAssertion:
		r.visitType(n.TypeAnnotation)
		return n.Expression
	case *ast.TSNonNullExpression:
		return n.Expression
	}
	return left
}

func (r *tsReferencer) visit(node ast.Node) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.ArrowFunctionExpression, *ast.FunctionDeclaration, *ast.FunctionExpression, *ast.TSDeclareFunction, *ast.TSEmptyBodyFunctionExpression:
		r.visitFunction(n)
	case *ast.AssignmentExpression:
		left := r.visitExpressionTarget(n.Left)
		if isPattern(left) {
			if n.Operator == "=" {
				r.visitPattern(left, true, func(pattern ast.Node, info patternInfo) {
					var maybeImplicitGlobal *implicitGlobalInfo
					if !r.currentScope().IsStrict {
						maybeImplicitGlobal = &implicitGlobalInfo{pattern: pattern, node: n}
					}
					r.referencingDefaultValue(pattern, info.assignments, maybeImplicitGlobal, false)
					r.currentScope().referenceValue(pattern, Write, n.Right, maybeImplicitGlobal, false)
				})
			} else if left.Type() == "Identifier" {
				r.currentScope().referenceValue(left, RW, n.Right, nil, false)
			}
		} else {
			r.visit(left)
		}
		r.visit(n.Right)
	case *ast.BlockStatement:
		r.sm.nestBlockScope(n)
		r.visitChildren(n)
		r.close(n)
	case *ast.BreakStatement, *ast.ContinueStatement, *ast.ExportAllDeclaration, *ast.ImportAttribute, *ast.MetaProperty, *ast.PrivateIdentifier:
	case *ast.CallExpression:
		r.visitChildren(n, "typeArguments")
		r.visitType(n.TypeArguments)
	case *ast.NewExpression:
		r.visitChildren(n, "typeArguments")
		r.visitType(n.TypeArguments)
	case *ast.TSInstantiationExpression:
		r.visitChildren(n, "typeArguments")
		r.visitType(n.TypeArguments)
	case *ast.CatchClause:
		r.sm.nestCatchScope(n)
		if n.Param != nil {
			r.visitPattern(n.Param, true, func(pattern ast.Node, info patternInfo) {
				r.currentScope().defineIdentifier(pattern, newDefinition(DefCatchClause, pattern, n, nil, -1, ""))
				r.referencingDefaultValue(pattern, info.assignments, nil, true)
			})
		}
		r.visit(n.Body)
		r.close(n)
	case *ast.ClassDeclaration, *ast.ClassExpression:
		(&tsClassVisitor{r: r}).visitClass(n)
	case *ast.ExportDefaultDeclaration:
		if n.Declaration != nil && n.Declaration.Type() == "Identifier" {
			(&tsExportVisitor{r: r, exportNode: n}).visit(n)
		} else {
			r.visit(n.Declaration)
		}
	case *ast.ExportNamedDeclaration:
		if n.Declaration != nil {
			r.visit(n.Declaration)
		} else {
			(&tsExportVisitor{r: r, exportNode: n}).visit(n)
		}
	case *ast.ForInStatement:
		r.visitForIn(n, n.Left, n.Right, n.Body)
	case *ast.ForOfStatement:
		r.visitForIn(n, n.Left, n.Right, n.Body)
	case *ast.ForStatement:
		if d, ok := n.Init.(*ast.VariableDeclaration); ok && d.Kind != "var" {
			r.sm.nestForScope(n)
		}
		r.visitChildren(n)
		r.close(n)
	case *ast.Identifier:
		r.currentScope().referenceValue(n, Read, nil, nil, false)
		r.visitType(n.TypeAnnotation)
	case *ast.ImportDeclaration:
		// typescript-eslint asserts that the source type is module, but its
		// assert function throws only for null and undefined, so a script
		// defines the imports in its global scope.
		(&tsImportVisitor{r: r, declaration: n}).visit(n)
	case *ast.JSXAttribute:
		r.visit(n.Value)
	case *ast.JSXClosingElement:
		r.visitJSXElement(n.Name)
	case *ast.JSXFragment:
		r.referenceJsxPragma()
		r.referenceJsxFragment()
		r.visitChildren(n)
	case *ast.JSXIdentifier:
		r.currentScope().referenceValue(n, Read, nil, nil, false)
	case *ast.JSXMemberExpression:
		if obj, ok := n.Object.(*ast.JSXIdentifier); !ok || obj.Name != "this" {
			r.visit(n.Object)
		}
	case *ast.JSXOpeningElement:
		r.referenceJsxPragma()
		r.visitJSXElement(n.Name)
		r.visitType(n.TypeArguments)
		for _, attr := range n.Attributes {
			r.visit(attr)
		}
	case *ast.LabeledStatement:
		r.visit(n.Body)
	case *ast.MemberExpression:
		r.visit(n.Object)
		if n.Computed {
			r.visit(n.Property)
		}
	case *ast.Program:
		globalScope := r.sm.nestGlobalScope(n)
		r.populateGlobalsFromLib(globalScope)
		if r.sm.IsGlobalReturn() {
			r.currentScope().IsStrict = false
			r.sm.nestFunctionScope(n, false)
		}
		if r.sm.IsModule() {
			r.sm.nestModuleScope(n)
		}
		if r.sm.IsImpliedStrict() {
			r.currentScope().IsStrict = true
		}
		r.visitChildren(n)
		r.close(n)
	case *ast.Property:
		if n.Computed {
			r.visit(n.Key)
		}
		r.visit(n.Value)
	case *ast.SwitchStatement:
		r.visit(n.Discriminant)
		r.sm.nestSwitchScope(n)
		for _, c := range n.Cases {
			r.visit(c)
		}
		r.close(n)
	case *ast.TaggedTemplateExpression:
		r.visit(n.Tag)
		r.visit(n.Quasi)
		r.visitType(n.TypeArguments)
	case *ast.TSAsExpression:
		r.visitTypeAssertion(n.Expression, n.TypeAnnotation)
	case *ast.TSSatisfiesExpression:
		r.visitTypeAssertion(n.Expression, n.TypeAnnotation)
	case *ast.TSTypeAssertion:
		r.visitTypeAssertion(n.Expression, n.TypeAnnotation)
	case *ast.TSEnumDeclaration:
		r.currentScope().defineIdentifier(n.ID, newDefinition(DefTSEnumName, n.ID, n, nil, -1, ""))
		r.sm.nestTSEnumScope(n)
		for _, m := range childNodes(n.Body, "members") {
			member, ok := m.(*ast.TSEnumMember)
			if !ok {
				continue
			}
			switch id := member.ID.(type) {
			case *ast.Literal:
				if _, isString := id.Value.(string); isString {
					r.currentScope().defineLiteralIdentifier(id, newDefinition(DefTSEnumMember, id, member, nil, -1, ""))
				}
			case *ast.Identifier:
				r.currentScope().defineIdentifier(id, newDefinition(DefTSEnumMember, id, member, nil, -1, ""))
			}
			r.visit(member.Initializer)
		}
		r.close(n)
	case *ast.TSExportAssignment:
		if n.Expression != nil && n.Expression.Type() == "Identifier" {
			r.currentScope().referenceDualValueType(n.Expression)
		} else {
			r.visit(n.Expression)
		}
	case *ast.TSImportEqualsDeclaration:
		r.currentScope().defineIdentifier(n.ID, newDefinition(DefImportBinding, n.ID, n, n, -1, ""))
		if q, ok := n.ModuleReference.(*ast.TSQualifiedName); ok {
			var moduleIdentifier ast.Node = q.Left
			for {
				inner, ok := moduleIdentifier.(*ast.TSQualifiedName)
				if !ok {
					break
				}
				moduleIdentifier = inner.Left
			}
			r.visit(moduleIdentifier)
		} else {
			r.visit(n.ModuleReference)
		}
	case *ast.TSInterfaceDeclaration, *ast.TSTypeAliasDeclaration:
		r.visitType(n)
	case *ast.TSModuleDeclaration:
		if n.ID != nil && n.ID.Type() == "Identifier" && n.Kind != "global" {
			r.currentScope().defineIdentifier(n.ID, newDefinition(DefTSModuleName, n.ID, n, nil, -1, ""))
		}
		r.sm.nestTSModuleScope(n)
		r.visit(n.Body)
		r.close(n)
	case *ast.UpdateExpression:
		argument := r.visitExpressionTarget(n.Argument)
		if isPattern(argument) {
			r.visitPattern(argument, false, func(pattern ast.Node, _ patternInfo) {
				r.currentScope().referenceValue(pattern, RW, nil, nil, false)
			})
		} else {
			r.visitChildren(n)
		}
	case *ast.VariableDeclaration:
		variableTargetScope := r.currentScope()
		if n.Kind == "var" {
			variableTargetScope = r.currentScope().VariableScope
		}
		for _, d := range n.Declarations {
			decl := d
			init := childNode(decl, "init")
			r.visitPattern(childNode(decl, "id"), true, func(pattern ast.Node, info patternInfo) {
				variableTargetScope.defineIdentifier(pattern, newDefinition(DefVariable, pattern, decl, n, -1, ""))
				r.referencingDefaultValue(pattern, info.assignments, nil, true)
				if init != nil {
					r.currentScope().referenceValue(pattern, Write, init, nil, true)
				}
			})
			r.visit(init)
			r.visitType(childNode(childNode(decl, "id"), "typeAnnotation"))
		}
	case *ast.WithStatement:
		r.visit(n.Object)
		r.sm.nestWithScope(n)
		r.visit(n.Body)
		r.close(n)
	default:
		r.visitChildren(node)
	}
}

// tsClassVisitor ports typescript-eslint's ClassVisitor.
type tsClassVisitor struct {
	r *tsReferencer
}

func (cv *tsClassVisitor) visit(node ast.Node) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.AccessorProperty, *ast.PropertyDefinition, *ast.TSAbstractAccessorProperty, *ast.TSAbstractPropertyDefinition:
		cv.visitPropertyDefinition(n)
	case *ast.ClassBody:
		cv.r.eachChild(n, cv.visit)
	case *ast.Identifier:
		cv.r.visit(n)
	case *ast.MethodDefinition:
		cv.visitMethod(n)
	case *ast.PrivateIdentifier:
	case *ast.StaticBlock:
		cv.r.sm.nestClassStaticBlockScope(n)
		for _, b := range n.Body {
			cv.visit(b)
		}
		cv.r.close(n)
	case *ast.TSAbstractMethodDefinition:
		cv.visitPropertyBase(n)
	case *ast.TSIndexSignature:
		cv.r.visitType(n)
	default:
		cv.r.visit(node)
	}
}

func (cv *tsClassVisitor) visitClass(node ast.Node) {
	r := cv.r
	id := childNode(node, "id")
	if node.Type() == "ClassDeclaration" && id != nil {
		r.currentScope().defineIdentifier(id, newDefinition(DefClassName, id, node, nil, -1, ""))
	}
	for _, d := range childNodes(node, "decorators") {
		r.visit(d)
	}
	r.sm.nestClassScope(node)
	if id != nil {
		r.currentScope().defineIdentifier(id, newDefinition(DefClassName, id, node, nil, -1, ""))
	}
	r.visit(childNode(node, "superClass"))
	r.visitType(childNode(node, "typeParameters"))
	r.visitType(childNode(node, "superTypeArguments"))
	for _, imp := range childNodes(node, "implements") {
		r.visitType(imp)
	}
	cv.visit(childNode(node, "body"))
	r.close(node)
}

func (cv *tsClassVisitor) visitMethod(node *ast.MethodDefinition) {
	r := cv.r
	if node.Computed {
		r.visit(node.Key)
	}
	if fn, ok := node.Value.(*ast.FunctionExpression); ok {
		cv.visitMethodFunction(fn)
	} else {
		r.visit(node.Value)
	}
	for _, d := range node.Decorators {
		r.visit(d)
	}
}

func (cv *tsClassVisitor) visitMethodFunction(node *ast.FunctionExpression) {
	r := cv.r
	if node.ID != nil {
		r.sm.nestFunctionExpressionNameScope(node)
	}
	for _, param := range node.Params {
		for _, d := range childNodes(param, "decorators") {
			cv.visit(d)
		}
	}
	r.sm.nestFunctionScope(node, true)
	for _, param := range node.Params {
		r.visitPattern(param, true, func(pattern ast.Node, info patternInfo) {
			r.currentScope().defineIdentifier(pattern, newParameterDefinition(pattern, node, -1, info.rest))
			r.referencingDefaultValue(pattern, info.assignments, nil, true)
		})
		r.visitFunctionParameterTypeAnnotation(param)
	}
	r.visitType(node.ReturnType)
	r.visitType(node.TypeParameters)
	r.visitChildren(node.Body)
	r.close(node)
}

func (cv *tsClassVisitor) visitPropertyBase(node ast.Node) {
	r := cv.r
	var computed bool
	switch n := node.(type) {
	case *ast.PropertyDefinition:
		computed = n.Computed
	case *ast.AccessorProperty:
		computed = n.Computed
	case *ast.TSAbstractPropertyDefinition:
		computed = n.Computed
	case *ast.TSAbstractAccessorProperty:
		computed = n.Computed
	case *ast.TSAbstractMethodDefinition:
		computed = n.Computed
	}
	if computed {
		r.visit(childNode(node, "key"))
	}
	if value := childNode(node, "value"); value != nil {
		initializerScope := node.Type() == "PropertyDefinition" || node.Type() == "AccessorProperty"
		if initializerScope {
			r.sm.nestClassFieldInitializerScope(value)
		}
		r.visit(value)
		if initializerScope {
			r.close(value)
		}
	}
	for _, d := range childNodes(node, "decorators") {
		r.visit(d)
	}
}

func (cv *tsClassVisitor) visitPropertyDefinition(node ast.Node) {
	cv.visitPropertyBase(node)
	cv.r.visitType(childNode(node, "typeAnnotation"))
}

// tsTypeVisitor ports typescript-eslint's TypeVisitor.
type tsTypeVisitor struct {
	r *tsReferencer
}

func (tv *tsTypeVisitor) visitChildren(node ast.Node, exclude ...string) {
	tv.r.eachChildExcept(node, exclude, tv.visit)
}

func (tv *tsTypeVisitor) visitFunctionType(node ast.Node) {
	r := tv.r
	r.sm.nestFunctionTypeScope(node)
	tv.visit(childNode(node, "typeParameters"))
	for _, param := range childNodes(node, "params") {
		didVisitAnnotation := false
		visitor := &patternVisitor{keyVisitor: r.keyVisitor, ts: true, rootPattern: param, callback: func(pattern ast.Node, info patternInfo) {
			r.currentScope().defineIdentifier(pattern, newParameterDefinition(pattern, node, -1, info.rest))
			if ta := childNode(pattern, "typeAnnotation"); ta != nil {
				tv.visit(ta)
				didVisitAnnotation = true
			}
		}}
		visitor.visit(param)
		if !didVisitAnnotation {
			tv.visit(childNode(param, "typeAnnotation"))
		}
	}
	tv.visit(childNode(node, "returnType"))
	r.close(node)
}

func (tv *tsTypeVisitor) visitPropertyKey(computed bool, key ast.Node) {
	if !computed {
		return
	}
	tv.r.visit(key)
}

func (tv *tsTypeVisitor) visit(node ast.Node) {
	if node == nil {
		return
	}
	r := tv.r
	switch n := node.(type) {
	case *ast.Identifier:
		r.currentScope().referenceType(n)
	case *ast.MemberExpression:
		tv.visit(n.Object)
	case *ast.TSCallSignatureDeclaration, *ast.TSConstructorType, *ast.TSConstructSignatureDeclaration, *ast.TSFunctionType:
		tv.visitFunctionType(n)
	case *ast.TSConditionalType:
		r.sm.nestConditionalTypeScope(n)
		tv.visitChildren(n, "falseType")
		r.close(n)
		tv.visit(n.FalseType)
	case *ast.TSImportType:
		tv.visit(n.TypeArguments)
	case *ast.TSIndexSignature:
		for _, param := range n.Parameters {
			if param.Type() == "Identifier" {
				tv.visit(childNode(param, "typeAnnotation"))
			}
		}
		tv.visit(n.TypeAnnotation)
	case *ast.TSInferType:
		typeParameter, _ := n.TypeParameter.(*ast.TSTypeParameter)
		if typeParameter == nil {
			return
		}
		s := r.currentScope()
		// A type parameter inferred inside a function or mapped type within
		// a conditional type belongs to the conditional type's scope, so
		// that the true branch can reference it.
		if s.Type == TypeFunctionType || s.Type == TypeMappedType {
			for current := s.Upper; current != nil; {
				if current.Type == TypeFunctionType || current.Type == TypeMappedType {
					current = current.Upper
					continue
				}
				if current.Type == TypeConditionalType {
					s = current
				}
				break
			}
		}
		s.defineIdentifier(typeParameter.Name, newDefinition(DefType, typeParameter.Name, typeParameter, nil, -1, ""))
		tv.visit(typeParameter.Constraint)
	case *ast.TSInterfaceDeclaration:
		r.currentScope().defineIdentifier(n.ID, newDefinition(DefType, n.ID, n, nil, -1, ""))
		if n.TypeParameters != nil {
			r.sm.nestTypeScope(n)
			tv.visit(n.TypeParameters)
		}
		for _, e := range n.Extends {
			tv.visit(e)
		}
		tv.visit(n.Body)
		if n.TypeParameters != nil {
			r.close(n)
		}
	case *ast.TSMappedType:
		r.sm.nestMappedTypeScope(n)
		r.currentScope().defineIdentifier(n.Key, newDefinition(DefType, n.Key, n, nil, -1, ""))
		tv.visit(n.Constraint)
		tv.visit(n.NameType)
		tv.visit(n.TypeAnnotation)
		r.close(n)
	case *ast.TSMethodSignature:
		tv.visitPropertyKey(n.Computed, n.Key)
		tv.visitFunctionType(n)
	case *ast.TSNamedTupleMember:
		tv.visit(n.ElementType)
	case *ast.TSPropertySignature:
		tv.visitPropertyKey(n.Computed, n.Key)
		tv.visit(n.TypeAnnotation)
	case *ast.TSQualifiedName:
		tv.visit(n.Left)
	case *ast.TSTypeAliasDeclaration:
		r.currentScope().defineIdentifier(n.ID, newDefinition(DefType, n.ID, n, nil, -1, ""))
		if n.TypeParameters != nil {
			r.sm.nestTypeScope(n)
			tv.visit(n.TypeParameters)
		}
		tv.visit(n.TypeAnnotation)
		if n.TypeParameters != nil {
			r.close(n)
		}
	case *ast.TSTypeParameter:
		r.currentScope().defineIdentifier(n.Name, newDefinition(DefType, n.Name, n, nil, -1, ""))
		tv.visit(n.Constraint)
		tv.visit(n.Default)
	case *ast.TSTypePredicate:
		if n.ParameterName != nil && n.ParameterName.Type() != "TSThisType" {
			r.currentScope().referenceValue(n.ParameterName, Read, nil, nil, false)
		}
		tv.visit(n.TypeAnnotation)
	case *ast.TSTypeQuery:
		var entityName ast.Node
		if q, ok := n.ExprName.(*ast.TSQualifiedName); ok {
			iter := q
			for {
				left, ok := iter.Left.(*ast.TSQualifiedName)
				if !ok {
					break
				}
				iter = left
			}
			entityName = iter.Left
		} else {
			entityName = n.ExprName
			if n.ExprName != nil && n.ExprName.Type() == "TSImportType" {
				tv.visit(n.ExprName)
			}
		}
		if entityName != nil && entityName.Type() == "Identifier" {
			r.currentScope().referenceValue(entityName, Read, nil, nil, false)
		}
		tv.visit(n.TypeArguments)
	default:
		tv.visitChildren(node)
	}
}

// tsExportVisitor ports typescript-eslint's ExportVisitor.
type tsExportVisitor struct {
	r          *tsReferencer
	exportNode ast.Node
}

func (ev *tsExportVisitor) visit(node ast.Node) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.ExportDefaultDeclaration:
		if n.Declaration != nil && n.Declaration.Type() == "Identifier" {
			ev.visit(n.Declaration)
		}
	case *ast.ExportNamedDeclaration:
		if n.Source != nil {
			return
		}
		if n.Declaration == nil {
			ev.r.eachChild(n, ev.visit)
		}
	case *ast.ExportSpecifier:
		if n.ExportKind == "type" && n.Local != nil && n.Local.Type() == "Identifier" {
			ev.r.currentScope().referenceType(n.Local)
		} else {
			ev.visit(n.Local)
		}
	case *ast.Identifier:
		kind, _ := propString(ev.exportNode, "exportKind")
		if kind == "type" {
			ev.r.currentScope().referenceType(n)
		} else {
			ev.r.currentScope().referenceDualValueType(n)
		}
	default:
		ev.r.eachChild(node, ev.visit)
	}
}

// tsImportVisitor ports typescript-eslint's ImportVisitor.
type tsImportVisitor struct {
	r           *tsReferencer
	declaration *ast.ImportDeclaration
}

func (iv *tsImportVisitor) visit(node ast.Node) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.ImportDefaultSpecifier:
		iv.visitImport(n.Local, n)
	case *ast.ImportNamespaceSpecifier:
		iv.visitImport(n.Local, n)
	case *ast.ImportSpecifier:
		iv.visitImport(n.Local, n)
	default:
		iv.r.eachChild(node, iv.visit)
	}
}

func (iv *tsImportVisitor) visitImport(id, specifier ast.Node) {
	iv.r.currentScope().defineIdentifier(id, newDefinition(DefImportBinding, id, specifier, iv.declaration, -1, ""))
}

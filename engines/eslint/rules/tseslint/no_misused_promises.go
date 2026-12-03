package tseslint

import (
	"encoding/json"
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/typeinfo"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-misused-promises", noMisusedPromises) }

type noMisusedPromisesOptions struct {
	ChecksConditionals json.RawMessage `json:"checksConditionals"`
	ChecksSpreads      bool            `json:"checksSpreads"`
	ChecksVoidReturn   json.RawMessage `json:"checksVoidReturn"`
}

type checksVoidReturn struct {
	Arguments        *bool `json:"arguments"`
	Attributes       *bool `json:"attributes"`
	InheritedMethods *bool `json:"inheritedMethods"`
	Properties       *bool `json:"properties"`
	Returns          *bool `json:"returns"`
	Variables        *bool `json:"variables"`
}

// parseChecksVoidReturn ports parseChecksVoidReturn: false turns all
// checks off, true or no value turns them on, and an object turns on the
// checks it does not set to false. It reports whether any check is on.
func parseChecksVoidReturn(raw json.RawMessage) (checksVoidReturn, bool) {
	on := func(b *bool) *bool {
		if b == nil {
			t := true
			return &t
		}
		return b
	}
	var flag bool
	if len(raw) == 0 || string(raw) == "null" || (json.Unmarshal(raw, &flag) == nil && flag) {
		return checksVoidReturn{Arguments: on(nil), Attributes: on(nil), InheritedMethods: on(nil), Properties: on(nil), Returns: on(nil), Variables: on(nil)}, true
	}
	if json.Unmarshal(raw, &flag) == nil {
		return checksVoidReturn{}, false
	}
	var c checksVoidReturn
	if err := json.Unmarshal(raw, &c); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	return checksVoidReturn{Arguments: on(c.Arguments), Attributes: on(c.Attributes), InheritedMethods: on(c.InheritedMethods), Properties: on(c.Properties), Returns: on(c.Returns), Variables: on(c.Variables)}, true
}

// parseChecksConditionals reads checksConditionals, true (the default),
// false or {flagUnions}: whether conditionals are checked, and which
// unions with a promise they report (normalizeFlagUnionsOption): "none"
// (only types that are always promises), "all" (any union with a promise)
// or "strict" (a union of a promise and the type it resolves to).
func parseChecksConditionals(raw json.RawMessage) (bool, string) {
	var flag bool
	if len(raw) == 0 || string(raw) == "null" {
		return true, "none"
	}
	if json.Unmarshal(raw, &flag) == nil {
		return flag, "none"
	}
	var options struct {
		FlagUnions string `json:"flagUnions"`
	}
	if err := json.Unmarshal(raw, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	if options.FlagUnions == "" {
		return true, "none"
	}
	return true, options.FlagUnions
}

var arrayPredicateFunctions = map[string]bool{
	"every": true, "filter": true, "find": true, "findIndex": true, "findLast": true, "findLastIndex": true, "some": true,
}

// isArrayMethodCallWithPredicate ports isArrayMethodCallWithPredicate.
func isArrayMethodCallWithPredicate(ctx *linter.RuleContext, services *typeinfo.Services, node *ast.CallExpression) bool {
	callee, ok := node.Callee.(*ast.MemberExpression)
	if !ok {
		return false
	}
	name, ok := tsutil.GetStaticMemberAccessValue(callee, ctx.SourceCode)
	if !ok || !arrayPredicateFunctions[name] {
		return false
	}
	checker := services.Checker()
	t := tu.GetConstrainedTypeAtLocation(services, callee.Object)
	for _, part := range tu.UnionConstituents(t) {
		for _, sub := range tu.IntersectionConstituents(part) {
			if checker.IsArrayType(sub) || tsapi.IsTupleType(sub) {
				return true
			}
		}
	}
	return false
}

// isPossiblyFunctionType is a syntactic check of a type annotation that
// may be a function type, which avoids requesting types.
func isPossiblyFunctionType(annotation ast.Node) bool {
	var typeNode ast.Node
	if a, ok := annotation.(*ast.TSTypeAnnotation); ok {
		typeNode = a.TypeAnnotation
	}
	if typeNode == nil {
		return false
	}
	switch typeNode.Type() {
	case "TSConditionalType", "TSConstructorType", "TSFunctionType", "TSImportType", "TSIndexedAccessType", "TSInferType",
		"TSIntersectionType", "TSQualifiedName", "TSThisType", "TSTypeOperator", "TSTypeQuery", "TSTypeReference", "TSUnionType":
		return true
	case "TSTypeLiteral":
		for _, member := range typeNode.(*ast.TSTypeLiteral).Members {
			if t := member.Type(); t == "TSCallSignatureDeclaration" || t == "TSConstructSignatureDeclaration" {
				return true
			}
		}
	}
	return false
}

func typeAnnotationOf(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.Identifier:
		return n.TypeAnnotation
	case *ast.ArrayPattern:
		return n.TypeAnnotation
	case *ast.ObjectPattern:
		return n.TypeAnnotation
	}
	return nil
}

// noMisusedPromises ports no-misused-promises.
func noMisusedPromises(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	sc := ctx.SourceCode
	var options noMisusedPromisesOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	voidChecks, checkVoid := parseChecksVoidReturn(options.ChecksVoidReturn)
	checkConditionals, flagUnions := parseChecksConditionals(options.ChecksConditionals)
	checkedNodes := map[ast.Node]bool{}

	var checkConditional func(node ast.Node, isTestExpr bool)
	checkConditional = func(node ast.Node, isTestExpr bool) {
		if checkedNodes[node] {
			return
		}
		checkedNodes[node] = true
		if logical, ok := node.(*ast.LogicalExpression); ok {
			// The left operand of ?? outside a test, and the right operand
			// outside a test, are not conditions.
			if logical.Operator != "??" || isTestExpr {
				checkConditional(logical.Left, isTestExpr)
			}
			if isTestExpr {
				checkConditional(logical.Right, isTestExpr)
			}
			return
		}
		tsNode := services.ESTreeNodeToTSNode(node)
		if isAlwaysThenable(checker, tsNode) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "conditional"})
			return
		}
		if flagUnions == "all" && isSometimesThenable(checker, tsNode) || flagUnions == "strict" && hasMatchingPromiseTypeArgument(checker, tsNode) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "conditional"})
		}
	}
	checkTestConditional := func(node ast.Node) {
		var test ast.Node
		switch n := node.(type) {
		case *ast.ConditionalExpression:
			test = n.Test
		case *ast.DoWhileStatement:
			test = n.Test
		case *ast.ForStatement:
			test = n.Test
		case *ast.IfStatement:
			test = n.Test
		case *ast.WhileStatement:
			test = n.Test
		}
		if test != nil {
			checkConditional(test, true)
		}
	}
	checkArrayPredicates := func(node ast.Node) {
		parent, ok := node.GetParent().(*ast.CallExpression)
		if !ok || len(parent.Arguments) == 0 {
			return
		}
		callback := parent.Arguments[0]
		if isArrayMethodCallWithPredicate(ctx, services, parent) && returnsThenable(checker, services.ESTreeNodeToTSNode(callback)) {
			ctx.Report(linter.ReportDescriptor{Node: callback, MessageID: "predicate"})
		}
	}
	isPromiseFinallyMethod := func(node *ast.CallExpression) bool {
		call := parsePromiseMethodCall(node, sc, "finally")
		return call != nil && tu.IsPromiseLike(services.Program, checker, tu.GetConstrainedTypeAtLocation(services, call.object))
	}
	checkArguments := func(node ast.Node) {
		var args []ast.Node
		switch n := node.(type) {
		case *ast.CallExpression:
			if isPromiseFinallyMethod(n) {
				return
			}
			args = n.Arguments
		case *ast.NewExpression:
			args = n.Arguments
		}
		if len(args) == 0 {
			return
		}
		voidArgs := voidFunctionArguments(checker, services.ESTreeNodeToTSNode(node))
		if len(voidArgs) == 0 {
			return
		}
		for i, argument := range args {
			if voidArgs[i] && returnsThenable(checker, services.ESTreeNodeToTSNode(argument)) {
				ctx.Report(linter.ReportDescriptor{Node: argument, MessageID: "voidReturnArgument"})
			}
		}
	}
	checkAssignment := func(n ast.Node) {
		node := n.(*ast.AssignmentExpression)
		tsNode := services.ESTreeNodeToTSNode(node).AsBinaryExpression()
		varType := services.GetTypeAtLocation(node.Left)
		if !isVoidReturningFunctionType(checker, tsNode.Left, varType) {
			return
		}
		if returnsThenable(checker, tsNode.Right) {
			ctx.Report(linter.ReportDescriptor{Node: node.Right, MessageID: "voidReturnVariable"})
		}
	}
	checkVariableDeclaration := func(n ast.Node) {
		node := n.(*ast.VariableDeclarator)
		tsNode := services.ESTreeNodeToTSNode(node)
		initializer := tsNode.Initializer()
		if initializer == nil || node.Init == nil {
			return
		}
		if declaration, ok := node.GetParent().(*ast.VariableDeclaration); ok && declaration.Kind == "using" &&
			hasWellKnownSymbolWithThenableReturn(checker, initializer, checker.GetTypeAtLocation(initializer), "dispose") {
			ctx.Report(linter.ReportDescriptor{Node: node.Init, MessageID: "voidReturnVariable"})
		}
		annotation := typeAnnotationOf(node.ID)
		if annotation == nil {
			return
		}
		variableType := services.GetTypeAtLocation(node.ID)
		if hasWellKnownSymbolWithVoidReturn(checker, tsNode.Name(), variableType, "dispose") &&
			hasWellKnownSymbolWithThenableReturn(checker, initializer, checker.GetTypeAtLocation(initializer), "dispose") {
			ctx.Report(linter.ReportDescriptor{Node: node.Init, MessageID: "voidReturnVariable"})
		}
		// Known-good cases are left out by the syntax, without types.
		if !isPossiblyFunctionType(annotation) {
			return
		}
		varType := services.GetTypeAtLocation(node.ID)
		if !isVoidReturningFunctionType(checker, initializer, varType) {
			return
		}
		if returnsThenable(checker, initializer) {
			ctx.Report(linter.ReportDescriptor{Node: node.Init, MessageID: "voidReturnVariable"})
		}
	}
	reportFunctionProperty := func(value ast.Node) {
		if returnType := functionReturnTypeOf(value); returnType != nil {
			ctx.Report(linter.ReportDescriptor{Node: returnType.(*ast.TSTypeAnnotation).TypeAnnotation, MessageID: "voidReturnProperty"})
			return
		}
		ctx.Report(linter.ReportDescriptor{Loc: linter.LocOf(tsutil.GetFunctionHeadLoc(value, sc)), MessageID: "voidReturnProperty"})
	}
	checkProperty := func(n ast.Node) {
		node := n.(*ast.Property)
		tsNode := services.ESTreeNodeToTSNode(node)
		if tsNode == nil {
			return
		}
		switch tsNode.Kind {
		case tsapi.KindPropertyAssignment:
			initializer := tsNode.Initializer()
			contextual := checker.GetContextualType(initializer, tsapi.ContextFlagsNone)
			if contextual != nil && isVoidReturningFunctionType(checker, initializer, contextual) && returnsThenable(checker, initializer) {
				if tsutil.IsFunction(node.Value) {
					reportFunctionProperty(node.Value)
				} else {
					ctx.Report(linter.ReportDescriptor{Node: node.Value, MessageID: "voidReturnProperty"})
				}
			}
		case tsapi.KindShorthandPropertyAssignment:
			name := tsNode.Name()
			contextual := checker.GetContextualType(name, tsapi.ContextFlagsNone)
			if contextual != nil && isVoidReturningFunctionType(checker, name, contextual) && returnsThenable(checker, name) {
				ctx.Report(linter.ReportDescriptor{Node: node.Value, MessageID: "voidReturnProperty"})
			}
		case tsapi.KindMethodDeclaration:
			name := tsNode.Name()
			if name.Kind == tsapi.KindComputedPropertyName {
				return
			}
			object := tsNode.Parent
			if object.Kind != tsapi.KindObjectLiteralExpression || !returnsThenable(checker, tsNode) {
				return
			}
			objectType := checker.GetContextualType(object, tsapi.ContextFlagsNone)
			if objectType == nil {
				return
			}
			var property *tsapi.Symbol
			for _, part := range tu.UnionConstituents(objectType) {
				if property = checker.GetPropertyOfType(part, tsapi.NodeText(name)); property != nil {
					break
				}
			}
			if property == nil {
				return
			}
			contextual := checker.GetTypeOfSymbolAtLocation(property, name)
			if isVoidReturningFunctionType(checker, name, contextual) {
				reportFunctionProperty(node.Value)
			}
		}
	}
	checkReturnStatement := func(n ast.Node) {
		node := n.(*ast.ReturnStatement)
		tsNode := services.ESTreeNodeToTSNode(node)
		expression := tsNode.Expression()
		if expression == nil || node.Argument == nil {
			return
		}
		current := node.GetParent()
		for current != nil && !tsutil.IsFunction(current) {
			current = current.GetParent()
		}
		// A return outside a function is valid in a CommonJS module, and
		// there is no signature to check the value with.
		if current == nil {
			return
		}
		// Known-good cases are left out by the syntax, without types.
		if returnType := functionReturnTypeOf(current); returnType != nil && !isPossiblyFunctionType(returnType) {
			return
		}
		contextual := checker.GetContextualType(expression, tsapi.ContextFlagsNone)
		if contextual != nil && isVoidReturningFunctionType(checker, expression, contextual) && returnsThenable(checker, expression) {
			ctx.Report(linter.ReportDescriptor{Node: node.Argument, MessageID: "voidReturnReturnValue"})
		}
	}
	checkClassLikeOrInterfaceNode := func(node ast.Node) {
		tsNode := services.ESTreeNodeToTSNode(node)
		heritageTypes := getHeritageTypes(checker, tsNode)
		if len(heritageTypes) == 0 {
			return
		}
		for _, member := range tsNode.Members() {
			name := member.Name()
			if name == nil {
				// Call, construct and index signatures have no name.
				continue
			}
			memberName := tsapi.NodeText(name)
			if !returnsThenable(checker, member) {
				continue
			}
			if isStaticMember(services.TSNodeToESTreeNode(member)) {
				continue
			}
			for _, heritageType := range heritageTypes {
				heritageMember := getMemberIfExists(checker, heritageType, memberName)
				if heritageMember == nil {
					continue
				}
				memberType := checker.GetTypeOfSymbolAtLocation(heritageMember, member)
				if !isVoidReturningFunctionType(checker, member, memberType) {
					continue
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      services.TSNodeToESTreeNode(member),
					MessageID: "voidReturnInheritedMethod",
					Data:      map[string]any{"heritageTypeName": checker.TypeToString(heritageType)},
				})
			}
		}
	}
	checkJSXAttribute := func(n ast.Node) {
		node := n.(*ast.JSXAttribute)
		container, ok := node.Value.(*ast.JSXExpressionContainer)
		if !ok {
			return
		}
		tsContainer := services.ESTreeNodeToTSNode(container)
		expression := services.ESTreeNodeToTSNode(container.Expression)
		contextual := checker.GetContextualType(tsContainer, tsapi.ContextFlagsNone)
		if contextual != nil && isVoidReturningFunctionType(checker, tsContainer, contextual) && returnsThenable(checker, expression) {
			ctx.Report(linter.ReportDescriptor{Node: node.Value, MessageID: "voidReturnAttribute"})
		}
	}
	checkSpread := func(n ast.Node) {
		node := n.(*ast.SpreadElement)
		if isSometimesThenable(checker, services.ESTreeNodeToTSNode(node).Expression()) {
			ctx.Report(linter.ReportDescriptor{Node: node.Argument, MessageID: "spread"})
		}
	}

	listeners := linter.Listeners{}
	if checkConditionals {
		listeners["CallExpression > MemberExpression"] = checkArrayPredicates
		listeners["ConditionalExpression"] = checkTestConditional
		listeners["DoWhileStatement"] = checkTestConditional
		listeners["ForStatement"] = checkTestConditional
		listeners["IfStatement"] = checkTestConditional
		listeners["LogicalExpression"] = func(node ast.Node) { checkConditional(node, false) }
		listeners[`UnaryExpression[operator="!"]`] = func(node ast.Node) { checkConditional(node.(*ast.UnaryExpression).Argument, true) }
		listeners["WhileStatement"] = checkTestConditional
	}
	if checkVoid {
		if *voidChecks.Arguments {
			listeners["CallExpression"] = checkArguments
			listeners["NewExpression"] = checkArguments
		}
		if *voidChecks.Attributes {
			listeners["JSXAttribute"] = checkJSXAttribute
		}
		if *voidChecks.InheritedMethods {
			listeners["ClassDeclaration"] = checkClassLikeOrInterfaceNode
			listeners["ClassExpression"] = checkClassLikeOrInterfaceNode
			listeners["TSInterfaceDeclaration"] = checkClassLikeOrInterfaceNode
		}
		if *voidChecks.Properties {
			listeners["Property"] = checkProperty
		}
		if *voidChecks.Returns {
			listeners["ReturnStatement"] = checkReturnStatement
		}
		if *voidChecks.Variables {
			listeners["AssignmentExpression"] = checkAssignment
			listeners["VariableDeclarator"] = checkVariableDeclaration
		}
	}
	if options.ChecksSpreads {
		listeners["SpreadElement"] = checkSpread
	}
	return listeners
}

func functionReturnTypeOf(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.FunctionExpression:
		return n.ReturnType
	case *ast.ArrowFunctionExpression:
		return n.ReturnType
	case *ast.FunctionDeclaration:
		return n.ReturnType
	case *ast.TSDeclareFunction:
		return n.ReturnType
	case *ast.TSEmptyBodyFunctionExpression:
		return n.ReturnType
	}
	return nil
}

func isSometimesThenable(c *tsapi.Checker, node *tsapi.Node) bool {
	t := c.GetTypeAtLocation(node)
	for _, sub := range tu.UnionConstituents(c.GetApparentType(t)) {
		if tu.IsThenableType(c, node, sub) {
			return true
		}
	}
	return false
}

// isAlwaysThenable reports whether every constituent of the type at node
// has a then method whose first parameter is a function, so that a check
// whether a value is defined is not taken for a promise.
func isAlwaysThenable(c *tsapi.Checker, node *tsapi.Node) bool {
	t := c.GetTypeAtLocation(node)
	for _, sub := range tu.UnionConstituents(c.GetApparentType(t)) {
		then := c.GetPropertyOfType(sub, "then")
		if then == nil {
			return false
		}
		thenType := c.GetTypeOfSymbolAtLocation(then, node)
		thenable := false
		for _, part := range tu.UnionConstituents(thenType) {
			for _, signature := range c.GetCallSignatures(part) {
				if params := signature.Parameters(); len(params) != 0 && isFunctionParam(c, params[0], node) {
					thenable = true
					break
				}
			}
			if thenable {
				break
			}
		}
		if !thenable {
			return false
		}
	}
	return true
}

func checkThenableOrVoidArgument(c *tsapi.Checker, node *tsapi.Node, t *tsapi.Type, index int, thenableReturn, voidReturn map[int]bool) {
	if isThenableReturningFunctionType(c, node.Expression(), t) {
		thenableReturn[index] = true
	} else if isVoidReturningFunctionType(c, node.Expression(), t) && !thenableReturn[index] {
		// An argument that accepts both thenable and void returns
		// accepts a promise-returning function.
		voidReturn[index] = true
	}
	if contextual := c.GetContextualTypeForArgumentAtIndex(node, index); contextual != nil && contextual != t {
		checkThenableOrVoidArgument(c, node, contextual, index, thenableReturn, voidReturn)
	}
}

// voidFunctionArguments returns the indices of the arguments of a call or
// new expression whose parameters are void-returning functions and not
// also thenable-returning functions. A rest parameter of an array type
// covers the arguments from its position on; checker.getResolvedSignature
// is not used because it prefers an early `() => void` overload over a
// later `() => Promise<void>` (TypeScript issue 48077).
func voidFunctionArguments(c *tsapi.Checker, node *tsapi.Node) map[int]bool {
	voidReturn := map[int]bool{}
	// `new Object` has no argument list.
	if node.ArgumentList() == nil {
		return voidReturn
	}
	thenableReturn := map[int]bool{}
	argCount := len(node.Arguments())
	t := c.GetTypeAtLocation(node.Expression())
	for _, sub := range tu.UnionConstituents(t) {
		signatures := c.GetConstructSignatures(sub)
		if node.Kind == tsapi.KindCallExpression {
			signatures = c.GetCallSignatures(sub)
		}
		for _, signature := range signatures {
			for index, parameter := range signature.Parameters() {
				paramType := c.GetTypeOfSymbolAtLocation(parameter, node.Expression())
				if decl := parameter.ValueDeclaration; decl != nil && tu.IsRestParameterDeclaration(decl) {
					if c.IsArrayType(paramType) {
						paramType = c.GetTypeArguments(paramType)[0]
						for i := index; i < argCount; i++ {
							checkThenableOrVoidArgument(c, node, paramType, i, thenableReturn, voidReturn)
						}
					} else if tsapi.IsTupleType(paramType) {
						args := c.GetTypeArguments(paramType)
						for i := index; i < argCount && i-index < len(args); i++ {
							checkThenableOrVoidArgument(c, node, args[i-index], i, thenableReturn, voidReturn)
						}
					}
				} else {
					checkThenableOrVoidArgument(c, node, paramType, index, thenableReturn, voidReturn)
				}
			}
		}
	}
	for index := range thenableReturn {
		delete(voidReturn, index)
	}
	return voidReturn
}

func anySignatureIsThenableType(c *tsapi.Checker, node *tsapi.Node, t *tsapi.Type) bool {
	for _, signature := range c.GetCallSignatures(t) {
		if tu.IsThenableType(c, node, c.GetReturnTypeOfSignature(signature)) {
			return true
		}
	}
	return false
}

func isThenableReturningFunctionType(c *tsapi.Checker, node *tsapi.Node, t *tsapi.Type) bool {
	for _, sub := range tu.UnionConstituents(t) {
		if anySignatureIsThenableType(c, node, sub) {
			return true
		}
	}
	return false
}

func isVoidReturningFunctionType(c *tsapi.Checker, node *tsapi.Node, t *tsapi.Type) bool {
	hadVoidReturn := false
	for _, sub := range tu.UnionConstituents(t) {
		for _, signature := range c.GetCallSignatures(sub) {
			returnType := c.GetReturnTypeOfSignature(signature)
			// A position that accepts both thenable and void returns
			// accepts a promise-returning function.
			if tu.IsThenableType(c, node, returnType) {
				return false
			}
			hadVoidReturn = hadVoidReturn || returnType.Flags()&tsapi.TypeFlagsVoid != 0
		}
	}
	return hadVoidReturn
}

func returnsThenable(c *tsapi.Checker, node *tsapi.Node) bool {
	t := c.GetApparentType(c.GetTypeAtLocation(node))
	return slices.ContainsFunc(tu.UnionConstituents(t), func(part *tsapi.Type) bool { return anySignatureIsThenableType(c, node, part) })
}

func getHeritageTypes(c *tsapi.Checker, node *tsapi.Node) []*tsapi.Type {
	var clauses *tsapi.NodeList
	switch node.Kind {
	case tsapi.KindClassDeclaration:
		clauses = node.AsClassDeclaration().HeritageClauses
	case tsapi.KindClassExpression:
		clauses = node.AsClassExpression().HeritageClauses
	case tsapi.KindInterfaceDeclaration:
		clauses = node.AsInterfaceDeclaration().HeritageClauses
	}
	if clauses == nil {
		return nil
	}
	var types []*tsapi.Type
	for _, clause := range clauses.Nodes {
		for _, expression := range clause.AsHeritageClause().Types.Nodes {
			types = append(types, c.GetTypeAtLocation(expression))
		}
	}
	return types
}

// getMemberIfExists returns the member of a type with the given name.
func getMemberIfExists(c *tsapi.Checker, t *tsapi.Type, name string) *tsapi.Symbol {
	if symbol := t.Symbol(); symbol != nil {
		if member, ok := symbol.Members[name]; ok && member != nil {
			return member
		}
	}
	return c.GetPropertyOfType(t, name)
}

func isStaticMember(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.MethodDefinition:
		return n.Static
	case *ast.PropertyDefinition:
		return n.Static
	case *ast.AccessorProperty:
		return n.Static
	}
	return false
}

func hasWellKnownSymbolWithThenableReturn(c *tsapi.Checker, node *tsapi.Node, t *tsapi.Type, name string) bool {
	for _, part := range tu.UnionConstituents(c.GetApparentType(t)) {
		if symbol := tu.GetWellKnownSymbolPropertyOfType(part, name, c); symbol != nil && isThenableReturningFunctionType(c, node, c.GetTypeOfSymbolAtLocation(symbol, node)) {
			return true
		}
	}
	return false
}

func hasWellKnownSymbolWithVoidReturn(c *tsapi.Checker, node *tsapi.Node, t *tsapi.Type, name string) bool {
	for _, part := range tu.UnionConstituents(c.GetApparentType(t)) {
		if symbol := tu.GetWellKnownSymbolPropertyOfType(part, name, c); symbol != nil && isVoidReturningFunctionType(c, node, c.GetTypeOfSymbolAtLocation(symbol, node)) {
			return true
		}
	}
	return false
}

// hasMatchingPromiseTypeArgument reports whether the type at node is a
// union of promises and of the types they resolve to (Promise<T> | T), each
// of the other constituents equivalent to a constituent of an awaited type
// and each of those equivalent to one of the others.
func hasMatchingPromiseTypeArgument(c *tsapi.Checker, node *tsapi.Node) bool {
	constituents := tu.UnionConstituents(c.GetApparentType(c.GetTypeAtLocation(node)))
	var promiseTypes, others, awaitedConstituents []*tsapi.Type
	for _, t := range constituents {
		if tu.IsThenableType(c, node, t) {
			promiseTypes = append(promiseTypes, t)
		}
	}
	if len(promiseTypes) == 0 {
		return false
	}
	for _, t := range constituents {
		if !slices.Contains(promiseTypes, t) {
			others = append(others, t)
		}
	}
	for _, promiseType := range promiseTypes {
		awaited := c.GetAwaitedType(promiseType)
		if awaited == nil {
			return false
		}
		awaitedConstituents = append(awaitedConstituents, tu.UnionConstituents(awaited)...)
	}
	equivalent := func(left, right *tsapi.Type) bool {
		return c.IsTypeAssignableTo(left, right) && c.IsTypeAssignableTo(right, left)
	}
	matchesSome := func(t *tsapi.Type, candidates []*tsapi.Type) bool {
		return slices.ContainsFunc(candidates, func(candidate *tsapi.Type) bool { return equivalent(t, candidate) })
	}
	for _, t := range others {
		if !matchesSome(t, awaitedConstituents) {
			return false
		}
	}
	for _, t := range awaitedConstituents {
		if !matchesSome(t, others) {
			return false
		}
	}
	return true
}

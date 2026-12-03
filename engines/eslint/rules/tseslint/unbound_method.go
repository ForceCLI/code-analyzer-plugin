package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("unbound-method", unboundMethod) }

// nativelyBoundMembers are upstream's nativelyBoundMembers: the functions
// among the own properties (not starting with `_`) of SUPPORTED_GLOBALS
// in the Node.js that runs the rule. This is the list of Node.js 25.2.1,
// which runs sf code-analyzer 5.16.0 here.
var nativelyBoundMembers = map[string]bool{}

func init() {
	for _, name := range []string{
		"Number.isFinite", "Number.isInteger", "Number.isNaN", "Number.isSafeInteger", "Number.parseFloat", "Number.parseInt",
		"Object.assign", "Object.getOwnPropertyDescriptor", "Object.getOwnPropertyDescriptors", "Object.getOwnPropertyNames",
		"Object.getOwnPropertySymbols", "Object.hasOwn", "Object.is", "Object.preventExtensions", "Object.seal", "Object.create",
		"Object.defineProperties", "Object.defineProperty", "Object.freeze", "Object.getPrototypeOf", "Object.setPrototypeOf",
		"Object.isExtensible", "Object.isFrozen", "Object.isSealed", "Object.keys", "Object.entries", "Object.fromEntries",
		"Object.values", "Object.groupBy",
		"String.fromCharCode", "String.fromCodePoint", "String.raw",
		"RegExp.escape",
		"Symbol.for", "Symbol.keyFor",
		"Array.isArray", "Array.from", "Array.fromAsync", "Array.of",
		"Proxy.revocable",
		"Date.now", "Date.parse", "Date.UTC",
		"Atomics.load", "Atomics.store", "Atomics.add", "Atomics.sub", "Atomics.and", "Atomics.or", "Atomics.xor",
		"Atomics.exchange", "Atomics.compareExchange", "Atomics.isLockFree", "Atomics.wait", "Atomics.waitAsync",
		"Atomics.notify", "Atomics.pause",
		"Reflect.defineProperty", "Reflect.deleteProperty", "Reflect.apply", "Reflect.construct", "Reflect.get",
		"Reflect.getOwnPropertyDescriptor", "Reflect.getPrototypeOf", "Reflect.has", "Reflect.isExtensible", "Reflect.ownKeys",
		"Reflect.preventExtensions", "Reflect.set", "Reflect.setPrototypeOf",
		"console.log", "console.info", "console.debug", "console.warn", "console.error", "console.dir", "console.time",
		"console.timeEnd", "console.timeLog", "console.trace", "console.assert", "console.clear", "console.count",
		"console.countReset", "console.group", "console.groupEnd", "console.table", "console.dirxml", "console.groupCollapsed",
		"console.Console", "console.profile", "console.profileEnd", "console.timeStamp", "console.context", "console.createTask",
		"Math.abs", "Math.acos", "Math.acosh", "Math.asin", "Math.asinh", "Math.atan", "Math.atanh", "Math.atan2", "Math.ceil",
		"Math.cbrt", "Math.expm1", "Math.clz32", "Math.cos", "Math.cosh", "Math.exp", "Math.floor", "Math.fround", "Math.hypot",
		"Math.imul", "Math.log", "Math.log1p", "Math.log2", "Math.log10", "Math.max", "Math.min", "Math.pow", "Math.random",
		"Math.round", "Math.sign", "Math.sin", "Math.sinh", "Math.sqrt", "Math.tan", "Math.tanh", "Math.trunc", "Math.f16round",
		"JSON.parse", "JSON.stringify", "JSON.rawJSON", "JSON.isRawJSON",
		"Intl.getCanonicalLocales", "Intl.supportedValuesOf", "Intl.DateTimeFormat", "Intl.NumberFormat", "Intl.Collator",
		"Intl.PluralRules", "Intl.RelativeTimeFormat", "Intl.ListFormat", "Intl.Locale", "Intl.DisplayNames", "Intl.Segmenter",
		"Intl.DurationFormat",
	} {
		nativelyBoundMembers[name] = true
	}
}

// nativelyBoundInstanceMethods are methods of built-in class instances
// that the ECMAScript specification binds to their instance but that the
// lib files declare as plain methods (Intl.Collator.prototype.compare).
var nativelyBoundInstanceMethods = map[string]bool{"Collator.compare": true}

var unboundMethodSupportedGlobalTypes = []string{
	"NumberConstructor", "ObjectConstructor", "StringConstructor", "SymbolConstructor", "ArrayConstructor", "Array",
	"ProxyConstructor", "Console", "DateConstructor", "Atomics", "Math", "JSON",
}

type unboundMethodOptions struct {
	IgnoreStatic bool `json:"ignoreStatic"`
}

// unboundMethod ports unbound-method.
func unboundMethod(ctx *linter.RuleContext) linter.Listeners {
	var options unboundMethodOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	currentSourceFile := services.File

	checkIfMethodAndReport := func(node ast.Node, symbol *tsapi.Symbol) bool {
		if symbol == nil {
			return false
		}
		dangerous, firstParamIsThis := unboundCheckIfMethod(symbol, options.IgnoreStatic)
		if !dangerous {
			return false
		}
		messageID := "unbound"
		if firstParamIsThis == 0 {
			messageID = "unboundWithoutThisAnnotation"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID})
		return true
	}
	checkUnionConstituentsAndReport := func(reportNode ast.Node, propertyName string, t *tsapi.Type) bool {
		checker := services.Checker()
		for _, unionPart := range tu.UnionConstituents(t) {
			for _, intersectionPart := range tu.IntersectionConstituents(unionPart) {
				if checkIfMethodAndReport(reportNode, checker.GetPropertyOfType(intersectionPart, propertyName)) {
					return true
				}
			}
		}
		return false
	}
	getAccessedPropertyNames := func(node *ast.MemberExpression) []string {
		if !node.Computed {
			if id, ok := node.Property.(*ast.Identifier); ok {
				return []string{id.Name}
			}
			return nil
		}
		var names []string
		for _, part := range tu.UnionConstituents(services.GetTypeAtLocation(node.Property)) {
			if part.Flags()&(tsapi.TypeFlagsStringLiteral|tsapi.TypeFlagsNumberLiteral) != 0 {
				names = append(names, jsvalue.ToString(tu.LiteralValue(part)))
			}
		}
		return names
	}
	isNativelyBound := func(object, property ast.Node) bool {
		objectID, ok1 := object.(*ast.Identifier)
		propertyID, ok2 := property.(*ast.Identifier)
		if ok1 && ok2 {
			objectSymbol := services.GetSymbolAtLocation(object)
			notImported := objectSymbol != nil && objectSymbol.ValueDeclaration != nil && currentSourceFile != nil && currentSourceFile.AsNode() != sourceFileOfNode(objectSymbol.ValueDeclaration)
			if notImported && nativelyBoundMembers[objectID.Name+"."+propertyID.Name] {
				return true
			}
		}
		// A method of a built-in class instance that the specification binds
		// to the instance (collator.compare).
		if propertyID, ok := property.(*ast.Identifier); ok {
			if symbol := services.GetTypeAtLocation(object).Symbol(); symbol != nil && tu.IsSymbolFromDefaultLibrary(services.Program, symbol) && nativelyBoundInstanceMethods[symbol.Name+"."+propertyID.Name] {
				return true
			}
		}
		checker := services.Checker()
		return tu.IsBuiltinSymbolLike(services.Program, checker, services.GetTypeAtLocation(object), unboundMethodSupportedGlobalTypes...) &&
			tu.IsSymbolFromDefaultLibrary(services.Program, services.GetTypeAtLocation(property).Symbol())
	}

	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			if isSafeUse(node) || isNativelyBound(node.Object, node.Property) {
				return
			}
			propertyNames := getAccessedPropertyNames(node)
			if len(propertyNames) == 0 {
				return
			}
			objectType := services.GetTypeAtLocation(node.Object)
			for _, propertyName := range propertyNames {
				if checkUnionConstituentsAndReport(node, propertyName, objectType) {
					break
				}
			}
		},
		"ObjectPattern": func(n ast.Node) {
			node := n.(*ast.ObjectPattern)
			if isNodeInsideTypeDeclaration(node) {
				return
			}
			var initNode ast.Node
			_, parentIsAssignmentPattern := node.Parent.(*ast.AssignmentPattern)
			switch p := node.Parent.(type) {
			case *ast.VariableDeclarator:
				initNode = p.Init
			case *ast.AssignmentPattern:
				initNode = p.Right
			case *ast.AssignmentExpression:
				initNode = p.Right
			}
			for _, pr := range node.Properties {
				property, ok := pr.(*ast.Property)
				if !ok {
					continue
				}
				key, ok := property.Key.(*ast.Identifier)
				if !ok {
					continue
				}
				if initNode != nil {
					if !isNativelyBound(initNode, key) {
						if checkIfMethodAndReport(key, services.Checker().GetPropertyOfType(services.GetTypeAtLocation(initNode), key.Name)) {
							continue
						}
					} else if !parentIsAssignmentPattern {
						continue
					}
				}
				checkUnionConstituentsAndReport(key, key.Name, services.GetTypeAtLocation(node))
			}
		},
	}
}

// sourceFileOfNode returns the source file node that contains n.
func sourceFileOfNode(n *tsapi.Node) *tsapi.Node {
	for n != nil && n.Kind != tsapi.KindSourceFile {
		n = n.Parent
	}
	return n
}

func isNodeInsideTypeDeclaration(node ast.Node) bool {
	for parent := node.GetParent(); parent != nil; parent = parent.GetParent() {
		switch p := parent.(type) {
		case *ast.ClassDeclaration:
			if p.Declare {
				return true
			}
		case *ast.VariableDeclaration:
			if p.Declare {
				return true
			}
		case *ast.TSAbstractMethodDefinition, *ast.TSDeclareFunction, *ast.TSFunctionType, *ast.TSInterfaceDeclaration, *ast.TSTypeAliasDeclaration:
			return true
		}
	}
	return false
}

// unboundCheckIfMethod is checkIfMethod. firstParamIsThis is -1 where
// upstream leaves it undefined, 0 for false and 1 for true.
func unboundCheckIfMethod(symbol *tsapi.Symbol, ignoreStatic bool) (dangerous bool, firstParamIsThis int) {
	valueDeclaration := symbol.ValueDeclaration
	if valueDeclaration == nil {
		return false, -1
	}
	switch valueDeclaration.Kind {
	case tsapi.KindPropertyAssignment, tsapi.KindPropertyDeclaration:
		initializer := valueDeclaration.Initializer()
		if initializer == nil || initializer.Kind != tsapi.KindFunctionExpression {
			return false, -1
		}
		return unboundCheckMethod(initializer, ignoreStatic)
	case tsapi.KindMethodDeclaration, tsapi.KindMethodSignature:
		return unboundCheckMethod(valueDeclaration, ignoreStatic)
	}
	return false, -1
}

func unboundCheckMethod(valueDeclaration *tsapi.Node, ignoreStatic bool) (bool, int) {
	params := valueDeclaration.Parameters()
	isThis := false
	thisArgIsVoid := false
	if len(params) > 0 {
		first := params[0]
		if name := first.Name(); name != nil && name.Kind == tsapi.KindIdentifier && name.Text() == "this" {
			isThis = true
			thisArgIsVoid = first.Type() != nil && first.Type().Kind == tsapi.KindVoidKeyword
		}
	}
	isStatic := false
	if modifiers := valueDeclaration.Modifiers(); modifiers != nil {
		for _, m := range modifiers.Nodes {
			if m.Kind == tsapi.KindStaticKeyword {
				isStatic = true
			}
		}
	}
	firstParamIsThis := 0
	if isThis {
		firstParamIsThis = 1
	}
	return !thisArgIsVoid && !(ignoreStatic && isStatic), firstParamIsThis
}

func isSafeUse(node ast.Node) bool {
	switch parent := node.GetParent().(type) {
	case *ast.IfStatement, *ast.ForStatement, *ast.MemberExpression, *ast.SwitchStatement, *ast.UpdateExpression, *ast.WhileStatement:
		return true
	case *ast.CallExpression:
		return parent.Callee == node
	case *ast.ConditionalExpression:
		return parent.Test == node
	case *ast.TaggedTemplateExpression:
		return parent.Tag == node
	case *ast.UnaryExpression:
		switch parent.Operator {
		case "!", "delete", "typeof", "void":
			return true
		}
		return false
	case *ast.BinaryExpression:
		switch parent.Operator {
		case "!=", "!==", "==", "===", "instanceof":
			return true
		}
		return false
	case *ast.AssignmentExpression:
		if parent.Operator != "=" {
			return false
		}
		if node == parent.Left {
			return true
		}
		member, ok := node.(*ast.MemberExpression)
		if !ok {
			return false
		}
		_, objectIsSuper := member.Object.(*ast.Super)
		left, ok := parent.Left.(*ast.MemberExpression)
		if !ok || !objectIsSuper {
			return false
		}
		_, leftIsThis := left.Object.(*ast.ThisExpression)
		return leftIsThis
	case *ast.ChainExpression, *ast.TSNonNullExpression, *ast.TSAsExpression, *ast.TSTypeAssertion:
		return isSafeUse(parent)
	case *ast.LogicalExpression:
		if parent.Operator == "&&" && parent.Left == node {
			return true
		}
		return isSafeUse(parent)
	}
	return false
}

package tseslint

import (
	"errors"
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-deprecated", noDeprecated) }

type noDeprecatedOptions struct {
	Allow any `json:"allow"`
}

// noDeprecated ports no-deprecated. A deprecation reason is a *string:
// nil where upstream's is undefined.
func noDeprecated(ctx *linter.RuleContext) linter.Listeners {
	var options noDeprecatedOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	if mode, _ := ctx.ParserOptions["jsDocParsingMode"].(string); mode == "none" || mode == "type-info" {
		panic(errors.New("Cannot be used with jsDocParsingMode: '" + mode + "'."))
	}
	allow := tu.ParseSpecifiers(options.Allow)
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	jsdoc := tu.NewJSDocTags(checker)

	deprecationOf := func(tags []tu.JSDocTagInfo, ok bool) *string {
		if !ok {
			return nil
		}
		for _, tag := range tags {
			if tag.Name == "deprecated" {
				text := tag.Text
				return &text
			}
		}
		return nil
	}
	symbolDeprecation := func(symbol *tsapi.Symbol) *string {
		if symbol == nil {
			return nil
		}
		return deprecationOf(jsdoc.OfSymbol(symbol))
	}
	signatureDeprecation := func(signature *tsapi.Signature) *string {
		if signature == nil {
			return nil
		}
		return deprecationOf(jsdoc.OfSignature(signature))
	}
	isAlias := func(symbol *tsapi.Symbol) bool {
		return symbol != nil && symbol.Flags&tsapi.SymbolFlagsAlias != 0
	}
	searchForDeprecationInAliasesChain := func(symbol *tsapi.Symbol, checkDeprecationsOfAliasedSymbol bool) *string {
		if !isAlias(symbol) {
			if checkDeprecationsOfAliasedSymbol {
				return symbolDeprecation(symbol)
			}
			return nil
		}
		targetSymbol := checker.GetAliasedSymbol(symbol)
		// A circular alias (export { x } from './self') never reaches a
		// symbol that is not an alias.
		visited := map[*tsapi.Symbol]bool{}
		for isAlias(symbol) && !visited[symbol] {
			visited[symbol] = true
			if reason := symbolDeprecation(symbol); reason != nil {
				return reason
			}
			if symbol.Declarations == nil {
				break
			}
			immediate := checker.GetImmediateAliasedSymbol(symbol)
			if immediate == nil {
				break
			}
			symbol = immediate
			if checkDeprecationsOfAliasedSymbol && symbol == targetSymbol {
				return symbolDeprecation(symbol)
			}
		}
		return nil
	}
	firstOf := func(reasons ...func() *string) *string {
		for _, r := range reasons {
			if reason := r(); reason != nil {
				return reason
			}
		}
		return nil
	}

	// getPropertyDeprecation is the deprecation of the property of the
	// first constituent of a union type whose property is deprecated, and
	// that constituent.
	getPropertyDeprecation := func(t *tsapi.Type, propertyName string) (*string, *tsapi.Type) {
		for _, constituent := range tu.UnionConstituents(t) {
			if reason := symbolDeprecation(checker.GetPropertyOfType(constituent, propertyName)); reason != nil {
				return reason, constituent
			}
		}
		return nil, nil
	}

	getCallLikeDeprecation := func(node ast.Node) *string {
		signature := checker.GetResolvedSignature(services.ESTreeNodeToTSNode(node.GetParent()))
		if signature == nil {
			panic(errors.New("Non-null Assertion Failed: Expected call like node to have signature"))
		}
		symbol := services.GetSymbolAtLocation(node)
		aliasedSymbol := symbol
		if isAlias(symbol) {
			aliasedSymbol = checker.GetAliasedSymbol(symbol)
		}
		var kind tsapi.Kind
		if aliasedSymbol != nil && len(aliasedSymbol.Declarations) > 0 {
			kind = aliasedSymbol.Declarations[0].Kind
		}
		if kind != tsapi.KindMethodDeclaration && kind != tsapi.KindFunctionDeclaration && kind != tsapi.KindMethodSignature {
			return firstOf(
				func() *string { return searchForDeprecationInAliasesChain(symbol, true) },
				func() *string { return signatureDeprecation(signature) },
				func() *string { return symbolDeprecation(aliasedSymbol) },
			)
		}
		// The deprecation of a function or method is that of the
		// overload the call resolves to, not of all its declarations.
		return firstOf(
			func() *string { return searchForDeprecationInAliasesChain(symbol, false) },
			func() *string { return signatureDeprecation(signature) },
		)
	}
	getDeprecationReason := func(node ast.Node) *string {
		if callee := deprecatedCallLikeNode(node); callee != nil {
			return getCallLikeDeprecation(callee)
		}
		_, isSuper := node.(*ast.Super)
		parent := node.GetParent()
		if attribute, ok := parent.(*ast.JSXAttribute); ok && !isSuper {
			opening := attribute.GetParent().(*ast.JSXOpeningElement)
			contextualType := services.GetContextualType(opening.Name)
			if contextualType == nil {
				panic(errors.New("Non-null Assertion Failed: Expected JSX opening element name to have contextualType"))
			}
			reason, _ := getPropertyDeprecation(contextualType, deprecatedNodeName(node))
			return reason
		}
		if _, ok := parent.(*ast.Property); ok && !isSuper {
			property := checker.GetPropertyOfType(services.GetTypeAtLocation(parent.GetParent()), deprecatedNodeName(node))
			propertySymbol := services.GetSymbolAtLocation(node)
			var valueSymbol *tsapi.Symbol
			if propertySymbol != nil && propertySymbol.ValueDeclaration != nil {
				valueSymbol = checker.GetShorthandAssignmentValueSymbol(propertySymbol.ValueDeclaration)
			}
			return firstOf(
				func() *string { return searchForDeprecationInAliasesChain(propertySymbol, true) },
				func() *string { return symbolDeprecation(property) },
				func() *string { return symbolDeprecation(propertySymbol) },
				func() *string { return searchForDeprecationInAliasesChain(valueSymbol, true) },
			)
		}
		return searchForDeprecationInAliasesChain(services.GetSymbolAtLocation(node), true)
	}
	report := func(node ast.Node, name string, reason string) {
		if reason != "" {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "deprecatedWithReason", Data: map[string]any{"name": name, "reason": reason}})
		} else {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "deprecated", Data: map[string]any{"name": name}})
		}
	}
	checkIdentifier := func(node ast.Node) {
		if isDeprecatedDeclaration(node) || isInsideImport(node) {
			return
		}
		reason := getDeprecationReason(node)
		if reason == nil {
			return
		}
		t := services.GetTypeAtLocation(node)
		if tu.TypeMatchesSomeSpecifier(services.Program, services.Checker(), t, allow) || tu.ValueMatchesSomeSpecifier(services.Program, services.Checker(), node, allow, t) {
			return
		}
		name := deprecatedNodeName(node)
		switch node.(type) {
		case *ast.Super:
			name = "super"
		case *ast.PrivateIdentifier:
			name = "#" + name
		}
		report(node, name, *reason)
	}
	checkMemberExpression := func(n ast.Node) {
		node := n.(*ast.MemberExpression)
		if !node.Computed {
			return
		}
		propertyType := services.GetTypeAtLocation(node.Property)
		if !tu.IsLiteral(propertyType) {
			return
		}
		objectType := services.GetTypeAtLocation(node.Object)
		var propertyName string
		switch v := tu.LiteralValue(propertyType).(type) {
		case string:
			propertyName = v
		case float64:
			propertyName = jsvalue.ToString(v)
		default:
			// String() of TypeScript 5.9's PseudoBigInt object.
			propertyName = "[object Object]"
		}
		reason, constituent := getPropertyDeprecation(objectType, propertyName)
		if reason == nil {
			return
		}
		if tu.TypeMatchesSomeSpecifier(services.Program, services.Checker(), constituent, allow) {
			return
		}
		report(node.Property, propertyName, *reason)
	}
	// getObjectLiteralPropertyName is the name a key of an object literal
	// refers to, or false when it is not known statically ({ [s]: 1 }).
	getObjectLiteralPropertyName := func(node *ast.Property) (string, bool) {
		if !node.Computed {
			switch key := node.Key.(type) {
			case *ast.Identifier:
				return key.Name, true
			case *ast.Literal:
				if key.Bigint != "" {
					return key.Bigint, true
				}
				return jsvalue.ToString(key.Value), true
			}
			return "", false
		}
		keyType := services.GetTypeAtLocation(node.Key)
		if keyType.Flags()&(tsapi.TypeFlagsStringLiteral|tsapi.TypeFlagsNumberLiteral) == 0 {
			return "", false
		}
		return jsvalue.ToString(tu.LiteralValue(keyType)), true
	}
	// A key of an object literal refers to a property of the literal's
	// contextual type rather than declaring a property of its own:
	// const options: Options = { oldName: 1 };
	checkObjectLiteralProperty := func(n ast.Node) {
		node := n.(*ast.Property)
		object, ok := node.GetParent().(*ast.ObjectExpression)
		if !ok {
			return
		}
		propertyName, ok := getObjectLiteralPropertyName(node)
		if !ok {
			return
		}
		contextualType := services.GetContextualType(object)
		if contextualType == nil {
			return
		}
		reason, constituent := getPropertyDeprecation(contextualType, propertyName)
		if reason == nil || tu.TypeMatchesSomeSpecifier(services.Program, services.Checker(), constituent, allow) {
			return
		}
		report(node.Key, propertyName, *reason)
	}
	return linter.Listeners{
		"Identifier": func(n ast.Node) {
			node := n.(*ast.Identifier)
			switch parent := node.Parent.(type) {
			case *ast.ExportNamedDeclaration, *ast.ExportAllDeclaration:
				return
			case *ast.MemberExpression:
				if parent.Computed && parent.Property == ast.Node(node) {
					return
				}
			case *ast.ExportSpecifier:
				if parent.Exported != ast.Node(node) {
					return
				}
				if symbolDeprecation(services.GetSymbolAtLocation(node)) != nil {
					return
				}
			}
			checkIdentifier(node)
		},
		"JSXIdentifier": func(n ast.Node) {
			if _, ok := n.GetParent().(*ast.JSXClosingElement); !ok {
				checkIdentifier(n)
			}
		},
		"MemberExpression":  checkMemberExpression,
		"PrivateIdentifier": checkIdentifier,
		"Property":          checkObjectLiteralProperty,
		"Super":             checkIdentifier,
	}
}

// deprecatedNodeName is the name of an Identifier, JSXIdentifier or
// PrivateIdentifier.
func deprecatedNodeName(node ast.Node) string {
	switch n := node.(type) {
	case *ast.Identifier:
		return n.Name
	case *ast.JSXIdentifier:
		return n.Name
	case *ast.PrivateIdentifier:
		return n.Name
	}
	return ""
}

// deprecatedCallLikeNode is no-deprecated's getCallLikeNode: the callee
// (or tag, or JSX element name) that node is, or is the last property of.
func deprecatedCallLikeNode(node ast.Node) ast.Node {
	callee := node
	for {
		member, ok := callee.GetParent().(*ast.MemberExpression)
		if !ok || member.Property != callee {
			break
		}
		callee = member
	}
	switch parent := callee.GetParent().(type) {
	case *ast.NewExpression:
		if parent.Callee == callee {
			return callee
		}
	case *ast.CallExpression:
		if parent.Callee == callee {
			return callee
		}
	case *ast.TaggedTemplateExpression:
		if parent.Tag == callee {
			return callee
		}
	case *ast.JSXOpeningElement:
		if parent.Name == callee {
			return callee
		}
	}
	return nil
}

// isDeprecatedDeclaration is no-deprecated's isDeclaration: whether the
// identifier declares a name.
func isDeprecatedDeclaration(node ast.Node) bool {
	switch parent := node.GetParent().(type) {
	case *ast.ArrayPattern:
		return slices.Contains(parent.Elements, node)
	case *ast.ClassExpression:
		return parent.ID == node
	case *ast.ClassDeclaration:
		return parent.ID == node
	case *ast.VariableDeclarator:
		return parent.ID == node
	case *ast.TSEnumMember:
		return parent.ID == node
	case *ast.MethodDefinition:
		return parent.Key == node
	case *ast.PropertyDefinition:
		return parent.Key == node
	case *ast.AccessorProperty:
		return parent.Key == node
	case *ast.Property:
		if parent.Value == node {
			_, ok := parent.GetParent().(*ast.ObjectPattern)
			return ok
		}
		_, ok := parent.GetParent().(*ast.ObjectExpression)
		return ok
	case *ast.AssignmentPattern:
		return parent.Left == node
	case *ast.ArrowFunctionExpression, *ast.FunctionDeclaration, *ast.FunctionExpression, *ast.TSDeclareFunction,
		*ast.TSEmptyBodyFunctionExpression, *ast.TSEnumDeclaration, *ast.TSInterfaceDeclaration, *ast.TSMethodSignature,
		*ast.TSModuleDeclaration, *ast.TSParameterProperty, *ast.TSPropertySignature, *ast.TSTypeAliasDeclaration,
		*ast.TSTypeParameter:
		return true
	case *ast.TSImportEqualsDeclaration:
		return parent.ID == node
	}
	return false
}

func isInsideImport(node ast.Node) bool {
	for current := node; current != nil; current = current.GetParent() {
		switch current.(type) {
		case *ast.ImportDeclaration:
			return true
		case *ast.ArrowFunctionExpression, *ast.ExportAllDeclaration, *ast.ExportNamedDeclaration, *ast.BlockStatement,
			*ast.ClassDeclaration, *ast.TSInterfaceDeclaration, *ast.FunctionDeclaration, *ast.FunctionExpression,
			*ast.Program, *ast.TSUnionType, *ast.VariableDeclarator:
			return false
		}
	}
	return false
}

package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-misused-spread", noMisusedSpread) }

// noMisusedSpread ports no-misused-spread.
func noMisusedSpread(ctx *linter.RuleContext) linter.Listeners {
	allow := tu.ParseSpecifiers(ctx.ObjectOption(0)["allow"])
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	program := services.Program

	isString := func(t *tsapi.Type) bool {
		return isTypeRecurser(t, func(t *tsapi.Type) bool { return tu.IsTypeFlagSet(t, tsapi.TypeFlagsStringLike) })
	}
	isMap := func(t *tsapi.Type) bool {
		return isTypeRecurser(t, func(t *tsapi.Type) bool {
			return tu.IsBuiltinSymbolLike(program, services.Checker(), t, "Map", "ReadonlyMap", "WeakMap")
		})
	}

	checkArrayOrCallSpread := func(n ast.Node) {
		node := n.(*ast.SpreadElement)
		t := tu.GetConstrainedTypeAtLocation(services, node.Argument)
		if !tu.TypeMatchesSomeSpecifier(program, services.Checker(), t, allow) && isString(t) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noStringSpread"})
		}
	}

	// A WeakMap cannot be iterated, so Object.fromEntries does not accept it.
	isIterableMap := func(t *tsapi.Type) bool {
		return isTypeRecurser(t, func(t *tsapi.Type) bool {
			return tu.IsBuiltinSymbolLike(program, services.Checker(), t, "Map", "ReadonlyMap")
		})
	}

	getMapSpreadSuggestions := func(node, argument ast.Node, t *tsapi.Type) []linter.SuggestionDescriptor {
		for _, part := range tu.UnionConstituents(t) {
			if !isIterableMap(part) {
				return nil
			}
		}
		wrap := func(codes ...string) string { return "Object.fromEntries(" + codes[0] + ")" }
		if parent, ok := node.GetParent().(*ast.ObjectExpression); ok && len(parent.Properties) == 1 {
			return []linter.SuggestionDescriptor{{
				MessageID: "replaceMapSpreadInObject",
				Fix:       tsutil.GetWrappingFixer(sc, tsutil.WrappingFixer{Node: parent, InnerNodes: []ast.Node{argument}, Wrap: wrap}),
			}}
		}
		return []linter.SuggestionDescriptor{{
			MessageID: "replaceMapSpreadInObject",
			Fix:       tsutil.GetWrappingFixer(sc, tsutil.WrappingFixer{Node: argument, Wrap: wrap}),
		}}
	}

	getPromiseSpreadSuggestions := func(argument ast.Node) []linter.SuggestionDescriptor {
		isHighPrecedence := tsutil.IsHigherPrecedenceThanAwait(services.ESTreeNodeToTSNode(argument))
		return []linter.SuggestionDescriptor{{
			MessageID: "addAwait",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if isHighPrecedence {
					return linter.Fixes(f.InsertTextBefore(argument, "await "))
				}
				return linter.Fixes(f.InsertTextBefore(argument, "await ("), f.InsertTextAfter(argument, ")"))
			},
		}}
	}

	checkObjectSpread := func(n ast.Node) {
		var argument ast.Node
		switch node := n.(type) {
		case *ast.SpreadElement:
			argument = node.Argument
		case *ast.JSXSpreadAttribute:
			argument = node.Argument
		}
		checker := services.Checker()
		t := tu.GetConstrainedTypeAtLocation(services, argument)
		if tu.TypeMatchesSomeSpecifier(program, services.Checker(), t, allow) {
			return
		}
		report := func(messageID string, suggest []linter.SuggestionDescriptor) {
			ctx.Report(linter.ReportDescriptor{Node: n, MessageID: messageID, Suggest: suggest})
		}
		switch {
		case isTypeRecurser(t, func(t *tsapi.Type) bool { return tu.IsPromiseLike(program, checker, t) }):
			report("noPromiseSpreadInObject", getPromiseSpreadSuggestions(argument))
		case isTypeRecurser(t, func(t *tsapi.Type) bool {
			return len(checker.GetCallSignatures(t)) > 0 && len(checker.GetPropertiesOfType(t)) == 0
		}):
			report("noFunctionSpreadInObject", nil)
		case isMap(t):
			report("noMapSpreadInObject", getMapSpreadSuggestions(n, argument, t))
		case isTypeRecurser(t, func(t *tsapi.Type) bool { return checker.IsArrayType(t) || tsapi.IsTupleType(t) }):
			report("noArraySpreadInObject", nil)
		case isSomeConstituentIterable(checker, t) && !isString(t):
			report("noIterableSpreadInObject", nil)
		case isClassInstance(checker, t):
			report("noClassInstanceSpreadInObject", nil)
		case isClassDeclaration(t):
			report("noClassDeclarationSpreadInObject", nil)
		}
	}

	return linter.Listeners{
		"ArrayExpression > SpreadElement":  checkArrayOrCallSpread,
		"CallExpression > SpreadElement":   checkArrayOrCallSpread,
		"JSXSpreadAttribute":               checkObjectSpread,
		"ObjectExpression > SpreadElement": checkObjectSpread,
	}
}

// isSomeConstituentIterable is no-misused-spread's isIterable: whether a
// constituent of the type has a Symbol.iterator property.
func isSomeConstituentIterable(checker *tsapi.Checker, t *tsapi.Type) bool {
	for _, part := range tu.TypeConstituents(t) {
		if tu.GetWellKnownSymbolPropertyOfType(part, "iterator", checker) != nil {
			return true
		}
	}
	return false
}

func isClassInstance(checker *tsapi.Checker, t *tsapi.Type) bool {
	return isTypeRecurser(t, func(t *tsapi.Type) bool {
		// A type with a construct signature is a class, not an instance.
		if len(checker.GetConstructSignatures(t)) > 0 {
			return false
		}
		symbol := t.Symbol()
		if symbol == nil {
			return false
		}
		for _, declaration := range symbol.Declarations {
			if len(checker.GetConstructSignatures(checker.GetTypeOfSymbolAtLocation(symbol, declaration))) > 0 {
				return true
			}
		}
		return false
	})
}

func isClassDeclaration(t *tsapi.Type) bool {
	return isTypeRecurser(t, func(t *tsapi.Type) bool {
		if tu.IsObjectType(t) && tu.IsObjectFlagSet(t, tsapi.ObjectFlagsInstantiationExpressionType) {
			return true
		}
		symbol := t.Symbol()
		if symbol == nil || symbol.ValueDeclaration == nil {
			return false
		}
		kind := symbol.ValueDeclaration.Kind
		return kind == tsapi.KindClassDeclaration || kind == tsapi.KindClassExpression
	})
}

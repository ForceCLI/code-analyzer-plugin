package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-floating-promises", noFloatingPromises) }

type noFloatingPromisesOptions struct {
	AllowForKnownSafeCalls    []any `json:"allowForKnownSafeCalls"`
	AllowForKnownSafePromises []any `json:"allowForKnownSafePromises"`
	CheckThenables            bool  `json:"checkThenables"`
	IgnoreIIFE                bool  `json:"ignoreIIFE"`
	IgnoreVoid                bool  `json:"ignoreVoid"`
}

type unhandledResult struct {
	isUnhandled        bool
	nonFunctionHandler bool
	promiseArray       bool
}

// promiseHandlerCall is the result of parseThenCall, parseCatchCall and
// parseFinallyCall.
type promiseHandlerCall struct {
	object      ast.Node
	onFulfilled ast.Node
	onRejected  ast.Node
	onFinally   ast.Node
}

// parsePromiseMethodCall ports parseThenCall, parseCatchCall and
// parseFinallyCall: a call of the method that has the name method.
func parsePromiseMethodCall(node *ast.CallExpression, sc *linter.SourceCode, method string) *promiseHandlerCall {
	callee, ok := node.Callee.(*ast.MemberExpression)
	if !ok {
		return nil
	}
	if name, ok := tsutil.GetStaticMemberAccessValue(callee, sc); !ok || name != method {
		return nil
	}
	call := &promiseHandlerCall{object: callee.Object}
	args := node.Arguments
	if len(args) == 0 || args[0].Type() == "SpreadElement" {
		return call
	}
	switch method {
	case "then":
		call.onFulfilled = args[0]
		if len(args) >= 2 && args[1].Type() != "SpreadElement" {
			call.onRejected = args[1]
		}
	case "catch":
		call.onRejected = args[0]
	case "finally":
		call.onFinally = args[0]
	}
	return call
}

// noFloatingPromises ports no-floating-promises.
func noFloatingPromises(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	sc := ctx.SourceCode
	var options noFloatingPromisesOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	safeCalls := tu.ParseSpecifiers(options.AllowForKnownSafeCalls)
	safePromises := tu.ParseSpecifiers(options.AllowForKnownSafePromises)

	isPromiseLike := func(node *tsapi.Node, t *tsapi.Type) bool {
		if t == nil {
			t = checker.GetTypeAtLocation(node)
		}
		// Anything allowlisted has the highest priority.
		if tu.TypeMatchesSomeSpecifier(services.Program, services.Checker(), t, safePromises) {
			return false
		}
		parts := tu.UnionConstituents(checker.GetApparentType(t))
		for _, part := range parts {
			if tu.IsBuiltinSymbolLike(services.Program, checker, part, "Promise") {
				return true
			}
		}
		if !options.CheckThenables {
			return false
		}
		// Thenables whose rejection can be caught with a second
		// parameter.
		for _, part := range parts {
			then := checker.GetPropertyOfType(part, "then")
			if then == nil {
				continue
			}
			thenType := checker.GetTypeOfSymbolAtLocation(then, node)
			for _, sub := range tu.UnionConstituents(thenType) {
				for _, signature := range checker.GetCallSignatures(sub) {
					params := signature.Parameters()
					if len(params) >= 2 && isFunctionParam(checker, params[0], node) && isFunctionParam(checker, params[1], node) {
						return true
					}
				}
			}
		}
		return false
	}

	isPromiseArray := func(node *tsapi.Node) bool {
		t := checker.GetTypeAtLocation(node)
		if t == nil {
			return false
		}
		for _, part := range tu.UnionConstituents(t) {
			ty := checker.GetApparentType(part)
			if checker.IsArrayType(ty) {
				if args := checker.GetTypeArguments(ty); len(args) > 0 && isPromiseLike(node, args[0]) {
					return true
				}
			}
			if tsapi.IsTupleType(ty) {
				for _, element := range checker.GetTypeArguments(ty) {
					if isPromiseLike(node, element) {
						return true
					}
				}
			}
		}
		return false
	}

	isValidRejectionHandler := func(handler ast.Node) bool {
		return len(checker.GetCallSignatures(checker.GetTypeAtLocation(services.ESTreeNodeToTSNode(handler)))) > 0
	}

	var isUnhandledPromise func(node ast.Node) unhandledResult
	isUnhandledPromise = func(node ast.Node) unhandledResult {
		switch n := node.(type) {
		case *ast.AssignmentExpression:
			return unhandledResult{}
		case *ast.SequenceExpression:
			// Any child of a comma expression could give an unhandled
			// promise.
			for _, item := range n.Expressions {
				if r := isUnhandledPromise(item); r.isUnhandled {
					return r
				}
			}
			return unhandledResult{}
		case *ast.UnaryExpression:
			if !options.IgnoreVoid && n.Operator == "void" {
				return isUnhandledPromise(n.Argument)
			}
		}
		tsNode := services.ESTreeNodeToTSNode(node)
		if isPromiseArray(tsNode) {
			return unhandledResult{isUnhandled: true, promiseArray: true}
		}
		// TypeScript gives `await (promise as Promise<number> & number)` the
		// type Promise<number> & number.
		if node.Type() == "AwaitExpression" {
			return unhandledResult{}
		}
		if !isPromiseLike(tsNode, nil) {
			return unhandledResult{}
		}
		switch n := node.(type) {
		case *ast.CallExpression:
			// A .catch() or a .then() with a rejection handler handles
			// the promise.
			call := parsePromiseMethodCall(n, sc, "catch")
			if call == nil {
				call = parsePromiseMethodCall(n, sc, "then")
			}
			if call != nil {
				if call.onRejected != nil {
					if isValidRejectionHandler(call.onRejected) {
						return unhandledResult{}
					}
					return unhandledResult{isUnhandled: true, nonFunctionHandler: true}
				}
				return unhandledResult{isUnhandled: true}
			}
			if finally := parsePromiseMethodCall(n, sc, "finally"); finally != nil {
				return isUnhandledPromise(finally.object)
			}
			return unhandledResult{isUnhandled: true}
		case *ast.ConditionalExpression:
			if r := isUnhandledPromise(n.Alternate); r.isUnhandled {
				return r
			}
			return isUnhandledPromise(n.Consequent)
		case *ast.LogicalExpression:
			if r := isUnhandledPromise(n.Left); r.isUnhandled {
				return r
			}
			return isUnhandledPromise(n.Right)
		}
		return unhandledResult{isUnhandled: true}
	}

	isKnownSafePromiseCall := func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpression)
		if !ok {
			return false
		}
		t := services.GetTypeAtLocation(call.Callee)
		if tu.ValueMatchesSomeSpecifier(services.Program, services.Checker(), call.Callee, safeCalls, t) {
			return true
		}
		return tu.TypeMatchesSomeSpecifier(services.Program, services.Checker(), t, safeCalls)
	}

	wrap := func(f *linter.RuleFixer, node, expression ast.Node, keyword string) []linter.Fix {
		if tsutil.IsParenthesized(expression, sc) || tsutil.GetOperatorPrecedenceForNode(expression) > tsutil.PrecedenceUnary {
			return linter.Fixes(f.InsertTextBefore(node, keyword+" "))
		}
		end := expression.GetRange()[1]
		return linter.Fixes(f.InsertTextBefore(node, keyword+" ("), f.InsertTextAfterRange(ast.Range{end, end}, ")"))
	}
	addAwait := func(f *linter.RuleFixer, expression, node ast.Node) []linter.Fix {
		if u, ok := expression.(*ast.UnaryExpression); ok && u.Operator == "void" {
			start := expression.GetRange()[0]
			return linter.Fixes(f.ReplaceTextRange(ast.Range{start, start + 4}, "await"))
		}
		return wrap(f, node, expression, "await")
	}

	checkNode := func(node, expression ast.Node) {
		if isKnownSafePromiseCall(expression) {
			return
		}
		result := isUnhandledPromise(expression)
		if !result.isUnhandled {
			return
		}
		awaitSuggestion := linter.SuggestionDescriptor{
			MessageID: "floatingFixAwait",
			Fix:       func(f *linter.RuleFixer) []linter.Fix { return addAwait(f, expression, node) },
		}
		switch {
		case result.promiseArray:
			messageID := "floatingPromiseArray"
			if options.IgnoreVoid {
				messageID = "floatingPromiseArrayVoid"
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID})
		case options.IgnoreVoid:
			messageID := "floatingVoid"
			if result.nonFunctionHandler {
				messageID = "floatingUselessRejectionHandlerVoid"
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: messageID,
				Suggest: []linter.SuggestionDescriptor{
					{MessageID: "floatingFixVoid", Fix: func(f *linter.RuleFixer) []linter.Fix { return wrap(f, node, expression, "void") }},
					awaitSuggestion,
				},
			})
		default:
			messageID := "floating"
			if result.nonFunctionHandler {
				messageID = "floatingUselessRejectionHandler"
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Suggest: []linter.SuggestionDescriptor{awaitSuggestion}})
		}
	}

	isAsyncIIFE := func(node *ast.ExpressionStatement) bool {
		call, ok := node.Expression.(*ast.CallExpression)
		if !ok {
			return false
		}
		t := call.Callee.Type()
		return t == "ArrowFunctionExpression" || t == "FunctionExpression"
	}

	return linter.Listeners{
		"ArrowFunctionExpression": func(n ast.Node) {
			node := n.(*ast.ArrowFunctionExpression)
			if node.Body.Type() == "UnaryExpression" {
				checkNode(node.Body, node.Body)
			}
		},
		"ExpressionStatement": func(n ast.Node) {
			node := n.(*ast.ExpressionStatement)
			if options.IgnoreIIFE && isAsyncIIFE(node) {
				return
			}
			checkNode(node, astutils.SkipChainExpression(node.Expression))
		},
	}
}

func isFunctionParam(c *tsapi.Checker, param *tsapi.Symbol, node *tsapi.Node) bool {
	t := c.GetApparentType(c.GetTypeOfSymbolAtLocation(param, node))
	for _, part := range tu.UnionConstituents(t) {
		if len(c.GetCallSignatures(part)) != 0 {
			return true
		}
	}
	return false
}

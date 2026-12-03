package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/typeinfo"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("await-thenable", awaitThenable) }

func isAwaitKeyword(t *linter.Token) bool {
	return t.Type == "Identifier" && t.Value == "await"
}

// getForStatementHeadLoc ports getForStatementHeadLoc: from the start of
// the statement to the closing parenthesis of its head.
func getForStatementHeadLoc(sc *linter.SourceCode, node ast.Node, body ast.Node) *linter.ReportLoc {
	closing := sc.GetTokenBefore(body, linter.Filter(func(t *linter.Token) bool { return t.Value == ")" }))
	if closing == nil {
		panic(linter.TypeError("for statement must have a closing parenthesis."))
	}
	end := closing.Loc.End
	return &linter.ReportLoc{Start: node.GetLoc().Start, End: &end}
}

var promiseConstructorArrayMethods = map[string]bool{"all": true, "allSettled": true, "race": true, "any": true}

// isPromiseAggregatorMethod ports isPromiseAggregatorMethod.
func isPromiseAggregatorMethod(ctx *linter.RuleContext, services *typeinfo.Services, node *ast.CallExpression) bool {
	callee, ok := node.Callee.(*ast.MemberExpression)
	if !ok {
		return false
	}
	name, ok := tsutil.GetStaticMemberAccessValue(callee, ctx.SourceCode)
	if !ok || !promiseConstructorArrayMethods[name] {
		return false
	}
	return tu.IsPromiseConstructorLike(services.Program, services.Checker(), tu.GetConstrainedTypeAtLocation(services, callee.Object))
}

type awaitThenableOptions struct {
	AllowMixedPromiseArrays bool `json:"allowMixedPromiseArrays"`
}

// awaitThenable ports await-thenable.
func awaitThenable(ctx *linter.RuleContext) linter.Listeners {
	var options awaitThenableOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	checker := services.Checker()
	awaitKeyword := func(node ast.Node, what string) *linter.Token {
		token := sc.GetFirstToken(node, linter.Filter(isAwaitKeyword))
		if token == nil {
			panic(linter.TypeError("Expected to find a await for the " + what + "."))
		}
		return token
	}
	removeToken := func(node ast.Node, what string) func(*linter.RuleFixer) []linter.Fix {
		return func(f *linter.RuleFixer) []linter.Fix {
			return linter.Fixes(f.RemoveRange(tsutil.GetAwaitTokenRemovalRange(sc, awaitKeyword(node, what))))
		}
	}
	// removeAwait removes the await of an await expression, and wraps its
	// operand in parentheses where the operand would otherwise start a
	// block or declaration (async () => await {}).
	removeAwait := func(node *ast.AwaitExpression) func(*linter.RuleFixer) []linter.Fix {
		return func(f *linter.RuleFixer) []linter.Fix {
			token := awaitKeyword(node, "await expression")
			fixes := linter.Fixes(f.RemoveRange(tsutil.GetAwaitTokenRemovalRange(sc, token)))
			firstOperandToken := sc.GetTokenAfter(token)
			if firstOperandToken == nil {
				panic(linter.TypeError("Expected to find a operand for the await expression."))
			}
			if tsutil.IsStartOfArrowFunctionBodyNeedingParentheses(node, firstOperandToken, sc) || tsutil.IsStartOfExpressionStatementNeedingParentheses(node, firstOperandToken) {
				fixes = append(fixes, f.InsertTextBefore(node.Argument, "("), f.InsertTextAfter(node.Argument, ")"))
			}
			return fixes
		}
	}
	// hasMaybeAwaitableValue reports whether an iterable of a union may
	// hold a value that may be a promise.
	hasMaybeAwaitableValue := func(node ast.Node) bool {
		tsNode := services.ESTreeNodeToTSNode(node)
		for _, part := range tu.UnionConstituents(tu.GetConstrainedTypeAtLocation(services, node)) {
			for _, valueType := range valueTypesOfArrayLike(part, checker) {
				if !isAlwaysNonAwaitableType(valueType, tsNode, checker) {
					return true
				}
			}
		}
		return false
	}
	return linter.Listeners{
		"AwaitExpression": func(n ast.Node) {
			node := n.(*ast.AwaitExpression)
			argumentType := services.GetTypeAtLocation(node.Argument)
			argumentNode := services.ESTreeNodeToTSNode(node.Argument)
			if tu.NeedsToBeAwaited(checker, argumentNode, argumentType) == tu.AwaitableNever {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "await",
					Suggest:   []linter.SuggestionDescriptor{{MessageID: "removeAwait", Fix: removeAwait(node)}},
				})
			}
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if !isPromiseAggregatorMethod(ctx, services, node) || len(node.Arguments) == 0 {
				return
			}
			argument := node.Arguments[0]
			if options.AllowMixedPromiseArrays && hasMaybeAwaitableValue(argument) {
				return
			}
			if array, ok := argument.(*ast.ArrayExpression); ok {
				for _, element := range array.Elements {
					if element == nil {
						continue
					}
					t := tu.GetConstrainedTypeAtLocation(services, element)
					tsNode := services.ESTreeNodeToTSNode(element)
					if isAlwaysNonAwaitableType(t, tsNode, checker) {
						ctx.Report(linter.ReportDescriptor{Node: element, MessageID: "invalidPromiseAggregatorInput"})
					}
				}
				return
			}
			t := tu.GetConstrainedTypeAtLocation(services, argument)
			if isInvalidPromiseAggregatorInput(checker, services.ESTreeNodeToTSNode(argument), t) {
				ctx.Report(linter.ReportDescriptor{Node: argument, MessageID: "invalidPromiseAggregatorInput"})
			}
		},
		"ForOfStatement[await=true]": func(n ast.Node) {
			node := n.(*ast.ForOfStatement)
			t := services.GetTypeAtLocation(node.Right)
			if tu.IsTypeAnyType(t) {
				return
			}
			for _, part := range tu.UnionConstituents(t) {
				if tu.GetWellKnownSymbolPropertyOfType(part, "asyncIterator", checker) != nil {
					return
				}
			}
			ctx.Report(linter.ReportDescriptor{
				Loc:       getForStatementHeadLoc(sc, node, node.Body),
				MessageID: "forAwaitOfNonAsyncIterable",
				// The suggestion breaks sync iterables of promises, since
				// the loop variable is not awaited.
				Suggest: []linter.SuggestionDescriptor{{MessageID: "convertToOrdinaryFor", Fix: removeToken(node, "for await loop")}},
			})
		},
		`VariableDeclaration[kind="await using"]`: func(n ast.Node) {
			node := n.(*ast.VariableDeclaration)
			for _, d := range node.Declarations {
				init := d.(*ast.VariableDeclarator).Init
				if init == nil {
					continue
				}
				t := services.GetTypeAtLocation(init)
				if tu.IsTypeAnyType(t) {
					continue
				}
				disposable := false
				for _, part := range tu.UnionConstituents(t) {
					if tu.GetWellKnownSymbolPropertyOfType(part, "asyncDispose", checker) != nil {
						disposable = true
						break
					}
				}
				if disposable {
					continue
				}
				fixOrSuggest := "none"
				if len(node.Declarations) == 1 {
					fixOrSuggest = "suggest"
				}
				ctx.Report(getFixOrSuggest(linter.ReportDescriptor{Node: init, MessageID: "awaitUsingOfNonAsyncDisposable"}, fixOrSuggest,
					linter.SuggestionDescriptor{MessageID: "removeAwait", Fix: removeToken(node, "await using")}))
			}
		},
	}
}

func isInvalidPromiseAggregatorInput(c *tsapi.Checker, node *tsapi.Node, t *tsapi.Type) bool {
	// Types that are not arrays, tuples or iterables are type errors.
	if !isIterable(t, c) {
		return false
	}
	for _, part := range tu.UnionConstituents(t) {
		for _, argument := range valueTypesOfArrayLike(part, c) {
			if containsNonAwaitableType(argument, node, c) {
				return true
			}
		}
	}
	return false
}

func valueTypesOfArrayLike(t *tsapi.Type, c *tsapi.Checker) []*tsapi.Type {
	if tsapi.IsTupleType(t) {
		return c.GetTypeArguments(t)
	}
	if c.IsArrayLikeType(t) {
		index := c.GetNumberIndexType(t)
		if index == nil {
			panic(linter.TypeError("number index type should exist on an array-like"))
		}
		return []*tsapi.Type{index}
	}
	if tu.IsTypeReference(t) {
		args := c.GetTypeArguments(t)
		if len(args) > 1 {
			args = args[:1]
		}
		return args
	}
	return nil
}

func isAlwaysNonAwaitableType(t *tsapi.Type, node *tsapi.Node, c *tsapi.Checker) bool {
	for _, part := range tu.UnionConstituents(t) {
		if tu.NeedsToBeAwaited(c, node, part) != tu.AwaitableNever {
			return false
		}
	}
	return true
}

func containsNonAwaitableType(t *tsapi.Type, node *tsapi.Node, c *tsapi.Checker) bool {
	for _, part := range tu.UnionConstituents(t) {
		if tu.NeedsToBeAwaited(c, node, part) == tu.AwaitableNever {
			return true
		}
	}
	return false
}

func isIterable(t *tsapi.Type, c *tsapi.Checker) bool {
	for _, part := range tu.UnionConstituents(t) {
		if tu.GetWellKnownSymbolPropertyOfType(part, "iterator", c) == nil {
			return false
		}
	}
	return true
}

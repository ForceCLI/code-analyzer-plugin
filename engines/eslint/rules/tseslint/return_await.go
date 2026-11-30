package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("return-await", returnAwait) }

// The rule's contexts: whether a returned promise must be awaited, must
// not be, or either.
const (
	returnAwaitAwait    = "await"
	returnAwaitDontCare = "don't-care"
	returnAwaitNoAwait  = "no-await"
)

// returnAwaitConfiguration is getConfiguration: what the option requires
// in an error-handling context and in an ordinary one.
func returnAwaitConfiguration(option string) (errorHandlingContext, ordinaryContext string) {
	switch option {
	case "always":
		return returnAwaitAwait, returnAwaitAwait
	case "error-handling-correctness-only":
		return returnAwaitAwait, returnAwaitDontCare
	case "never":
		return returnAwaitNoAwait, returnAwaitNoAwait
	}
	return returnAwaitAwait, returnAwaitNoAwait
}

// returnAwait ports return-await.
func returnAwait(ctx *linter.RuleContext) linter.Listeners {
	option, _ := ctx.Option(0).(string)
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	type scopeInfo struct{ hasAsync bool }
	var scopeInfoStack []scopeInfo

	enterFunction := func(n ast.Node) {
		async, _ := astutils.FunctionFlags(n)
		scopeInfoStack = append(scopeInfoStack, scopeInfo{hasAsync: async})
	}
	exitFunction := func(ast.Node) { scopeInfoStack = scopeInfoStack[:len(scopeInfoStack)-1] }

	// affectsExplicitResourceManagement is whether a `using` or `await
	// using` declaration of the function's scopes comes before node.
	affectsExplicitResourceManagement := func(node ast.Node) bool {
		scope := sc.GetScope(node)
		functionScope := scope.VariableScope
		for scope != nil {
			for _, variable := range scope.Variables {
				// `using` declarations cannot be declared twice in a scope.
				if len(variable.Defs) != 1 || variable.Defs[0].Node == nil {
					continue
				}
				declarator := variable.Defs[0].Node
				if declaration, ok := declarator.GetParent().(*ast.VariableDeclaration); ok &&
					(declaration.Kind == "await using" || declaration.Kind == "using") &&
					declarator.GetRange()[1] < node.GetRange()[0] {
					return true
				}
			}
			if scope == functionScope {
				break
			}
			scope = scope.Upper
		}
		return false
	}

	// affectsExplicitErrorHandling is whether node is in a try block, or
	// in a catch block followed by a finally block, of the function or of
	// an enclosing try statement.
	var affectsExplicitErrorHandling func(node *tsapi.Node) bool
	affectsExplicitErrorHandling = func(node *tsapi.Node) bool {
		child := node
		for ancestor := node.Parent; ancestor != nil && !tu.IsFunctionLike(ancestor); child, ancestor = ancestor, ancestor.Parent {
			if ancestor.Kind != tsapi.KindTryStatement {
				continue
			}
			try := ancestor.AsTryStatement()
			switch child {
			case try.TryBlock:
				return true
			case try.CatchClause:
				if try.FinallyBlock != nil {
					return true
				}
			}
			return affectsExplicitErrorHandling(ancestor)
		}
		return false
	}

	removeAwait := func(f *linter.RuleFixer, node ast.Node) []linter.Fix {
		await, ok := node.(*ast.AwaitExpression)
		if !ok {
			return nil
		}
		awaitToken := sc.GetFirstToken(node, linter.Filter(isAwaitKeyword))
		if awaitToken == nil {
			return nil
		}
		end := awaitToken.Range[1]
		// Remove the white space after `await` too.
		if next := sc.GetTokenAfter(awaitToken, linter.IncludeComments()); next != nil {
			end = next.Range[0]
		}
		removal := f.RemoveRange(ast.Range{awaitToken.Range[0], end})
		firstOperandToken := sc.GetTokenAfter(awaitToken)
		if astutils.IsOpeningBraceToken(firstOperandToken) && tsutil.IsStartOfArrowFunctionBody(node, sc) {
			return linter.Fixes(removal, f.InsertTextBefore(await.Argument, "("), f.InsertTextAfter(await.Argument, ")"))
		}
		return linter.Fixes(removal)
	}

	insertAwait := func(f *linter.RuleFixer, node ast.Node, isHighPrecedence bool) []linter.Fix {
		if isHighPrecedence {
			return linter.Fixes(f.InsertTextBefore(node, "await "))
		}
		return linter.Fixes(f.InsertTextBefore(node, "await ("), f.InsertTextAfter(node, ")"))
	}

	// report reports with a fix, or, where the fix could change the
	// handling of errors, with the fix as a suggestion (getFixOrSuggest).
	report := func(node ast.Node, messageID, suggestionMessageID string, useAutoFix bool, fix func(*linter.RuleFixer) []linter.Fix) {
		d := linter.ReportDescriptor{Node: node, MessageID: messageID}
		if useAutoFix {
			d.Fix = fix
		} else {
			d.Suggest = []linter.SuggestionDescriptor{{MessageID: suggestionMessageID, Fix: fix}}
		}
		ctx.Report(d)
	}

	test := func(node ast.Node, expression *tsapi.Node) {
		checker := services.Checker()
		isAwait := expression.Kind == tsapi.KindAwaitExpression
		child := expression
		if isAwait {
			child = expression.AsAwaitExpression().Expression
		}
		certainty := tu.NeedsToBeAwaited(checker, expression, checker.GetTypeAtLocation(child))
		if certainty != tu.AwaitableAlways {
			// An awaited value that is not a thenable.
			if isAwait && certainty != tu.AwaitableMay {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "nonPromiseAwait",
					Fix:       func(f *linter.RuleFixer) []linter.Fix { return removeAwait(f, node) },
				})
			}
			return
		}
		affectsErrorHandling := affectsExplicitErrorHandling(expression) || affectsExplicitResourceManagement(node)
		errorHandlingContext, ordinaryContext := returnAwaitConfiguration(option)
		shouldAwait := ordinaryContext
		if affectsErrorHandling {
			shouldAwait = errorHandlingContext
		}
		switch shouldAwait {
		case returnAwaitAwait:
			if !isAwait {
				isHighPrecedence := tsutil.IsHigherPrecedenceThanAwait(expression)
				report(node, "requiredPromiseAwait", "requiredPromiseAwaitSuggestion", !affectsErrorHandling, func(f *linter.RuleFixer) []linter.Fix {
					return insertAwait(f, node, isHighPrecedence)
				})
			}
		case returnAwaitNoAwait:
			if isAwait {
				report(node, "disallowedPromiseAwait", "disallowedPromiseAwaitSuggestion", !affectsErrorHandling, func(f *linter.RuleFixer) []linter.Fix {
					return removeAwait(f, node)
				})
			}
		}
	}

	var findPossiblyReturnedNodes func(node ast.Node) []ast.Node
	findPossiblyReturnedNodes = func(node ast.Node) []ast.Node {
		if c, ok := node.(*ast.ConditionalExpression); ok {
			return append(findPossiblyReturnedNodes(c.Alternate), findPossiblyReturnedNodes(c.Consequent)...)
		}
		return []ast.Node{node}
	}

	testReturned := func(argument ast.Node) {
		for _, node := range findPossiblyReturnedNodes(argument) {
			if tsNode := services.ESTreeNodeToTSNode(node); tsNode != nil {
				test(node, tsNode)
			}
		}
	}

	return linter.Listeners{
		"ArrowFunctionExpression":      enterFunction,
		"ArrowFunctionExpression:exit": exitFunction,
		"FunctionDeclaration":          enterFunction,
		"FunctionDeclaration:exit":     exitFunction,
		"FunctionExpression":           enterFunction,
		"FunctionExpression:exit":      exitFunction,
		"ArrowFunctionExpression[async = true]:exit": func(n ast.Node) {
			if body := n.(*ast.ArrowFunctionExpression).Body; body.Type() != "BlockStatement" {
				testReturned(body)
			}
		},
		"ReturnStatement": func(n ast.Node) {
			argument := n.(*ast.ReturnStatement).Argument
			if len(scopeInfoStack) == 0 || !scopeInfoStack[len(scopeInfoStack)-1].hasAsync || argument == nil {
				return
			}
			testReturned(argument)
		},
	}
}

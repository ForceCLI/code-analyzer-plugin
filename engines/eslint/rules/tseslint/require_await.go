package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("require-await", requireAwait) }

type requireAwaitScope struct {
	hasAsync, hasAwait, isAsyncYield, isGen bool
	upper                                   *requireAwaitScope
}

// requireAwait ports require-await.
func requireAwait(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	var scopeInfo *requireAwaitScope

	enterFunction := func(n ast.Node) {
		async, generator := astutils.FunctionFlags(n)
		scopeInfo = &requireAwaitScope{hasAsync: async, isGen: generator, upper: scopeInfo}
	}

	exitFunction := func(n ast.Node) {
		if scopeInfo == nil {
			return
		}
		async, _ := astutils.FunctionFlags(n)
		body := astutils.FunctionBody(n)
		block, isBlock := body.(*ast.BlockStatement)
		isEmpty := isBlock && len(block.Body) == 0
		if async && !scopeInfo.hasAwait && !isEmpty && !(scopeInfo.isGen && scopeInfo.isAsyncYield) {
			reportMissingAwait(ctx, sc, n, scopeInfo.isGen)
		}
		scopeInfo = scopeInfo.upper
	}

	isThenableType := func(node *tsapi.Node) bool {
		if node == nil {
			return false
		}
		return tu.IsThenableType(services.Checker(), node, nil)
	}

	markAsHasAwait := func(ast.Node) {
		if scopeInfo != nil {
			scopeInfo.hasAwait = true
		}
	}

	return linter.Listeners{
		"ArrowFunctionExpression":                   enterFunction,
		"ArrowFunctionExpression:exit":              exitFunction,
		"AwaitExpression":                           markAsHasAwait,
		"ForOfStatement[await = true]":              markAsHasAwait,
		"FunctionDeclaration":                       enterFunction,
		"FunctionDeclaration:exit":                  exitFunction,
		"FunctionExpression":                        enterFunction,
		"FunctionExpression:exit":                   exitFunction,
		`VariableDeclaration[kind = "await using"]`: markAsHasAwait,
		"YieldExpression": func(n ast.Node) {
			node := n.(*ast.YieldExpression)
			if scopeInfo == nil || !scopeInfo.isGen || node.Argument == nil {
				return
			}
			if node.Argument.Type() == "Literal" {
				// A literal needs no look at its definition (`yield* 1`).
				return
			}
			if !node.Delegate {
				if isThenableType(services.ESTreeNodeToTSNode(node.Argument)) {
					scopeInfo.isAsyncYield = true
				}
				return
			}
			checker := services.Checker()
			for _, t := range expandUnionOrIntersectionType(services.GetTypeAtLocation(node.Argument)) {
				if tu.GetWellKnownSymbolPropertyOfType(t, "asyncIterator", checker) != nil {
					scopeInfo.isAsyncYield = true
					break
				}
			}
		},
		// The expression body of an async arrow function; `async () =>
		// await foo` has an await. The selector matches the other children
		// of the function too, such as its parameters, as upstream's does.
		"ArrowFunctionExpression[async = true] > :not(BlockStatement, AwaitExpression)": func(n ast.Node) {
			if isThenableType(services.ESTreeNodeToTSNode(n)) {
				markAsHasAwait(n)
			}
		},
		"ReturnStatement": func(n ast.Node) {
			if scopeInfo == nil || scopeInfo.hasAwait || !scopeInfo.hasAsync {
				return
			}
			tsNode := services.ESTreeNodeToTSNode(n)
			if tsNode == nil {
				return
			}
			if expression := tsNode.Expression(); expression != nil && isThenableType(expression) {
				markAsHasAwait(n)
			}
		},
	}
}

// reportMissingAwait reports an async function without await, with the
// suggestion to remove `async` (and to unwrap a Promise<T> return type,
// or change AsyncGenerator<T> to Generator<T>).
func reportMissingAwait(ctx *linter.RuleContext, sc *linter.SourceCode, node ast.Node, isGen bool) {
	// The range of the function of a method or property may not include
	// the `async` keyword; the parent's does.
	nodeWithAsyncKeyword := node
	switch p := node.GetParent().(type) {
	case *ast.MethodDefinition:
		if p.Value == node {
			nodeWithAsyncKeyword = p
		}
	case *ast.Property:
		if p.Method && p.Value == node {
			nodeWithAsyncKeyword = p
		}
	}
	asyncToken := sc.GetFirstToken(nodeWithAsyncKeyword, linter.Filter(func(t *linter.Token) bool { return t.Value == "async" }))
	asyncRange := ast.Range{asyncToken.Range[0], sc.GetTokenAfter(asyncToken, linter.IncludeComments()).Range[0]}
	// Removing `async` can break a statement that relies on automatic
	// semicolon insertion; then `async` is replaced with a semicolon.
	nextToken := sc.GetTokenAfter(asyncToken)
	addSemicolon := nextToken.Type == "Punctuator" && (nextToken.Value == "[" || nextToken.Value == "(") &&
		(nodeWithAsyncKeyword.Type() == "MethodDefinition" || astutils.IsStartOfExpressionStatement(nodeWithAsyncKeyword)) &&
		tsutil.NeedsPrecedingSemicolon(sc, nodeWithAsyncKeyword)
	type change struct {
		r           ast.Range
		replacement *string
	}
	var changes []change
	if addSemicolon {
		semicolon := ";"
		changes = append(changes, change{asyncRange, &semicolon})
	} else {
		changes = append(changes, change{r: asyncRange})
	}
	if returnType, ok := functionReturnTypeOf(node).(*ast.TSTypeAnnotation); ok {
		if ref, ok := returnType.TypeAnnotation.(*ast.TSTypeReference); ok {
			if isGen {
				if hasTypeName(ref, "AsyncGenerator") {
					generator := "Generator"
					changes = append(changes, change{ref.TypeName.GetRange(), &generator})
				}
			} else if hasTypeName(ref, "Promise") && ref.TypeArguments != nil {
				isPunctuator := func(value string) linter.CursorOption {
					return linter.Filter(func(t *linter.Token) bool { return t.Type == "Punctuator" && t.Value == value })
				}
				openAngle := sc.GetFirstToken(ref, isPunctuator("<"))
				closeAngle := sc.GetLastToken(ref, isPunctuator(">"))
				changes = append(changes,
					change{r: closeAngle.Range},
					change{r: ast.Range{ref.TypeName.GetRange()[0], openAngle.Range[1]}})
			}
		}
	}
	ctx.Report(linter.ReportDescriptor{
		Loc:       linter.LocOf(tsutil.GetFunctionHeadLoc(node, sc)),
		Node:      node,
		MessageID: "missingAwait",
		Data:      map[string]any{"name": tsutil.UpperCaseFirst(getFunctionNameWithKind(node, nil))},
		Suggest: []linter.SuggestionDescriptor{{
			MessageID: "removeAsync",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				fixes := make([]linter.Fix, len(changes))
				for i, c := range changes {
					if c.replacement != nil {
						fixes[i] = f.ReplaceTextRange(c.r, *c.replacement)
					} else {
						fixes[i] = f.RemoveRange(c.r)
					}
				}
				return fixes
			},
		}},
	})
}

func expandUnionOrIntersectionType(t *tsapi.Type) []*tsapi.Type {
	if t.Flags()&(tsapi.TypeFlagsUnion|tsapi.TypeFlagsIntersection) != 0 {
		var out []*tsapi.Type
		for _, part := range t.Types() {
			out = append(out, expandUnionOrIntersectionType(part)...)
		}
		return out
	}
	return []*tsapi.Type{t}
}

func hasTypeName(ref *ast.TSTypeReference, name string) bool {
	id, ok := ref.TypeName.(*ast.Identifier)
	return ok && id.Name == name
}

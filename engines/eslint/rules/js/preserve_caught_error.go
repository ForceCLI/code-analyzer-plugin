package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var builtInErrorTypes = map[string]bool{"Error": true, "EvalError": true, "RangeError": true, "ReferenceError": true, "SyntaxError": true, "TypeError": true, "URIError": true, "AggregateError": true}

// errorCause is the cause property of the options of a thrown error.
type errorCause struct {
	value               ast.Node
	multipleDefinitions bool
	unknown             bool
}

func callParts(node ast.Node) (callee ast.Node, args []ast.Node) {
	switch n := node.(type) {
	case *ast.NewExpression:
		return n.Callee, n.Arguments
	case *ast.CallExpression:
		return n.Callee, n.Arguments
	}
	return nil, nil
}

// getErrorCause returns the cause of the error that a throw statement
// creates, nil when it has none, or an unknown cause when it cannot be
// determined.
func getErrorCause(throwStatement *ast.ThrowStatement) *errorCause {
	callee, args := callParts(throwStatement.Argument)
	optionsIndex := 1
	if astutils.IsSpecificID(callee, "AggregateError") {
		optionsIndex = 2
	}
	for i, a := range args {
		if a.Type() == "SpreadElement" {
			if i <= optionsIndex {
				return &errorCause{unknown: true}
			}
			break
		}
	}
	if optionsIndex >= len(args) {
		return nil
	}
	options, ok := args[optionsIndex].(*ast.ObjectExpression)
	if !ok {
		return &errorCause{unknown: true}
	}
	var causes []*ast.Property
	for _, p := range options.Properties {
		if p.Type() == "SpreadElement" {
			return &errorCause{unknown: true}
		}
		if name, ok := astutils.GetStaticPropertyName(p); ok && name == "cause" {
			causes = append(causes, p.(*ast.Property))
		}
	}
	if len(causes) == 0 {
		return nil
	}
	return &errorCause{value: causes[len(causes)-1].Value, multipleDefinitions: len(causes) > 1}
}

func findParentCatch(node ast.Node) *ast.CatchClause {
	for current := node; current != nil; current = current.GetParent() {
		switch c := current.(type) {
		case *ast.CatchClause:
			return c
		case *ast.FunctionDeclaration, *ast.FunctionExpression, *ast.ArrowFunctionExpression, *ast.StaticBlock:
			// A throw in a function inside the catch clause does not
			// re-throw the caught error.
			return nil
		}
	}
	return nil
}

// preserveCaughtError ports preserve-caught-error.
func preserveCaughtError(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	requireCatchParameter, _ := ctx.ObjectOption(0)["requireCatchParameter"].(bool)
	isThrowingNewError := func(throwStatement *ast.ThrowStatement) bool {
		callee, _ := callParts(throwStatement.Argument)
		id, ok := callee.(*ast.Identifier)
		return ok && builtInErrorTypes[id.Name] && sc.IsGlobalReference(id)
	}
	insertCauseIntoOptions := func(f *linter.RuleFixer, options *ast.ObjectExpression, name string) []linter.Fix {
		if len(options.Properties) == 0 {
			return linter.Fixes(f.InsertTextAfter(sc.GetFirstToken(options), "cause: "+name))
		}
		return linter.Fixes(f.InsertTextAfter(options.Properties[len(options.Properties)-1], ", cause: "+name))
	}
	return linter.Listeners{
		"ThrowStatement": func(n ast.Node) {
			throwStatement := n.(*ast.ThrowStatement)
			parentCatch := findParentCatch(throwStatement)
			if parentCatch == nil || !isThrowingNewError(throwStatement) {
				return
			}
			if parentCatch.Param != nil && parentCatch.Param.Type() != "Identifier" {
				ctx.Report(linter.ReportDescriptor{MessageID: "partiallyLostError", Node: parentCatch})
				return
			}
			caughtError, _ := parentCatch.Param.(*ast.Identifier)
			if caughtError == nil {
				if requireCatchParameter {
					ctx.Report(linter.ReportDescriptor{Node: throwStatement, MessageID: "missingCatchErrorParam"})
				}
				return
			}
			info := getErrorCause(throwStatement)
			if info != nil && info.unknown {
				return
			}
			name := caughtError.Name
			if info == nil {
				ctx.Report(linter.ReportDescriptor{
					MessageID: "missingCause",
					Node:      throwStatement,
					Suggest: []linter.SuggestionDescriptor{{
						MessageID: "includeCause",
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							throwExpression := throwStatement.Argument
							callee, args := callParts(throwExpression)
							arg := func(i int) ast.Node {
								if i < len(args) {
									return args[i]
								}
								return nil
							}
							insertArguments := func(text string) []linter.Fix {
								lastToken := sc.GetLastToken(throwExpression)
								lastCalleeToken := sc.GetLastToken(callee)
								if paren := sc.GetFirstTokenBetween(lastCalleeToken, lastToken, linter.Filter(astutils.IsOpeningParenToken)); paren != nil {
									return linter.Fixes(f.InsertTextAfter(paren, text))
								}
								return linter.Fixes(f.InsertTextAfter(callee, "("+text+")"))
							}
							cause := "{ cause: " + name + " }"
							if astutils.IsSpecificID(callee, "AggregateError") {
								errorsArg, messageArg, optionsArg := arg(0), arg(1), arg(2)
								switch {
								case errorsArg == nil:
									return insertArguments(`[], "", ` + cause)
								case messageArg == nil:
									return linter.Fixes(f.InsertTextAfter(errorsArg, `, "", `+cause))
								case optionsArg == nil:
									return linter.Fixes(f.InsertTextAfter(messageArg, ", "+cause))
								}
								if o, ok := optionsArg.(*ast.ObjectExpression); ok {
									return insertCauseIntoOptions(f, o, name)
								}
								return nil
							}
							messageArg, optionsArg := arg(0), arg(1)
							switch {
							case messageArg == nil:
								return insertArguments(`"", ` + cause)
							case optionsArg == nil:
								return linter.Fixes(f.InsertTextAfter(messageArg, ", "+cause))
							}
							if o, ok := optionsArg.(*ast.ObjectExpression); ok {
								return insertCauseIntoOptions(f, o, name)
							}
							return nil
						},
					}},
				})
				return
			}
			thrownErrorCause := info.value
			if !astutils.IsSpecificID(thrownErrorCause, name) {
				var suggest []linter.SuggestionDescriptor
				if !info.multipleDefinitions {
					suggest = []linter.SuggestionDescriptor{{
						MessageID: "includeCause",
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							// A method, shorthand or accessor cause is
							// replaced as a whole property.
							if p, ok := thrownErrorCause.GetParent().(*ast.Property); ok && (p.Method || p.Shorthand || p.Kind != "init") {
								return linter.Fixes(f.ReplaceText(p, "cause: "+name))
							}
							return linter.Fixes(f.ReplaceText(thrownErrorCause, name))
						},
					}}
				}
				ctx.Report(linter.ReportDescriptor{MessageID: "incorrectCause", Node: thrownErrorCause, Suggest: suggest})
				return
			}
			// The cause must be the catch parameter, not a variable of the
			// same name declared closer to the throw.
			s := sc.GetScope(throwStatement)
			for s != nil && s.Set[name] == nil {
				s = s.Upper
			}
			if s == nil || s.Block != ast.Node(parentCatch) {
				ctx.Report(linter.ReportDescriptor{MessageID: "caughtErrorShadowed", Node: throwStatement})
			}
		},
	}
}

package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// handleCallbackErr ports handle-callback-err.
func handleCallbackErr(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	errorArgument, _ := ctx.Option(0).(string)
	if errorArgument == "" {
		errorArgument = "err"
	}
	matchesConfiguredErrorName := func(name string) bool {
		if strings.HasPrefix(errorArgument, "^") {
			// Upstream compiles the pattern on each check, so an invalid
			// pattern throws only when a function has a parameter.
			ok, _ := optionRegExp(errorArgument, "u").Test(jsregex.TextFromString(name))
			return ok
		}
		return name == errorArgument
	}
	checkForError := func(node ast.Node) {
		var firstParameter *scope.Variable
		for _, variable := range sc.GetScope(node).Variables {
			if len(variable.Defs) > 0 && variable.Defs[0].Type == scope.DefParameter {
				firstParameter = variable
				break
			}
		}
		if firstParameter != nil && matchesConfiguredErrorName(firstParameter.Name) && len(firstParameter.References) == 0 {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "expected"})
		}
	}
	return linter.Listeners{
		"FunctionDeclaration":     checkForError,
		"FunctionExpression":      checkForError,
		"ArrowFunctionExpression": checkForError,
	}
}

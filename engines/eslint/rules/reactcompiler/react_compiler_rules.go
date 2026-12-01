package reactcompiler

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// This file is eslint-plugin-react-hooks 7.1.1's shared/ReactCompiler.ts:
// one ESLint rule per error category, each reporting the compiler's
// errors of its category. Their metadata comes from catalog.json, as for
// the other ported rules.

// Rules maps the names of the compiler's rules ("react-hooks/<name>") to
// their create functions, in the form of the other rule packages' Rules;
// rules/rules.go registers them with the engine.
var Rules = func() map[string]func(*linter.RuleContext) linter.Listeners {
	rules := map[string]func(*linter.RuleContext) linter.Listeners{}
	for _, rule := range LintRules {
		rules["react-hooks/"+rule.Name] = makeRule(rule)
	}
	return rules
}()

func makeSuggestions(suggestions []CompilerSuggestion) []linter.SuggestionDescriptor {
	suggest := []linter.SuggestionDescriptor{}
	for _, suggestion := range suggestions {
		r := ast.Range{suggestion.Range[0], suggestion.Range[1]}
		text := suggestion.Text
		var fix func(fixer *linter.RuleFixer) []linter.Fix
		switch suggestion.Op {
		case CompilerSuggestionInsertBefore:
			fix = func(fixer *linter.RuleFixer) []linter.Fix { return []linter.Fix{fixer.InsertTextBeforeRange(r, text)} }
		case CompilerSuggestionInsertAfter:
			fix = func(fixer *linter.RuleFixer) []linter.Fix { return []linter.Fix{fixer.InsertTextAfterRange(r, text)} }
		case CompilerSuggestionReplace:
			fix = func(fixer *linter.RuleFixer) []linter.Fix { return []linter.Fix{fixer.ReplaceTextRange(r, text)} }
		case CompilerSuggestionRemove:
			fix = func(fixer *linter.RuleFixer) []linter.Fix { return []linter.Fix{fixer.RemoveRange(r)} }
		default:
			panic("Unhandled suggestion operation")
		}
		suggest = append(suggest, linter.SuggestionDescriptor{Desc: suggestion.Description, Fix: fix})
	}
	return suggest
}

func hasFlowSuppression(result *RunCacheEntry, loc *SourceLocation, suppressions []string) bool {
	for _, comment := range result.FlowSuppressions {
		for _, s := range suppressions {
			if comment.Code == s && comment.Line == loc.Start.Line-1 {
				return true
			}
		}
	}
	return false
}

// makeRule returns the create function of a rule: it runs the compiler (or
// takes its cached result) and reports each CompileError event of the
// rule's category that has a location and no Flow suppression on the line
// before.
func makeRule(rule LintRule) func(*linter.RuleContext) linter.Listeners {
	return func(context *linter.RuleContext) linter.Listeners {
		userOpts := context.Option(0)
		result := RunReactCompiler(context.SourceCode, context.Filename, userOpts)
		for _, event := range result.Events {
			compileError, ok := event.(*CompileErrorEvent)
			if !ok {
				continue
			}
			detail := compileError.Detail
			if detail.Category() != rule.Category {
				continue
			}
			loc := detail.PrimaryLocation()
			if loc == nil || loc.IsGenerated() {
				continue
			}
			if hasFlowSuppression(result, loc, []string{"react-rule-hook", "react-rule-unsafe-ref"}) {
				continue
			}
			end := ast.Position{Line: loc.End.Line, Column: loc.End.Column}
			context.Report(linter.ReportDescriptor{
				Message: detail.PrintErrorMessage(result.SourceCode, PrintErrorMessageOptions{ESLint: true}),
				Loc:     &linter.ReportLoc{Start: ast.Position{Line: loc.Start.Line, Column: loc.Start.Column}, End: &end},
				Suggest: makeSuggestions(detail.Suggestions()),
			})
		}
		return linter.Listeners{}
	}
}

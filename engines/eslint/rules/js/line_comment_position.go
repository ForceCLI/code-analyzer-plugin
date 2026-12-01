package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	// lineCommentPositionIgnorePattern is ast-utils' COMMENTS_IGNORE_PATTERN.
	lineCommentPositionIgnorePattern      = jsregex.MustNew(`^\s*(?:eslint|jshint\s+|jslint\s+|istanbul\s+|globals?\s+|exported\s+|jscs)`, "u")
	lineCommentPositionFallThroughPattern = jsregex.MustNew(`^\s*falls?\s?through`, "u")
)

// lineCommentPosition ports line-comment-position.
func lineCommentPosition(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	above := true
	ignorePattern := ""
	applyDefaultIgnorePatterns := true
	switch option := ctx.Option(0).(type) {
	case string:
		above = option == "above"
	case map[string]any:
		position, _ := option["position"].(string)
		above = position == "" || position == "above"
		ignorePattern, _ = option["ignorePattern"].(string)
		if v, ok := option["applyDefaultIgnorePatterns"]; ok {
			applyDefaultIgnorePatterns = v != false && v != nil
		} else {
			applyDefaultIgnorePatterns = option["applyDefaultPatterns"] != false
		}
	}
	var customIgnoreRegExp *jsregex.RegExp
	if ignorePattern != "" {
		customIgnoreRegExp = optionRegExp(ignorePattern, "u")
	}
	return linter.Listeners{
		"Program": func(ast.Node) {
			for _, node := range sc.GetAllComments() {
				if node.Type != "Line" {
					continue
				}
				if applyDefaultIgnorePatterns && (jsTest(lineCommentPositionIgnorePattern, node.Value) || jsTest(lineCommentPositionFallThroughPattern, node.Value)) {
					continue
				}
				if customIgnoreRegExp != nil && jsTest(customIgnoreRegExp, node.Value) {
					continue
				}
				previous := sc.GetTokenBefore(node, linter.IncludeComments())
				isOnSameLine := previous != nil && previous.Loc.End.Line == node.Loc.Start.Line
				if above {
					if isOnSameLine {
						ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "above"})
					}
				} else if !isOnSameLine {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "beside"})
				}
			}
		},
	}
}

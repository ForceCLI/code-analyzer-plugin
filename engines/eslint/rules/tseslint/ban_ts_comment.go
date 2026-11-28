package tseslint

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
	"github.com/rivo/uniseg"
)

func init() { register("ban-ts-comment", banTSComment) }

var (
	tsSingleLinePragmaRegExp     = mustJSRegExp(`^\/\/\/?\s*@ts-(?<directive>check|nocheck)(?<description>.*)$`, "")
	tsCommentDirectiveSingleLine = mustJSRegExp(`^\/*\s*@ts-(?<directive>expect-error|ignore)(?<description>.*)`, "")
	tsCommentDirectiveMultiLine  = mustJSRegExp(`^\s*(?:\/|\*)*\s*@ts-(?<directive>expect-error|ignore)(?<description>.*)`, "")
	asciiPattern                 = regexp.MustCompile(`^[\x20-\x7f]*$`)
	linebreakMatcher             = regexp.MustCompile("\r\n|[\r\n  ]")
	banTSCommentDirectiveOptions = []string{"ts-expect-error", "ts-ignore", "ts-nocheck", "ts-check"}
)

// getStringLength is getStringLength: the length of an ASCII string, or
// the number of grapheme clusters (Intl.Segmenter) of another string.
func getStringLength(value string) int {
	if asciiPattern.MatchString(value) {
		return len(value)
	}
	return uniseg.GraphemeClusterCount(value)
}

// banTSComment ports ban-ts-comment.
func banTSComment(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	descriptionFormats := map[string]*jsregex.RegExp{}
	for _, directive := range banTSCommentDirectiveOptions {
		if option, ok := options[directive].(map[string]any); ok {
			if format, ok := option["descriptionFormat"]; ok && truthy(format) {
				descriptionFormats[directive] = optionJSRegExp(jsvalue.ToString(format), "")
			}
		}
	}
	type directiveMatch struct{ directive, description string }
	exec := func(re *jsregex.RegExp, s string) *directiveMatch {
		m := execJSRegExp(re, s)
		if m == nil {
			return nil
		}
		directive, _ := m.NamedGroup("directive")
		description, _ := m.NamedGroup("description")
		return &directiveMatch{jsregex.UnitsToString(directive), jsregex.UnitsToString(description)}
	}
	findDirective := func(comment *linter.Token) *directiveMatch {
		if comment.Type == "Line" {
			if m := exec(tsSingleLinePragmaRegExp, "//"+comment.Value); m != nil {
				return m
			}
			return exec(tsCommentDirectiveSingleLine, comment.Value)
		}
		lines := linebreakMatcher.Split(comment.Value, -1)
		return exec(tsCommentDirectiveMultiLine, lines[len(lines)-1])
	}
	return linter.Listeners{
		"Program": func(n ast.Node) {
			program := n.(*ast.Program)
			var firstStatement ast.Node
			if len(program.Body) > 0 {
				firstStatement = program.Body[0]
			}
			for _, comment := range ctx.SourceCode.GetAllComments() {
				match := findDirective(comment)
				if match == nil {
					continue
				}
				directive, description := match.directive, match.description
				if directive == "nocheck" && firstStatement != nil && firstStatement.GetLoc().Start.Line <= comment.Loc.Start.Line {
					continue
				}
				fullDirective := "ts-" + directive
				option := options[fullDirective]
				if option == true {
					if directive == "ignore" {
						comment := comment
						ctx.Report(linter.ReportDescriptor{
							Node:      comment,
							MessageID: "tsIgnoreInsteadOfExpectError",
							Suggest: []linter.SuggestionDescriptor{{
								MessageID: "replaceTsIgnoreWithTsExpectError",
								Fix: func(f *linter.RuleFixer) []linter.Fix {
									text := strings.Replace(comment.Value, "@ts-ignore", "@ts-expect-error", 1)
									if comment.Type == "Line" {
										text = "//" + text
									} else {
										text = "/*" + text + "*/"
									}
									return linter.Fixes(f.ReplaceText(comment, text))
								},
							}},
						})
					} else {
						ctx.Report(linter.ReportDescriptor{Node: comment, MessageID: "tsDirectiveComment", Data: map[string]any{"directive": directive}})
					}
				}
				objectOption, isObject := option.(map[string]any)
				if option == "allow-with-description" || (isObject && truthy(objectOption["descriptionFormat"])) {
					minimumDescriptionLength := options["minimumDescriptionLength"]
					format := descriptionFormats[fullDirective]
					if minimumDescriptionLength == nil {
						panic(linter.TypeError("Expected minimumDescriptionLength to be set"))
					}
					if jsvalue.LessThan(float64(getStringLength(jsvalue.Trim(description))), minimumDescriptionLength) {
						ctx.Report(linter.ReportDescriptor{Node: comment, MessageID: "tsDirectiveCommentRequiresDescription", Data: map[string]any{"directive": directive, "minimumDescriptionLength": minimumDescriptionLength}})
					} else if format != nil && !testJSRegExp(format, description) {
						ctx.Report(linter.ReportDescriptor{Node: comment, MessageID: "tsDirectiveCommentDescriptionNotMatchPattern", Data: map[string]any{"directive": directive, "format": format.Source()}})
					}
				}
			}
		},
	}
}

// truthy is JavaScript's ToBoolean for option values.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case float64:
		return x != 0 && x == x
	}
	return true
}

package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	capitalizedDefaultIgnore = jsregex.MustNew(`^\s*(?:eslint|jshint\s+|jslint\s+|istanbul\s+|globals?\s+|exported\s+|jscs)`, "u")
	capitalizedWhitespace    = jsregex.MustNew(`\s`, "gu")
	capitalizedAsterisks     = jsregex.MustNew(`\*`, "gu")
	capitalizedMaybeURL      = jsregex.MustNew(`^\s*[^:/?#\s]+:\/\/[^?#]`, "u")
	capitalizedLetter        = jsregex.MustNew(`\p{L}`, "u")
)

// capitalizedCommentsOptions are the options of one comment type.
type capitalizedCommentsOptions struct {
	ignorePattern             *jsregex.RegExp
	ignoreInlineComments      bool
	ignoreConsecutiveComments bool
}

// capitalizedComments ports capitalized-comments.
func capitalizedComments(ctx *linter.RuleContext) linter.Listeners {
	capitalize, _ := ctx.Option(0).(string)
	if capitalize == "" {
		capitalize = "always"
	}
	raw := ctx.ObjectOption(1)
	normalized := func(which string) capitalizedCommentsOptions {
		o := raw
		if sub, ok := raw[which].(map[string]any); ok {
			o = sub
		}
		var result capitalizedCommentsOptions
		if p, _ := o["ignorePattern"].(string); p != "" {
			result.ignorePattern = optionRegExp(`^\s*(?:`+p+`)`, "u")
		}
		result.ignoreInlineComments, _ = o["ignoreInlineComments"].(bool)
		result.ignoreConsecutiveComments, _ = o["ignoreConsecutiveComments"].(bool)
		return result
	}
	options := map[string]capitalizedCommentsOptions{"Line": normalized("line"), "Block": normalized("block")}
	sc := ctx.SourceCode

	isInlineComment := func(comment *linter.Token) bool {
		previous := sc.GetTokenBefore(comment, linter.IncludeComments())
		next := sc.GetTokenAfter(comment, linter.IncludeComments())
		return previous != nil && next != nil && comment.Loc.Start.Line == previous.Loc.End.Line && comment.Loc.End.Line == next.Loc.Start.Line
	}
	isConsecutiveComment := func(comment *linter.Token) bool {
		previous := sc.GetTokenBefore(comment, linter.IncludeComments())
		return previous != nil && (previous.Type == "Block" || previous.Type == "Line")
	}
	isCommentValid := func(comment *linter.Token, o capitalizedCommentsOptions) bool {
		if jsTest(capitalizedDefaultIgnore, comment.Value) {
			return true
		}
		withoutAsterisks := jsReplaceAll(capitalizedAsterisks, comment.Value, "")
		if o.ignorePattern != nil && jsTest(o.ignorePattern, withoutAsterisks) {
			return true
		}
		if o.ignoreInlineComments && isInlineComment(comment) {
			return true
		}
		if o.ignoreConsecutiveComments && isConsecutiveComment(comment) {
			return true
		}
		if jsTest(capitalizedMaybeURL, withoutAsterisks) {
			return true
		}
		wordChars := jsReplaceAll(capitalizedWhitespace, withoutAsterisks, "")
		if wordChars == "" {
			return true
		}
		var first string
		for _, r := range wordChars {
			first = string(r)
			break
		}
		if !jsTest(capitalizedLetter, first) {
			return true
		}
		isUppercase := first != strings.ToLower(first)
		isLowercase := first != strings.ToUpper(first)
		if capitalize == "always" && isLowercase {
			return false
		}
		if capitalize == "never" && isUppercase {
			return false
		}
		return true
	}
	processComment := func(comment *linter.Token) {
		if isCommentValid(comment, options[comment.Type]) {
			return
		}
		messageID := "unexpectedUppercaseComment"
		if capitalize == "always" {
			messageID = "unexpectedLowercaseComment"
		}
		ctx.Report(linter.ReportDescriptor{
			Loc:       linter.LocOf(comment.Loc),
			MessageID: messageID,
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				m := jsExec(capitalizedLetter, comment.Value)
				char, _ := m.GroupString(0)
				charIndex := comment.Range[0] + m.Index() + 2
				replacement := strings.ToLower(char)
				if capitalize == "always" {
					replacement = strings.ToUpper(char)
				}
				return linter.Fixes(f.ReplaceTextRange(ast.Range{charIndex, charIndex + m.End() - m.Index()}, replacement))
			},
		})
	}
	return linter.Listeners{
		"Program": func(ast.Node) {
			for _, c := range sc.GetAllComments() {
				if c.Type != "Shebang" {
					processComment(c)
				}
			}
		},
	}
}

package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	selfConfigPattern = jsregex.MustNew(`\bno-warning-comments\b`, "u")
	wordStartPattern  = jsregex.MustNew(`^\w`, "u")
	wordEndPattern    = jsregex.MustNew(`\w$`, "u")
	whitespaceRun     = jsregex.MustNew(`\s+`, "gu")
)

// noWarningComments ports no-warning-comments.
func noWarningComments(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	decoration := ""
	if list, ok := options["decoration"].([]any); ok {
		for _, d := range list {
			s, _ := d.(string)
			decoration += s
		}
	}
	escapedDecoration := escapeRegExp(decoration)
	location := optionString(options, "location", "start")
	var terms []string
	if list, ok := options["terms"].([]any); ok {
		for _, t := range list {
			s, _ := t.(string)
			terms = append(terms, s)
		}
	}
	var patterns []*jsregex.RegExp
	for _, term := range terms {
		prefix := ""
		if location == "start" {
			prefix = `^[\s` + escapedDecoration + `]*`
		} else if jsTest(wordStartPattern, term) {
			prefix = `\b`
		}
		suffix := ""
		if jsTest(wordEndPattern, term) {
			suffix = `\b`
		}
		re := optionRegExp(prefix+escapeRegExp(term)+suffix, "iu")
		patterns = append(patterns, re)
	}
	sc := ctx.SourceCode
	check := func(node *linter.Token) {
		comment := node.Value
		if astutils.IsDirectiveComment(node) && jsTest(selfConfigPattern, comment) {
			return
		}
		for i, re := range patterns {
			if re == nil || !jsTest(re, comment) {
				continue
			}
			display, truncated := "", false
			for _, word := range splitJS(whitespaceRun, jsvalue.Trim(comment)) {
				tmp := word
				if display != "" {
					tmp = display + " " + word
				}
				if jsvalue.UTF16Len(tmp) <= 40 {
					display = tmp
				} else {
					truncated = true
					break
				}
			}
			if truncated {
				display += "..."
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedComment", Data: map[string]any{"matchedTerm": terms[i], "comment": display}})
		}
	}
	return linter.Listeners{
		"Program": func(ast.Node) {
			for _, c := range sc.GetAllComments() {
				if c.Type != "Shebang" {
					check(c)
				}
			}
		},
	}
}

// splitJS splits s at the matches of a global regular expression, as
// String.prototype.split does with a pattern without groups.
func splitJS(re *jsregex.RegExp, s string) []string {
	t := jsregex.TextFromString(s)
	matches, _ := re.MatchAll(t)
	units := t.Units()
	var parts []string
	last := 0
	for _, m := range matches {
		if m.End() == m.Index() {
			continue
		}
		parts = append(parts, jsregex.NewText(units[last:m.Index()]).String())
		last = m.End()
	}
	return append(parts, jsregex.NewText(units[last:]).String())
}

// noInlineComments ports no-inline-comments.
func noInlineComments(ctx *linter.RuleContext) linter.Listeners {
	var ignore *jsregex.RegExp
	if p, _ := ctx.ObjectOption(0)["ignorePattern"].(string); p != "" {
		ignore = optionRegExp(p, "u")
	}
	sc := ctx.SourceCode
	check := func(node *linter.Token) {
		startLine := sc.Lines[node.Loc.Start.Line-1]
		endLine := sc.Lines[node.Loc.End.Line-1]
		preamble := jsvalue.Trim(styleUTF16Slice(startLine, 0, node.Loc.Start.Column))
		postamble := jsvalue.Trim(styleUTF16Slice(endLine, node.Loc.End.Column, -1))
		if preamble == "" && postamble == "" {
			return
		}
		if ignore != nil && jsTest(ignore, node.Value) {
			return
		}
		// A comment alone in a JSX expression container, {/* ... */}, is
		// the way to comment in JSX.
		if (preamble == "" || preamble == "{") && (postamble == "" || postamble == "}") {
			if enclosing := sc.GetNodeByRangeIndex(node.Range[0]); enclosing != nil && enclosing.Type() == "JSXEmptyExpression" {
				return
			}
		}
		if astutils.IsDirectiveComment(node) {
			return
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedInlineComment"})
	}
	return linter.Listeners{
		"Program": func(ast.Node) {
			for _, c := range sc.GetAllComments() {
				if c.Type != "Shebang" {
					check(c)
				}
			}
		},
	}
}

// unicodeBOM ports unicode-bom.
func unicodeBOM(ctx *linter.RuleContext) linter.Listeners {
	requireBOM, _ := ctx.Option(0).(string)
	sc := ctx.SourceCode
	return linter.Listeners{
		"Program": func(node ast.Node) {
			loc := linter.LocAt(ast.Position{Line: 1, Column: 0})
			if !sc.HasBOM && requireBOM == "always" {
				ctx.Report(linter.ReportDescriptor{Node: node, Loc: loc, MessageID: "expected", Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBeforeRange(ast.Range{0, 1}, "\ufeff"))
				}})
			} else if sc.HasBOM && requireBOM == "never" {
				ctx.Report(linter.ReportDescriptor{Node: node, Loc: loc, MessageID: "unexpected", Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{-1, 0}))
				}})
			}
		},
	}
}

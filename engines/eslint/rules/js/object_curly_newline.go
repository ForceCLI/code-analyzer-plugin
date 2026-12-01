package js

import (
	"math"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// objectCurlyNewlineOptions is the normalized option of
// object-curly-newline for a kind of node.
type objectCurlyNewlineOptions struct {
	multiline     bool
	minProperties float64
	consistent    bool
}

// objectCurlyNewlineNormalize normalizes an option of
// object-curly-newline: "always", "never" or an object with multiline,
// minProperties and consistent. No option means consistent.
func objectCurlyNewlineNormalize(value any) objectCurlyNewlineOptions {
	if !arrayBracketNewlineTruthy(value) {
		return objectCurlyNewlineOptions{minProperties: math.Inf(1), consistent: true}
	}
	switch v := value.(type) {
	case string:
		if v == "always" {
			return objectCurlyNewlineOptions{minProperties: 0}
		}
		return objectCurlyNewlineOptions{minProperties: math.Inf(1)}
	case map[string]any:
		o := objectCurlyNewlineOptions{
			multiline:     arrayBracketNewlineTruthy(v["multiline"]),
			minProperties: math.Inf(1),
			consistent:    arrayBracketNewlineTruthy(v["consistent"]),
		}
		if n, ok := v["minProperties"].(float64); ok && arrayBracketNewlineTruthy(n) {
			o.minProperties = n
		}
		return o
	}
	return objectCurlyNewlineOptions{minProperties: math.Inf(1)}
}

// objectCurlyNewline ports object-curly-newline.
func objectCurlyNewline(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	normalized := map[string]objectCurlyNewlineOptions{}
	option := ctx.Option(0)
	nodeSpecific := false
	if m, ok := option.(map[string]any); ok {
		for _, v := range m {
			switch v.(type) {
			case map[string]any, string:
				nodeSpecific = true
			}
		}
		if nodeSpecific {
			normalized["ObjectExpression"] = objectCurlyNewlineNormalize(m["ObjectExpression"])
			normalized["ObjectPattern"] = objectCurlyNewlineNormalize(m["ObjectPattern"])
			normalized["ImportDeclaration"] = objectCurlyNewlineNormalize(m["ImportDeclaration"])
			normalized["ExportNamedDeclaration"] = objectCurlyNewlineNormalize(m["ExportDeclaration"])
		}
	}
	if !nodeSpecific {
		value := objectCurlyNewlineNormalize(option)
		for _, t := range []string{"ObjectExpression", "ObjectPattern", "ImportDeclaration", "ExportNamedDeclaration"} {
			normalized[t] = value
		}
	}

	isBrace := func(value string) func(*linter.Token) bool {
		return func(t *linter.Token) bool { return t.Value == value }
	}

	check := func(n ast.Node) {
		options := normalized[n.Type()]
		var properties []ast.Node
		var typeAnnotation ast.Node
		switch node := n.(type) {
		case *ast.ObjectExpression:
			properties = node.Properties
		case *ast.ObjectPattern:
			properties = node.Properties
			typeAnnotation = node.TypeAnnotation
		case *ast.ImportDeclaration:
			for _, s := range node.Specifiers {
				if _, ok := s.(*ast.ImportSpecifier); ok {
					properties = append(properties, s)
				}
			}
			if len(properties) == 0 {
				return
			}
		case *ast.ExportNamedDeclaration:
			for _, s := range node.Specifiers {
				if _, ok := s.(*ast.ExportSpecifier); ok {
					properties = append(properties, s)
				}
			}
			if len(properties) == 0 {
				return
			}
		}

		openBrace := sc.GetFirstToken(n, linter.Filter(isBrace("{")))
		var closeBrace *linter.Token
		if typeAnnotation != nil {
			closeBrace = sc.GetTokenBefore(typeAnnotation)
		} else {
			closeBrace = sc.GetLastToken(n, linter.Filter(isBrace("}")))
		}
		first := sc.GetTokenAfter(openBrace, linter.IncludeComments())
		last := sc.GetTokenBefore(closeBrace, linter.IncludeComments())

		needsLineBreaks := float64(len(properties)) >= options.minProperties ||
			(options.multiline && len(properties) > 0 && first.Loc.Start.Line != last.Loc.End.Line)

		hasCommentsFirstToken := astutils.IsCommentToken(first)
		hasCommentsLastToken := astutils.IsCommentToken(last)

		// The line breaks are checked between the braces and the tokens
		// next to them, comments aside.
		first = sc.GetTokenAfter(openBrace)
		last = sc.GetTokenBefore(closeBrace)

		if needsLineBreaks {
			if astutils.IsTokenOnSameLine(openBrace, first) {
				ctx.Report(linter.ReportDescriptor{
					MessageID: "expectedLinebreakAfterOpeningBrace",
					Node:      n,
					Loc:       linter.LocOf(openBrace.Loc),
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						if hasCommentsFirstToken {
							return nil
						}
						return linter.Fixes(f.InsertTextAfter(openBrace, "\n"))
					},
				})
			}
			if astutils.IsTokenOnSameLine(last, closeBrace) {
				ctx.Report(linter.ReportDescriptor{
					MessageID: "expectedLinebreakBeforeClosingBrace",
					Node:      n,
					Loc:       linter.LocOf(closeBrace.Loc),
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						if hasCommentsLastToken {
							return nil
						}
						return linter.Fixes(f.InsertTextBefore(closeBrace, "\n"))
					},
				})
			}
			return
		}

		consistent := options.consistent
		breakAfterOpenBrace := !astutils.IsTokenOnSameLine(openBrace, first)
		breakBeforeCloseBrace := !astutils.IsTokenOnSameLine(last, closeBrace)
		if (!consistent && breakAfterOpenBrace) || (consistent && breakAfterOpenBrace && !breakBeforeCloseBrace) {
			ctx.Report(linter.ReportDescriptor{
				MessageID: "unexpectedLinebreakAfterOpeningBrace",
				Node:      n,
				Loc:       linter.LocOf(openBrace.Loc),
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if hasCommentsFirstToken {
						return nil
					}
					return linter.Fixes(f.RemoveRange(ast.Range{openBrace.Range[1], first.Range[0]}))
				},
			})
		}
		if (!consistent && breakBeforeCloseBrace) || (consistent && !breakAfterOpenBrace && breakBeforeCloseBrace) {
			ctx.Report(linter.ReportDescriptor{
				MessageID: "unexpectedLinebreakBeforeClosingBrace",
				Node:      n,
				Loc:       linter.LocOf(closeBrace.Loc),
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if hasCommentsLastToken {
						return nil
					}
					return linter.Fixes(f.RemoveRange(ast.Range{last.Range[1], closeBrace.Range[0]}))
				},
			})
		}
	}

	return linter.Listeners{
		"ObjectExpression":       check,
		"ObjectPattern":          check,
		"ImportDeclaration":      check,
		"ExportNamedDeclaration": check,
	}
}

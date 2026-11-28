package reactlayout

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-curly-spacing"] = jsxCurlySpacing
}

type curlySpacingConfig struct {
	when                string
	allowMultiline      bool
	objectLiteralSpaces string
}

var (
	leadingSpacePerLine  = jsRegexp(`(?m)^\s+`)
	trailingSpacePerLine = jsRegexp(`(?m)\s+$`)
)

// jsxCurlySpacing ports jsx-curly-spacing: spaces inside the braces of
// JSX attribute values, spread attributes and (with the children option)
// expression children.
func jsxCurlySpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	normalize := func(configOrTrue any, defaults curlySpacingConfig, lastPass bool) curlySpacingConfig {
		config, _ := configOrTrue.(map[string]any)
		result := defaults
		if when, ok := config["when"].(string); ok && when != "" {
			result.when = when
		}
		if v, ok := config["allowMultiline"]; ok {
			result.allowMultiline = truthy(v)
		}
		spacing, _ := config["spacing"].(map[string]any)
		if s, ok := spacing["objectLiterals"].(string); ok && s != "" {
			result.objectLiteralSpaces = s
		}
		if lastPass && result.objectLiteralSpaces == "" {
			result.objectLiteralSpaces = result.when
		}
		return result
	}
	original, _ := ctx.Option(0).(map[string]any)
	if s, ok := ctx.Option(0).(string); ok && (s == "always" || s == "never") {
		original = map[string]any{"when": s}
		for k, v := range ctx.ObjectOption(1) {
			original[k] = v
		}
	}
	defaultConfig := normalize(original, curlySpacingConfig{when: "never", allowMultiline: true}, false)
	var attributes any = true
	if v, ok := original["attributes"]; ok {
		attributes = v
	}
	var children any = false
	if v, ok := original["children"]; ok {
		children = v
	}
	var attributesConfig, childrenConfig *curlySpacingConfig
	if truthy(attributes) {
		c := normalize(attributes, defaultConfig, true)
		attributesConfig = &c
	}
	if truthy(children) {
		c := normalize(children, defaultConfig, true)
		childrenConfig = &c
	}

	isMultiline := func(left, right linter.Locatable) bool {
		return left.GetLoc().End.Line != right.GetLoc().Start.Line
	}
	fixByTrimming := func(f *linter.RuleFixer, from, to int, start bool, spacing string) []linter.Fix {
		text := sc.Slice(from, to)
		if start {
			text = leadingSpacePerLine.ReplaceAllString(text, "")
		} else {
			text = trailingSpacePerLine.ReplaceAllString(text, "")
		}
		if spacing == "always" {
			if start {
				text += " "
			} else {
				text = " " + text
			}
		}
		return linter.Fixes(f.ReplaceTextRange(ast.Range{from, to}, text))
	}
	report := func(node ast.Node, token *linter.Token, messageID string, fix func(*linter.RuleFixer) []linter.Fix) {
		ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocAt(token.Loc.Start), MessageID: messageID, Data: map[string]any{"token": token.Value}, Fix: fix})
	}
	noBeginningNewline := func(node ast.Node, token *linter.Token, spacing string) {
		report(node, token, "noNewlineAfter", func(f *linter.RuleFixer) []linter.Fix {
			return fixByTrimming(f, token.Range[1], sc.GetTokenAfter(token).Range[0], true, spacing)
		})
	}
	noEndingNewline := func(node ast.Node, token *linter.Token, spacing string) {
		report(node, token, "noNewlineBefore", func(f *linter.RuleFixer) []linter.Fix {
			return fixByTrimming(f, sc.GetTokenBefore(token).Range[1], token.Range[0], false, spacing)
		})
	}
	noBeginningSpace := func(node ast.Node, token *linter.Token) {
		report(node, token, "noSpaceAfter", func(f *linter.RuleFixer) []linter.Fix {
			next := sc.GetTokenAfter(token)
			end := next.Range[0]
			if comments := sc.GetCommentsAfter(token); len(comments) > 0 && comments[0].Range[0] < end {
				end = comments[0].Range[0]
			}
			return fixByTrimming(f, token.Range[1], end, true, "")
		})
	}
	noEndingSpace := func(node ast.Node, token *linter.Token) {
		report(node, token, "noSpaceBefore", func(f *linter.RuleFixer) []linter.Fix {
			previous := sc.GetTokenBefore(token)
			start := previous.Range[1]
			if comments := sc.GetCommentsBefore(token); len(comments) > 0 && comments[0].Range[1] > start {
				start = comments[0].Range[1]
			}
			return fixByTrimming(f, start, token.Range[0], false, "")
		})
	}
	validate := func(node ast.Node) {
		var config *curlySpacingConfig
		switch node.GetParent().Type() {
		case "JSXAttribute", "JSXOpeningElement":
			config = attributesConfig
		case "JSXElement", "JSXFragment":
			config = childrenConfig
		default:
			return
		}
		if config == nil {
			return
		}
		first := sc.GetFirstToken(node)
		last := sc.GetLastToken(node)
		second := sc.GetTokenAfter(first, linter.IncludeComments())
		penultimate := sc.GetTokenBefore(last, linter.IncludeComments())
		spacing := config.when
		if first.Value == second.Value {
			spacing = config.objectLiteralSpaces
		}
		switch spacing {
		case "always":
			if !sc.IsSpaceBetweenTokens(first, second) {
				report(node, first, "spaceNeededAfter", func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextAfter(first, " "))
				})
			} else if !config.allowMultiline && isMultiline(first, second) {
				noBeginningNewline(node, first, spacing)
			}
			if !sc.IsSpaceBetweenTokens(penultimate, last) {
				report(node, last, "spaceNeededBefore", func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(last, " "))
				})
			} else if !config.allowMultiline && isMultiline(penultimate, last) {
				noEndingNewline(node, last, spacing)
			}
		case "never":
			if isMultiline(first, second) {
				if !config.allowMultiline {
					noBeginningNewline(node, first, spacing)
				}
			} else if sc.IsSpaceBetweenTokens(first, second) {
				noBeginningSpace(node, first)
			}
			if isMultiline(penultimate, last) {
				if !config.allowMultiline {
					noEndingNewline(node, last, spacing)
				}
			} else if sc.IsSpaceBetweenTokens(penultimate, last) {
				noEndingSpace(node, last)
			}
		}
	}
	return linter.Listeners{
		"JSXExpressionContainer": validate,
		"JSXSpreadAttribute":     validate,
	}
}

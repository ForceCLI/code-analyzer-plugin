package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// spacedCommentEscape escapes a marker or exception as a non-capturing group.
func spacedCommentEscape(s string) string {
	return "(?:" + escapeRegExp(s) + ")"
}

// spacedCommentExceptionsPattern returns the pattern of what must follow
// the marker: a space, or a sequence of one of the exceptions followed by
// the end of the comment or a line break.
func spacedCommentExceptionsPattern(exceptions []string) string {
	if len(exceptions) == 0 {
		return `\s`
	}
	pattern := `(?:\s|`
	if len(exceptions) == 1 {
		pattern += spacedCommentEscape(exceptions[0]) + "+"
	} else {
		var alternatives []string
		for _, e := range exceptions {
			alternatives = append(alternatives, spacedCommentEscape(e)+"+")
		}
		pattern += "(?:" + strings.Join(alternatives, "|") + ")"
	}
	// ast-utils' LINEBREAKS, joined into a character class.
	pattern += "(?:$|[\r\n\r\n  ]))"
	return pattern
}

// spacedCommentMarkersPattern joins the escaped markers as alternatives.
func spacedCommentMarkersPattern(markers []string) string {
	var escaped []string
	for _, m := range markers {
		escaped = append(escaped, spacedCommentEscape(m))
	}
	return strings.Join(escaped, "|")
}

// spacedCommentStyle holds the patterns of block or line comments.
type spacedCommentStyle struct {
	beginRegex, endRegex, captureMarker *jsregex.RegExp
	hasExceptions                       bool
	markers                             map[string]bool
}

// spacedCommentStrings returns an array option of strings; ok is false
// when the option is not set, which differs from an empty array.
func spacedCommentStrings(v any) (list []string, ok bool) {
	items, ok := v.([]any)
	if !ok {
		return nil, false
	}
	list = []string{}
	for _, item := range items {
		s, _ := item.(string)
		list = append(list, s)
	}
	return list, true
}

// spacedComment ports spaced-comment.
func spacedComment(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	requireSpace := ctx.Option(0) != "never"
	config := ctx.ObjectOption(1)
	blockConfig, _ := config["block"].(map[string]any)
	balanced := false
	if blockConfig != nil {
		balanced = jsTruthy(blockConfig["balanced"])
	}

	styleRules := map[string]*spacedCommentStyle{}
	for _, styleType := range []string{"block", "line"} {
		typeConfig, _ := config[styleType].(map[string]any)
		markers, ok := spacedCommentStrings(typeConfig["markers"])
		if !ok {
			if markers, ok = spacedCommentStrings(config["markers"]); !ok {
				markers = []string{}
			}
		}
		// `*` is a marker for JSDoc comments.
		hasStar := false
		for _, m := range markers {
			if m == "*" {
				hasStar = true
			}
		}
		if !hasStar {
			markers = append(append([]string{}, markers...), "*")
		}
		exceptions, ok := spacedCommentStrings(typeConfig["exceptions"])
		if !ok {
			if exceptions, ok = spacedCommentStrings(config["exceptions"]); !ok {
				exceptions = []string{}
			}
		}
		style := &spacedCommentStyle{hasExceptions: len(exceptions) > 0, markers: map[string]bool{}}
		if requireSpace {
			pattern := "^"
			if len(markers) == 1 {
				pattern += spacedCommentEscape(markers[0])
			} else {
				pattern += "(?:" + spacedCommentMarkersPattern(markers) + ")"
			}
			pattern += "?" + spacedCommentExceptionsPattern(exceptions)
			style.beginRegex = optionRegExp(pattern, "u")
		} else {
			style.beginRegex = optionRegExp("^("+spacedCommentMarkersPattern(markers)+")?[ \t]+", "u")
		}
		if balanced && requireSpace {
			style.endRegex = optionRegExp(spacedCommentExceptionsPattern(exceptions)+"$", "u")
		} else {
			style.endRegex = optionRegExp("[ \t]+$", "u")
		}
		style.captureMarker = optionRegExp("^("+spacedCommentMarkersPattern(markers)+")", "u")
		for _, m := range markers {
			style.markers[m] = true
		}
		styleRules[styleType] = style
	}

	matchLength := func(m *jsregex.Match) int {
		return m.End() - m.Index()
	}
	group1 := func(m *jsregex.Match) string {
		s, _ := m.GroupString(1)
		return s
	}
	reportBegin := func(node *linter.Token, messageID string, match *jsregex.Match, refChar string) {
		commentIdentifier := "//"
		if node.Type == "Block" {
			commentIdentifier = "/*"
		}
		ctx.Report(linter.ReportDescriptor{
			Node: node,
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				start := node.Range[0]
				end := start + 2
				if requireSpace {
					if match != nil {
						end += matchLength(match)
					}
					return linter.Fixes(f.InsertTextAfterRange(ast.Range{start, end}, " "))
				}
				end += matchLength(match)
				return linter.Fixes(f.ReplaceTextRange(ast.Range{start, end}, commentIdentifier+group1(match)))
			},
			MessageID: messageID,
			Data:      map[string]any{"refChar": refChar},
		})
	}
	reportEnd := func(node *linter.Token, messageID string, match *jsregex.Match) {
		ctx.Report(linter.ReportDescriptor{
			Node: node,
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if requireSpace {
					return linter.Fixes(f.InsertTextAfterRange(ast.Range{node.Range[0], node.Range[1] - 2}, " "))
				}
				end := node.Range[1] - 2
				start := end - matchLength(match)
				return linter.Fixes(f.ReplaceTextRange(ast.Range{start, end}, ""))
			},
			MessageID: messageID,
		})
	}
	checkCommentForSpace := func(node *linter.Token) {
		styleType := strings.ToLower(node.Type)
		rule := styleRules[styleType]
		commentIdentifier := "//"
		if styleType == "block" {
			commentIdentifier = "/*"
		}
		// Empty comments and comments that are only a marker are ignored.
		if node.Value == "" || rule.markers[node.Value] {
			return
		}
		beginMatch := jsExec(rule.beginRegex, node.Value)
		endMatch := jsExec(rule.endRegex, node.Value)
		if requireSpace {
			if beginMatch == nil {
				hasMarker := jsExec(rule.captureMarker, node.Value)
				marker := commentIdentifier
				if hasMarker != nil {
					s, _ := hasMarker.GroupString(0)
					marker = commentIdentifier + s
				}
				if rule.hasExceptions {
					reportBegin(node, "expectedExceptionAfter", hasMarker, marker)
				} else {
					reportBegin(node, "expectedSpaceAfter", hasMarker, marker)
				}
			}
			if balanced && styleType == "block" && endMatch == nil {
				reportEnd(node, "expectedSpaceBefore", nil)
			}
			return
		}
		if beginMatch != nil {
			if group1(beginMatch) == "" {
				reportBegin(node, "unexpectedSpaceAfter", beginMatch, commentIdentifier)
			} else {
				reportBegin(node, "unexpectedSpaceAfterMarker", beginMatch, group1(beginMatch))
			}
		}
		if balanced && styleType == "block" && endMatch != nil {
			reportEnd(node, "unexpectedSpaceBefore", endMatch)
		}
	}

	return linter.Listeners{
		"Program": func(ast.Node) {
			for _, comment := range sc.GetAllComments() {
				if comment.Type != "Shebang" {
					checkCommentForSpace(comment)
				}
			}
		},
	}
}

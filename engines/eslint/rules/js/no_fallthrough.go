package js

import (
	"fmt"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	// directivesPattern is lib/shared/directives.js's pattern of the
	// directive comments.
	directivesPattern         = jsregex.MustNew(`^(eslint(?:-env|-enable|-disable(?:(?:-next)?-line)?)?|exported|globals?)(?:\s|$)`, "u")
	defaultFallthroughComment = jsregex.MustNew(`falls?\s?through`, "iu")
)

func jsRegexTest(re *jsregex.RegExp, s string) bool {
	ok, _ := re.Test(jsregex.TextFromString(s))
	return ok
}

// noFallthrough ports no-fallthrough.
func noFallthrough(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	allowEmptyCase, _ := options["allowEmptyCase"].(bool)
	reportUnused, _ := options["reportUnusedFallthroughComment"].(bool)
	pattern := defaultFallthroughComment
	if commentPattern, _ := options["commentPattern"].(string); commentPattern != "" {
		re, err := jsregex.New(commentPattern, "u")
		if err != nil {
			panic(linter.SyntaxError(fmt.Sprintf("Invalid regular expression: /%s/u: %v", commentPattern, err)))
		}
		pattern = re
	}
	isFallThroughComment := func(comment string) bool {
		return jsRegexTest(pattern, comment) && !jsRegexTest(directivesPattern, jsvalue.Trim(comment))
	}
	lastComment := func(comments []*linter.Token) *linter.Token {
		if len(comments) == 0 {
			return nil
		}
		return comments[len(comments)-1]
	}
	getFallthroughComment := func(caseWhichFallsThrough, subsequentCase *ast.SwitchCase) *linter.Token {
		if len(caseWhichFallsThrough.Consequent) == 1 && caseWhichFallsThrough.Consequent[0].Type() == "BlockStatement" {
			trailingCloseBrace := sc.GetLastToken(caseWhichFallsThrough.Consequent[0])
			if c := lastComment(sc.GetCommentsBefore(trailingCloseBrace)); c != nil && isFallThroughComment(c.Value) {
				return c
			}
		}
		if c := lastComment(sc.GetCommentsBefore(subsequentCase)); c != nil && isFallThroughComment(c.Value) {
			return c
		}
		return nil
	}
	type caseInfo struct {
		node                                 *ast.SwitchCase
		isSwitchExitReachable, isFallthrough bool
	}
	var previousCase *caseInfo
	var codePathSegments []*segmentSet
	current := &segmentSet{}
	return linter.Listeners{
		"onCodePathStart": func() {
			codePathSegments = append(codePathSegments, current)
			current = &segmentSet{}
		},
		"onCodePathEnd": func() {
			current = codePathSegments[len(codePathSegments)-1]
			codePathSegments = codePathSegments[:len(codePathSegments)-1]
		},
		"onUnreachableCodePathSegmentStart": func(s *codepath.CodePathSegment) { current.add(s) },
		"onUnreachableCodePathSegmentEnd":   func(s *codepath.CodePathSegment) { current.delete(s) },
		"onCodePathSegmentStart":            func(s *codepath.CodePathSegment) { current.add(s) },
		"onCodePathSegmentEnd":              func(s *codepath.CodePathSegment) { current.delete(s) },
		// A case that falls through to this one is reported here, since
		// this case's location is the report's location.
		"SwitchCase": func(n ast.Node) {
			node := n.(*ast.SwitchCase)
			if previousCase != nil && previousCase.node.GetParent() == node.GetParent() {
				comment := getFallthroughComment(previousCase.node, node)
				if previousCase.isFallthrough && comment == nil {
					messageID := "default"
					if node.Test != nil {
						messageID = "case"
					}
					ctx.Report(linter.ReportDescriptor{MessageID: messageID, Node: node})
				} else if reportUnused && !previousCase.isSwitchExitReachable && comment != nil {
					ctx.Report(linter.ReportDescriptor{MessageID: "unusedFallthroughComment", Node: comment})
				}
			}
			previousCase = nil
		},
		"SwitchCase:exit": func(n ast.Node) {
			node := n.(*ast.SwitchCase)
			nextToken := sc.GetTokenAfter(node)
			// The exit of the case is reachable when the case's last
			// segment is reachable.
			reachable := current.anyReachable()
			cases := node.GetParent().(*ast.SwitchStatement).Cases
			isFallthrough := reachable &&
				(len(node.Consequent) > 0 || (!allowEmptyCase && nextToken.Loc.Start.Line > node.GetLoc().End.Line+1)) &&
				cases[len(cases)-1] != ast.Node(node)
			previousCase = &caseInfo{node: node, isSwitchExitReachable: reachable, isFallthrough: isFallthrough}
		},
	}
}

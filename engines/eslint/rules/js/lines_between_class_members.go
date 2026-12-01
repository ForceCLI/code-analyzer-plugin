package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// linesBetweenClassMembersConfig is an entry of the enforce option.
type linesBetweenClassMembersConfig struct {
	blankLine, prev, next string
}

// linesBetweenClassMembersMatch tests a class member against a member type
// of the enforce option.
func linesBetweenClassMembersMatch(node ast.Node, memberType string) bool {
	switch memberType {
	case "field":
		return node.Type() == "PropertyDefinition"
	case "method":
		return node.Type() == "MethodDefinition"
	}
	return true
}

// linesBetweenClassMembers ports lines-between-class-members.
func linesBetweenClassMembers(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	var configureList []linesBetweenClassMembersConfig
	switch option := ctx.Option(0).(type) {
	case map[string]any:
		list, _ := option["enforce"].([]any)
		for _, item := range list {
			m, _ := item.(map[string]any)
			configureList = append(configureList, linesBetweenClassMembersConfig{
				blankLine: optionString(m, "blankLine", ""),
				prev:      optionString(m, "prev", "*"),
				next:      optionString(m, "next", "*"),
			})
		}
	case string:
		if option == "" {
			option = "always"
		}
		configureList = []linesBetweenClassMembersConfig{{blankLine: option, prev: "*", next: "*"}}
	default:
		configureList = []linesBetweenClassMembersConfig{{blankLine: "always", prev: "*", next: "*"}}
	}
	exceptAfterSingleLine := optionBool(ctx.ObjectOption(1), "exceptAfterSingleLine", false)

	getBoundaryTokens := func(curNode, nextNode ast.Node) (curLast, nextFirst *linter.Token) {
		lastToken := sc.GetLastToken(curNode)
		prevToken := sc.GetTokenBefore(lastToken)
		// The first token of the next member skips a lone ; between them.
		nextToken := sc.GetFirstToken(nextNode)
		isSemicolonLessStyle := astutils.IsSemicolonToken(lastToken) &&
			!astutils.IsTokenOnSameLine(prevToken, lastToken) &&
			astutils.IsTokenOnSameLine(lastToken, nextToken)
		if isSemicolonLessStyle {
			return prevToken, lastToken
		}
		return lastToken, nextToken
	}
	findLastConsecutiveTokenAfter := func(prevLastToken, nextFirstToken *linter.Token, maxLine int) *linter.Token {
		for {
			after := sc.GetTokenAfter(prevLastToken, linter.IncludeComments())
			if after == nextFirstToken || after.Loc.Start.Line-prevLastToken.Loc.End.Line > maxLine {
				return prevLastToken
			}
			prevLastToken = after
		}
	}
	findFirstConsecutiveTokenBefore := func(nextFirstToken, prevLastToken *linter.Token, maxLine int) *linter.Token {
		for {
			before := sc.GetTokenBefore(nextFirstToken, linter.IncludeComments())
			if before == prevLastToken || nextFirstToken.Loc.Start.Line-before.Loc.End.Line > maxLine {
				return nextFirstToken
			}
			nextFirstToken = before
		}
	}
	getPaddingType := func(prevNode, nextNode ast.Node) string {
		for i := len(configureList) - 1; i >= 0; i-- {
			configure := configureList[i]
			if linesBetweenClassMembersMatch(prevNode, configure.prev) && linesBetweenClassMembersMatch(nextNode, configure.next) {
				return configure.blankLine
			}
		}
		return ""
	}

	return linter.Listeners{
		"ClassBody": func(n ast.Node) {
			body := n.(*ast.ClassBody).Body
			for i := 0; i < len(body)-1; i++ {
				curFirst := sc.GetFirstToken(body[i])
				curLast, nextFirst := getBoundaryTokens(body[i], body[i+1])
				isMulti := !astutils.IsTokenOnSameLine(curFirst, curLast)
				skip := !isMulti && exceptAfterSingleLine
				beforePadding := findLastConsecutiveTokenAfter(curLast, nextFirst, 1)
				afterPadding := findFirstConsecutiveTokenBefore(nextFirst, curLast, 1)
				isPadded := afterPadding.Loc.Start.Line-beforePadding.Loc.End.Line > 1
				hasTokenInPadding := len(sc.GetTokensBetween(beforePadding, afterPadding, linter.IncludeComments())) != 0
				curLineLastToken := findLastConsecutiveTokenAfter(curLast, nextFirst, 0)
				paddingType := getPaddingType(body[i], body[i+1])
				if paddingType == "never" && isPadded {
					ctx.Report(linter.ReportDescriptor{
						Node:      body[i+1],
						MessageID: "never",
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							if hasTokenInPadding {
								return nil
							}
							return linter.Fixes(f.ReplaceTextRange(ast.Range{beforePadding.Range[1], afterPadding.Range[0]}, "\n"))
						},
					})
				} else if paddingType == "always" && !skip && !isPadded {
					ctx.Report(linter.ReportDescriptor{
						Node:      body[i+1],
						MessageID: "always",
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							if hasTokenInPadding {
								return nil
							}
							return linter.Fixes(f.InsertTextAfter(curLineLastToken, "\n"))
						},
					})
				}
			}
		},
	}
}

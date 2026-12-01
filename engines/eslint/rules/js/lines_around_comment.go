package js

import (
	"reflect"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// linesAroundCommentIgnorePattern is ast-utils' COMMENTS_IGNORE_PATTERN.
var linesAroundCommentIgnorePattern = jsregex.MustNew(`^\s*(?:eslint|jshint\s+|jslint\s+|istanbul\s+|globals?\s+|exported\s+|jscs)`, "u")

// linesAroundCommentChildType returns the type of the node in a property
// of a node, or "" when the property is missing or is not a node.
func linesAroundCommentChildType(node ast.Node, name string) string {
	v, _ := node.Prop(name)
	child, ok := v.(ast.Node)
	if !ok || child == nil {
		return ""
	}
	if rv := reflect.ValueOf(child); rv.Kind() == reflect.Pointer && rv.IsNil() {
		return ""
	}
	return child.Type()
}

// linesAroundComment ports lines-around-comment.
func linesAroundComment(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	option := func(name string) bool { return jsTruthy(options[name]) }
	ignorePattern, _ := options["ignorePattern"].(string)
	var customIgnoreRegExp *jsregex.RegExp
	if ignorePattern != "" {
		customIgnoreRegExp = optionRegExp(ignorePattern, "u")
	}
	applyDefaultIgnorePatterns := options["applyDefaultIgnorePatterns"] != false
	beforeBlockComment := true
	if v, ok := options["beforeBlockComment"]; ok {
		beforeBlockComment = jsTruthy(v)
	}

	lines := sc.Lines
	numLines := len(lines) + 1
	comments := sc.GetAllComments()
	commentAndEmptyLines := map[int]bool{}
	for _, token := range comments {
		commentAndEmptyLines[token.Loc.Start.Line] = true
		commentAndEmptyLines[token.Loc.End.Line] = true
	}
	for i, line := range lines {
		if jsvalue.Trim(line) == "" {
			commentAndEmptyLines[i+1] = true
		}
	}

	codeAroundComment := func(token *linter.Token) bool {
		currentToken := token
		for {
			currentToken = sc.GetTokenBefore(currentToken, linter.IncludeComments())
			if currentToken == nil || !astutils.IsCommentToken(currentToken) {
				break
			}
		}
		if currentToken != nil && astutils.IsTokenOnSameLine(currentToken, token) {
			return true
		}
		currentToken = token
		for {
			currentToken = sc.GetTokenAfter(currentToken, linter.IncludeComments())
			if currentToken == nil || !astutils.IsCommentToken(currentToken) {
				break
			}
		}
		return currentToken != nil && astutils.IsTokenOnSameLine(token, currentToken)
	}
	isParentNodeType := func(parent ast.Node, nodeType string) bool {
		return parent.Type() == nodeType ||
			linesAroundCommentChildType(parent, "body") == nodeType ||
			linesAroundCommentChildType(parent, "consequent") == nodeType
	}
	getParentNodeOfToken := func(token *linter.Token) ast.Node {
		node := sc.GetNodeByRangeIndex(token.Range[0])
		// A comment is in a StaticBlock only when it is inside its braces,
		// not between `static` and `{`.
		if node != nil && node.Type() == "StaticBlock" {
			openingBrace := sc.GetFirstToken(node, linter.Skip(1))
			if token.Range[0] >= openingBrace.Range[0] {
				return node
			}
			return nil
		}
		return node
	}
	isCommentAtParentStart := func(token *linter.Token, nodeType string) bool {
		parent := getParentNodeOfToken(token)
		if parent == nil || !isParentNodeType(parent, nodeType) {
			return false
		}
		startLine := parent.GetLoc().Start.Line
		switch p := parent.(type) {
		case *ast.StaticBlock:
			// The opening brace of the static block.
			startLine = sc.GetFirstToken(p, linter.Skip(1)).Loc.Start.Line
		case *ast.SwitchStatement:
			// The opening brace of the switch statement.
			startLine = sc.GetTokenAfter(p.Discriminant, linter.Filter(astutils.IsOpeningBraceToken)).Loc.Start.Line
		}
		return token.Loc.Start.Line-startLine == 1
	}
	isCommentAtParentEnd := func(token *linter.Token, nodeType string) bool {
		parent := getParentNodeOfToken(token)
		return parent != nil && isParentNodeType(parent, nodeType) && parent.GetLoc().End.Line-token.Loc.End.Line == 1
	}
	blockTypes := []string{"ClassBody", "BlockStatement", "StaticBlock", "SwitchCase", "SwitchStatement"}
	atStart := func(token *linter.Token, types ...string) bool {
		for _, t := range types {
			if isCommentAtParentStart(token, t) {
				return true
			}
		}
		return false
	}
	atEnd := func(token *linter.Token, types ...string) bool {
		for _, t := range types {
			if isCommentAtParentEnd(token, t) {
				return true
			}
		}
		return false
	}

	checkForEmptyLine := func(token *linter.Token, after, before bool) {
		if applyDefaultIgnorePatterns && jsTest(linesAroundCommentIgnorePattern, token.Value) {
			return
		}
		if customIgnoreRegExp != nil && jsTest(customIgnoreRegExp, token.Value) {
			return
		}
		prevLineNum := token.Loc.Start.Line - 1
		nextLineNum := token.Loc.End.Line + 1
		commentIsNotAlone := codeAroundComment(token)

		blockStartAllowed := option("allowBlockStart") && atStart(token, blockTypes...) &&
			!(options["allowClassStart"] == false && atStart(token, "ClassBody"))
		blockEndAllowed := option("allowBlockEnd") && atEnd(token, blockTypes...) &&
			!(options["allowClassEnd"] == false && atEnd(token, "ClassBody"))
		classStartAllowed := option("allowClassStart") && atStart(token, "ClassBody")
		classEndAllowed := option("allowClassEnd") && atEnd(token, "ClassBody")
		objectStartAllowed := option("allowObjectStart") && atStart(token, "ObjectExpression", "ObjectPattern")
		objectEndAllowed := option("allowObjectEnd") && atEnd(token, "ObjectExpression", "ObjectPattern")
		arrayStartAllowed := option("allowArrayStart") && atStart(token, "ArrayExpression", "ArrayPattern")
		arrayEndAllowed := option("allowArrayEnd") && atEnd(token, "ArrayExpression", "ArrayPattern")
		exceptionStartAllowed := blockStartAllowed || classStartAllowed || objectStartAllowed || arrayStartAllowed
		exceptionEndAllowed := blockEndAllowed || classEndAllowed || objectEndAllowed || arrayEndAllowed

		// The top and the bottom of the file are ignored.
		if prevLineNum < 1 {
			before = false
		}
		if nextLineNum >= numLines {
			after = false
		}
		// Comments with code on their line are ignored.
		if commentIsNotAlone {
			return
		}
		previousTokenOrComment := sc.GetTokenBefore(token, linter.IncludeComments())
		nextTokenOrComment := sc.GetTokenAfter(token, linter.IncludeComments())

		if !exceptionStartAllowed && before && !commentAndEmptyLines[prevLineNum] &&
			!(previousTokenOrComment != nil && astutils.IsCommentToken(previousTokenOrComment) && astutils.IsTokenOnSameLine(previousTokenOrComment, token)) {
			lineStart := token.Range[0] - token.Loc.Start.Column
			ctx.Report(linter.ReportDescriptor{
				Node:      token,
				MessageID: "before",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBeforeRange(ast.Range{lineStart, lineStart}, "\n"))
				},
			})
		}
		if !exceptionEndAllowed && after && !commentAndEmptyLines[nextLineNum] &&
			!(nextTokenOrComment != nil && astutils.IsCommentToken(nextTokenOrComment) && astutils.IsTokenOnSameLine(token, nextTokenOrComment)) {
			ctx.Report(linter.ReportDescriptor{
				Node:      token,
				MessageID: "after",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextAfter(token, "\n"))
				},
			})
		}
	}

	return linter.Listeners{
		"Program": func(ast.Node) {
			for _, token := range comments {
				switch token.Type {
				case "Line":
					if option("beforeLineComment") || option("afterLineComment") {
						checkForEmptyLine(token, option("afterLineComment"), option("beforeLineComment"))
					}
				case "Block":
					if beforeBlockComment || option("afterBlockComment") {
						checkForEmptyLine(token, option("afterBlockComment"), beforeBlockComment)
					}
				case "Shebang":
					if option("afterHashbangComment") {
						checkForEmptyLine(token, true, false)
					}
				}
			}
		},
	}
}

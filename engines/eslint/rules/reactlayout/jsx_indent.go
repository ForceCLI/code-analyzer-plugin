package reactlayout

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-indent"] = jsxIndent
}

var (
	textLineIndent      = jsRegexp(`\n[\t ]*(\S)`)
	firstTextLineIndent = jsRegexp(`^\n[\t ]*(\S)`)
	spaceIndentPerLine  = jsRegexp(`\n( *)[\t ]*\S`)
	tabIndentPerLine    = jsRegexp(`\n(\t*)[\t ]*\S`)
	spaceIndent         = regexp.MustCompile(`^[ ]+`)
	spaceOrCommaIndent  = regexp.MustCompile(`^[ ,]+`)
	tabIndent           = regexp.MustCompile(`^[\t]+`)
	tabOrCommaIndent    = regexp.MustCompile(`^[\t,]+`)
)

// jsxIndent ports jsx-indent: the indentation of JSX elements, closing
// tags, expression children, text and (with checkAttributes) attribute
// values.
func jsxIndent(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	indentType := "space"
	indentSize := 4
	switch o := ctx.Option(0).(type) {
	case string:
		if o == "tab" {
			indentSize, indentType = 1, "tab"
		}
	case float64:
		indentSize = int(o)
	}
	indentChar := " "
	if indentType != "space" {
		indentChar = "\t"
	}
	options := ctx.ObjectOption(1)
	checkAttributes := truthy(options["checkAttributes"])
	indentLogicalExpressions := truthy(options["indentLogicalExpressions"])

	fixerFor := func(node linter.Locatable, needed int) func(*linter.RuleFixer) []linter.Fix {
		indent := repeat(indentChar, needed)
		if n, ok := node.(ast.Node); ok {
			switch n.Type() {
			case "JSXText", "Literal":
				return func(f *linter.RuleFixer) []linter.Fix {
					fixed := textLineIndent.ReplaceAllString(rawText(n), "\n"+indent+"${1}")
					return linter.Fixes(f.ReplaceText(n, fixed))
				}
			case "ReturnStatement":
				raw := sc.GetText(n)
				if strings.Contains(raw, "\n") {
					return func(f *linter.RuleFixer) []linter.Fix {
						lastLineStart := strings.LastIndex(raw, "\n")
						lastLine := firstTextLineIndent.ReplaceAllString(raw[lastLineStart:], "\n"+indent+"${1}")
						start := n.GetRange()[0] + utf16Len(raw[:lastLineStart])
						return linter.Fixes(f.ReplaceTextRange(ast.Range{start, n.GetRange()[1]}, lastLine))
					}
				}
			}
		}
		return func(f *linter.RuleFixer) []linter.Fix {
			return linter.Fixes(f.ReplaceTextRange(ast.Range{node.GetRange()[0] - node.GetLoc().Start.Column, node.GetRange()[0]}, indent))
		}
	}
	report := func(node linter.Locatable, needed, gotten int) {
		characters := "characters"
		if needed == 1 {
			characters = "character"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "wrongIndent", Data: map[string]any{"needed": needed, "type": indentType, "characters": characters, "gotten": gotten}, Fix: fixerFor(node, needed)})
	}
	getNodeIndent := func(node linter.Locatable, byLastLine, excludeCommas bool) int {
		lines := strings.Split(sc.GetText(node, node.GetLoc().Start.Column), "\n")
		src := lines[0]
		if byLastLine {
			src = lines[len(lines)-1]
		}
		pattern := spaceIndent
		switch {
		case indentType == "space" && excludeCommas:
			pattern = spaceOrCommaIndent
		case indentType != "space" && excludeCommas:
			pattern = tabOrCommaIndent
		case indentType != "space":
			pattern = tabIndent
		}
		return len(pattern.FindString(src))
	}
	parentOf := func(node linter.Locatable) ast.Node {
		if n, ok := node.(ast.Node); ok {
			return n.GetParent()
		}
		return nil
	}
	isRightInLogicalExp := func(node linter.Locatable) bool {
		parent := parentOf(node)
		if parent == nil {
			return false
		}
		logical, ok := parent.GetParent().(*ast.LogicalExpression)
		return ok && logical.Right == parent && !indentLogicalExpressions
	}
	isAlternateInConditionalExp := func(node linter.Locatable) bool {
		parent := parentOf(node)
		if parent == nil {
			return false
		}
		conditional, ok := parent.GetParent().(*ast.ConditionalExpression)
		return ok && conditional.Alternate == parent && sc.GetTokenBefore(node).Value != "("
	}
	isSecondOrSubsequentExpWithinDoExp := func(node ast.Node) bool {
		parent := node.GetParent()
		if parent == nil {
			return false
		}
		expStmt, ok := parent.GetParent().(*ast.ExpressionStatement)
		if !ok {
			return false
		}
		block, ok := expStmt.GetParent().(*ast.BlockStatement)
		if !ok || !reactutil.Is(block.GetParent(), "DoExpression") {
			return false
		}
		return block.Body[0] != ast.Node(expStmt)
	}
	isFirstInLine := func(node linter.Locatable) bool {
		token := reactutil.GetFirstNodeInLine(sc, node)
		endLine := -1
		if token != nil {
			endLine = token.Loc.End.Line
		}
		return node.GetLoc().Start.Line != endLine
	}
	checkNodesIndent := func(node linter.Locatable, indent int) {
		nodeIndent := getNodeIndent(node, false, false)
		isCorrectRightInLogicalExp := isRightInLogicalExp(node) && nodeIndent-indent == indentSize
		isCorrectAlternateInCondExp := isAlternateInConditionalExp(node) && nodeIndent-indent == 0
		if nodeIndent != indent && isFirstInLine(node) && !isCorrectRightInLogicalExp && !isCorrectAlternateInCondExp {
			report(node, indent, nodeIndent)
		}
	}
	checkLiteralNodeIndent := func(node ast.Node, indent int) {
		pattern := spaceIndentPerLine
		if indentType != "space" {
			pattern = tabIndentPerLine
		}
		var indents []int
		for _, m := range pattern.FindAllStringSubmatch(literalString(node), -1) {
			indents = append(indents, len(m[1]))
		}
		if len(indents) == 0 {
			return
		}
		all := true
		for _, i := range indents {
			if i != indent {
				all = false
			}
		}
		if all {
			return
		}
		for _, i := range indents {
			report(node, indent, i)
		}
	}
	handleOpeningElement := func(node ast.Node) {
		token := sc.GetTokenBefore(node)
		if token == nil {
			return
		}
		var prev linter.Locatable = token
		if token.Type == "JSXText" || (token.Type == "Punctuator" && token.Value == ",") {
			n := sc.GetNodeByRangeIndex(token.Range[0])
			if n.Type() == "Literal" || n.Type() == "JSXText" {
				n = n.GetParent()
			}
			prev = n
		} else if token.Type == "Punctuator" && token.Value == ":" {
			beforeColon := sc.GetTokenBefore(token)
			token = beforeColon
			for token != nil && token.Type == "Punctuator" && token.Value != "/" {
				token = sc.GetTokenBefore(token)
			}
			if token == nil {
				// Every token before the : is a punctuator other than /.
				// Upstream reads the type of the missing token before the
				// first token and throws; the port starts from the token
				// before the :, which is in the consequent as the token
				// upstream looks for is.
				token = beforeColon
			}
			n := sc.GetNodeByRangeIndex(token.Range[0])
			for n.GetParent() != nil && n.GetParent().Type() != "ConditionalExpression" {
				n = n.GetParent()
			}
			prev = n
		}
		if container, ok := prev.(*ast.JSXExpressionContainer); ok {
			prev = container.Expression
		}
		parentElementIndent := getNodeIndent(prev, false, false)
		indent := indentSize
		if prev.GetLoc().Start.Line == node.GetLoc().Start.Line || isRightInLogicalExp(node) ||
			isAlternateInConditionalExp(node) || isSecondOrSubsequentExpWithinDoExp(node) {
			indent = 0
		}
		checkNodesIndent(node, parentElementIndent+indent)
	}
	handleClosingElement := func(node ast.Node) {
		parent := node.GetParent()
		if parent == nil {
			return
		}
		opening := reactutil.Child(parent, "openingElement")
		if opening == nil {
			opening = reactutil.Child(parent, "openingFragment")
		}
		checkNodesIndent(node, getNodeIndent(opening, false, false))
	}
	handleLiteral := func(node ast.Node) {
		parent := node.GetParent()
		if parent == nil || (parent.Type() != "JSXElement" && parent.Type() != "JSXFragment") {
			return
		}
		checkLiteralNodeIndent(node, getNodeIndent(parent, false, false)+indentSize)
	}
	return linter.Listeners{
		"JSXOpeningElement":  handleOpeningElement,
		"JSXOpeningFragment": handleOpeningElement,
		"JSXClosingElement":  handleClosingElement,
		"JSXClosingFragment": handleClosingElement,
		"JSXAttribute": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			if !checkAttributes || node.Value == nil || node.Value.Type() != "JSXExpressionContainer" {
				return
			}
			lastToken := sc.GetLastToken(node.Value)
			nameIndent := getNodeIndent(node.Name, false, false)
			firstInLine := reactutil.GetFirstNodeInLine(sc, lastToken)
			indent := nameIndent
			if node.Name.GetLoc().Start.Line == firstInLine.Loc.Start.Line {
				indent = 0
			}
			checkNodesIndent(firstInLine, indent)
		},
		"JSXExpressionContainer": func(n ast.Node) {
			if n.GetParent() == nil {
				return
			}
			checkNodesIndent(n, getNodeIndent(n.GetParent(), false, false)+indentSize)
		},
		"Literal": handleLiteral,
		"JSXText": handleLiteral,
		"ReturnStatement": func(n ast.Node) {
			node := n.(*ast.ReturnStatement)
			if node.GetParent() == nil || !reactutil.IsJSX(node.Argument) {
				return
			}
			fn := node.GetParent()
			for fn != nil && fn.Type() != "FunctionDeclaration" && fn.Type() != "FunctionExpression" {
				fn = fn.GetParent()
			}
			if fn == nil || !reactutil.IsReturningJSX(ctx, node, true, false) {
				return
			}
			openingIndent := getNodeIndent(node, false, false)
			closingIndent := getNodeIndent(node, true, false)
			if openingIndent != closingIndent {
				report(node, openingIndent, closingIndent)
			}
		},
	}
}

// literalString is String(node.value) of a JSXText or Literal.
func literalString(n ast.Node) string {
	switch x := n.(type) {
	case *ast.JSXText:
		return x.Value
	case *ast.Literal:
		if s, ok := x.Value.(string); ok {
			return s
		}
	}
	return ""
}

// utf16Len returns the length of s in UTF-16 code units.
func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

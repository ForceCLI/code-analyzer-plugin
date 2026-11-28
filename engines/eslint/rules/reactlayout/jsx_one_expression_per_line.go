package reactlayout

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-one-expression-per-line"] = jsxOneExpressionPerLine
}

var (
	newlinesBeforeContent = jsRegexp(`^\s*\n`)
	newlinesAfterContent  = jsRegexp(`\n\s*$`)
	edgeSpaces            = regexp.MustCompile(`^ +| +$`)
)

type expressionFixDetails struct {
	node                                                         ast.Node
	source, descriptor                                           string
	leadingSpace, leadingNewLine, trailingNewLine, trailingSpace bool
}

func isTextChild(n ast.Node) bool {
	return n.Type() == "Literal" || n.Type() == "JSXText"
}

func rawText(n ast.Node) string {
	switch x := n.(type) {
	case *ast.JSXText:
		return x.Raw
	case *ast.Literal:
		return x.Raw
	}
	return ""
}

// jsxOneExpressionPerLine ports jsx-one-expression-per-line: each child
// of an element on a line of its own.
func jsxOneExpressionPerLine(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	allow, _ := ctx.ObjectOption(0)["allow"].(string)
	if _, ok := ctx.ObjectOption(0)["allow"]; !ok {
		allow = "none"
	}
	descriptorOf := func(n ast.Node) string {
		if el, ok := n.(*ast.JSXElement); ok {
			return nameString(el.OpeningElement.(*ast.JSXOpeningElement).Name)
		}
		return strings.ReplaceAll(sc.GetText(n), "\n", "")
	}
	handle := func(node ast.Node) {
		children := reactutil.Children(node, "children")
		if len(children) == 0 {
			return
		}
		if allow == "non-jsx" {
			hasJSX := false
			for _, c := range children {
				if c.Type() == "JSXFragment" || c.Type() == "JSXElement" {
					hasJSX = true
				}
			}
			if !hasJSX {
				return
			}
		}
		opening := reactutil.Child(node, "openingElement")
		if opening == nil {
			opening = reactutil.Child(node, "openingFragment")
		}
		closing := reactutil.Child(node, "closingElement")
		if closing == nil {
			closing = reactutil.Child(node, "closingFragment")
		}
		openingStart, openingEnd := opening.GetLoc().Start.Line, opening.GetLoc().End.Line
		closingStart, closingEnd := closing.GetLoc().Start.Line, closing.GetLoc().End.Line
		if len(children) == 1 {
			child := children[0]
			if openingStart == openingEnd && openingEnd == closingStart && closingStart == closingEnd &&
				closingEnd == child.GetLoc().Start.Line && child.GetLoc().Start.Line == child.GetLoc().End.Line {
				if allow == "single-child" || (allow == "literal" && isTextChild(child)) {
					return
				}
			}
		}
		grouped := map[int][]ast.Node{}
		for _, child := range children {
			before, after := 0, 0
			if isTextChild(child) {
				raw := rawText(child)
				if reactutil.IsWhiteSpaces(raw) {
					continue
				}
				if newlinesBeforeContent.MatchString(raw) {
					before = 1
				}
				if newlinesAfterContent.MatchString(raw) {
					after = 1
				}
			}
			startLine := child.GetLoc().Start.Line + before
			endLine := child.GetLoc().End.Line - after
			grouped[startLine] = append(grouped[startLine], child)
			if startLine != endLine {
				grouped[endLine] = append(grouped[endLine], child)
			}
		}
		lines := make([]int, 0, len(grouped))
		for line := range grouped {
			lines = append(lines, line)
		}
		sort.Ints(lines)
		var order []string
		details := map[string]*expressionFixDetails{}
		for _, line := range lines {
			group := grouped[line]
			for i, child := range group {
				var prevChild, nextChild ast.Node
				if i == 0 {
					if line == openingEnd {
						prevChild = opening
					}
				} else {
					prevChild = group[i-1]
				}
				if i == len(group)-1 && line == closingStart {
					nextChild = closing
				}
				if prevChild == nil && nextChild == nil {
					continue
				}
				leadingSpace := prevChild != nil && ((isTextChild(prevChild) && strings.HasSuffix(rawText(prevChild), " ")) ||
					(isTextChild(child) && strings.HasPrefix(rawText(child), " ")) ||
					sc.IsSpaceBetweenTokens(prevChild, child))
				trailingSpace := nextChild != nil && ((isTextChild(nextChild) && strings.HasPrefix(rawText(nextChild), " ")) ||
					(isTextChild(child) && strings.HasSuffix(rawText(child), " ")) ||
					sc.IsSpaceBetweenTokens(child, nextChild))
				key := fmt.Sprintf("%d,%d", child.GetLoc().Start.Line, child.GetLoc().Start.Column)
				d, ok := details[key]
				if !ok {
					d = &expressionFixDetails{node: child, source: sc.GetText(child), descriptor: descriptorOf(child)}
					details[key] = d
					order = append(order, key)
				}
				d.leadingSpace = d.leadingSpace || leadingSpace
				d.leadingNewLine = d.leadingNewLine || prevChild != nil
				d.trailingNewLine = d.trailingNewLine || nextChild != nil
				d.trailingSpace = d.trailingSpace || trailingSpace
			}
		}
		for _, key := range order {
			d := details[key]
			var b strings.Builder
			if d.leadingSpace {
				b.WriteString("\n{' '}")
			}
			if d.leadingNewLine {
				b.WriteString("\n")
			}
			b.WriteString(edgeSpaces.ReplaceAllString(d.source, ""))
			if d.trailingNewLine {
				b.WriteString("\n")
			}
			if d.trailingSpace {
				b.WriteString("{' '}\n")
			}
			replaceText := b.String()
			node := d.node
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "moveToNewLine", Data: map[string]any{"descriptor": d.descriptor}, Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceText(node, replaceText))
			}})
		}
	}
	return linter.Listeners{
		"JSXElement":  handle,
		"JSXFragment": handle,
	}
}

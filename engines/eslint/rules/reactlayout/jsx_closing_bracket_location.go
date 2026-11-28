package reactlayout

import (
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-closing-bracket-location"] = jsxClosingBracketLocation
}

var bracketLocationMessages = map[string]string{
	"after-props":   "placed after the last prop",
	"after-tag":     "placed after the opening tag",
	"props-aligned": "aligned with the last prop",
	"tag-aligned":   "aligned with the opening tag",
	"line-aligned":  "aligned with the line containing the opening tag",
}

// jsxClosingBracketLocation ports jsx-closing-bracket-location: where the
// > or /> of an opening element goes.
func jsxClosingBracketLocation(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	var nonEmpty, selfClosing any = "tag-aligned", "tag-aligned"
	switch config := ctx.Option(0).(type) {
	case string:
		nonEmpty, selfClosing = config, config
	case map[string]any:
		if v, ok := config["location"]; ok {
			nonEmpty, selfClosing = v, v
		}
		if v, ok := config["nonEmpty"]; ok {
			nonEmpty = v
		}
		if v, ok := config["selfClosing"]; ok {
			selfClosing = v
		}
	}
	type lastPropInfo struct{ column, firstLine, lastLine int }
	return linter.Listeners{
		"JSXOpeningElement:exit": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			opening := sc.GetFirstToken(node).Loc.Start
			count := 1
			if node.SelfClosing {
				count = 2
			}
			closing := sc.GetLastTokens(node, linter.Count(count))[0].Loc.Start
			tag := sc.GetFirstToken(node.Name).Loc.Start
			var lastProp *lastPropInfo
			var lastAttribute ast.Node
			if len(node.Attributes) > 0 {
				lastAttribute = node.Attributes[len(node.Attributes)-1]
				lastProp = &lastPropInfo{
					column:    sc.GetFirstToken(lastAttribute).Loc.Start.Column,
					firstLine: sc.GetFirstToken(lastAttribute).Loc.Start.Line,
					lastLine:  sc.GetLastToken(lastAttribute).Loc.End.Line,
				}
			}
			openingLine := sc.Lines[opening.Line-1]
			closingLine := sc.Lines[closing.Line-1]
			openTab, closeTab := strings.HasPrefix(openingLine, "\t"), strings.HasPrefix(closingLine, "\t")
			openingStartColumn := leadingSpace(openingLine)

			var expected any
			switch {
			case lastProp == nil:
				expected = "after-tag"
			case opening.Line == lastProp.lastLine:
				expected = "after-props"
			case node.SelfClosing:
				expected = selfClosing
			default:
				expected = nonEmpty
			}
			location, _ := expected.(string)
			correctColumn := -1
			switch location {
			case "props-aligned":
				correctColumn = lastProp.column
			case "tag-aligned":
				correctColumn = opening.Column
			case "line-aligned":
				correctColumn = openingStartColumn
			}
			correct := true
			switch location {
			case "after-tag":
				correct = tag.Line == closing.Line
			case "after-props":
				correct = lastProp.lastLine == closing.Line
			case "props-aligned", "tag-aligned", "line-aligned":
				correct = correctColumn == closing.Column
			}
			usingSameIndentation := true
			if location == "tag-aligned" {
				usingSameIndentation = openTab == closeTab
			}
			if correct && usingSameIndentation {
				return
			}
			details := ""
			expectedNextLine := false
			if correctColumn >= 0 {
				expectedNextLine = lastProp != nil && lastProp.lastLine == closing.Line
				details = " (expected column " + strconv.Itoa(correctColumn+1)
				if expectedNextLine {
					details += " on the next line)"
				} else {
					details += ")"
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocAt(closing), MessageID: "bracketLocation", Data: map[string]any{"location": bracketLocationMessages[location], "details": details}, Fix: func(f *linter.RuleFixer) []linter.Fix {
				closingTag := ">"
				if node.SelfClosing {
					closingTag = "/>"
				}
				newline := ""
				if expectedNextLine {
					newline = "\n"
				}
				switch location {
				case "after-tag":
					if lastAttribute != nil {
						return linter.Fixes(f.ReplaceTextRange(ast.Range{lastAttribute.GetRange()[1], node.Range[1]}, newline+closingTag))
					}
					separator := " "
					if expectedNextLine {
						separator = "\n"
					}
					return linter.Fixes(f.ReplaceTextRange(ast.Range{node.Name.GetRange()[1], node.Range[1]}, separator+closingTag))
				case "after-props":
					return linter.Fixes(f.ReplaceTextRange(ast.Range{lastAttribute.GetRange()[1], node.Range[1]}, newline+closingTag))
				}
				var indentation string
				switch location {
				case "props-aligned":
					indentation = leadingSpaceText(sc.Lines[lastProp.firstLine-1])
				default:
					indentation = leadingSpaceText(sc.Lines[opening.Line-1])
				}
				indentLength := len([]rune(indentation))
				if indentLength+1 < correctColumn {
					indentation += repeat(" ", correctColumn-indentLength)
				}
				return linter.Fixes(f.ReplaceTextRange(ast.Range{lastAttribute.GetRange()[1], node.Range[1]}, "\n"+indentation+closingTag))
			}})
		},
	}
}

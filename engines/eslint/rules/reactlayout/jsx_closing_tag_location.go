package reactlayout

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-closing-tag-location"] = jsxClosingTagLocation
}

// jsxClosingTagLocation ports jsx-closing-tag-location: the closing tag of
// a multiline element aligned with its opening tag ("tag-aligned") or
// with the start of the opening tag's line ("line-aligned").
func jsxClosingTagLocation(ctx *linter.RuleContext) linter.Listeners {
	option := "tag-aligned"
	switch config := ctx.Option(0).(type) {
	case string:
		option = config
	case map[string]any:
		if location, ok := config["location"]; ok {
			option, _ = location.(string)
		}
	}
	sc := ctx.SourceCode
	handle := func(node ast.Node) {
		parent := node.GetParent()
		if parent == nil {
			return
		}
		opening := reactutil.Child(parent, "openingElement")
		if opening == nil {
			opening = reactutil.Child(parent, "openingFragment")
		}
		openingLoc := sc.GetFirstToken(opening).Loc.Start
		openingStartColumn := leadingSpace(sc.Lines[openingLoc.Line-1])
		loc := node.GetLoc()
		if opening.GetLoc().Start.Line == loc.Start.Line {
			return
		}
		if opening.GetLoc().Start.Column == loc.Start.Column && option == "tag-aligned" {
			return
		}
		if openingStartColumn == loc.Start.Column && option == "line-aligned" {
			return
		}
		messageID := "onOwnLine"
		if reactutil.IsNodeFirstInLine(sc, node) {
			messageID = map[string]string{"tag-aligned": "matchIndent", "line-aligned": "alignWithOpening"}[option]
		}
		ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocOf(loc), MessageID: messageID, Fix: func(f *linter.RuleFixer) []linter.Fix {
			indentation := 0
			switch option {
			case "line-aligned":
				indentation = openingStartColumn
			case "tag-aligned":
				indentation = opening.GetLoc().Start.Column
			}
			indent := strings.Repeat(" ", indentation)
			if reactutil.IsNodeFirstInLine(sc, node) {
				return linter.Fixes(f.ReplaceTextRange(ast.Range{node.GetRange()[0] - loc.Start.Column, node.GetRange()[0]}, indent))
			}
			return linter.Fixes(f.InsertTextBefore(node, "\n"+indent))
		}})
	}
	return linter.Listeners{
		"JSXClosingElement":  handle,
		"JSXClosingFragment": handle,
	}
}

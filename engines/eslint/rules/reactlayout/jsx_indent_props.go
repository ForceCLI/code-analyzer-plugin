package reactlayout

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-indent-props"] = jsxIndentProps
}

var (
	leadingSpaces    = regexp.MustCompile(`^[ ]+`)
	leadingTabs      = regexp.MustCompile(`^[\t]+`)
	operatorColon    = regexp.MustCompile(`^([ ]|[\t])*[:]`)
	operatorQuestion = regexp.MustCompile(`^([ ]|[\t])*[?]`)
	lessThan         = regexp.MustCompile(`[<]`)
)

// jsxIndentProps ports jsx-indent-props: the indentation of attributes
// that start a line.
func jsxIndentProps(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	indentType := "space"
	indentSize := 4
	first := false
	isUsingOperator, currentOperator := false, false
	ignoreTernaryOperator := false
	if len(ctx.Options) > 0 {
		config, isConfigObject := ctx.Options[0].(map[string]any)
		var indentMode any = ctx.Options[0]
		if isConfigObject {
			indentMode = config["indentMode"]
		}
		switch m := indentMode.(type) {
		case string:
			switch m {
			case "first":
				first = true
			case "tab":
				indentSize, indentType = 1, "tab"
			}
		case float64:
			indentSize = int(m)
		}
		if isConfigObject && truthy(config["ignoreTernaryOperator"]) {
			ignoreTernaryOperator = true
		}
	}
	report := func(node ast.Node, needed, gotten int) {
		characters := "characters"
		if needed == 1 {
			characters = "character"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "wrongIndent", Data: map[string]any{"needed": needed, "type": indentType, "characters": characters, "gotten": gotten}, Fix: func(f *linter.RuleFixer) []linter.Fix {
			char := " "
			if indentType != "space" {
				char = "\t"
			}
			return linter.Fixes(f.ReplaceTextRange(ast.Range{node.GetRange()[0] - node.GetLoc().Start.Column, node.GetRange()[0]}, repeat(char, needed)))
		}})
	}
	getNodeIndent := func(node ast.Node) int {
		src := firstLine(sc.GetText(node, node.GetLoc().Start.Column))
		pattern := leadingSpaces
		if indentType != "space" {
			pattern = leadingTabs
		}
		currentOperator = false
		if operatorColon.MatchString(src) || operatorQuestion.MatchString(src) {
			isUsingOperator, currentOperator = true, true
		} else if lessThan.MatchString(src) {
			isUsingOperator = false
		}
		return len(pattern.FindString(src))
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			if len(node.Attributes) == 0 {
				return
			}
			var propIndent int
			if first {
				propIndent = node.Attributes[0].GetLoc().Start.Column
			} else {
				propIndent = getNodeIndent(node) + indentSize
			}
			nestedIndent := propIndent
			for _, attr := range node.Attributes {
				nodeIndent := getNodeIndent(attr)
				if isUsingOperator && !currentOperator && !first && !ignoreTernaryOperator {
					nestedIndent += indentSize
					isUsingOperator = false
				}
				if nodeIndent != nestedIndent && reactutil.IsNodeFirstInLine(sc, attr) {
					report(attr, nestedIndent, nodeIndent)
				}
			}
		},
	}
}

// firstLine returns the text up to the first "\n".
func firstLine(s string) string {
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			return s[:i]
		}
	}
	return s
}

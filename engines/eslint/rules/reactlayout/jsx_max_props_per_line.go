package reactlayout

import (
	"math"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-max-props-per-line"] = jsxMaxPropsPerLine
}

// jsxMaxPropsPerLine ports jsx-max-props-per-line: the number of
// attributes on one line of an element.
func jsxMaxPropsPerLine(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	configuration := ctx.ObjectOption(0)
	var maximum any = configuration["maximum"]
	if !truthy(maximum) {
		maximum = 1.0
	}
	var single, multi float64
	if m, ok := maximum.(float64); ok {
		single, multi = m, m
		if configuration["when"] == "multiline" {
			single = math.Inf(1)
		}
	} else {
		object, _ := maximum.(map[string]any)
		single, multi = math.Inf(1), math.Inf(1)
		if v, ok := object["single"].(float64); ok && v != 0 {
			single = v
		}
		if v, ok := object["multi"].(float64); ok && v != 0 {
			multi = v
		}
	}
	getPropName := func(n ast.Node) string {
		if s, ok := n.(*ast.JSXSpreadAttribute); ok {
			return sc.GetText(s.Argument)
		}
		return nameString(n.(*ast.JSXAttribute).Name)
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			if len(node.Attributes) == 0 {
				return
			}
			isSingleLineTag := node.Loc.Start.Line == node.Loc.End.Line
			applicable := multi
			if isSingleLineTag {
				applicable = single
			}
			if math.IsInf(applicable, 1) {
				return
			}
			lines := [][]ast.Node{{node.Attributes[0]}}
			for i := 1; i < len(node.Attributes); i++ {
				last, decl := node.Attributes[i-1], node.Attributes[i]
				if last.GetLoc().End.Line == decl.GetLoc().Start.Line {
					lines[len(lines)-1] = append(lines[len(lines)-1], decl)
				} else {
					lines = append(lines, []ast.Node{decl})
				}
			}
			for _, line := range lines {
				max := multi
				if isSingleLineTag && line[0].GetLoc().Start.Line == node.Loc.Start.Line {
					max = single
				}
				if float64(len(line)) <= max {
					continue
				}
				// A maximum with a fraction, which the schema allows, makes
				// upstream read a missing array element and throw; the
				// port allows the whole number of props below it.
				count := int(math.Floor(max))
				line := line
				ctx.Report(linter.ReportDescriptor{Node: line[count], MessageID: "newLine", Data: map[string]any{"prop": getPropName(line[count])}, Fix: func(f *linter.RuleFixer) []linter.Fix {
					var output []string
					for i := 0; i < len(line); i += count {
						end := i + count
						if end > len(line) {
							end = len(line)
						}
						parts := make([]string, 0, end-i)
						for _, p := range line[i:end] {
							parts = append(parts, sc.GetText(p))
						}
						output = append(output, strings.Join(parts, " "))
					}
					return linter.Fixes(f.ReplaceTextRange(ast.Range{line[0].GetRange()[0], line[len(line)-1].GetRange()[1]}, strings.Join(output, "\n")))
				}})
			}
		},
	}
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	}
	return true
}

package js

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils/regexpp"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var regexSpacesPattern = regexp.MustCompile(`( {2,})(?: [+*{?]|[^+*{?]|$)`)

// noRegexSpaces ports no-regex-spaces.
func noRegexSpaces(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	parser := regexpp.NewParser(regexpp.Options{})
	checkRegex := func(nodeToReport linter.Locatable, pattern, rawPattern string, rawPatternStartRange int, flags string) {
		// Without two consecutive spaces in the source, such as in
		// RegExp(' \ '), there is nothing to report.
		if !strings.Contains(rawPattern, "  ") {
			return
		}
		regExpAST, err := parser.ParsePattern(pattern, &regexpp.PatternFlags{Unicode: strings.Contains(flags, "u"), UnicodeSets: strings.Contains(flags, "v")})
		if err != nil {
			return
		}
		var characterClassNodes []*regexpp.Node
		regexpp.Visit(regExpAST, regexpp.Handlers{
			OnCharacterClassEnter: func(n *regexpp.Node) { characterClassNodes = append(characterClassNodes, n) },
		})
		for _, m := range regexSpacesPattern.FindAllStringSubmatchIndex(pattern, -1) {
			index := len(regexpp.ToUTF16(pattern[:m[2]]))
			length := m[3] - m[2]
			outside := true
			for _, cc := range characterClassNodes {
				if !(index < cc.Start || cc.End <= index) {
					outside = false
					break
				}
			}
			if !outside {
				continue
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      nodeToReport,
				MessageID: "multipleSpaces",
				Data:      map[string]any{"length": length},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if pattern != rawPattern {
						return nil
					}
					return linter.Fixes(f.ReplaceTextRange(ast.Range{rawPatternStartRange + index, rawPatternStartRange + index + length}, fmt.Sprintf(" {%d}", length)))
				},
			})
			// Only the first run of spaces is reported.
			return
		}
	}
	checkFunction := func(node ast.Node, callee ast.Node, args []ast.Node) {
		regExpVar := astutils.GetVariableByName(sc.GetScope(node), "RegExp")
		shadowed := regExpVar != nil && len(regExpVar.Defs) > 0
		if id, ok := callee.(*ast.Identifier); !ok || id.Name != "RegExp" || len(args) == 0 || shadowed {
			return
		}
		patternNode, ok := args[0].(*ast.Literal)
		if !ok {
			return
		}
		pattern, ok := patternNode.Value.(string)
		if !ok {
			return
		}
		raw := patternNode.Raw
		rawPattern := raw[1 : len(raw)-1]
		flags := ""
		if len(args) >= 2 {
			flagsNode, ok := args[1].(*ast.Literal)
			if !ok {
				return
			}
			if flags, ok = flagsNode.Value.(string); !ok {
				return
			}
		}
		checkRegex(node.(linter.Locatable), pattern, rawPattern, patternNode.GetRange()[0]+1, flags)
	}
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			if node.Regex == nil {
				return
			}
			rawPattern := node.Raw[1:strings.LastIndex(node.Raw, "/")]
			checkRegex(node, node.Regex.Pattern, rawPattern, node.GetRange()[0]+1, node.Regex.Flags)
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			checkFunction(node, node.Callee, node.Arguments)
		},
		"NewExpression": func(n ast.Node) {
			node := n.(*ast.NewExpression)
			checkFunction(node, node.Callee, node.Arguments)
		},
	}
}

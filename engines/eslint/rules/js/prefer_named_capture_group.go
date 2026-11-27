package js

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils/regexpp"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var tempGroupNamePattern = regexp.MustCompile(`temp\d+`)

// namedCaptureGroupSuggestions returns the suggestions for an unnamed
// group, or nil when its position in the source is not known.
func namedCaptureGroupSuggestions(groupStart int, pattern, rawText string, regexNode ast.Node) []linter.SuggestionDescriptor {
	switch n := regexNode.(type) {
	case *ast.Literal:
		if _, isString := n.Value.(string); isString && strings.Contains(rawText, "\\") {
			return nil
		}
	case *ast.TemplateLiteral:
		units := regexpp.ToUTF16(rawText)
		if len(n.Expressions) > 0 || len(units) < 2 || regexpp.FromUTF16(units[1:len(units)-1]) != pattern {
			return nil
		}
	default:
		return nil
	}
	start := regexNode.GetRange()[0] + groupStart + 2
	return []linter.SuggestionDescriptor{
		{
			MessageID: "addGroupName",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				highestTempCount := 0.0
				for _, temp := range tempGroupNamePattern.FindAllString(pattern, -1) {
					n, _ := strconv.ParseFloat(temp[len("temp"):], 64)
					highestTempCount = max(highestTempCount, n)
				}
				return linter.Fixes(f.InsertTextBeforeRange(ast.Range{start, start}, fmt.Sprintf("?<temp%s>", strconv.FormatFloat(highestTempCount+1, 'f', -1, 64))))
			},
		},
		{
			MessageID: "addNonCapture",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.InsertTextBeforeRange(ast.Range{start, start}, "?:"))
			},
		},
	}
}

// preferNamedCaptureGroup ports prefer-named-capture-group.
func preferNamedCaptureGroup(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	parser := regexpp.NewParser(regexpp.Options{})
	checkRegex := func(pattern string, node, regexNode ast.Node, flags string) {
		regExpAST, err := parser.ParsePattern(pattern, &regexpp.PatternFlags{Unicode: strings.Contains(flags, "u"), UnicodeSets: strings.Contains(flags, "v")})
		if err != nil {
			return
		}
		regexpp.Visit(regExpAST, regexpp.Handlers{
			OnCapturingGroupEnter: func(group *regexpp.Node) {
				if group.Name != nil {
					return
				}
				rawText := sc.GetText(regexNode)
				ctx.Report(linter.ReportDescriptor{
					Node:      node.(linter.Locatable),
					MessageID: "required",
					Data:      map[string]any{"group": group.Raw},
					Suggest:   namedCaptureGroupSuggestions(group.Start, pattern, rawText, regexNode),
				})
			},
		})
	}
	return linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			if node.Regex != nil {
				checkRegex(node.Regex.Pattern, node, node, node.Regex.Flags)
			}
		},
		"Program": func(node ast.Node) {
			tracker := astutils.NewReferenceTracker(sc.GetScope(node))
			traceMap := &astutils.TraceMap{}
			regExp := traceMap.Prop("RegExp")
			regExp.Call, regExp.Construct = true, true
			for _, ref := range tracker.IterateGlobalReferences(traceMap) {
				args := callArguments(ref.Node)
				if len(args) == 0 {
					continue
				}
				regex, ok := astutils.GetStringIfConstant(args[0], nil)
				if !ok || regex == "" {
					continue
				}
				flags := ""
				if len(args) > 1 {
					flags, _ = astutils.GetStringIfConstant(args[1], nil)
				}
				checkRegex(regex, ref.Node, args[0], flags)
			}
		},
	}
}

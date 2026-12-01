package jest

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("consistent-test-it", consistentTestIt) }

// structure1RawObjectOption returns the option at index as the configuration gives
// it, before a RuleCreator rule's defaultOptions are merged into it: what
// a rule that reads context.options sees.
func structure1RawObjectOption(ctx *linter.RuleContext, index int) map[string]any {
	if index < len(ctx.ConfiguredOptions) {
		if m, ok := ctx.ConfiguredOptions[index].(map[string]any); ok {
			return m
		}
	}
	return map[string]any{}
}

// structure1TruthyString returns the string value of an option when it is a
// non-empty string, as `a || b` keeps it.
func structure1TruthyString(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok && s != ""
}

// consistentTestIt ports consistent-test-it.
func consistentTestIt(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	config := structure1RawObjectOption(ctx, 0)
	testKeyword := "test"
	if s, ok := structure1TruthyString(config["fn"]); ok {
		testKeyword = s
	}
	testKeywordWithinDescribe := "it"
	if s, ok := structure1TruthyString(config["withinDescribe"]); ok {
		testKeywordWithinDescribe = s
	} else if s, ok := structure1TruthyString(config["fn"]); ok {
		testKeywordWithinDescribe = s
	}
	opposite := func(keyword string) string {
		if keyword == "test" {
			return "it"
		}
		return "test"
	}
	preferredNodeName := func(nodeName, preferred string) string {
		if nodeName == "fit" {
			return "test.only"
		}
		if strings.HasPrefix(nodeName, "f") || strings.HasPrefix(nodeName, "x") {
			return nodeName[:1] + preferred
		}
		return preferred
	}
	describeNestingLevel := 0
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			call := p.parse(node)
			if call == nil {
				return
			}
			if call.kind == "describe" {
				describeNestingLevel++
				return
			}
			funcNode := node.Callee
			switch c := node.Callee.(type) {
			case *ast.TaggedTemplateExpression:
				funcNode = c.Tag
			case *ast.CallExpression:
				funcNode = c.Callee
			}
			report := func(messageID string, data map[string]any, keyword string) {
				ctx.Report(linter.ReportDescriptor{
					MessageID: messageID,
					Node:      node.Callee,
					Data:      data,
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						target := funcNode
						if m, ok := funcNode.(*ast.MemberExpression); ok {
							target = m.Object
						}
						return linter.Fixes(fixer.ReplaceText(target, preferredNodeName(call.name, keyword)))
					},
				})
			}
			if call.kind == "test" && describeNestingLevel == 0 && !strings.HasSuffix(call.name, testKeyword) {
				report("consistentMethod", map[string]any{"testKeyword": testKeyword, "oppositeTestKeyword": opposite(testKeyword)}, testKeyword)
			}
			if call.kind == "test" && describeNestingLevel > 0 && !strings.HasSuffix(call.name, testKeywordWithinDescribe) {
				report("consistentMethodWithinDescribe", map[string]any{"testKeywordWithinDescribe": testKeywordWithinDescribe, "oppositeTestKeyword": opposite(testKeywordWithinDescribe)}, testKeywordWithinDescribe)
			}
		},
		"CallExpression:exit": func(n ast.Node) {
			if p.isType(n, "describe") {
				describeNestingLevel--
			}
		},
	}
}

package tseslint

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-array-delete", noArrayDelete) }

// noArrayDelete ports no-array-delete.
func noArrayDelete(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	isUnderlyingTypeArray := func(t *tsapi.Type) bool {
		checker := services.Checker()
		predicate := func(t *tsapi.Type) bool { return checker.IsArrayType(t) || tsapi.IsTupleType(t) }
		switch {
		case t.Flags()&tsapi.TypeFlagsUnion != 0:
			for _, part := range t.Types() {
				if !predicate(part) {
					return false
				}
			}
			return true
		case t.Flags()&tsapi.TypeFlagsIntersection != 0:
			for _, part := range t.Types() {
				if predicate(part) {
					return true
				}
			}
			return false
		}
		return predicate(t)
	}
	return linter.Listeners{
		`UnaryExpression[operator="delete"]`: func(n ast.Node) {
			node := n.(*ast.UnaryExpression)
			argument, ok := node.Argument.(*ast.MemberExpression)
			if !ok {
				return
			}
			if !isUnderlyingTypeArray(tu.GetConstrainedTypeAtLocation(services, argument.Object)) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "noArrayDelete",
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "useSplice",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						target := tsapi.NodeText(services.ESTreeNodeToTSNode(argument.Object))
						key := tsapi.NodeText(services.ESTreeNodeToTSNode(argument.Property))
						if argument.Property.Type() == "SequenceExpression" {
							key = "(" + key + ")"
						}
						suggestion := target + ".splice(" + key + ", 1)"
						if comments := sc.GetCommentsInside(node); len(comments) > 0 {
							indentation := strings.Repeat(" ", node.GetLoc().Start.Column)
							texts := make([]string, len(comments))
							for i, comment := range comments {
								if comment.Type == "Line" {
									texts[i] = "//" + comment.Value
								} else {
									texts[i] = "/*" + comment.Value + "*/"
								}
							}
							suggestion = strings.Join(texts, "\n"+indentation) + "\n" + indentation + suggestion
						}
						return linter.Fixes(f.ReplaceText(node, suggestion))
					},
				}},
			})
		},
	}
}

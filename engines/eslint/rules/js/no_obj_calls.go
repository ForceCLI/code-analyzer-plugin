package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var nonCallableGlobals = []string{"Atomics", "JSON", "Math", "Reflect", "Intl"}

// objCallReportName is the name of the callee of a call of a non-callable
// global, or nil.
func objCallReportName(node ast.Node) any {
	switch n := node.(type) {
	case *ast.ChainExpression:
		return objCallReportName(n.Expression)
	case *ast.MemberExpression:
		if name, ok := astutils.GetStaticPropertyName(n); ok {
			return name
		}
		return nil
	case *ast.Identifier:
		return n.Name
	}
	return nil
}

// noObjCalls ports no-obj-calls.
func noObjCalls(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"Program": func(node ast.Node) {
			tracker := astutils.NewReferenceTracker(sc.GetScope(node))
			traceMap := &astutils.TraceMap{}
			for _, g := range nonCallableGlobals {
				m := traceMap.Prop(g)
				m.Call, m.Construct = true, true
			}
			for _, ref := range tracker.IterateGlobalReferences(traceMap) {
				callee, _ := ref.Node.Prop("callee")
				name := objCallReportName(callee.(ast.Node))
				messageID := "unexpectedRefCall"
				if name == ref.Path[0] {
					messageID = "unexpectedCall"
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      ref.Node,
					MessageID: messageID,
					Data:      map[string]any{"name": name, "ref": ref.Path[0]},
				})
			}
		},
	}
}

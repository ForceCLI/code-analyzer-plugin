package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// operationWithHighCostInLoop is OperationWithHighCostInLoopRule
// (category performance): a call of Schema.getGlobalDescribe or
// Schema.describeSObjects (with or without "System.") in a loop.
type operationWithHighCostInLoop struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.performance.OperationWithHighCostInLoopRule",
		New:   func(Properties) (Rule, error) { return operationWithHighCostInLoop{}, nil },
	})
}

var schemaPerformanceMethods = lowerSet(
	"System.Schema.getGlobalDescribe", "Schema.getGlobalDescribe",
	"System.Schema.describeSObjects", "Schema.describeSObjects",
)

func (operationWithHighCostInLoop) Apply(root *apex.Node, ctx *Context) {
	for _, call := range root.DescendantsCrossing("MethodCallExpression") {
		if schemaPerformanceMethods[strings.ToLower(call.Attr("FullMethodName"))] {
			checkNodeInLoop(call, ctx)
		}
	}
}

package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// operationWithLimitsInLoop is OperationWithLimitsInLoopRule (category
// performance): DML, SOQL, SOSL, System.runAs and calls of methods of
// Database and Approval, of Messaging.renderEmailTemplate,
// renderStoredEmailTemplate and sendEmail, and of System.enqueueJob,
// schedule and scheduleBatch in a loop.
type operationWithLimitsInLoop struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.performance.OperationWithLimitsInLoopRule",
		New:   func(Properties) (Rule, error) { return operationWithLimitsInLoop{}, nil },
	})
}

var (
	messagingLimitMethods = []string{"renderEmailTemplate", "renderStoredEmailTemplate", "sendEmail"}
	systemLimitMethods    = []string{"enqueueJob", "schedule", "scheduleBatch"}
)

func (operationWithLimitsInLoop) Apply(root *apex.Node, ctx *Context) {
	kinds := append([]string{"SoqlExpression", "SoslExpression", "MethodCallExpression", "RunAsBlockStatement"}, dmlKinds...)
	for _, n := range root.DescendantsCrossing(kinds...) {
		if n.Kind == "MethodCallExpression" && !isLimitedCall(n) {
			continue
		}
		checkNodeInLoop(n, ctx)
	}
}

func isLimitedCall(call *apex.Node) bool {
	if isAnyDatabaseMethodCall(call) || isMethodNameOf(call, "Approval", anyMethod) {
		return true
	}
	for _, m := range messagingLimitMethods {
		if isMethodNameOf(call, "Messaging", m) {
			return true
		}
	}
	for _, m := range systemLimitMethods {
		if isMethodNameOf(call, "System", m) {
			return true
		}
	}
	return false
}

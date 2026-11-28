package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// queueableWithoutFinalizer is QueueableWithoutFinalizerRule (category
// bestpractices): the execute(QueueableContext) method of a class that
// implements Queueable and does not call System.attachFinalizer.
type queueableWithoutFinalizer struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.bestpractices.QueueableWithoutFinalizerRule",
		New:   func(Properties) (Rule, error) { return queueableWithoutFinalizer{}, nil },
	})
}

func (queueableWithoutFinalizer) Apply(root *apex.Node, ctx *Context) {
	for _, class := range root.DescendantsCrossing("UserClass") {
		if !equalFoldAny("queueable", class.ListAttr("InterfaceNames")) {
			continue
		}
		for _, method := range class.Descendants("Method") {
			if isQueueableExecute(method) && !callsAttachFinalizer(method) {
				ctx.AddViolation(method)
			}
		}
	}
}

// isQueueableExecute reports whether the method is execute with one
// parameter of type QueueableContext (names compared ignoring case).
func isQueueableExecute(method *apex.Node) bool {
	if !strings.EqualFold(method.Attr("CanonicalName"), "execute") {
		return false
	}
	params := method.Descendants("Parameter")
	return len(params) == 1 && strings.EqualFold(params[0].Attr("Type"), "queueablecontext")
}

func callsAttachFinalizer(method *apex.Node) bool {
	for _, call := range method.Descendants("MethodCallExpression") {
		if strings.EqualFold(call.Attr("FullMethodName"), "system.attachfinalizer") {
			return true
		}
	}
	return false
}

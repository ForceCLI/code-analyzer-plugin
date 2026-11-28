package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// apexAssertionsShouldIncludeMessage is
// ApexAssertionsShouldIncludeMessageRule (category bestpractices): an
// assertion of System or Assert called without its message argument. The
// visitor does not look into the arguments of a method call.
type apexAssertionsShouldIncludeMessage struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.bestpractices.ApexAssertionsShouldIncludeMessageRule",
		New:   func(Properties) (Rule, error) { return apexAssertionsShouldIncludeMessage{}, nil },
	})
}

// The assertions with one argument besides the message.
var assertionsWithOneArgument = []string{"System.assert", "Assert.isFalse", "Assert.isNotNull", "Assert.isNull", "Assert.isTrue"}

// The assertions with two arguments besides the message.
var assertionsWithTwoArguments = []string{"System.assertEquals", "System.assertNotEquals", "Assert.areEqual",
	"Assert.areNotEqual", "Assert.isInstanceOfType", "Assert.isNotInstanceOfType"}

func (apexAssertionsShouldIncludeMessage) Apply(root *apex.Node, ctx *Context) {
	unitTestVisitor{visitCall: func(call *apex.Node) {
		name := call.Attr("FullMethodName")
		// The children are the reference and the arguments.
		children := call.NumChildren()
		switch {
		case strings.EqualFold(name, "Assert.fail") && children == 1:
			ctx.AddViolationWithMessage(call, "''{0}'' should have 1 parameters.", "Assert.fail")
		case equalFoldAny(name, assertionsWithOneArgument) && children == 2:
			ctx.AddViolationWithMessage(call, "''{0}'' should have 2 parameters.", name)
		case equalFoldAny(name, assertionsWithTwoArguments) && children == 3:
			ctx.AddViolationWithMessage(call, "''{0}'' should have 3 parameters.", name)
		}
	}}.walk(root)
}

// equalFoldAny reports whether s equals one of the names, ignoring case.
func equalFoldAny(s string, names []string) bool {
	for _, n := range names {
		if strings.EqualFold(s, n) {
			return true
		}
	}
	return false
}

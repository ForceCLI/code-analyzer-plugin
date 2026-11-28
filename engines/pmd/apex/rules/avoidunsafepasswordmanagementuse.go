package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidUnsafePasswordManagementUse is DangerousPasswordMethods
// (AppExchange): a call of movePassword, resetPassword,
// resetPasswordWithEmailTemplate or setPassword (also with "System.", in
// any case) in a controller method (see isMethodInvokedInsideAController).
// For setPassword, the message names the first variable below the call and
// says whether it is a parameter of the method.
//
// As AvoidChangeProtectionUnprotected, the Java rule reports a call in a
// nested class once for each enclosing class; the port reports it once.
// For a setPassword call without a variable below it
// (System.setPassword('005...', 'x')), the Java rule throws a
// NullPointerException, which PMD reports as a processing error of the
// file; the port reports no violation for the call, since no argument can
// be tainted.
type avoidUnsafePasswordManagementUse struct{}

func init() {
	Register(&Definition{
		Class: appExchangeClassPrefix + "DangerousPasswordMethods",
		New:   func(Properties) (Rule, error) { return avoidUnsafePasswordManagementUse{}, nil },
	})
}

func (avoidUnsafePasswordManagementUse) Apply(root *apex.Node, ctx *Context) {
	for _, n := range callsInClasses(root) {
		name := n.Attr("FullMethodName")
		is := func(method string) bool {
			return strings.EqualFold(name, method) || strings.EqualFold(name, "System."+method)
		}
		switch {
		case is("movePassword"):
			if isMethodInvokedInsideAController(n) {
				// The Java message lacks a space after "that".
				ctx.AddViolationWithMessage(n, "movePassword() is invoked inside a controller; ensure thatmovePassword() does not use tainted input")
			}
		case is("resetPassword"):
			if isMethodInvokedInsideAController(n) {
				ctx.AddViolationWithMessage(n, "resetPassword() is invoked inside a controller; ensure that resetPassword() does not use tainted input")
			}
		case is("resetPasswordWithEmailTemplate"):
			if isMethodInvokedInsideAController(n) {
				ctx.AddViolationWithMessage(n, "resetPasswordWithEmailTemplate() is invoked inside a controller; ensure that resetPasswordWithEmailTemplate() does not use tainted input")
			}
		case is("setPassword"):
			if !isMethodInvokedInsideAController(n) {
				continue
			}
			v := n.FirstDescendant("VariableExpression")
			if v == nil {
				continue
			}
			if getInstanceHighConfidence(n) {
				ctx.AddViolationWithMessage(n, "setPassword() is invoked inside a controller with tainted input parameter: "+v.Image())
			} else {
				ctx.AddViolationWithMessage(n, "setPassword() is invoked inside a controller; ensure that variable: "+v.Image()+" passed to setPassword() is not tainted")
			}
		}
	}
}

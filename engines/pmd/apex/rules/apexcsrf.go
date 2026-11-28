package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// apexCSRF is ApexCSRFRule (category errorprone): DML in a constructor, a
// static initializer, a method named init or an instance initializer
// block, outside test classes and the classes Helper.isSystemLevelClass
// accepts.
type apexCSRF struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.errorprone.ApexCSRFRule",
		New:   func(Properties) (Rule, error) { return apexCSRF{}, nil },
	})
}

func (apexCSRF) Apply(root *apex.Node, ctx *Context) {
	root.Walk(func(n *apex.Node) bool {
		switch n.Kind {
		case "UserClass":
			// A test class or a system level class is not visited, nor
			// are the classes nested in it.
			return !isTestMethodOrClass(n) && !isSystemLevelClass(n)
		case "Method":
			if !isTestMethodOrClass(n) {
				checkForCSRF(n, ctx)
			}
			return false
		case "BlockStatement":
			if n.Parent != nil && n.Parent.Kind == "UserClass" && foundAnyDML(n) {
				ctx.AddViolation(n)
			}
			return false
		}
		return true
	})
}

// checkForCSRF reports a constructor, a static initializer or a method
// named init (in any case) that contains DML. PMD checks the constructor
// and the name separately and reports a constructor of a class named Init
// twice; the port reports it once.
func checkForCSRF(method *apex.Node, ctx *Context) {
	if !foundAnyDML(method) {
		return
	}
	if method.BoolAttr("Constructor") || method.BoolAttr("StaticInitializer") || strings.EqualFold(method.Image(), "init") {
		ctx.AddViolation(method)
	}
}

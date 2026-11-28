package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// apexXSSFromEscapeFalse is ApexXSSFromEscapeFalseRule (category
// security): the variables in an addError(message, false) call, which
// turns off the escaping of the message.
type apexXSSFromEscapeFalse struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.security.ApexXSSFromEscapeFalseRule",
		New:   func(Properties) (Rule, error) { return apexXSSFromEscapeFalse{}, nil },
	})
}

func (apexXSSFromEscapeFalse) Apply(root *apex.Node, ctx *Context) {
	for _, class := range userClasses(root) {
		if isTestMethodOrClass(class) || isSystemLevelClass(class) {
			continue
		}
		for _, call := range class.Descendants("MethodCallExpression") {
			if !isMethodName(call, "addError") || call.NumChildren() != 3 {
				continue
			}
			// Boolean.parseBoolean of the literal's image is false for
			// "false" in any case.
			if p := call.Child(2); p.Kind == "LiteralExpression" && p.BoolAttr("Boolean") && !equalsIgnoreCaseTrue(p.Image()) {
				for _, v := range call.Descendants("VariableExpression") {
					ctx.AddViolation(v)
				}
			}
		}
	}
}

// equalsIgnoreCaseTrue is Boolean.parseBoolean.
func equalsIgnoreCaseTrue(s string) bool { return lowerASCII(s) == "true" }

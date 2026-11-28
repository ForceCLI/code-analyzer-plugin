package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// invocableClassNoArgConstructor is InvocableClassNoArgConstructorRule
// (category errorprone): a class with @InvocableVariable fields or
// properties that declares constructors but no accessible constructor
// without parameters (a global one in a global class, a non-private one
// otherwise).
type invocableClassNoArgConstructor struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.errorprone.InvocableClassNoArgConstructorRule",
		New:   func(Properties) (Rule, error) { return invocableClassNoArgConstructor{}, nil },
	})
}

func (invocableClassNoArgConstructor) Apply(root *apex.Node, ctx *Context) {
	for _, class := range root.DescendantsCrossing("UserClass") {
		if !hasInvocableVariable(class) {
			continue
		}
		var ctors []*apex.Node
		for _, m := range class.Descendants("Method") {
			if m.BoolAttr("Constructor") {
				ctors = append(ctors, m)
			}
		}
		classGlobal := isGlobalModifiers(class.Modifiers())
		valid := false
		for _, c := range ctors {
			if c.IntAttr("Arity") != 0 {
				continue
			}
			m := c.Modifiers()
			if classGlobal {
				// A global class needs a global constructor for flows
				// of other packages.
				if isGlobalModifiers(m) {
					valid = true
					break
				}
			} else if m == nil || !m.IsPrivate() {
				valid = true
				break
			}
		}
		if len(ctors) > 0 && !valid {
			ctx.AddViolation(class, class.Image())
		}
	}
}

func hasInvocableVariable(class *apex.Node) bool {
	for _, n := range class.Descendants("Field") {
		if hasAnnotationNamed(n.Modifiers(), "InvocableVariable") {
			return true
		}
	}
	for _, n := range class.Descendants("Property") {
		if hasAnnotationNamed(n.Modifiers(), "InvocableVariable") {
			return true
		}
	}
	return false
}

func isGlobalModifiers(m *apex.Node) bool { return m != nil && m.BoolAttr("Global") }

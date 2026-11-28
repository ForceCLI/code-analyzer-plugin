package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// This file ports AbstractNamingConventionsRule, the base of the naming
// convention rules of category codestyle.

// The default patterns of AbstractNamingConventionsRule.
const (
	camelCase                 = "[a-z][a-zA-Z0-9]*"
	pascalCaseWithUnderscores = "[A-Z][a-zA-Z0-9_]*"
	allCaps                   = "[A-Z][A-Z0-9_]*"
)

// namingProperty is a Regex property of a naming convention rule with the
// display name its message uses ("prop" in the Java class).
type namingProperty struct {
	name, displayName, defaultPattern string
}

// namingDefinition registers a naming convention rule class with its Regex
// properties. newRule creates the rule from the compiled patterns.
func namingDefinition(class string, props []namingProperty, newRule func(c namingChecker) Rule) *Definition {
	descriptors := make([]PropertyDescriptor, len(props))
	for i, p := range props {
		descriptors[i] = PropertyDescriptor{Name: p.name, Type: "Regex", Default: p.defaultPattern}
	}
	return &Definition{
		Class:      class,
		Properties: descriptors,
		New: func(values Properties) (Rule, error) {
			c := namingChecker{patterns: map[string]*Regex{}, displayNames: map[string]string{}}
			for _, p := range props {
				c.patterns[p.name] = values.Regex(p.name)
				c.displayNames[p.name] = p.displayName
			}
			return newRule(c), nil
		},
	}
}

// namingChecker holds the patterns of a naming convention rule.
type namingChecker struct {
	patterns     map[string]*Regex
	displayNames map[string]string
}

// checkMatches is AbstractNamingConventionsRule.checkMatches: a violation
// when the node's image does not match the pattern of the property, with
// the property's display name, the name and the pattern as arguments.
func (c namingChecker) checkMatches(property string, n *apex.Node, ctx *Context) {
	name := n.Image()
	pattern := c.patterns[property]
	if !pattern.Matches(name) {
		ctx.AddViolation(n, c.displayNames[property], name, pattern.String())
	}
}

package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// avoidLogicInTrigger is AvoidLogicInTriggerRule (category bestpractices):
// a trigger with a block statement.
type avoidLogicInTrigger struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.bestpractices.AvoidLogicInTriggerRule",
		New:   func(Properties) (Rule, error) { return avoidLogicInTrigger{}, nil },
	})
}

func (avoidLogicInTrigger) Apply(root *apex.Node, ctx *Context) {
	for _, trigger := range root.DescendantsCrossing("UserTrigger") {
		if trigger.HasDescendant("BlockStatement") {
			ctx.AddViolation(trigger)
		}
	}
}

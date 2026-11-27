package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	loopConditionSentinelPattern = regexp.MustCompile(`(?:(?:Call|Class|Function|Member|New|Yield)Expression|Statement|Declaration)$`)
	loopConditionLoopPattern     = regexp.MustCompile(`^(?:DoWhile|For|While)Statement$`)
	loopConditionGroupPattern    = regexp.MustCompile(`^(?:BinaryExpression|ConditionalExpression)$`)
	loopConditionSkipPattern     = regexp.MustCompile(`^(?:ArrowFunction|Class|Function)Expression$`)
	loopConditionDynamicPattern  = regexp.MustCompile(`^(?:Call|Member|New|TaggedTemplate|Yield)Expression$`)
)

type loopCondition struct {
	reference *scope.Reference
	group     ast.Node
	loop      ast.Node
	modified  bool
}

func isInRangeOf(node ast.Node, reference *scope.Reference) bool {
	or, ir := node.GetRange(), reference.Identifier.GetRange()
	return or[0] <= ir[0] && ir[1] <= or[1]
}

// isInLoop reports whether the reference is in the loop of the condition,
// outside the initializer of a for statement.
func (c *loopCondition) isInLoop(reference *scope.Reference) bool {
	if f, ok := c.loop.(*ast.ForStatement); ok {
		return isInRangeOf(f, reference) && !(f.Init != nil && isInRangeOf(f.Init, reference))
	}
	return isInRangeOf(c.loop, reference)
}

func isLoopConditionWriteReference(reference *scope.Reference) bool {
	if reference.Init {
		if reference.Resolved == nil || len(reference.Resolved.Defs) == 0 {
			return false
		}
		def := reference.Resolved.Defs[0]
		if def.Type != scope.DefVariable || def.Kind != "var" {
			return false
		}
	}
	return reference.IsWrite()
}

func getEncloseFunctionDeclaration(reference *scope.Reference) *ast.FunctionDeclaration {
	for node := reference.Identifier; node != nil; node = node.GetParent() {
		if f, ok := node.(*ast.FunctionDeclaration); ok {
			if f.ID != nil {
				return f
			}
			return nil
		}
	}
	return nil
}

func hasDynamicExpressions(root ast.Node) bool {
	found := false
	ast.Walk(root, func(n ast.Node) bool {
		if found {
			return false
		}
		if loopConditionDynamicPattern.MatchString(n.Type()) {
			found = true
			return false
		}
		return !loopConditionSkipPattern.MatchString(n.Type())
	}, nil)
	return found
}

// noUnmodifiedLoopCondition ports no-unmodified-loop-condition.
func noUnmodifiedLoopCondition(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	var groupKeys []ast.Node
	var groups map[ast.Node][]*loopCondition
	report := func(c *loopCondition) {
		node := c.reference.Identifier
		name, _ := node.Prop("name")
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "loopConditionNotModified", Data: map[string]any{"name": name}})
	}
	toLoopCondition := func(reference *scope.Reference) *loopCondition {
		if reference.Init {
			return nil
		}
		var group ast.Node
		child := reference.Identifier
		for node := child.GetParent(); node != nil; node = node.GetParent() {
			if loopConditionSentinelPattern.MatchString(node.Type()) {
				if loopConditionLoopPattern.MatchString(node.Type()) {
					if test, _ := node.Prop("test"); test == child {
						return &loopCondition{reference: reference, group: group, loop: node}
					}
				}
				break
			}
			// A group of conditions in a binary or conditional
			// expression is reported only when none of them is modified.
			if loopConditionGroupPattern.MatchString(node.Type()) {
				if hasDynamicExpressions(node) {
					break
				}
				group = node
			}
			child = node
		}
		return nil
	}
	checkReferences := func(variable *scope.Variable) {
		var conditions []*loopCondition
		for _, r := range variable.References {
			if c := toLoopCondition(r); c != nil {
				conditions = append(conditions, c)
			}
		}
		if len(conditions) == 0 {
			return
		}
		for _, c := range conditions {
			if c.group != nil {
				if _, ok := groups[c.group]; !ok {
					groupKeys = append(groupKeys, c.group)
				}
				groups[c.group] = append(groups[c.group], c)
			}
		}
		var modifiers []*scope.Reference
		for _, r := range variable.References {
			if isLoopConditionWriteReference(r) {
				modifiers = append(modifiers, r)
			}
		}
		for _, c := range conditions {
			for _, modifier := range modifiers {
				if c.modified {
					break
				}
				// A modification in a function declaration counts when
				// the function is called in the loop.
				inLoop := c.isInLoop(modifier)
				if !inLoop {
					if funcNode := getEncloseFunctionDeclaration(modifier); funcNode != nil {
						if funcVar := astutils.GetVariableByName(modifier.From.Upper, funcNode.ID.(*ast.Identifier).Name); funcVar != nil {
							for _, r := range funcVar.References {
								if c.isInLoop(r) {
									inLoop = true
									break
								}
							}
						}
					}
				}
				c.modified = inLoop
			}
		}
		for _, c := range conditions {
			if !c.modified && c.group == nil {
				report(c)
			}
		}
	}
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			queue := []*scope.Scope{sc.GetScope(node)}
			groupKeys, groups = nil, map[ast.Node][]*loopCondition{}
			for len(queue) > 0 {
				s := queue[len(queue)-1]
				queue = append(queue[:len(queue)-1], s.ChildScopes...)
				for _, v := range s.Variables {
					checkReferences(v)
				}
			}
			for _, key := range groupKeys {
				conditions := groups[key]
				allUnmodified := true
				for _, c := range conditions {
					if c.modified {
						allUnmodified = false
					}
				}
				if allUnmodified {
					for _, c := range conditions {
						report(c)
					}
				}
			}
		},
	}
}

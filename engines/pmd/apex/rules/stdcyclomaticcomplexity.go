package rules

import (
	"math"
	"strconv"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// stdCyclomaticComplexity is StdCyclomaticComplexityRule (category
// design): a method whose decision points reach "reportLevel", and a class
// or trigger whose average or highest method decision points reach it.
type stdCyclomaticComplexity struct {
	reportLevel              int
	showClasses, showMethods bool
}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.design.StdCyclomaticComplexityRule",
		Properties: []PropertyDescriptor{
			{Name: "reportLevel", Type: "Integer", Default: "10"},
			{Name: "showClassesComplexity", Type: "Boolean", Default: "true"},
			{Name: "showMethodsComplexity", Type: "Boolean", Default: "true"},
		},
		New: func(p Properties) (Rule, error) {
			return stdCyclomaticComplexity{
				reportLevel: p.Int("reportLevel"),
				showClasses: p.Bool("showClassesComplexity"),
				showMethods: p.Bool("showMethodsComplexity"),
			}, nil
		},
	})
}

// stdCycloEntry is StdCyclomaticComplexityRule.Entry.
type stdCycloEntry struct {
	decisionPoints        int
	highestDecisionPoints int
	methodCount           int
}

// complexityAverage is Entry.getComplexityAverage: the decision points
// divided by the method count, rounded half to even (Math.rint); 1
// without methods.
func (e *stdCycloEntry) complexityAverage() int {
	if e.methodCount == 0 {
		return 1
	}
	return int(math.RoundToEven(float64(e.decisionPoints) / float64(e.methodCount)))
}

func (r stdCyclomaticComplexity) Apply(root *apex.Node, ctx *Context) {
	var stack []*stdCycloEntry
	// Every method and decision point PMD's tree has is inside a class or
	// trigger; the entry for none only keeps a malformed tree from
	// stopping the rule.
	top := func() *stdCycloEntry {
		if len(stack) == 0 {
			return &stdCycloEntry{}
		}
		return stack[len(stack)-1]
	}
	var visit func(*apex.Node)
	children := func(n *apex.Node) {
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit = func(n *apex.Node) {
		switch n.Kind {
		case "UserClass", "UserTrigger":
			stack = append(stack, &stdCycloEntry{decisionPoints: 1})
			children(n)
			entry := top()
			stack = stack[:len(stack)-1]
			if r.showClasses && (entry.complexityAverage() >= r.reportLevel || entry.highestDecisionPoints >= r.reportLevel) {
				kind := "class"
				if n.Kind == "UserTrigger" {
					kind = "trigger"
				}
				ctx.AddViolation(n, kind, n.Attr("SimpleName"),
					strconv.Itoa(entry.complexityAverage())+" (Highest = "+strconv.Itoa(entry.highestDecisionPoints)+")")
			}
		case "UserInterface", "UserEnum", "BooleanExpression":
			// Not visited: the methods of interfaces and enums and the
			// ternary expressions in boolean expressions do not count.
		case "Method":
			stack = append(stack, &stdCycloEntry{decisionPoints: 1})
			children(n)
			method := top()
			stack = stack[:len(stack)-1]
			class := top()
			class.methodCount++
			class.decisionPoints += method.decisionPoints
			if method.decisionPoints > class.highestDecisionPoints {
				class.highestDecisionPoints = method.decisionPoints
			}
			if r.showMethods && method.decisionPoints >= r.reportLevel {
				kind := "method"
				if n.BoolAttr("Constructor") {
					kind = "constructor"
				}
				ctx.AddViolation(n, kind, n.Image(), strconv.Itoa(method.decisionPoints))
			}
		case "IfBlockStatement", "TryCatchFinallyBlockStatement", "ForLoopStatement", "ForEachStatement",
			"WhileLoopStatement", "DoLoopStatement", "TernaryExpression":
			top().decisionPoints++
			children(n)
		default:
			children(n)
		}
	}
	visit(root)
}

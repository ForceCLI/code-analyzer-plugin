package js

import (
	"fmt"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils/regexpp"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func regexpPathToRoot(node *regexpp.Node) []*regexpp.Node {
	var path []*regexpp.Node
	for current := node; current != nil; current = current.Parent {
		path = append(path, current)
	}
	return path
}

func isNegativeLookaround(node *regexpp.Node) bool {
	return node.IsLookaround() && node.Negate
}

// callArguments returns the arguments of a call or new expression.
func callArguments(node ast.Node) []ast.Node {
	switch n := node.(type) {
	case *ast.CallExpression:
		return n.Arguments
	case *ast.NewExpression:
		return n.Arguments
	}
	return nil
}

// noUselessBackreference ports no-useless-backreference.
func noUselessBackreference(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	parser := regexpp.NewParser(regexpp.Options{})
	type problem struct {
		messageID string
		group     *regexpp.Node
	}
	checkRegex := func(node linter.Locatable, pattern, flags string) {
		regExpAST, err := parser.ParsePattern(pattern, &regexpp.PatternFlags{Unicode: strings.Contains(flags, "u"), UnicodeSets: strings.Contains(flags, "v")})
		if err != nil {
			return
		}
		regexpp.Visit(regExpAST, regexpp.Handlers{
			OnBackreferenceEnter: func(bref *regexpp.Node) {
				brefPath := regexpPathToRoot(bref)
				var problems []*problem
				for _, group := range bref.Resolved {
					problems = append(problems, func() *problem {
						groupPath := regexpPathToRoot(group)
						for _, n := range brefPath {
							if n == group {
								// The group contains the backreference, so it
								// has not matched when the backreference does.
								return &problem{"nested", group}
							}
						}
						// The lowest common ancestor, from the root down.
						i, j := len(brefPath)-1, len(groupPath)-1
						for {
							i--
							j--
							if i < 0 || j < 0 || brefPath[i] != groupPath[j] {
								break
							}
						}
						indexOfLowestCommonAncestor := j + 1
						groupCut := groupPath[:indexOfLowestCommonAncestor]
						commonPath := groupPath[indexOfLowestCommonAncestor:]
						var lowestCommonLookaround *regexpp.Node
						for _, n := range commonPath {
							if n.IsLookaround() {
								lowestCommonLookaround = n
								break
							}
						}
						isMatchingBackward := lowestCommonLookaround != nil && lowestCommonLookaround.Kind == "lookbehind"
						if groupCut[len(groupCut)-1].Type == regexpp.TypeAlternative {
							return &problem{"disjunctive", group}
						}
						if !isMatchingBackward && bref.End <= group.Start {
							return &problem{"forward", group}
						}
						if isMatchingBackward && group.End <= bref.Start {
							return &problem{"backward", group}
						}
						for _, n := range groupCut {
							if isNegativeLookaround(n) {
								return &problem{"intoNegativeLookaround", group}
							}
						}
						return nil
					}())
				}
				if len(problems) == 0 {
					return
				}
				for _, p := range problems {
					if p == nil {
						// The backreference is useful for one of its groups.
						return
					}
				}
				var problemsToReport []*problem
				for _, p := range problems {
					if p.messageID != "disjunctive" {
						problemsToReport = append(problemsToReport, p)
					}
				}
				if len(problemsToReport) == 0 {
					problemsToReport = problems
				}
				otherGroups := ""
				switch other := len(problemsToReport) - 1; {
				case other == 1:
					otherGroups = " and another group"
				case other > 1:
					otherGroups = fmt.Sprintf(" and other %d groups", other)
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: problemsToReport[0].messageID,
					Data:      map[string]any{"bref": bref.Raw, "group": problemsToReport[0].group.Raw, "otherGroups": otherGroups},
				})
			},
		})
	}
	return linter.Listeners{
		"Literal[regex]": func(n ast.Node) {
			node := n.(*ast.Literal)
			checkRegex(node, node.Regex.Pattern, node.Regex.Flags)
		},
		"Program": func(node ast.Node) {
			s := sc.GetScope(node)
			tracker := astutils.NewReferenceTracker(s)
			traceMap := &astutils.TraceMap{}
			regExp := traceMap.Prop("RegExp")
			regExp.Call, regExp.Construct = true, true
			for _, ref := range tracker.IterateGlobalReferences(traceMap) {
				args := callArguments(ref.Node)
				var pattern, flags string
				var ok bool
				if len(args) > 0 {
					pattern, ok = astutils.GetStringIfConstant(args[0], s)
				}
				if !ok {
					continue
				}
				if len(args) > 1 {
					flags, _ = astutils.GetStringIfConstant(args[1], s)
				}
				checkRegex(ref.Node.(linter.Locatable), pattern, flags)
			}
		},
	}
}

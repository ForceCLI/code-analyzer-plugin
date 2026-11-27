package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noExtraLabel ports no-extra-label.
func noExtraLabel(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	type scopeInfo struct {
		label     string
		breakable bool
		upper     *scopeInfo
	}
	var info *scopeInfo
	enterBreakable := func(node ast.Node) {
		info = &scopeInfo{label: labelName(node.GetParent()), breakable: true, upper: info}
	}
	exitBreakable := func(ast.Node) { info = info.upper }
	reportIfUnnecessary := func(node ast.Node) {
		name := labelName(node)
		if name == "" {
			return
		}
		var labelNode ast.Node
		switch n := node.(type) {
		case *ast.BreakStatement:
			labelNode = n.Label
		case *ast.ContinueStatement:
			labelNode = n.Label
		}
		for i := info; i != nil; i = i.upper {
			if !i.breakable && i.label != name {
				continue
			}
			if i.breakable && i.label == name {
				ctx.Report(linter.ReportDescriptor{
					Node:      labelNode,
					MessageID: "unexpected",
					Data:      map[string]any{"name": name},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						keyword := sc.GetFirstToken(node)
						if sc.CommentsExistBetween(keyword, labelNode) {
							return nil
						}
						return linter.Fixes(f.RemoveRange(ast.Range{keyword.Range[1], labelNode.GetRange()[1]}))
					},
				})
			}
			return
		}
	}
	listeners := linter.Listeners{
		"LabeledStatement": func(n ast.Node) {
			node := n.(*ast.LabeledStatement)
			if !astutils.IsBreakableStatement(node.Body) {
				info = &scopeInfo{label: labelName(node), upper: info}
			}
		},
		"LabeledStatement:exit": func(n ast.Node) {
			if !astutils.IsBreakableStatement(n.(*ast.LabeledStatement).Body) {
				info = info.upper
			}
		},
		"BreakStatement":    reportIfUnnecessary,
		"ContinueStatement": reportIfUnnecessary,
	}
	for _, t := range []string{"WhileStatement", "DoWhileStatement", "ForStatement", "ForInStatement", "ForOfStatement", "SwitchStatement"} {
		listeners[t] = enterBreakable
		listeners[t+":exit"] = exitBreakable
	}
	return listeners
}

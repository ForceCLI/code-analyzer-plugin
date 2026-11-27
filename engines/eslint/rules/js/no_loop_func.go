package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noLoopFunc ports no-loop-func.
func noLoopFunc(ctx *linter.RuleContext) linter.Listeners {
	skippedIIFENodes := map[ast.Node]bool{}
	sc := ctx.SourceCode
	getContainingLoopNode := func(node ast.Node) ast.Node {
		for current := node; current.GetParent() != nil; current = current.GetParent() {
			switch parent := current.GetParent().(type) {
			case *ast.WhileStatement, *ast.DoWhileStatement:
				return parent
			case *ast.ForStatement:
				if parent.Init != current {
					return parent
				}
			case *ast.ForInStatement:
				if parent.Right != current {
					return parent
				}
			case *ast.ForOfStatement:
				if parent.Right != current {
					return parent
				}
			case *ast.ArrowFunctionExpression, *ast.FunctionExpression, *ast.FunctionDeclaration:
				if !skippedIIFENodes[parent] {
					return nil
				}
			}
		}
		return nil
	}
	getTopLoopNode := func(node, excludedNode ast.Node) ast.Node {
		border := 0
		if excludedNode != nil {
			border = excludedNode.GetRange()[1]
		}
		retv := node
		for containing := node; containing != nil && containing.GetRange()[0] >= border; containing = getContainingLoopNode(containing) {
			retv = containing
		}
		return retv
	}
	isSafe := func(loopNode ast.Node, reference *scope.Reference) bool {
		variable := reference.Resolved
		var declaration *ast.VariableDeclaration
		if variable != nil && len(variable.Defs) > 0 {
			declaration, _ = variable.Defs[0].Parent.(*ast.VariableDeclaration)
		}
		kind := ""
		if declaration != nil {
			kind = declaration.Kind
		}
		if kind == "const" || kind == "using" || kind == "await using" {
			return true
		}
		// A let declared in the loop is a new binding on each iteration.
		if kind == "let" && declaration.GetRange()[0] > loopNode.GetRange()[0] && declaration.GetRange()[1] < loopNode.GetRange()[1] {
			return true
		}
		var excluded ast.Node
		if kind == "let" {
			excluded = declaration
		}
		border := getTopLoopNode(loopNode, excluded).GetRange()[0]
		if variable == nil {
			return false
		}
		// The variable is safe when it is not written after the loop
		// starts.
		for _, upperRef := range variable.References {
			if upperRef.IsWrite() && !(variable.Scope.VariableScope == upperRef.From.VariableScope && upperRef.Identifier.GetRange()[0] < border) {
				return false
			}
		}
		return true
	}
	checkForLoops := func(node ast.Node) {
		loopNode := getContainingLoopNode(node)
		if loopNode == nil {
			return
		}
		references := sc.GetScope(node).Through
		async, generator := astutils.FunctionFlags(node)
		if !async && !generator && (node.Type() == "FunctionExpression" || node.Type() == "ArrowFunctionExpression") && astutils.IsCallee(node) {
			isFunctionReferenced := false
			if id := astutils.FunctionID(node); node.Type() == "FunctionExpression" && id != nil {
				for _, r := range references {
					if identName(r.Identifier) == identName(id) {
						isFunctionReferenced = true
					}
				}
			}
			if !isFunctionReferenced {
				skippedIIFENodes[node] = true
				return
			}
		}
		var unsafeRefs []string
		seen := map[string]bool{}
		for _, r := range references {
			if r.Resolved != nil && !isSafe(loopNode, r) {
				name := identName(r.Identifier)
				if !seen[name] {
					seen[name] = true
					unsafeRefs = append(unsafeRefs, name)
				}
			}
		}
		if len(unsafeRefs) > 0 {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unsafeRefs", Data: map[string]any{"varNames": "'" + strings.Join(unsafeRefs, "', '") + "'"}})
		}
	}
	return linter.Listeners{
		"ArrowFunctionExpression": checkForLoops,
		"FunctionExpression":      checkForLoops,
		"FunctionDeclaration":     checkForLoops,
	}
}

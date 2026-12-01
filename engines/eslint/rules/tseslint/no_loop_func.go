package tseslint

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-loop-func", noLoopFunc) }

// noLoopFunc ports the deprecated no-loop-func, typescript-eslint's copy
// of ESLint's rule. It differs from ESLint 9.39.5's rule in two ways: type
// references are safe, and a variable referenced more than once is named
// once per reference in the message.
func noLoopFunc(ctx *linter.RuleContext) linter.Listeners {
	skippedIIFENodes := map[ast.Node]bool{}
	sc := ctx.SourceCode
	getContainingLoopNode := func(node ast.Node) ast.Node {
		for current := node; current.GetParent() != nil; current = current.GetParent() {
			switch parent := current.GetParent().(type) {
			case *ast.WhileStatement, *ast.DoWhileStatement:
				return parent
			case *ast.ForStatement:
				// init is outside of the loop.
				if parent.Init != current {
					return parent
				}
			case *ast.ForInStatement:
				// right is outside of the loop.
				if parent.Right != current {
					return parent
				}
			case *ast.ForOfStatement:
				if parent.Right != current {
					return parent
				}
			case *ast.ArrowFunctionExpression, *ast.FunctionExpression, *ast.FunctionDeclaration:
				// Nested functions are checked only when they are IIFEs.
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
		var declaration ast.Node
		kind := ""
		if variable != nil && len(variable.Defs) > 0 {
			declaration = variable.Defs[0].Parent
			if decl, ok := declaration.(*ast.VariableDeclaration); ok {
				kind = decl.Kind
			}
		}
		if reference.IsTypeReference {
			return true
		}
		if kind == "const" || kind == "using" || kind == "await using" {
			return true
		}
		// A let declared in the loop is a new binding on each iteration.
		if kind == "let" && declaration != nil && declaration.GetRange()[0] > loopNode.GetRange()[0] && declaration.GetRange()[1] < loopNode.GetRange()[1] {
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
		// Writes after the start of the outermost loop can change the
		// variable between iterations.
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
		if !async && !generator && astutils.IsCallee(node) {
			isFunctionReferenced := false
			if id, ok := astutils.FunctionID(node).(*ast.Identifier); ok && node.Type() == "FunctionExpression" {
				for _, r := range references {
					if r.Name() == id.Name {
						isFunctionReferenced = true
						break
					}
				}
			}
			if !isFunctionReferenced {
				skippedIIFENodes[node] = true
				return
			}
		}
		var unsafeRefs []string
		for _, r := range references {
			if r.Resolved != nil && !isSafe(loopNode, r) {
				unsafeRefs = append(unsafeRefs, r.Name())
			}
		}
		if len(unsafeRefs) > 0 {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unsafeRefs", Data: map[string]any{"varNames": "'" + strings.Join(unsafeRefs, "', '") + "'"}})
		}
	}
	return linter.Listeners{
		"ArrowFunctionExpression": checkForLoops,
		"FunctionDeclaration":     checkForLoops,
		"FunctionExpression":      checkForLoops,
	}
}

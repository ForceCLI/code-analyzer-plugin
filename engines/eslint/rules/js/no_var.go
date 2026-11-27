package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var noVarScopeNodeType = regexp.MustCompile(`^(?:Program|BlockStatement|SwitchStatement|ForStatement|ForInStatement|ForOfStatement)$`)

// enclosingFunctionScope returns the nearest function or global scope.
func enclosingFunctionScope(s *scope.Scope) *scope.Scope {
	current := s
	for current.Type != scope.TypeFunction && current.Type != scope.TypeGlobal {
		current = current.Upper
	}
	return current
}

// isLoopAssignee reports whether node is the left side of a for-in or
// for-of statement.
func isLoopAssignee(node ast.Node) bool {
	switch p := node.GetParent().(type) {
	case *ast.ForOfStatement:
		return p.Left == node
	case *ast.ForInStatement:
		return p.Left == node
	}
	return false
}

// noVar ports no-var.
func noVar(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	isGlobal := func(v *scope.Variable) bool { return v.Scope != nil && v.Scope.Type == scope.TypeGlobal }
	isReferencedInClosure := func(v *scope.Variable) bool {
		enclosing := enclosingFunctionScope(v.Scope)
		for _, r := range v.References {
			if enclosingFunctionScope(r.From) != enclosing {
				return true
			}
		}
		return false
	}
	isDeclarationInitialized := func(node *ast.VariableDeclaration) bool {
		for _, d := range node.Declarations {
			if d.(*ast.VariableDeclarator).Init == nil {
				return false
			}
		}
		return true
	}
	getScopeNode := func(node ast.Node) ast.Node {
		for current := node; current != nil; current = current.GetParent() {
			if noVarScopeNodeType.MatchString(current.Type()) {
				return current
			}
		}
		return nil
	}
	isUsedFromOutsideOf := func(scopeNode ast.Node, v *scope.Variable) bool {
		sr := scopeNode.GetRange()
		for _, r := range v.References {
			id := r.Identifier.GetRange()
			if id[0] < sr[0] || id[1] > sr[1] {
				return true
			}
		}
		return false
	}
	hasReferenceInTDZ := func(init ast.Node, v *scope.Variable) bool {
		initRange := init.GetRange()
		id := v.Defs[0].Name
		idStart := id.GetRange()[0]
		var defaultValue ast.Node
		if ap, ok := id.GetParent().(*ast.AssignmentPattern); ok {
			defaultValue = ap.Right
		}
		for _, r := range v.References {
			rr := r.Identifier.GetRange()
			if r.Init {
				continue
			}
			if rr[0] < idStart ||
				(defaultValue != nil && rr[0] >= defaultValue.GetRange()[0] && rr[1] <= defaultValue.GetRange()[1]) ||
				(!astutils.IsFunction(init) && rr[0] >= initRange[0] && rr[1] <= initRange[1]) {
				return true
			}
		}
		return false
	}
	hasSelfReferenceInTDZ := func(declarator *ast.VariableDeclarator) bool {
		if declarator.Init == nil {
			return false
		}
		for _, v := range sc.GetDeclaredVariables(declarator) {
			if hasReferenceInTDZ(declarator.Init, v) {
				return true
			}
		}
		return false
	}
	canFix := func(node *ast.VariableDeclaration) bool {
		variables := sc.GetDeclaredVariables(node)
		scopeNode := getScopeNode(node)
		if node.GetParent().Type() == "SwitchCase" {
			return false
		}
		for _, d := range node.Declarations {
			if hasSelfReferenceInTDZ(d.(*ast.VariableDeclarator)) {
				return false
			}
		}
		for _, v := range variables {
			if isGlobal(v) || len(v.Defs) >= 2 || isUsedFromOutsideOf(scopeNode, v) || v.Name == "let" {
				return false
			}
		}
		if astutils.IsInLoop(node) {
			for _, v := range variables {
				if isReferencedInClosure(v) {
					return false
				}
			}
			if !isLoopAssignee(node) && !isDeclarationInitialized(node) {
				return false
			}
		}
		parent := node.GetParent()
		isForInit := false
		if f, ok := parent.(*ast.ForStatement); ok && f.Init == ast.Node(node) {
			isForInit = true
		}
		if !isLoopAssignee(node) && !isForInit && !astutils.StatementListParents[parent.Type()] {
			return false
		}
		return true
	}
	return linter.Listeners{
		"VariableDeclaration:exit": func(n ast.Node) {
			node := n.(*ast.VariableDeclaration)
			if node.Kind != "var" {
				return
			}
			if parent := node.GetParent(); parent.Type() == "TSModuleBlock" && parent.GetParent().Type() == "TSModuleDeclaration" {
				if global, _ := parent.GetParent().Prop("global"); global == true {
					return
				}
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "unexpectedVar",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					varToken := sc.GetFirstToken(node, linter.Filter(func(t *linter.Token) bool { return t.Value == "var" }))
					if !canFix(node) {
						return nil
					}
					return linter.Fixes(f.ReplaceText(varToken, "let"))
				},
			})
		},
	}
}

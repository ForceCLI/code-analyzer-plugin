package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

type callbackInfo struct{ isCallback, isLexicalThis bool }

// getCallbackInfo reports whether a function is a callback, possibly
// through .bind(), and whether it is bound to this.
func getCallbackInfo(node ast.Node) callbackInfo {
	var retv callbackInfo
	current, parent := node, node.GetParent()
	bound := false
	for current != nil {
		switch p := parent.(type) {
		case *ast.LogicalExpression, *ast.ChainExpression, *ast.ConditionalExpression:
		case *ast.MemberExpression:
			if p.Object != current || !astutils.IsSpecificID(p.Property, "bind") {
				return retv
			}
			var maybeCallee ast.Node = p
			if p.GetParent().Type() == "ChainExpression" {
				maybeCallee = p.GetParent()
			}
			if !astutils.IsCallee(maybeCallee) {
				return retv
			}
			call := maybeCallee.GetParent().(*ast.CallExpression)
			if !bound {
				bound = true
				retv.isLexicalThis = len(call.Arguments) == 1 && call.Arguments[0].Type() == "ThisExpression"
			}
			parent = call
		case *ast.CallExpression:
			retv.isCallback = p.Callee != current
			return retv
		case *ast.NewExpression:
			retv.isCallback = p.Callee != current
			return retv
		default:
			return retv
		}
		current = parent
		parent = parent.GetParent()
	}
	return retv
}

func hasDuplicateParams(params []ast.Node) bool {
	names := map[string]bool{}
	for _, p := range params {
		id, ok := p.(*ast.Identifier)
		if !ok {
			return false
		}
		names[id.Name] = true
	}
	return len(names) != len(params)
}

// argumentsVariable returns the implicit arguments variable of a function
// scope, or nil.
func argumentsVariable(s *scope.Scope) *scope.Variable {
	for _, v := range s.Variables {
		if v.Name == "arguments" {
			if len(v.Identifiers) == 0 {
				return v
			}
			return nil
		}
	}
	return nil
}

// preferArrowCallback ports prefer-arrow-callback.
func preferArrowCallback(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allowNamedFunctions := optionBool(options, "allowNamedFunctions", false)
	allowUnboundThis := optionBool(options, "allowUnboundThis", true)
	sc := ctx.SourceCode
	type scopeInfo struct{ this, super, meta bool }
	var stack []*scopeInfo
	top := func() *scopeInfo {
		if len(stack) == 0 {
			return nil
		}
		return stack[len(stack)-1]
	}
	enterScope := func(ast.Node) { stack = append(stack, &scopeInfo{}) }
	exitScope := func() *scopeInfo {
		info := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return info
	}
	return linter.Listeners{
		"Program": func(ast.Node) { stack = nil },
		"ThisExpression": func(ast.Node) {
			if info := top(); info != nil {
				info.this = true
			}
		},
		"Super": func(ast.Node) {
			if info := top(); info != nil {
				info.super = true
			}
		},
		"MetaProperty": func(n ast.Node) {
			node := n.(*ast.MetaProperty)
			if info := top(); info != nil && astutils.IsSpecificID(node.Meta, "new") && astutils.IsSpecificID(node.Property, "target") {
				info.meta = true
			}
		},
		"FunctionDeclaration":      enterScope,
		"FunctionDeclaration:exit": func(ast.Node) { exitScope() },
		"FunctionExpression":       enterScope,
		"FunctionExpression:exit": func(n ast.Node) {
			node := n.(*ast.FunctionExpression)
			info := exitScope()
			if allowNamedFunctions && node.ID != nil && node.ID.(*ast.Identifier).Name != "" {
				return
			}
			if node.Generator {
				return
			}
			// A recursive function needs its name.
			if vars := sc.GetDeclaredVariables(node); len(vars) > 0 && vars[0].Defs[0].Type == scope.DefFunctionName && len(vars[0].References) > 0 {
				return
			}
			if v := argumentsVariable(sc.GetScope(node)); v != nil && len(v.References) > 0 {
				return
			}
			cb := getCallbackInfo(node)
			if !cb.isCallback || !(!allowUnboundThis || !info.this || cb.isLexicalThis) || info.super || info.meta {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "preferArrowCallback",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					// The fix would change the meaning of this, or create a
					// syntax error with duplicate parameters.
					if (!cb.isLexicalThis && info.this) || hasDuplicateParams(node.Params) {
						return nil
					}
					if len(node.Params) > 0 && astutils.IsSpecificID(node.Params[0], "this") {
						return nil
					}
					var fixes []linter.Fix
					if cb.isLexicalThis {
						memberNode, ok := node.GetParent().(*ast.MemberExpression)
						if !ok {
							return nil
						}
						callNode := memberNode.GetParent()
						first := sc.GetTokenAfter(memberNode.Object, linter.Filter(astutils.Not(astutils.IsClosingParenToken)))
						last := sc.GetLastToken(callNode)
						if astutils.IsParenthesised(sc, memberNode) || sc.CommentsExistBetween(first, last) {
							return nil
						}
						fixes = append(fixes, f.RemoveRange(ast.Range{first.Range[0], last.Range[1]}))
					}
					skip := 0
					if node.Async {
						skip = 1
					}
					functionToken := sc.GetFirstToken(node, linter.Skip(skip))
					leftParen := sc.GetTokenAfter(functionToken, linter.Filter(astutils.IsOpeningParenToken))
					tokenBeforeBody := sc.GetTokenBefore(node.Body)
					if sc.CommentsExistBetween(functionToken, leftParen) {
						fixes = append(fixes, f.Remove(functionToken))
						if node.ID != nil {
							fixes = append(fixes, f.Remove(node.ID))
						}
					} else {
						fixes = append(fixes, f.RemoveRange(ast.Range{functionToken.Range[0], leftParen.Range[0]}))
					}
					fixes = append(fixes, f.InsertTextAfter(tokenBeforeBody, " =>"))
					var replaced ast.Node = node
					if cb.isLexicalThis {
						replaced = node.GetParent().GetParent()
					}
					if replaced.Type() == "ChainExpression" {
						replaced = replaced.GetParent()
					}
					// An arrow function needs parentheses where a function
					// expression does not, such as before a member access.
					pt := replaced.GetParent().Type()
					if pt != "CallExpression" && pt != "ConditionalExpression" && !astutils.IsParenthesised(sc, replaced) && !astutils.IsParenthesised(sc, node) {
						fixes = append(fixes, f.InsertTextBefore(replaced, "("), f.InsertTextAfter(replaced, ")"))
					}
					return fixes
				},
			})
		},
	}
}

package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-each", preferEach) }

// preferEach ports prefer-each.
func preferEach(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	var jestFnCalls []string
	inTestCaseCall := false
	recommendFn := func() string {
		if len(jestFnCalls) == 1 && jestFnCalls[0] == "test" {
			return "it"
		}
		return "describe"
	}
	enterForLoop := func(ast.Node) {
		if len(jestFnCalls) == 0 || inTestCaseCall {
			return
		}
		jestFnCalls = nil
	}
	exitForLoop := func(n ast.Node) {
		if len(jestFnCalls) == 0 || inTestCaseCall {
			return
		}
		ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "preferEach", Data: map[string]any{"fn": recommendFn()}})
		jestFnCalls = nil
	}
	kindOf := func(n ast.Node) string {
		if call := p.parse(n); call != nil {
			return call.kind
		}
		return ""
	}
	return linter.Listeners{
		"ForStatement":        enterForLoop,
		"ForStatement:exit":   exitForLoop,
		"ForInStatement":      enterForLoop,
		"ForInStatement:exit": exitForLoop,
		"ForOfStatement":      enterForLoop,
		"ForOfStatement:exit": exitForLoop,
		"CallExpression": func(n ast.Node) {
			kind := kindOf(n)
			if kind == "hook" || kind == "describe" || kind == "test" {
				jestFnCalls = append(jestFnCalls, kind)
			}
			if kind == "test" {
				inTestCaseCall = true
			}
		},
		"CallExpression:exit": func(n ast.Node) {
			if kindOf(n) == "test" {
				inTestCaseCall = false
			}
		},
	}
}

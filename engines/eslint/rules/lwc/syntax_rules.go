package lwc

import (
	"strings"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

// noAsyncAwait ports no-async-await.
func noAsyncAwait(ctx *linter.RuleContext) linter.Listeners {
	report := func(n ast.Node) {
		if boolProp(n, "async") {
			ctx.Report(linter.ReportDescriptor{Node: n, Message: "Invalid usage of async-await."})
		}
	}
	return linter.Listeners{
		"FunctionDeclaration":     report,
		"FunctionExpression":      report,
		"ArrowFunctionExpression": report,
	}
}

// noForOf ports no-for-of.
func noForOf(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ForOfStatement": func(n ast.Node) {
			ctx.Report(linter.ReportDescriptor{Node: n, Message: "Invalid usage of for-of."})
		},
	}
}

// noRestParameter ports no-rest-parameter, which reports every RestElement,
// in parameters and in destructuring patterns.
func noRestParameter(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"RestElement": func(n ast.Node) {
			ctx.Report(linter.ReportDescriptor{Node: n, Message: "Invalid usage of rest parameter."})
		},
	}
}

// nodeExtname is Node.js's posix path.extname: the part of the last path
// segment from its last dot, or "" when the segment has no dot, starts
// with its only dot or is "..".
func nodeExtname(p string) string {
	base := strings.TrimRight(p, "/")
	base = base[strings.LastIndex(base, "/")+1:]
	dot := strings.LastIndex(base, ".")
	if dot <= 0 || base == ".." {
		return ""
	}
	return base[dot:]
}

// nodeBasenameWithoutExtname is path.basename(p, path.extname(p)) of
// Node.js's posix path module.
func nodeBasenameWithoutExtname(p string) string {
	base := strings.TrimRight(p, "/")
	base = base[strings.LastIndex(base, "/")+1:]
	return strings.TrimSuffix(base, nodeExtname(p))
}

// upperCaseFirstCodeUnit is s.charAt(0).toUpperCase() + s.slice(1). An
// astral first character is a surrogate pair in JavaScript, whose first
// code unit toUpperCase leaves unchanged, so the string is unchanged.
// toUpperCase applies Unicode's full case mapping ("ß" becomes "SS").
func upperCaseFirstCodeUnit(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if s == "" || r > 0xFFFF {
		return s
	}
	return cases.Upper(language.Und).String(s[:size]) + s[size:]
}

// consistentComponentName ports consistent-component-name.
func consistentComponentName(ctx *linter.RuleContext) linter.Listeners {
	expectComponentName := upperCaseFirstCodeUnit(nodeBasenameWithoutExtname(ctx.Filename))
	return linter.Listeners{
		"ClassDeclaration": func(n ast.Node) {
			node := n.(*ast.ClassDeclaration)
			if !isComponent(node, ctx.SourceCode) {
				return
			}
			report := func(fix func(*linter.RuleFixer) []linter.Fix) {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "unexpectedName",
					Data:      map[string]any{"name": expectComponentName},
					Fix:       fix,
				})
			}
			if node.ID == nil {
				report(func(fixer *linter.RuleFixer) []linter.Fix {
					// Upstream inserts the name after the first token of
					// the class, which is the @ of a decorator for a
					// decorated class; the port inserts it after the class
					// keyword, as upstream's comment intends.
					classToken := ctx.SourceCode.GetFirstToken(node)
					if len(node.Decorators) > 0 {
						classToken = ctx.SourceCode.GetTokenAfter(node.Decorators[len(node.Decorators)-1])
					}
					return linter.Fixes(fixer.InsertTextAfter(classToken, " "+expectComponentName))
				})
				return
			}
			if name, ok := nameProp(node.ID); !ok || name != expectComponentName {
				report(func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(fixer.ReplaceText(node.ID, expectComponentName))
				})
			}
		},
	}
}

func isEventListenerMethodName(name string) bool {
	return name == "addEventListener" || name == "removeEventListener"
}

// expressionRootNode returns the root object of a chain of member
// expressions and calls.
func expressionRootNode(n ast.Node) ast.Node {
	switch v := n.(type) {
	case *ast.MemberExpression:
		return expressionRootNode(v.Object)
	case *ast.CallExpression:
		return expressionRootNode(v.Callee)
	}
	return n
}

// noLeakyEventListeners ports no-leaky-event-listeners.
func noLeakyEventListeners(ctx *linter.RuleContext) linter.Listeners {
	reportListenerLeak := func(call *ast.CallExpression, method string) {
		if len(call.Arguments) < 2 {
			return
		}
		// Handlers that create a new function on every call: function
		// expressions, arrow functions and handler.bind(context).
		leaky := false
		switch handler := call.Arguments[1].(type) {
		case *ast.ArrowFunctionExpression, *ast.FunctionExpression:
			leaky = true
		case *ast.CallExpression:
			if callee, ok := handler.Callee.(*ast.MemberExpression); ok && !callee.Computed {
				name, ok := identifierName(callee.Property)
				leaky = ok && name == "bind"
			}
		}
		if !leaky {
			return
		}
		detail := "The passed handler is different than the registered one."
		if method == "addEventListener" {
			detail = "Make sure to keep a reference to the handler to remove it subsequently."
		}
		ctx.Report(linter.ReportDescriptor{Node: call, Message: "Event listener will leak. " + detail})
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			s := ctx.SourceCode.GetScope(node)
			if callee, ok := node.Callee.(*ast.Identifier); ok && isGlobalIdentifier(callee, s) && isEventListenerMethodName(callee.Name) {
				reportListenerLeak(node, callee.Name)
			}
			// Only handlers attached through document or window are
			// tracked: the listeners of a component's elements are
			// collected with the component.
			callee, ok := node.Callee.(*ast.MemberExpression)
			if !ok || callee.Computed {
				return
			}
			method, ok := identifierName(callee.Property)
			if !ok || !isEventListenerMethodName(method) {
				return
			}
			if root, ok := expressionRootNode(callee).(*ast.Identifier); ok && isGlobalIdentifier(root, s) && (root.Name == "window" || root.Name == "document") {
				reportListenerLeak(node, method)
			}
		},
	}
}

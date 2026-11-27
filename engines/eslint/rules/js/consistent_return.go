package js

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// upperCaseFirst ports upperCaseFirst of lib/shared/string-utils.js.
func upperCaseFirst(s string) string {
	r, size := utf8.DecodeRuneInString(s)
	if size == 0 {
		return s
	}
	return strings.ToUpper(string(r)) + s[size:]
}

// isES5Constructor reports whether a function's name starts with an
// uppercase letter.
func isES5Constructor(node ast.Node) bool {
	id, ok := astutils.FunctionID(node).(*ast.Identifier)
	if !ok {
		return false
	}
	r, _ := utf8.DecodeRuneInString(id.Name)
	return r != unicode.ToLower(r)
}

func isClassConstructor(node ast.Node) bool {
	return isConstructorFunction(node)
}

// consistentReturn ports consistent-return.
func consistentReturn(ctx *linter.RuleContext) linter.Listeners {
	treatUndefinedAsUnspecified, _ := ctx.ObjectOption(0)["treatUndefinedAsUnspecified"].(bool)
	sc := ctx.SourceCode
	type funcInfo struct {
		upper                     *funcInfo
		hasReturn, hasReturnValue bool
		messageID                 string
		data                      map[string]any
		node                      ast.Node
		currentSegments           *segmentSet
	}
	var info *funcInfo
	checkLastSegment := func(node ast.Node) {
		if !info.hasReturnValue || !info.currentSegments.anyReachable() || isES5Constructor(node) || isClassConstructor(node) {
			return
		}
		var loc *linter.ReportLoc
		name := ""
		parent := node.GetParent()
		switch {
		case node.Type() == "Program":
			loc = linter.LocAt(ast.Position{Line: 1, Column: 0})
			name = "program"
		case node.Type() == "ArrowFunctionExpression":
			loc = linter.LocOf(sc.GetTokenBefore(astutils.FunctionBody(node), linter.Filter(astutils.IsArrowToken)).Loc)
		case parent.Type() == "MethodDefinition":
			loc = linter.LocOf(parent.(*ast.MethodDefinition).Key.GetLoc())
		case parent.Type() == "Property" && parent.(*ast.Property).Method:
			loc = linter.LocOf(parent.(*ast.Property).Key.GetLoc())
		default:
			if id := astutils.FunctionID(node); id != nil {
				loc = linter.LocOf(id.GetLoc())
			} else {
				loc = linter.LocOf(sc.GetFirstToken(node).Loc)
			}
		}
		if name == "" {
			name = astutils.GetFunctionNameWithKind(node)
		}
		ctx.Report(linter.ReportDescriptor{Node: node, Loc: loc, MessageID: "missingReturn", Data: map[string]any{"name": name}})
	}
	return linter.Listeners{
		"onCodePathStart": func(_ *codepath.CodePath, node ast.Node) {
			info = &funcInfo{upper: info, node: node, currentSegments: &segmentSet{}}
		},
		"onCodePathEnd":                     func() { info = info.upper },
		"onUnreachableCodePathSegmentStart": func(s *codepath.CodePathSegment) { info.currentSegments.add(s) },
		"onUnreachableCodePathSegmentEnd":   func(s *codepath.CodePathSegment) { info.currentSegments.delete(s) },
		"onCodePathSegmentStart":            func(s *codepath.CodePathSegment) { info.currentSegments.add(s) },
		"onCodePathSegmentEnd":              func(s *codepath.CodePathSegment) { info.currentSegments.delete(s) },
		"ReturnStatement": func(n ast.Node) {
			argument := n.(*ast.ReturnStatement).Argument
			hasReturnValue := argument != nil
			if treatUndefinedAsUnspecified && hasReturnValue {
				hasReturnValue = !astutils.IsSpecificID(argument, "undefined") && !isVoidExpression(argument)
			}
			if !info.hasReturn {
				info.hasReturn = true
				info.hasReturnValue = hasReturnValue
				info.messageID = "unexpectedReturnValue"
				if hasReturnValue {
					info.messageID = "missingReturnValue"
				}
				name := "Program"
				if info.node.Type() != "Program" {
					name = upperCaseFirst(astutils.GetFunctionNameWithKind(info.node))
				}
				info.data = map[string]any{"name": name}
			} else if info.hasReturnValue != hasReturnValue {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: info.messageID, Data: info.data})
			}
		},
		"Program:exit":                 checkLastSegment,
		"FunctionDeclaration:exit":     checkLastSegment,
		"FunctionExpression:exit":      checkLastSegment,
		"ArrowFunctionExpression:exit": checkLastSegment,
	}
}

// noConstructorReturn ports no-constructor-return.
func noConstructorReturn(ctx *linter.RuleContext) linter.Listeners {
	var stack []ast.Node
	return linter.Listeners{
		"onCodePathStart": func(_ *codepath.CodePath, node ast.Node) { stack = append(stack, node) },
		"onCodePathEnd":   func() { stack = stack[:len(stack)-1] },
		"ReturnStatement": func(n ast.Node) {
			last := stack[len(stack)-1]
			if last.GetParent() == nil {
				return
			}
			if m, ok := last.GetParent().(*ast.MethodDefinition); ok && m.Kind == "constructor" && n.(*ast.ReturnStatement).Argument != nil {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "unexpected"})
			}
		},
	}
}

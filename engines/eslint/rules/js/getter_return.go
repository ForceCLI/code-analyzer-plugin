package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// propertyKind returns the kind of a Property or MethodDefinition.
func propertyKind(node ast.Node) string {
	switch p := node.(type) {
	case *ast.Property:
		return p.Kind
	case *ast.MethodDefinition:
		return p.Kind
	}
	return ""
}

func parentTypeIs(node ast.Node, typ string) bool {
	return node != nil && node.GetParent() != nil && node.GetParent().Type() == typ
}

// getterReturn ports getter-return.
func getterReturn(ctx *linter.RuleContext) linter.Listeners {
	allowImplicit, _ := ctx.ObjectOption(0)["allowImplicit"].(bool)
	sc := ctx.SourceCode
	type funcInfo struct {
		upper           *funcInfo
		hasReturn       bool
		shouldCheck     bool
		node            ast.Node
		currentSegments *segmentSet
	}
	info := &funcInfo{currentSegments: &segmentSet{}}

	isGetter := func(node ast.Node) bool {
		if node.Type() != "FunctionExpression" && node.Type() != "ArrowFunctionExpression" {
			return false
		}
		if astutils.FunctionBody(node).Type() != "BlockStatement" {
			return false
		}
		parent := node.GetParent()
		if propertyKind(parent) == "get" {
			return true
		}
		prop, ok := parent.(*ast.Property)
		if !ok {
			return false
		}
		if name, named := astutils.GetStaticPropertyName(prop); !named || name != "get" || !parentTypeIs(prop, "ObjectExpression") {
			return false
		}
		object := prop.GetParent()
		if call, ok := object.GetParent().(*ast.CallExpression); ok {
			if astutils.IsSpecificMemberAccess(call.Callee, "Object", "defineProperty") ||
				astutils.IsSpecificMemberAccess(call.Callee, "Reflect", "defineProperty") {
				return true
			}
		}
		outer := object.GetParent()
		if outer.Type() == "Property" && parentTypeIs(outer, "ObjectExpression") {
			if call, ok := outer.GetParent().GetParent().(*ast.CallExpression); ok {
				return astutils.IsSpecificMemberAccess(call.Callee, "Object", "defineProperties") ||
					astutils.IsSpecificMemberAccess(call.Callee, "Object", "create")
			}
		}
		return false
	}
	checkLastSegment := func(node ast.Node) {
		if info.shouldCheck && info.currentSegments.anyReachable() {
			messageID := "expected"
			if info.hasReturn {
				messageID = "expectedAlways"
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(astutils.GetFunctionHeadLoc(node, sc)),
				MessageID: messageID,
				Data:      map[string]any{"name": astutils.GetFunctionNameWithKind(info.node)},
			})
		}
	}
	return linter.Listeners{
		"onCodePathStart": func(_ *codepath.CodePath, node ast.Node) {
			info = &funcInfo{upper: info, shouldCheck: isGetter(node), node: node, currentSegments: &segmentSet{}}
		},
		"onCodePathEnd": func() { info = info.upper },
		"onUnreachableCodePathSegmentStart": func(s *codepath.CodePathSegment) {
			info.currentSegments.add(s)
		},
		"onUnreachableCodePathSegmentEnd": func(s *codepath.CodePathSegment) {
			info.currentSegments.delete(s)
		},
		"onCodePathSegmentStart": func(s *codepath.CodePathSegment) { info.currentSegments.add(s) },
		"onCodePathSegmentEnd":   func(s *codepath.CodePathSegment) { info.currentSegments.delete(s) },
		"ReturnStatement": func(n ast.Node) {
			if !info.shouldCheck {
				return
			}
			info.hasReturn = true
			if !allowImplicit && n.(*ast.ReturnStatement).Argument == nil {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "expected", Data: map[string]any{"name": astutils.GetFunctionNameWithKind(info.node)}})
			}
		},
		"FunctionExpression:exit":      checkLastSegment,
		"ArrowFunctionExpression:exit": checkLastSegment,
	}
}

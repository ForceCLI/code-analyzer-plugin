package importplugin

import (
	"fmt"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// newlineContains ports containsNodeOrEqual.
func newlineContains(outer, inner ast.Node) bool {
	o, i := outer.GetRange(), inner.GetRange()
	return o[0] <= i[0] && o[1] >= i[1]
}

// newlineDecorated returns the first decorator of a class declaration
// that has decorators.
func newlineDecorated(node ast.Node) (ast.Node, bool) {
	class, ok := node.(*ast.ClassDeclaration)
	if !ok || len(class.Decorators) == 0 {
		return nil, false
	}
	return class.Decorators[0], true
}

// importNewlineAfterImport ports rules/newline-after-import.js.
func importNewlineAfterImport(ctx *linter.RuleContext) linter.Listeners {
	count := 1
	exactCount := false
	considerComments := false
	options := ctx.ObjectOption(0)
	if v, ok := options["count"].(float64); ok {
		count = int(v)
	}
	if v, ok := options["exactCount"].(bool); ok {
		exactCount = v
	}
	if v, ok := options["considerComments"].(bool); ok {
		considerComments = v
	}
	sc := ctx.SourceCode
	level := 0
	var requireCalls []ast.Node

	report := func(node ast.Node, lineDifference int, kind string) {
		expected := count + 1
		column := node.GetLoc().Start.Column
		if node.GetLoc().Start.Line != node.GetLoc().End.Line {
			column = 0
		}
		plural := ""
		if count > 1 {
			plural = "s"
		}
		descriptor := linter.ReportDescriptor{
			Loc:     linter.LocAt(ast.Position{Line: node.GetLoc().End.Line, Column: column}),
			Message: fmt.Sprintf("Expected %d empty line%s after %s statement not followed by another %s.", count, plural, kind, kind),
		}
		if !(exactCount && expected < lineDifference) {
			descriptor.Fix = func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.InsertTextAfter(node, strings.Repeat("\n", expected-lineDifference)))
			}
		}
		ctx.Report(descriptor)
	}
	checkForNewLine := func(node, nextNode ast.Node, kind string) {
		switch next := nextNode.(type) {
		case *ast.ExportDefaultDeclaration:
			if decorator, ok := newlineDecorated(next.Declaration); ok {
				nextNode = decorator
			}
		case *ast.ExportNamedDeclaration:
			if decorator, ok := newlineDecorated(next.Declaration); ok {
				nextNode = decorator
			}
		default:
			if decorator, ok := newlineDecorated(nextNode); ok {
				nextNode = decorator
			}
		}
		lineDifference := nextNode.GetLoc().Start.Line - node.GetLoc().End.Line
		expected := count + 1
		if lineDifference < expected || exactCount && lineDifference != expected {
			report(node, lineDifference, kind)
		}
	}
	commentAfterImport := func(node ast.Node, comment *linter.Token, kind string) {
		lineDifference := comment.Loc.Start.Line - node.GetLoc().End.Line
		if lineDifference < count+1 {
			report(node, lineDifference, kind)
		}
	}
	// nextComment ports parent.comments.find(...): the comments of the
	// Program, which other parents do not have.
	nextComment := func(parent ast.Node, endLine int) *linter.Token {
		if _, ok := parent.(*ast.Program); !ok || !considerComments {
			return nil
		}
		for _, c := range sc.GetAllComments() {
			if c.Loc.Start.Line >= endLine && c.Loc.Start.Line <= endLine+count+1 {
				return c
			}
		}
		return nil
	}
	checkImport := func(node ast.Node) {
		parent := nodeParent(node)
		if parent == nil {
			return
		}
		body, ok := nodeBody(parent)
		if !ok {
			return
		}
		position := -1
		for i, n := range body {
			if n == node {
				position = i
				break
			}
		}
		var nextNode ast.Node
		if position+1 < len(body) {
			nextNode = body[position+1]
		}
		if comment := nextComment(parent, node.GetLoc().End.Line); comment != nil {
			commentAfterImport(node, comment, "import")
		} else if nextNode != nil && nextNode.Type() != "ImportDeclaration" && nextNode.Type() != "TSImportEqualsDeclaration" {
			checkForNewLine(node, nextNode, "import")
		}
	}
	increment := func(ast.Node) { level++ }
	decrement := func(ast.Node) { level-- }
	return linter.Listeners{
		"ImportDeclaration":         checkImport,
		"TSImportEqualsDeclaration": checkImport,
		"CallExpression": func(n ast.Node) {
			if isStaticRequire(n) && level == 0 {
				requireCalls = append(requireCalls, n)
			}
		},
		"Program:exit": func(n ast.Node) {
			scopeBody := n.(*ast.Program).Body
			for index, node := range requireCalls {
				position := -1
				for i, statement := range scopeBody {
					if newlineContains(statement, node) {
						position = i
						break
					}
				}
				if position < 0 {
					continue
				}
				statement := scopeBody[position]
				var nextStatement, nextRequireCall ast.Node
				if position+1 < len(scopeBody) {
					nextStatement = scopeBody[position+1]
				}
				if index+1 < len(requireCalls) {
					nextRequireCall = requireCalls[index+1]
				}
				if nextRequireCall != nil && newlineContains(statement, nextRequireCall) {
					continue
				}
				if nextStatement != nil && (nextRequireCall == nil || !newlineContains(nextStatement, nextRequireCall)) {
					if comment := nextComment(nodeParent(statement), node.GetLoc().End.Line); comment != nil {
						commentAfterImport(statement, comment, "require")
					} else {
						checkForNewLine(statement, nextStatement, "require")
					}
				}
			}
		},
		"FunctionDeclaration":          increment,
		"FunctionExpression":           increment,
		"ArrowFunctionExpression":      increment,
		"BlockStatement":               increment,
		"ObjectExpression":             increment,
		"Decorator":                    increment,
		"FunctionDeclaration:exit":     decrement,
		"FunctionExpression:exit":      decrement,
		"ArrowFunctionExpression:exit": decrement,
		"BlockStatement:exit":          decrement,
		"ObjectExpression:exit":        decrement,
		"Decorator:exit":               decrement,
	}
}

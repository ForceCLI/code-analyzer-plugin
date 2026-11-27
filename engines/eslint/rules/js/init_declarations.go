package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func isForLoop(block ast.Node) bool {
	switch block.Type() {
	case "ForInStatement", "ForOfStatement", "ForStatement":
		return true
	}
	return false
}

// initDeclarations ports init-declarations.
func initDeclarations(ctx *linter.RuleContext) linter.Listeners {
	mode, _ := ctx.Option(0).(string)
	if mode == "" {
		mode = "always"
	}
	ignoreForLoopInit, _ := ctx.ObjectOption(1)["ignoreForLoopInit"].(bool)
	isInitialized := func(node *ast.VariableDeclarator) bool {
		declaration := node.GetParent()
		block := declaration.GetParent()
		switch b := block.(type) {
		case *ast.ForStatement:
			return b.Init == declaration
		case *ast.ForInStatement:
			return b.Left == declaration
		case *ast.ForOfStatement:
			return b.Left == declaration
		}
		return node.Init != nil
	}
	insideDeclaredNamespace := false
	return linter.Listeners{
		"TSModuleDeclaration": func(node ast.Node) {
			if boolProp(node, "declare") {
				insideDeclaredNamespace = true
			}
		},
		"TSModuleDeclaration:exit": func(node ast.Node) {
			if boolProp(node, "declare") {
				insideDeclaredNamespace = false
			}
		},
		"VariableDeclaration:exit": func(n ast.Node) {
			node := n.(*ast.VariableDeclaration)
			if node.Declare || insideDeclaredNamespace {
				return
			}
			for _, d := range node.Declarations {
				declaration := d.(*ast.VariableDeclarator)
				initialized := isInitialized(declaration)
				isIgnoredForLoop := ignoreForLoopInit && isForLoop(node.GetParent())
				messageID := ""
				if mode == "always" && !initialized {
					messageID = "initialized"
				} else if mode == "never" && node.Kind != "const" && node.Kind != "using" && node.Kind != "await using" && initialized && !isIgnoredForLoop {
					messageID = "notInitialized"
				}
				if id, ok := declaration.ID.(*ast.Identifier); ok && messageID != "" {
					ctx.Report(linter.ReportDescriptor{Node: declaration, MessageID: messageID, Data: map[string]any{"idName": id.Name}})
				}
			}
		},
	}
}

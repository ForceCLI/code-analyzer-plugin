package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("init-declarations", initDeclarations) }

// initDeclarations ports init-declarations. Upstream runs ESLint's
// init-declarations with a context whose report narrows the location of
// uninitialized declarators to the name; the Go core rule cannot take
// such a context, so its VariableDeclaration:exit listener is ported here
// with that location. As upstream, the core rule's TSModuleDeclaration
// listeners are not used.
func initDeclarations(ctx *linter.RuleContext) linter.Listeners {
	mode, _ := ctx.Option(0).(string)
	if mode == "" {
		mode = "always"
	}
	ignoreForLoopInit, _ := ctx.ObjectOption(1)["ignoreForLoopInit"].(bool)
	isInitialized := func(node *ast.VariableDeclarator) bool {
		declaration := node.GetParent()
		switch b := declaration.GetParent().(type) {
		case *ast.ForStatement:
			return b.Init == declaration
		case *ast.ForInStatement:
			return b.Left == declaration
		case *ast.ForOfStatement:
			return b.Left == declaration
		}
		return node.Init != nil
	}
	isForLoop := func(node ast.Node) bool {
		switch node.Type() {
		case "ForInStatement", "ForOfStatement", "ForStatement":
			return true
		}
		return false
	}
	isAncestorNamespaceDeclared := func(node ast.Node) bool {
		for a := node.GetParent(); a != nil; a = a.GetParent() {
			if m, ok := a.(*ast.TSModuleDeclaration); ok && m.Declare {
				return true
			}
		}
		return false
	}
	return linter.Listeners{
		"VariableDeclaration:exit": func(n ast.Node) {
			node := n.(*ast.VariableDeclaration)
			if mode == "always" && (node.Declare || isAncestorNamespaceDeclared(node)) {
				return
			}
			if node.Declare {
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
				id, ok := declaration.ID.(*ast.Identifier)
				if !ok || messageID == "" {
					continue
				}
				report := linter.ReportDescriptor{Node: declaration, MessageID: messageID, Data: map[string]any{"idName": id.Name}}
				if declaration.Init == nil {
					start := declaration.Loc.Start
					report.Loc = &linter.ReportLoc{Start: start, End: &ast.Position{Line: start.Line, Column: start.Column + jsvalue.UTF16Len(id.Name)}}
				}
				ctx.Report(report)
			}
		},
	}
}

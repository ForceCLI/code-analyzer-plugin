package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// oneVar ports one-var.
func oneVar(ctx *linter.RuleContext) linter.Listeners {
	type kindOptions struct{ uninitialized, initialized string }
	options := map[string]*kindOptions{}
	separateRequires := false
	keys := []string{"var", "let", "const", "using", "awaitUsing"}
	switch mode := ctx.Option(0).(type) {
	case map[string]any:
		separateRequires, _ = mode["separateRequires"].(bool)
		for _, k := range keys {
			s, _ := mode[k].(string)
			options[k] = &kindOptions{uninitialized: s, initialized: s}
		}
		if v, ok := mode["uninitialized"]; ok {
			s, _ := v.(string)
			for _, k := range keys {
				options[k].uninitialized = s
			}
		}
		if v, ok := mode["initialized"]; ok {
			s, _ := v.(string)
			for _, k := range keys {
				options[k].initialized = s
			}
		}
	default:
		s, _ := mode.(string)
		if s == "" {
			s = "always"
		}
		for _, k := range keys {
			options[k] = &kindOptions{uninitialized: s, initialized: s}
		}
	}
	sc := ctx.SourceCode
	type scopeState struct{ initialized, uninitialized, required bool }
	type blockState map[string]*scopeState
	var functionStack []*scopeState
	var blockStack []blockState
	startBlock := func(ast.Node) {
		blockStack = append(blockStack, blockState{"let": {}, "const": {}, "using": {}, "awaitUsing": {}})
	}
	startFunction := func(node ast.Node) {
		functionStack = append(functionStack, &scopeState{})
		startBlock(node)
	}
	endBlock := func(ast.Node) { blockStack = blockStack[:len(blockStack)-1] }
	endFunction := func(node ast.Node) {
		functionStack = functionStack[:len(functionStack)-1]
		endBlock(node)
	}
	isRequire := func(d ast.Node) bool {
		decl := d.(*ast.VariableDeclarator)
		call, ok := decl.Init.(*ast.CallExpression)
		return ok && nameOf(call.Callee) == jsName{"require", true}
	}
	someRequire := func(declarations []ast.Node) bool {
		for _, d := range declarations {
			if isRequire(d) {
				return true
			}
		}
		return false
	}
	everyRequire := func(declarations []ast.Node) bool {
		for _, d := range declarations {
			if !isRequire(d) {
				return false
			}
		}
		return true
	}
	countDeclarations := func(declarations []ast.Node) (uninitialized, initialized int) {
		for _, d := range declarations {
			if d.(*ast.VariableDeclarator).Init == nil {
				uninitialized++
			} else {
				initialized++
			}
		}
		return
	}
	getCurrentScope := func(key string) *scopeState {
		if key == "var" {
			return functionStack[len(functionStack)-1]
		}
		return blockStack[len(blockStack)-1][key]
	}
	recordTypes := func(key string, declarations []ast.Node, current *scopeState) {
		for _, d := range declarations {
			if d.(*ast.VariableDeclarator).Init == nil {
				if options[key].uninitialized == "always" {
					current.uninitialized = true
				}
			} else if options[key].initialized == "always" {
				if separateRequires && isRequire(d) {
					current.required = true
				} else {
					current.initialized = true
				}
			}
		}
	}
	hasOnlyOneStatement := func(key string, declarations []ast.Node) bool {
		uninitialized, initialized := countDeclarations(declarations)
		current := getCurrentScope(key)
		hasRequires := someRequire(declarations)
		o := options[key]
		if o.uninitialized == "always" && o.initialized == "always" && (current.uninitialized || current.initialized) && !hasRequires {
			return false
		}
		if uninitialized > 0 && o.uninitialized == "always" && current.uninitialized {
			return false
		}
		if initialized > 0 && o.initialized == "always" && current.initialized && !hasRequires {
			return false
		}
		if current.required && hasRequires {
			return false
		}
		recordTypes(key, declarations, current)
		return true
	}
	statementList := func(node ast.Node) []ast.Node {
		if node == nil {
			return nil
		}
		v, _ := node.Prop("body")
		list, _ := v.([]ast.Node)
		return list
	}
	joinDeclarations := func(declarations []ast.Node) func(*linter.RuleFixer) []linter.Fix {
		declaration := declarations[0]
		statement := declaration.GetParent()
		body := statementList(statement.GetParent())
		currentIndex := -1
		for i, n := range body {
			if n.GetRange()[0] == statement.GetRange()[0] {
				currentIndex = i
				break
			}
		}
		var previousNode ast.Node
		if currentIndex >= 1 {
			previousNode = body[currentIndex-1]
		}
		return func(f *linter.RuleFixer) []linter.Fix {
			kind := statement.(*ast.VariableDeclaration).Kind
			if previousNode == nil || stringProp(previousNode, "kind") != kind {
				return nil
			}
			typeToken := sc.GetFirstToken(statement)
			beforeType := sc.GetTokenBefore(typeToken)
			var fixes []linter.Fix
			if beforeType.Value == ";" {
				fixes = append(fixes, f.ReplaceText(beforeType, ","))
			} else {
				fixes = append(fixes, f.InsertTextAfter(beforeType, ","))
			}
			if kind == "await using" {
				fixes = append(fixes, f.Remove(sc.GetTokenAfter(typeToken)))
			}
			return append(fixes, f.ReplaceText(typeToken, ""))
		}
	}
	splitDeclarations := func(declaration *ast.VariableDeclaration) func(*linter.RuleFixer) []linter.Fix {
		parent := declaration.GetParent()
		var listMember ast.Node = declaration
		if parent.Type() == "ExportNamedDeclaration" {
			listMember = parent
		}
		if !astutils.StatementListParents[listMember.GetParent().Type()] {
			return nil
		}
		return func(f *linter.RuleFixer) []linter.Fix {
			var fixes []linter.Fix
			exportPlacement := ""
			if parent.Type() == "ExportNamedDeclaration" {
				exportPlacement = "export "
			}
			for _, declarator := range declaration.Declarations {
				tokenAfterDeclarator := sc.GetTokenAfter(declarator)
				if tokenAfterDeclarator == nil || tokenAfterDeclarator.Value != "," {
					continue
				}
				afterComma := sc.GetTokenAfter(tokenAfterDeclarator, linter.IncludeComments())
				// A declarator right after the comma, as in `var a,b`.
				if afterComma.Range[0] == tokenAfterDeclarator.Range[1] {
					fixes = append(fixes, f.ReplaceText(tokenAfterDeclarator, "; "+exportPlacement+declaration.Kind+" "))
					continue
				}
				// A line break or comments after the comma are kept.
				if afterComma.Loc.Start.Line > tokenAfterDeclarator.Loc.End.Line || afterComma.Type == "Line" || afterComma.Type == "Block" {
					lastComment := afterComma
					for lastComment.Type == "Line" || lastComment.Type == "Block" {
						lastComment = sc.GetTokenAfter(lastComment, linter.IncludeComments())
					}
					fixes = append(fixes, f.ReplaceTextRange(ast.Range{tokenAfterDeclarator.Range[0], lastComment.Range[0]},
						";"+sc.Slice(tokenAfterDeclarator.Range[1], lastComment.Range[0])+exportPlacement+declaration.Kind+" "))
					continue
				}
				fixes = append(fixes, f.ReplaceText(tokenAfterDeclarator, "; "+exportPlacement+declaration.Kind))
			}
			return fixes
		}
	}
	checkVariableDeclaration := func(n ast.Node) {
		node := n.(*ast.VariableDeclaration)
		parent := node.GetParent()
		typ := node.Kind
		key := typ
		if typ == "await using" {
			key = "awaitUsing"
		}
		o := options[key]
		if o == nil {
			return
		}
		declarations := node.Declarations
		uninitialized, initialized := countDeclarations(declarations)
		mixedRequires := someRequire(declarations) && !everyRequire(declarations)
		report := func(messageID string, fix func(*linter.RuleFixer) []linter.Fix) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"type": typ}, Fix: fix})
		}
		if o.initialized == "always" && separateRequires && mixedRequires {
			report("splitRequires", nil)
		}
		nodeIndex := 0
		for i, s := range statementList(parent) {
			if s == ast.Node(node) {
				nodeIndex = i
				break
			}
		}
		if nodeIndex > 0 {
			previousNode, isPreviousNodeDeclaration := statementList(parent)[nodeIndex-1].(*ast.VariableDeclaration)
			if isPreviousNodeDeclaration && previousNode.Kind == typ {
				withPrevious := append(append([]ast.Node(nil), declarations...), previousNode.Declarations...)
				if !(someRequire(withPrevious) && !everyRequire(withPrevious)) {
					previousUninitialized, previousInitialized := countDeclarations(previousNode.Declarations)
					switch {
					case o.initialized == "consecutive" && o.uninitialized == "consecutive":
						report("combine", joinDeclarations(declarations))
					case o.initialized == "consecutive" && initialized > 0 && previousInitialized > 0:
						report("combineInitialized", joinDeclarations(declarations))
					case o.uninitialized == "consecutive" && uninitialized > 0 && previousUninitialized > 0:
						report("combineUninitialized", joinDeclarations(declarations))
					}
				}
			}
		}
		if !hasOnlyOneStatement(key, declarations) {
			if o.initialized == "always" && o.uninitialized == "always" {
				report("combine", joinDeclarations(declarations))
			} else {
				if o.initialized == "always" && initialized > 0 {
					report("combineInitialized", joinDeclarations(declarations))
				}
				if o.uninitialized == "always" && uninitialized > 0 {
					if (parent.Type() == "ForInStatement" || parent.Type() == "ForOfStatement") && nodeProp(parent, "left") == ast.Node(node) {
						return
					}
					report("combineUninitialized", joinDeclarations(declarations))
				}
			}
		}
		if f, ok := parent.(*ast.ForStatement); !ok || f.Init != ast.Node(node) {
			if uninitialized+initialized > 1 {
				switch {
				case o.initialized == "never" && o.uninitialized == "never":
					report("split", splitDeclarations(node))
				case o.initialized == "never" && initialized > 0:
					report("splitInitialized", splitDeclarations(node))
				case o.uninitialized == "never" && uninitialized > 0:
					report("splitUninitialized", splitDeclarations(node))
				}
			}
		}
	}
	return linter.Listeners{
		"Program":                      startFunction,
		"FunctionDeclaration":          startFunction,
		"FunctionExpression":           startFunction,
		"ArrowFunctionExpression":      startFunction,
		"StaticBlock":                  startFunction,
		"BlockStatement":               startBlock,
		"ForStatement":                 startBlock,
		"ForInStatement":               startBlock,
		"ForOfStatement":               startBlock,
		"SwitchStatement":              startBlock,
		"VariableDeclaration":          checkVariableDeclaration,
		"ForStatement:exit":            endBlock,
		"ForOfStatement:exit":          endBlock,
		"ForInStatement:exit":          endBlock,
		"SwitchStatement:exit":         endBlock,
		"BlockStatement:exit":          endBlock,
		"Program:exit":                 endFunction,
		"FunctionDeclaration:exit":     endFunction,
		"FunctionExpression:exit":      endFunction,
		"ArrowFunctionExpression:exit": endFunction,
		"StaticBlock:exit":             endFunction,
	}
}

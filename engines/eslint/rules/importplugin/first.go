package importplugin

import (
	"strings"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// firstImportValue ports getImportValue.
func firstImportValue(node ast.Node) string {
	switch n := node.(type) {
	case *ast.ImportDeclaration:
		v, _ := literalValue(n.Source)
		return v
	case *ast.TSImportEqualsDeclaration:
		v, _ := n.ModuleReference.Prop("expression")
		expression, _ := v.(ast.Node)
		s, _ := literalValue(expression)
		return s
	}
	return "undefined"
}

// firstIsPossibleDirective ports isPossibleDirective.
func firstIsPossibleDirective(node ast.Node) bool {
	statement, ok := node.(*ast.ExpressionStatement)
	if !ok {
		return false
	}
	_, isString := literalValue(statement.Expression)
	return isString
}

type firstErrorInfo struct {
	node  ast.Node
	start int
	end   int
}

// importFirst ports rules/first.js.
func importFirst(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Program": func(n ast.Node) {
			body := n.(*ast.Program).Body
			absoluteFirst := ctx.Option(0) == "absolute-first"
			const message = "Import in body of module; reorder to top."
			sc := ctx.SourceCode
			nonImportCount := 0
			anyExpressions := false
			anyRelative := false
			var lastLegalImp ast.Node
			var errorInfos []firstErrorInfo
			shouldSort := true
			lastSortNodesIndex := 0
			for index, node := range body {
				if !anyExpressions && firstIsPossibleDirective(node) {
					continue
				}
				anyExpressions = true
				_, isImport := node.(*ast.ImportDeclaration)
				_, isImportEquals := node.(*ast.TSImportEqualsDeclaration)
				if !isImport && !isImportEquals {
					nonImportCount++
					continue
				}
				if absoluteFirst {
					if strings.HasPrefix(firstImportValue(node), ".") {
						anyRelative = true
					} else if anyRelative {
						var reported ast.Node
						if d, ok := node.(*ast.ImportDeclaration); ok {
							reported = d.Source
						} else {
							reported = node.(*ast.TSImportEqualsDeclaration).ModuleReference
						}
						ctx.Report(linter.ReportDescriptor{Node: reported, Message: "Absolute imports should come before relative imports."})
					}
				}
				if nonImportCount > 0 {
					for _, variable := range sc.GetDeclaredVariables(node) {
						if !shouldSort {
							break
						}
						for _, reference := range variable.References {
							if reference.Identifier.GetRange()[0] < node.GetRange()[1] {
								shouldSort = false
								break
							}
						}
					}
					if shouldSort {
						lastSortNodesIndex = len(errorInfos)
					}
					errorInfos = append(errorInfos, firstErrorInfo{node: node, start: body[index-1].GetRange()[1], end: node.GetRange()[1]})
				} else {
					lastLegalImp = node
				}
			}
			if len(errorInfos) == 0 {
				return
			}
			for index, info := range errorInfos {
				descriptor := linter.ReportDescriptor{Node: info.node, Message: message}
				if index < lastSortNodesIndex {
					node := info.node
					descriptor.Fix = func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextAfter(node, ""))
					}
				} else if index == lastSortNodesIndex {
					sortNodes := errorInfos[:lastSortNodesIndex+1]
					descriptor.Fix = func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(firstSortFix(f, sc, body, lastLegalImp, sortNodes))
					}
				}
				ctx.Report(descriptor)
			}
		},
	}
}

// firstSortFix builds the fix that moves the imports of sortNodes after
// the last import that precedes every other statement (or before the
// first statement), as one replacement from the start of the text.
func firstSortFix(f *linter.RuleFixer, sc *linter.SourceCode, body []ast.Node, lastLegalImp ast.Node, sortNodes []firstErrorInfo) linter.Fix {
	var removeFixers []linter.Fix
	for _, info := range sortNodes {
		removeFixers = append(removeFixers, f.RemoveRange(ast.Range{info.start, info.end}))
	}
	rangeEnd := removeFixers[len(removeFixers)-1].Range[1]
	var insert strings.Builder
	for _, info := range sortNodes {
		code := jsSlice(sc, info.start, info.end)
		if r, _ := utf8.DecodeRuneInString(code); code != "" && !jsvalue.IsWhiteSpaceOrLineTerminator(r) {
			insert.WriteString("\n" + code)
		} else {
			insert.WriteString(code)
		}
	}
	insertSourceCode := insert.String()
	if lastLegalImp == nil {
		leading := insertSourceCode[:len(insertSourceCode)-len(strings.TrimLeftFunc(insertSourceCode, jsvalue.IsWhiteSpaceOrLineTerminator))]
		insertSourceCode = jsvalue.Trim(insertSourceCode) + leading
	}
	var insertFixer linter.Fix
	if lastLegalImp != nil {
		insertFixer = f.InsertTextAfter(lastLegalImp, insertSourceCode)
	} else {
		insertFixer = f.InsertTextBefore(body[0], insertSourceCode)
	}
	fixers := append([]linter.Fix{insertFixer}, removeFixers...)
	var replace strings.Builder
	for i, fixer := range fixers {
		from := 0
		if i > 0 {
			from = fixers[i-1].Range[1]
		}
		replace.WriteString(jsSlice(sc, from, fixer.Range[0]) + fixer.Text)
	}
	return f.ReplaceTextRange(ast.Range{0, rangeEnd}, replace.String())
}

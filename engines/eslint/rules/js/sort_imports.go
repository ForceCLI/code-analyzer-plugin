package js

import (
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// sortedText returns the text of nodes, which are in source order, with
// the nodes sorted by name and the text between them kept in place.
func sortedText(sc *linter.SourceCode, nodes []ast.Node, name func(ast.Node) string) string {
	sorted := append([]ast.Node(nil), nodes...)
	sort.SliceStable(sorted, func(i, j int) bool { return jsvalue.CompareUTF16(name(sorted[i]), name(sorted[j])) < 0 })
	var b strings.Builder
	for i, n := range sorted {
		b.WriteString(sc.GetText(n))
		if i < len(nodes)-1 {
			b.WriteString(sc.Slice(nodes[i].GetRange()[1], nodes[i+1].GetRange()[0]))
		}
	}
	return b.String()
}

func localName(specifier ast.Node) string {
	v, _ := specifier.Prop("local")
	if id, ok := v.(*ast.Identifier); ok {
		return id.Name
	}
	return ""
}

// sortImports ports sort-imports.
func sortImports(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	ignoreCase := optionBool(options, "ignoreCase", false)
	ignoreDeclarationSort := optionBool(options, "ignoreDeclarationSort", false)
	ignoreMemberSort := optionBool(options, "ignoreMemberSort", false)
	allowSeparatedGroups := optionBool(options, "allowSeparatedGroups", false)
	var memberSyntaxSortOrder []string
	if list, ok := options["memberSyntaxSortOrder"].([]any); ok {
		for _, v := range list {
			s, _ := v.(string)
			memberSyntaxSortOrder = append(memberSyntaxSortOrder, s)
		}
	}
	sc := ctx.SourceCode
	var previous *ast.ImportDeclaration
	usedMemberSyntax := func(node *ast.ImportDeclaration) string {
		switch {
		case len(node.Specifiers) == 0:
			return "none"
		case node.Specifiers[0].Type() == "ImportNamespaceSpecifier":
			return "all"
		case len(node.Specifiers) == 1:
			return "single"
		}
		return "multiple"
	}
	groupIndex := func(node *ast.ImportDeclaration) int {
		syntax := usedMemberSyntax(node)
		for i, s := range memberSyntaxSortOrder {
			if s == syntax {
				return i
			}
		}
		return -1
	}
	firstLocalMemberName := func(node *ast.ImportDeclaration) string {
		if len(node.Specifiers) > 0 {
			return localName(node.Specifiers[0])
		}
		return ""
	}
	sortable := func(name string) string {
		if ignoreCase {
			return strings.ToLower(name)
		}
		return name
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			if !ignoreDeclarationSort {
				if previous != nil && allowSeparatedGroups && node.GetLoc().Start.Line-previous.GetLoc().End.Line-1 > 0 {
					previous = nil
				}
				if previous != nil {
					current, prev := groupIndex(node), groupIndex(previous)
					currentName, previousName := sortable(firstLocalMemberName(node)), sortable(firstLocalMemberName(previous))
					if current != prev {
						if current < prev {
							ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedSyntaxOrder", Data: map[string]any{"syntaxA": memberSyntaxSortOrder[current], "syntaxB": memberSyntaxSortOrder[prev]}})
						}
					} else if previousName != "" && currentName != "" && jsvalue.CompareUTF16(currentName, previousName) < 0 {
						ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "sortImportsAlphabetically"})
					}
				}
				previous = node
			}
			if ignoreMemberSort {
				return
			}
			var specifiers []ast.Node
			for _, s := range node.Specifiers {
				if s.Type() == "ImportSpecifier" {
					specifiers = append(specifiers, s)
				}
			}
			name := func(s ast.Node) string { return sortable(localName(s)) }
			firstUnsorted := -1
			for i := 1; i < len(specifiers); i++ {
				if jsvalue.CompareUTF16(name(specifiers[i-1]), name(specifiers[i])) > 0 {
					firstUnsorted = i
					break
				}
			}
			if firstUnsorted == -1 {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      specifiers[firstUnsorted],
				MessageID: "sortMembersAlphabetically",
				Data:      map[string]any{"memberName": localName(specifiers[firstUnsorted])},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					for _, s := range specifiers {
						if len(sc.GetCommentsBefore(s)) > 0 || len(sc.GetCommentsAfter(s)) > 0 {
							return nil
						}
					}
					r := ast.Range{specifiers[0].GetRange()[0], specifiers[len(specifiers)-1].GetRange()[1]}
					return linter.Fixes(f.ReplaceTextRange(r, sortedText(sc, specifiers, name)))
				},
			})
		},
	}
}

// sortVars ports sort-vars.
func sortVars(ctx *linter.RuleContext) linter.Listeners {
	ignoreCase := optionBool(ctx.ObjectOption(0), "ignoreCase", false)
	sc := ctx.SourceCode
	name := func(n ast.Node) string {
		s := n.(*ast.VariableDeclarator).ID.(*ast.Identifier).Name
		if ignoreCase {
			return strings.ToLower(s)
		}
		return s
	}
	return linter.Listeners{
		"VariableDeclaration": func(n ast.Node) {
			var declarations []ast.Node
			unfixable := false
			for _, d := range n.(*ast.VariableDeclaration).Declarations {
				decl := d.(*ast.VariableDeclarator)
				if decl.ID.Type() != "Identifier" {
					continue
				}
				declarations = append(declarations, decl)
				if decl.Init != nil && decl.Init.Type() != "Literal" {
					unfixable = true
				}
			}
			if len(declarations) == 0 {
				return
			}
			fixed := false
			memo := declarations[0]
			for _, decl := range declarations[1:] {
				if jsvalue.CompareUTF16(name(decl), name(memo)) >= 0 {
					memo = decl
					continue
				}
				giveFix := !unfixable && !fixed
				ctx.Report(linter.ReportDescriptor{
					Node:      decl,
					MessageID: "sortVars",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						if !giveFix {
							return nil
						}
						r := ast.Range{declarations[0].GetRange()[0], declarations[len(declarations)-1].GetRange()[1]}
						return linter.Fixes(f.ReplaceTextRange(r, sortedText(sc, declarations, name)))
					},
				})
				fixed = true
			}
		},
	}
}

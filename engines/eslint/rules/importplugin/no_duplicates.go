package importplugin

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func duplicatesIsPunctuator(t *linter.Token, value string) bool {
	return t != nil && t.Type == "Punctuator" && t.Value == value
}

// duplicatesDefaultImportName returns the local name of the default
// import of the declaration, or "" when it has none.
func duplicatesDefaultImportName(n *ast.ImportDeclaration) (string, bool) {
	for _, s := range n.Specifiers {
		if d, ok := s.(*ast.ImportDefaultSpecifier); ok {
			return idName(d.Local), true
		}
	}
	return "", false
}

func duplicatesHasNamespace(n *ast.ImportDeclaration) bool {
	for _, s := range n.Specifiers {
		if s.Type() == "ImportNamespaceSpecifier" {
			return true
		}
	}
	return false
}

func duplicatesHasSpecifiers(n *ast.ImportDeclaration) bool {
	for _, s := range n.Specifiers {
		if s.Type() == "ImportSpecifier" {
			return true
		}
	}
	return false
}

// duplicatesHasProblematicComments ports hasProblematicComments: a comment
// that ends on the line before the declaration or on its first line, a
// comment that starts on its last line after it, or a comment inside it
// outside the braces.
func duplicatesHasProblematicComments(n ast.Node, sc *linter.SourceCode) bool {
	loc := n.GetLoc()
	for _, c := range sc.GetCommentsBefore(n) {
		if c.Loc.End.Line >= loc.Start.Line-1 {
			return true
		}
	}
	for _, c := range sc.GetCommentsAfter(n) {
		if c.Loc.Start.Line == loc.End.Line {
			return true
		}
	}
	tokens := sc.GetTokens(n)
	openBrace, closeBrace := -1, -1
	for i, t := range tokens {
		if openBrace < 0 && duplicatesIsPunctuator(t, "{") {
			openBrace = i
		}
		if closeBrace < 0 && duplicatesIsPunctuator(t, "}") {
			closeBrace = i
		}
	}
	var some []*linter.Token
	if openBrace >= 0 && closeBrace >= 0 {
		if openBrace+1 > 1 {
			some = append(some, tokens[1:openBrace+1]...)
		}
		some = append(some, tokens[closeBrace+1:]...)
	} else if len(tokens) > 1 {
		some = tokens[1:]
	}
	for _, t := range some {
		if len(sc.GetCommentsBefore(t)) > 0 {
			return true
		}
	}
	return false
}

func duplicatesFindToken(tokens []*linter.Token, value string) *linter.Token {
	for _, t := range tokens {
		if duplicatesIsPunctuator(t, value) {
			return t
		}
	}
	return nil
}

type duplicatesSpecifier struct {
	importNode  *ast.ImportDeclaration
	identifiers []string
	isEmpty     bool
}

// duplicatesFix ports getFix: the fix that merges the other imports of a
// module into the first, or nil.
func duplicatesFix(first *ast.ImportDeclaration, rest []*ast.ImportDeclaration, sc *linter.SourceCode, preferInline bool) func(*linter.RuleFixer) []linter.Fix {
	if duplicatesHasProblematicComments(first, sc) || duplicatesHasNamespace(first) {
		return nil
	}
	var defaultImportNames []string
	addDefault := func(name string) {
		for _, existing := range defaultImportNames {
			if existing == name {
				return
			}
		}
		defaultImportNames = append(defaultImportNames, name)
	}
	for _, n := range append([]*ast.ImportDeclaration{first}, rest...) {
		if name, ok := duplicatesDefaultImportName(n); ok && name != "" {
			addDefault(name)
		}
	}
	if len(defaultImportNames) > 1 {
		return nil
	}
	var restWithoutComments []*ast.ImportDeclaration
	for _, n := range rest {
		if !duplicatesHasProblematicComments(n, sc) && !duplicatesHasNamespace(n) {
			restWithoutComments = append(restWithoutComments, n)
		}
	}
	var specifiers []duplicatesSpecifier
	for _, n := range restWithoutComments {
		tokens := sc.GetTokens(n)
		openBrace := duplicatesFindToken(tokens, "{")
		closeBrace := duplicatesFindToken(tokens, "}")
		if openBrace == nil || closeBrace == nil {
			continue
		}
		specifiers = append(specifiers, duplicatesSpecifier{
			importNode:  n,
			identifiers: strings.Split(sc.Slice(openBrace.Range[1], closeBrace.Range[0]), ","),
			isEmpty:     !duplicatesHasSpecifiers(n),
		})
	}
	var unnecessaryImports []*ast.ImportDeclaration
	for _, n := range restWithoutComments {
		if duplicatesHasSpecifiers(n) || duplicatesHasNamespace(n) {
			continue
		}
		moved := false
		for _, s := range specifiers {
			if s.importNode == n {
				moved = true
				break
			}
		}
		if !moved {
			unnecessaryImports = append(unnecessaryImports, n)
		}
	}
	_, firstHasDefault := duplicatesDefaultImportName(first)
	shouldAddDefault := !firstHasDefault && len(defaultImportNames) == 1
	shouldAddSpecifiers := len(specifiers) > 0
	shouldRemoveUnnecessary := len(unnecessaryImports) > 0
	if !shouldAddDefault && !shouldAddSpecifiers && !shouldRemoveUnnecessary {
		return nil
	}
	return func(fixer *linter.RuleFixer) []linter.Fix {
		tokens := sc.GetTokens(first)
		openBrace := duplicatesFindToken(tokens, "{")
		closeBrace := duplicatesFindToken(tokens, "}")
		firstToken := sc.GetFirstToken(first)
		defaultImportName := "undefined"
		if len(defaultImportNames) > 0 {
			defaultImportName = defaultImportNames[0]
		}
		firstHasTrailingComma := closeBrace != nil && duplicatesIsPunctuator(sc.GetTokenBefore(closeBrace), ",")
		firstIsEmpty := !duplicatesHasSpecifiers(first)
		existing := map[string]bool{}
		if !firstIsEmpty {
			for _, x := range strings.Split(sc.Slice(openBrace.Range[1], closeBrace.Range[0]), ",") {
				existing[jsTrim(x)] = true
			}
		}
		specifiersText := ""
		needsComma := !firstHasTrailingComma && !firstIsEmpty
		for _, specifier := range specifiers {
			kind, _ := specifier.importNode.Prop("importKind")
			isTypeSpecifier := kind == "type"
			specifierText := ""
			for _, cur := range specifier.identifiers {
				trimmed := jsTrim(cur)
				curWithType := cur
				if len(trimmed) > 0 && preferInline && isTypeSpecifier {
					curWithType = "type " + cur
				}
				if existing[trimmed] {
					continue
				}
				if len(specifierText) > 0 {
					specifierText += "," + curWithType
				} else {
					specifierText = curWithType
				}
				existing[trimmed] = true
			}
			if needsComma && !specifier.isEmpty && len(specifierText) > 0 {
				specifiersText += "," + specifierText
			} else {
				specifiersText += specifierText
			}
			if !specifier.isEmpty {
				needsComma = true
			}
		}
		var fixes []linter.Fix
		if kind, _ := first.Prop("importKind"); shouldAddSpecifiers && preferInline && kind == "type" {
			for _, t := range tokens {
				if t.Type == "Identifier" && t.Value == "type" {
					fixes = append(fixes, fixer.RemoveRange(ast.Range{t.Range[0], t.Range[1] + 1}))
					break
				}
			}
			// The set of the first import's names has the names added
			// from the other imports by then (upstream adds them to the
			// same Set).
			for _, t := range tokens {
				if existing[t.Value] {
					fixes = append(fixes, fixer.ReplaceTextRange(t.Range, "type "+t.Value))
				}
			}
		}
		switch {
		case shouldAddDefault && openBrace == nil && shouldAddSpecifiers:
			fixes = append(fixes, fixer.InsertTextAfter(firstToken, " "+defaultImportName+", {"+specifiersText+"} from"))
		case shouldAddDefault && openBrace == nil && !shouldAddSpecifiers:
			fixes = append(fixes, fixer.InsertTextAfter(firstToken, " "+defaultImportName+" from"))
		case shouldAddDefault && openBrace != nil && closeBrace != nil:
			fixes = append(fixes, fixer.InsertTextAfter(firstToken, " "+defaultImportName+","))
			if shouldAddSpecifiers {
				fixes = append(fixes, fixer.InsertTextBefore(closeBrace, specifiersText))
			}
		case !shouldAddDefault && openBrace == nil && shouldAddSpecifiers:
			if len(first.Specifiers) == 0 {
				fixes = append(fixes, fixer.InsertTextAfter(firstToken, " {"+specifiersText+"} from"))
			} else {
				fixes = append(fixes, fixer.InsertTextAfter(first.Specifiers[0], ", {"+specifiersText+"}"))
			}
		case !shouldAddDefault && openBrace != nil && closeBrace != nil:
			fixes = append(fixes, fixer.InsertTextBefore(closeBrace, specifiersText))
		}
		remove := func(n *ast.ImportDeclaration) {
			fixes = append(fixes, fixer.Remove(n))
			end := n.GetRange()[1]
			if end < sc.Length() && sc.Slice(end, end+1) == "\n" {
				fixes = append(fixes, fixer.RemoveRange(ast.Range{end, end + 1}))
			}
		}
		for _, s := range specifiers {
			remove(s.importNode)
		}
		for _, n := range unnecessaryImports {
			remove(n)
		}
		return fixes
	}
}

// jsTrim ports String.prototype.trim.
func jsTrim(s string) string {
	return strings.TrimFunc(s, isJSWhiteSpace)
}

func isJSWhiteSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

var duplicatesQueryPattern = regexp.MustCompile(`^([^?]*)\?((?s:.*))$`)

// importNoDuplicates ports rules/no-duplicates.js.
func importNoDuplicates(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	considerQueryString := jsTruthy(options["considerQueryString"])
	preferInline := jsTruthy(options["prefer-inline"])
	defaultResolver := func(sourcePath string) string {
		if p, _ := resolveForContext(sourcePath, ctx); p != "" {
			return p
		}
		return sourcePath
	}
	resolver := defaultResolver
	if considerQueryString {
		resolver = func(sourcePath string) string {
			parts := duplicatesQueryPattern.FindStringSubmatch(sourcePath)
			if parts == nil {
				return defaultResolver(sourcePath)
			}
			return defaultResolver(parts[1]) + "?" + parts[2]
		}
	}
	type importMaps struct {
		imported, nsImported, defaultTypesImported, namedTypesImported orderedMap[[]*ast.ImportDeclaration]
	}
	var parents []ast.Node
	moduleMaps := map[ast.Node]*importMaps{}
	importMapOf := func(n *ast.ImportDeclaration) *orderedMap[[]*ast.ImportDeclaration] {
		parent := n.GetParent()
		m, ok := moduleMaps[parent]
		if !ok {
			m = &importMaps{}
			moduleMaps[parent] = m
			parents = append(parents, parent)
		}
		if kind, _ := n.Prop("importKind"); !preferInline && kind == "type" {
			if len(n.Specifiers) > 0 && n.Specifiers[0].Type() == "ImportDefaultSpecifier" {
				return &m.defaultTypesImported
			}
			return &m.namedTypesImported
		}
		if !preferInline {
			for _, s := range n.Specifiers {
				if kind, _ := s.Prop("importKind"); kind == "type" {
					return &m.namedTypesImported
				}
			}
		}
		if duplicatesHasNamespace(n) {
			return &m.nsImported
		}
		return &m.imported
	}
	checkImports := func(imported *orderedMap[[]*ast.ImportDeclaration]) {
		for _, module := range imported.keys {
			nodes := imported.values[module]
			if len(nodes) <= 1 {
				continue
			}
			message := "'" + module + "' imported multiple times."
			first, rest := nodes[0], nodes[1:]
			ctx.Report(linter.ReportDescriptor{Node: first.Source, Message: message, Fix: duplicatesFix(first, rest, ctx.SourceCode, preferInline)})
			for _, n := range rest {
				ctx.Report(linter.ReportDescriptor{Node: n.Source, Message: message})
			}
		}
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			source, _ := literalValue(node.Source)
			resolvedPath := resolver(source)
			m := importMapOf(node)
			existing, _ := m.get(resolvedPath)
			m.set(resolvedPath, append(existing, node))
		},
		"Program:exit": func(ast.Node) {
			for _, parent := range parents {
				m := moduleMaps[parent]
				checkImports(&m.imported)
				checkImports(&m.nsImported)
				checkImports(&m.defaultTypesImported)
				checkImports(&m.namedTypesImported)
			}
		},
	}
}

package jest

import (
	"sort"
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-importing-jest-globals", preferImportingJestGlobals) }

var mocksAllJestFnTypes = []any{"hook", "describe", "test", "expect", "jest", "unknown"}

// mocksOrderedSet is a set of strings that keeps their insertion order,
// as a JavaScript Set does.
type mocksOrderedSet struct {
	items []string
	seen  map[string]bool
}

func (s *mocksOrderedSet) add(item string) {
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	if !s.seen[item] {
		s.seen[item] = true
		s.items = append(s.items, item)
	}
}

// mocksCompareUTF16 compares strings by their UTF-16 code units, as
// Array.prototype.sort does without a comparator.
func mocksCompareUTF16(a, b string) bool {
	x, y := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	for i := 0; i < len(x) && i < len(y); i++ {
		if x[i] != y[i] {
			return x[i] < y[i]
		}
	}
	return len(x) < len(y)
}

func mocksCreateFixerImports(isModule bool, functionsToImport *mocksOrderedSet) string {
	sorted := append([]string{}, functionsToImport.items...)
	sort.SliceStable(sorted, func(i, j int) bool { return mocksCompareUTF16(sorted[i], sorted[j]) })
	all := strings.Join(sorted, ", ")
	if isModule {
		return "import { " + all + " } from '@jest/globals';"
	}
	return "const { " + all + " } = require('@jest/globals');"
}

// preferImportingJestGlobals ports prefer-importing-jest-globals. It
// reads context.options, without the rule's defaultOptions.
func preferImportingJestGlobals(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	types := mocksAllJestFnTypes
	if len(ctx.ConfiguredOptions) > 0 {
		if option, ok := ctx.ConfiguredOptions[0].(map[string]any); ok {
			if t, ok := option["types"].([]any); ok {
				types = t
			}
		}
	}
	functionsToImport := &mocksOrderedSet{}
	var reportingNode ast.Node
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.head.kind == "import" {
				return
			}
			for _, t := range types {
				if t == call.kind {
					functionsToImport.add(call.name)
					if reportingNode == nil {
						reportingNode = call.head.node
					}
					return
				}
			}
		},
		"Program:exit": func(n ast.Node) {
			if reportingNode == nil {
				return
			}
			isModule := ctx.ParserOptions["sourceType"] == "module" || (ctx.LanguageOptions != nil && ctx.LanguageOptions.SourceType == "module")
			jestFunctions := strings.Join(functionsToImport.items, ", ")
			body := n.(*ast.Program).Body
			ctx.Report(linter.ReportDescriptor{
				Node:      reportingNode,
				MessageID: "preferImportingJestGlobal",
				Data:      map[string]any{"jestFunctions": jestFunctions},
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(mocksImportingJestGlobalsFix(fixer, body, isModule, functionsToImport))
				},
			})
		},
	}
}

func mocksImportingJestGlobalsFix(fixer *linter.RuleFixer, body []ast.Node, isModule bool, functionsToImport *mocksOrderedSet) linter.Fix {
	firstNode := body[0]
	useStrict := "use strict"
	if statement, ok := firstNode.(*ast.ExpressionStatement); ok && isStringNode(statement.Expression, &useStrict) {
		return fixer.InsertTextAfter(firstNode, "\n"+mocksCreateFixerImports(isModule, functionsToImport))
	}
	for _, node := range body {
		importNode, ok := node.(*ast.ImportDeclaration)
		if !ok {
			continue
		}
		if source, _ := importNode.Source.(*ast.Literal).Value.(string); source != "@jest/globals" {
			continue
		}
		for _, s := range importNode.Specifiers {
			switch specifier := s.(type) {
			case *ast.ImportSpecifier:
				importName := ""
				if id, ok := specifier.Imported.(*ast.Identifier); ok {
					importName = id.Name
				}
				local := getAccessorValue(specifier.Local)
				if local != importName {
					importName = importName + " as " + local
				}
				if lit, ok := specifier.Imported.(*ast.Literal); ok {
					value, _ := lit.Value.(string)
					importName = "'" + value + "'" + importName
				}
				functionsToImport.add(importName)
			case *ast.ImportDefaultSpecifier:
				functionsToImport.add(specifier.Local.(*ast.Identifier).Name)
			}
		}
		return fixer.ReplaceText(importNode, mocksCreateFixerImports(isModule, functionsToImport))
	}
	globals := "@jest/globals"
	require := "require"
	var requireNode *ast.VariableDeclaration
	for _, node := range body {
		decl, ok := node.(*ast.VariableDeclaration)
		if !ok {
			continue
		}
		for _, d := range decl.Declarations {
			declarator := d.(*ast.VariableDeclarator)
			init, ok := declarator.Init.(*ast.CallExpression)
			if !ok || !isIdentifier(init.Callee, &require) || len(init.Arguments) == 0 || !isStringNode(init.Arguments[0], &globals) {
				continue
			}
			if t := typeOf(declarator.ID); t == "Identifier" || t == "ObjectPattern" {
				requireNode = decl
				break
			}
		}
		if requireNode != nil {
			break
		}
	}
	if requireNode == nil {
		return fixer.InsertTextBefore(firstNode, mocksCreateFixerImports(isModule, functionsToImport)+"\n")
	}
	if len(requireNode.Declarations) > 0 {
		if pattern, ok := requireNode.Declarations[0].(*ast.VariableDeclarator).ID.(*ast.ObjectPattern); ok {
			for _, prop := range pattern.Properties {
				property, ok := prop.(*ast.Property)
				if !ok || !isSupportedAccessor(property.Key, nil) {
					continue
				}
				importName := getAccessorValue(property.Key)
				if isSupportedAccessor(property.Value, nil) {
					if local := getAccessorValue(property.Value); importName != local {
						importName += ": " + local
					}
				}
				functionsToImport.add(importName)
			}
		}
	}
	return fixer.ReplaceText(requireNode, mocksCreateFixerImports(isModule, functionsToImport))
}

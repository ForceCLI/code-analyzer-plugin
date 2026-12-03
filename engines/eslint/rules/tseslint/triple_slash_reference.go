package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("triple-slash-reference", tripleSlashReference) }

var tripleSlashReferenceRegExp = mustJSRegExp(`^\/\s*<reference\s*(types|path|lib)\s*=\s*["|'](.*)["|']`, "")

// tripleSlashReference ports triple-slash-reference.
func tripleSlashReference(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	lib, _ := options["lib"].(string)
	path, _ := options["path"].(string)
	types, _ := options["types"].(string)
	type reference struct {
		comment    *linter.Token
		importName string
	}
	var programNode ast.Node
	var references []reference
	hasMatchingReference := func(source ast.Node) {
		lit, _ := source.(*ast.Literal)
		for _, r := range references {
			if lit != nil && lit.Value == r.importName {
				ctx.Report(linter.ReportDescriptor{Node: r.comment, MessageID: "tripleSlashReference", Data: map[string]any{"module": r.importName}})
			}
		}
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			if programNode != nil {
				hasMatchingReference(n.(*ast.ImportDeclaration).Source)
			}
		},
		"Program": func(node ast.Node) {
			if lib == "always" && path == "always" && types == "always" {
				return
			}
			programNode = node
			// The comments before the first token, or all comments in a
			// file without tokens.
			comments := ctx.SourceCode.GetAllComments()
			if firstToken := ctx.SourceCode.GetFirstToken(node); firstToken != nil {
				comments = ctx.SourceCode.GetCommentsBefore(firstToken)
			}
			for _, comment := range comments {
				if comment.Type != "Line" {
					continue
				}
				m := execJSRegExp(tripleSlashReferenceRegExp, comment.Value)
				if m == nil {
					continue
				}
				kind, _ := m.GroupString(1)
				name, _ := m.GroupString(2)
				if (kind == "types" && types == "never") || (kind == "path" && path == "never") || (kind == "lib" && lib == "never") {
					ctx.Report(linter.ReportDescriptor{Node: comment, MessageID: "tripleSlashReference", Data: map[string]any{"module": name}})
					continue
				}
				if kind == "types" && types == "prefer-import" {
					references = append(references, reference{comment, name})
				}
			}
		},
		"TSImportEqualsDeclaration": func(n ast.Node) {
			if programNode == nil {
				return
			}
			if ref, ok := n.(*ast.TSImportEqualsDeclaration).ModuleReference.(*ast.TSExternalModuleReference); ok {
				hasMatchingReference(ref.Expression)
			}
		},
	}
}

func mustJSRegExp(pattern, flags string) *jsregex.RegExp {
	re, err := jsregex.New(pattern, flags)
	if err != nil {
		panic(err)
	}
	return re
}

// optionJSRegExp compiles new RegExp(pattern, flags) from a rule option;
// an invalid pattern throws a SyntaxError, as upstream's RegExp
// constructor does.
func optionJSRegExp(pattern, flags string) *jsregex.RegExp {
	re, err := jsregex.New(pattern, flags)
	if err != nil {
		panic(linter.SyntaxError("Invalid regular expression: /" + pattern + "/" + flags + ": " + err.Error()))
	}
	return re
}

// execJSRegExp is regex.exec(s) for a regular expression without the g
// and y flags.
func execJSRegExp(re *jsregex.RegExp, s string) *jsregex.Match {
	m, err := re.ExecAt(jsregex.TextFromString(s), 0)
	if err != nil {
		return nil
	}
	return m
}

// testJSRegExp is regex.test(s) for a regular expression without the g
// and y flags.
func testJSRegExp(re *jsregex.RegExp, s string) bool {
	return execJSRegExp(re, s) != nil
}

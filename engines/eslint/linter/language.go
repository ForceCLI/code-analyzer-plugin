package linter

import (
	"fmt"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// LatestEcmaVersion is ESLint's LATEST_ECMA_VERSION, the ecmaVersion of
// "latest".
const LatestEcmaVersion = 2026

// LanguageOptions are the language options of a file's configuration.
type LanguageOptions struct {
	// EcmaVersion is the year of the ECMAScript version.
	EcmaVersion int
	// SourceType is "module", "script" or "commonjs".
	SourceType string
	// Globals are languageOptions.globals in configuration order.
	Globals []scope.Global
	// Parser are the options of skyfire's parser for the file.
	Parser estree.Options
	// ParserName is the name of the parser upstream uses, which
	// context.languageOptions.parser names.
	ParserName string
	// ParserOptions are languageOptions.parserOptions.
	ParserOptions map[string]any
}

// MatchesSelectorClass decides the class selectors of ESLint's JavaScript
// language (":statement", ":expression", and so on). It panics for other
// names, as ESLint throws.
func MatchesSelectorClass(className string, node ast.Node, ancestry []ast.Node) bool {
	typ := node.Type()
	switch strings.ToLower(className) {
	case "statement":
		if strings.HasSuffix(typ, "Statement") {
			return true
		}
		return strings.HasSuffix(typ, "Declaration")
	case "declaration":
		return strings.HasSuffix(typ, "Declaration")
	case "pattern":
		if strings.HasSuffix(typ, "Pattern") {
			return true
		}
		return isExpressionType(typ, ancestry)
	case "expression":
		return isExpressionType(typ, ancestry)
	case "function":
		return typ == "FunctionDeclaration" || typ == "FunctionExpression" || typ == "ArrowFunctionExpression"
	}
	panic(fmt.Errorf("Unknown class name: %s", className))
}

func isExpressionType(typ string, ancestry []ast.Node) bool {
	return strings.HasSuffix(typ, "Expression") ||
		strings.HasSuffix(typ, "Literal") ||
		(typ == "Identifier" && (len(ancestry) == 0 || ancestry[0].Type() != "MetaProperty")) ||
		typ == "MetaProperty"
}

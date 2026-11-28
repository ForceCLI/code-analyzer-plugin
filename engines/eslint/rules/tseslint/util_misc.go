package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// literalTypeOf returns typeof of a literal's value: regular expressions
// are objects, as is null.
func literalTypeOf(lit *ast.Literal) string {
	switch {
	case lit.Regex != nil:
		return "object"
	case lit.Bigint != "":
		return "bigint"
	}
	return jsvalue.TypeOf(lit.Value)
}

// optionBool reads a boolean property of an options object.
func optionBool(option map[string]any, key string) bool {
	b, _ := option[key].(bool)
	return b
}

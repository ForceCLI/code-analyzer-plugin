package reactmisc

import (
	"math"
	"math/big"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// truthy converts an option value to a boolean as JavaScript does.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil, jsvalue.UndefinedType:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	}
	return true
}

// stringValue returns the value of a string Literal.
func stringValue(n ast.Node) (string, bool) {
	lit, ok := n.(*ast.Literal)
	if !ok || lit.Regex != nil {
		return "", false
	}
	s, ok := lit.Value.(string)
	return s, ok
}

// stringList returns the strings of a list option.
func stringList(v any) []string {
	list, _ := v.([]any)
	out := []string{}
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// literalValue is the value property of a Literal: a *jsvalue.RegExp for
// a regular expression and a *big.Int for a BigInt.
func literalValue(lit *ast.Literal) any {
	switch {
	case lit.Regex != nil:
		return &jsvalue.RegExp{Pattern: lit.Regex.Pattern, Flags: lit.Regex.Flags}
	case lit.Bigint != "":
		b, _ := new(big.Int).SetString(lit.Bigint, 10)
		return b
	}
	return lit.Value
}

// firstUnitIsLowerCase reports whether the first UTF-16 code unit of s
// differs from its upper case.
func firstUnitIsLowerCase(s string) bool {
	for _, r := range s {
		if r >= 0x10000 {
			return false
		}
		c := string(r)
		return c != strings.ToUpper(c)
	}
	return false
}

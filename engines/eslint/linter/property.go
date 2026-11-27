package linter

import (
	"reflect"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/esquery"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Property returns node[key] (or value[key] for a value inside a node) as
// the parser upstream uses for the file would give it: the TypeScript
// properties of shared node types are undefined in espree's and Babel's
// trees, properties typescript-estree leaves out when empty are undefined,
// and the value of a regular expression Literal is a RegExp.
func (sc *SourceCode) Property(value any, key string) any {
	n, ok := value.(ast.Node)
	if !ok || n == nil || isNilValue(n) {
		return esquery.Property(value, key)
	}
	switch key {
	case "type", "range", "loc", "parent":
		return esquery.Property(value, key)
	}
	if lit, ok := n.(*ast.Literal); ok && key == "value" && lit.Regex != nil {
		return jsvalue.RegExp{Pattern: lit.Regex.Pattern, Flags: lit.Regex.Flags}
	}
	if info, ok := ast.LookupProperty(n.Type(), key); ok {
		if !info.ESTree {
			switch sc.Flavor {
			case ast.FlavorESTree:
				return jsvalue.Undefined
			case ast.FlavorBabel:
				if key != "decorators" {
					return jsvalue.Undefined
				}
			}
		}
		v, _ := n.Prop(key)
		if ast.IsAbsentValue(v) {
			if info.Nullable {
				return nil
			}
			if info.Undefinable {
				return jsvalue.Undefined
			}
		}
	}
	return esquery.Property(value, key)
}

func isNilValue(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func:
		return rv.IsNil()
	}
	return false
}

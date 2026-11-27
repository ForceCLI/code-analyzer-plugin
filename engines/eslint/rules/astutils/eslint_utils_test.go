package astutils_test

import (
	"encoding/json"
	"math"
	"math/big"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// notModeled are the programs whose value upstream computes with objects
// that this port does not model (symbols, dates, wrapper objects); the
// port reports them as not static.
var notModeled = map[string]bool{
	`Symbol.for("x")`: true,
	`new Date(0)`:     true,
	`new String("a")`: true,
}

func serialize(v any) string {
	switch x := v.(type) {
	case jsvalue.UndefinedType:
		return "undefined"
	case nil:
		return "null"
	case float64:
		if x == 0 && math.Signbit(x) {
			return "number:-0"
		}
		return "number:" + jsvalue.NumberToString(x)
	case string:
		data, _ := json.Marshal(x)
		return "string:" + string(data)
	case bool:
		return "boolean:" + strconv.FormatBool(x)
	case *big.Int:
		return "bigint:" + x.String()
	case *astutils.JSArray:
		parts := make([]string, len(x.Elements))
		for i, e := range x.Elements {
			if e != astutils.Hole {
				parts[i] = serialize(e)
			}
		}
		return "[" + strings.Join(parts, ",") + "]"
	case *astutils.JSRegExp:
		return "regexp:" + astutils.ToJSString(x)
	case *astutils.JSObject:
		var parts []string
		for _, k := range x.Keys() {
			v, _ := x.Get(k)
			data, _ := json.Marshal(k)
			parts = append(parts, string(data)+":"+serialize(v))
		}
		return "{" + strings.Join(parts, ",") + "}"
	case astutils.JSBuiltin:
		if x.IsFunction() {
			s := astutils.ToJSString(x)
			return "function:" + strings.TrimSuffix(strings.TrimPrefix(s, "function "), "() { [native code] }")
		}
		return "object:" + astutils.ToJSString(x)
	}
	return "other"
}

// TestGetStaticValue_matches_eslint_utils compares GetStaticValue and
// GetStringIfConstant with the results of eslint-utils 4.10.1 recorded by
// generate/record-static-values.js.
func TestGetStaticValue_matches_eslint_utils(t *testing.T) {
	data, err := os.ReadFile("testdata/static_values.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Code     string  `json:"code"`
		Static   bool    `json:"static"`
		Value    string  `json:"value"`
		Optional bool    `json:"optional"`
		String   *string `json:"string"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Code, func(t *testing.T) {
			program, err := estree.Parse(c.Code, estree.Options{SourceType: "module", Flavor: estree.FlavorESTree})
			if err != nil {
				t.Fatal(err)
			}
			sm, err := linter.AnalyzeScope(program, &linter.LanguageOptions{EcmaVersion: linter.LatestEcmaVersion, SourceType: "module"})
			if err != nil {
				t.Fatal(err)
			}
			global := sm.GlobalScope
			scope.AddDeclaredGlobals(global, scope.GlobalsForEcmaVersion(linter.LatestEcmaVersion), nil)
			programScope := global
			if len(global.ChildScopes) > 0 {
				programScope = global.ChildScopes[0]
			}
			expression := program.Body[len(program.Body)-1].(*ast.ExpressionStatement).Expression
			got := astutils.GetStaticValue(expression, programScope)
			if notModeled[c.Code] {
				if got != nil {
					t.Errorf("got %s, want not static", serialize(got.Value))
				}
				return
			}
			if (got != nil) != c.Static {
				if got != nil {
					t.Fatalf("got %s, want not static", serialize(got.Value))
				}
				t.Fatalf("got not static, want %s", c.Value)
			}
			if got != nil {
				if s := serialize(got.Value); s != c.Value {
					t.Errorf("value %s, want %s", s, c.Value)
				}
				if got.Optional != c.Optional {
					t.Errorf("optional %v, want %v", got.Optional, c.Optional)
				}
			}
			s, ok := astutils.GetStringIfConstant(expression, programScope)
			if ok != (c.String != nil) || (ok && s != *c.String) {
				t.Errorf("GetStringIfConstant %q %v, want %v", s, ok, c.String)
			}
		})
	}
}

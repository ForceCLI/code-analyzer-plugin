package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("restrict-template-expressions", restrictTemplateExpressions) }

type restrictTemplateExpressionsOptions struct {
	Allow        []any `json:"allow"`
	AllowAny     bool  `json:"allowAny"`
	AllowArray   bool  `json:"allowArray"`
	AllowBoolean bool  `json:"allowBoolean"`
	AllowNullish bool  `json:"allowNullish"`
	AllowNumber  bool  `json:"allowNumber"`
	AllowRegExp  bool  `json:"allowRegExp"`
	AllowNever   bool  `json:"allowNever"`
}

// restrictTemplateExpressions ports restrict-template-expressions.
func restrictTemplateExpressions(ctx *linter.RuleContext) linter.Listeners {
	var options restrictTemplateExpressionsOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	program := services.Program
	checker := services.Checker()
	allow := tu.ParseSpecifiers(options.Allow)

	var recursivelyCheckType func(t *tsapi.Type) bool
	type tester func(t *tsapi.Type) bool
	testTypeFlag := func(flags tsapi.TypeFlags) tester {
		return func(t *tsapi.Type) bool { return tu.IsTypeFlagSet(t, flags) }
	}
	var enabledOptionTesters []tester
	for _, option := range []struct {
		on     bool
		tester tester
	}{
		{options.AllowAny, tu.IsTypeAnyType},
		{options.AllowArray, func(t *tsapi.Type) bool {
			return (checker.IsArrayType(t) || tsapi.IsTupleType(t)) && recursivelyCheckType(checker.GetNumberIndexType(t))
		}},
		{options.AllowBoolean, testTypeFlag(tsapi.TypeFlagsBooleanLike)},
		{options.AllowNullish, testTypeFlag(tsapi.TypeFlagsNull | tsapi.TypeFlagsUndefined)},
		{options.AllowNumber, testTypeFlag(tsapi.TypeFlagsNumberLike | tsapi.TypeFlagsBigIntLike)},
		{options.AllowRegExp, func(t *tsapi.Type) bool { return tu.GetTypeName(checker, t) == "RegExp" }},
		{options.AllowNever, tu.IsTypeNeverType},
	} {
		if option.on {
			enabledOptionTesters = append(enabledOptionTesters, option.tester)
		}
	}

	recursivelyCheckType = func(t *tsapi.Type) bool {
		if t.Flags()&tsapi.TypeFlagsUnion != 0 {
			for _, sub := range t.Types() {
				if !recursivelyCheckType(sub) {
					return false
				}
			}
			return true
		}
		if t.Flags()&tsapi.TypeFlagsIntersection != 0 {
			for _, sub := range t.Types() {
				if recursivelyCheckType(sub) {
					return true
				}
			}
			return false
		}
		if tu.IsTypeFlagSet(t, tsapi.TypeFlagsStringLike) {
			return true
		}
		if tu.MatchesTypeOrBaseType(checker, func(sub *tsapi.Type) bool {
			return tu.TypeMatchesSomeSpecifier(program, services.Checker(), sub, allow)
		}, t) {
			return true
		}
		for _, test := range enabledOptionTesters {
			if test(t) {
				return true
			}
		}
		return false
	}

	return linter.Listeners{
		"TemplateLiteral": func(n ast.Node) {
			// Tagged templates are not checked.
			if n.GetParent().Type() == "TaggedTemplateExpression" {
				return
			}
			for _, expression := range n.(*ast.TemplateLiteral).Expressions {
				expressionType := tu.GetConstrainedTypeAtLocation(services, expression)
				if !recursivelyCheckType(expressionType) {
					ctx.Report(linter.ReportDescriptor{Node: expression, MessageID: "invalidType", Data: map[string]any{"type": checker.TypeToString(expressionType)}})
				}
			}
		},
	}
}

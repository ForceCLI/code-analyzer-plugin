package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("explicit-member-accessibility", explicitMemberAccessibility) }

// explicitMemberAccessibility ports explicit-member-accessibility.
func explicitMemberAccessibility(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	option := ctx.ObjectOption(0)
	stringOr := func(m map[string]any, key, fallback string) string {
		if s, ok := m[key].(string); ok {
			return s
		}
		return fallback
	}
	baseCheck := stringOr(option, "accessibility", "explicit")
	overrides, _ := option["overrides"].(map[string]any)
	ctorCheck := stringOr(overrides, "constructors", baseCheck)
	accessorCheck := stringOr(overrides, "accessors", baseCheck)
	methodCheck := stringOr(overrides, "methods", baseCheck)
	propCheck := stringOr(overrides, "properties", baseCheck)
	paramPropCheck := stringOr(overrides, "parameterProperties", baseCheck)
	var ignoredMethodNames []string
	if list, ok := option["ignoredMethodNames"].([]any); ok {
		for _, v := range list {
			if s, ok := v.(string); ok {
				ignoredMethodNames = append(ignoredMethodNames, s)
			}
		}
	}

	type publicKeyword struct {
		r, rangeToRemove ast.Range
	}
	findPublicKeyword := func(node ast.Node) publicKeyword {
		tokens := sc.GetTokens(node)
		var result publicKeyword
		for i, token := range tokens {
			if token.Type == "Keyword" && token.Value == "public" {
				result.r = token.Range
				if comments := sc.GetCommentsAfter(token); len(comments) > 0 {
					result.rangeToRemove = ast.Range{token.Range[0], comments[0].Range[0]}
				} else {
					result.rangeToRemove = ast.Range{token.Range[0], tokens[i+1].Range[0]}
				}
				break
			}
		}
		return result
	}
	missingAccessibilitySuggestions := func(node ast.Node) []linter.SuggestionDescriptor {
		fix := func(accessibility string) func(*linter.RuleFixer) []linter.Fix {
			return func(f *linter.RuleFixer) []linter.Fix {
				if decorators := tsutil.Decorators(node); len(decorators) > 0 {
					next := sc.GetTokenAfter(decorators[len(decorators)-1])
					return linter.Fixes(f.InsertTextBefore(next, accessibility+" "))
				}
				return linter.Fixes(f.InsertTextBefore(node, accessibility+" "))
			}
		}
		var suggestions []linter.SuggestionDescriptor
		for _, a := range []string{"public", "private", "protected"} {
			suggestions = append(suggestions, linter.SuggestionDescriptor{MessageID: "addExplicitAccessibility", Data: map[string]any{"type": a}, Fix: fix(a)})
		}
		return suggestions
	}
	reportUnwantedPublic := func(node ast.Node, name, nodeType string) {
		keyword := findPublicKeyword(node)
		ctx.Report(linter.ReportDescriptor{
			Loc:       linter.LocOf(rangeToLoc(sc, keyword.r)),
			MessageID: "unwantedPublicAccessibility",
			Data:      map[string]any{"name": name, "type": nodeType},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.RemoveRange(keyword.rangeToRemove))
			},
		})
	}
	checkMethod := func(node ast.Node) {
		if tsutil.MemberKey(node).Type() == "PrivateIdentifier" {
			return
		}
		nodeType := "method definition"
		check := baseCheck
		switch kind := stringProp(node, "kind"); kind {
		case "method":
			check = methodCheck
		case "constructor":
			check = ctorCheck
		case "get", "set":
			check = accessorCheck
			nodeType = kind + " property accessor"
		}
		methodName, _ := tsutil.GetNameFromMember(node, sc)
		if check == "off" || slices.Contains(ignoredMethodNames, methodName) {
			return
		}
		accessibility := stringProp(node, "accessibility")
		if check == "no-public" && accessibility == "public" {
			reportUnwantedPublic(node, methodName, nodeType)
		} else if check == "explicit" && accessibility == "" {
			ctx.Report(linter.ReportDescriptor{
				Loc:       linter.LocOf(getMemberHeadLoc(sc, node)),
				MessageID: "missingAccessibility",
				Data:      map[string]any{"name": methodName, "type": nodeType},
				Suggest:   missingAccessibilitySuggestions(node),
			})
		}
	}
	checkProperty := func(node ast.Node) {
		if tsutil.MemberKey(node).Type() == "PrivateIdentifier" {
			return
		}
		const nodeType = "class property"
		propertyName, _ := tsutil.GetNameFromMember(node, sc)
		accessibility := stringProp(node, "accessibility")
		if propCheck == "no-public" && accessibility == "public" {
			reportUnwantedPublic(node, propertyName, nodeType)
		} else if propCheck == "explicit" && accessibility == "" {
			ctx.Report(linter.ReportDescriptor{
				Loc:       linter.LocOf(getMemberHeadLoc(sc, node)),
				MessageID: "missingAccessibility",
				Data:      map[string]any{"name": propertyName, "type": nodeType},
				Suggest:   missingAccessibilitySuggestions(node),
			})
		}
	}
	checkParameterProperty := func(n ast.Node) {
		node := n.(*ast.TSParameterProperty)
		const nodeType = "parameter property"
		var nodeName string
		switch p := node.Parameter.(type) {
		case *ast.Identifier:
			nodeName = p.Name
		case *ast.AssignmentPattern:
			if id, ok := p.Left.(*ast.Identifier); ok {
				nodeName = id.Name
			}
		}
		switch paramPropCheck {
		case "explicit":
			if node.Accessibility == "" {
				ctx.Report(linter.ReportDescriptor{
					Loc:       linter.LocOf(getParameterPropertyHeadLoc(sc, node, nodeName)),
					MessageID: "missingAccessibility",
					Data:      map[string]any{"name": nodeName, "type": nodeType},
					Suggest:   missingAccessibilitySuggestions(node),
				})
			}
		case "no-public":
			if node.Accessibility == "public" && node.Readonly {
				reportUnwantedPublic(node, nodeName, nodeType)
			}
		}
	}
	return linter.Listeners{
		"MethodDefinition, TSAbstractMethodDefinition":                                                   checkMethod,
		"PropertyDefinition, TSAbstractPropertyDefinition, AccessorProperty, TSAbstractAccessorProperty": checkProperty,
		"TSParameterProperty": checkParameterProperty,
	}
}

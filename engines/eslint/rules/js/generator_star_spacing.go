package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// generatorStarSpacingMode is whether a space is required before and after
// the star.
type generatorStarSpacingMode struct {
	before, after bool
}

var generatorStarSpacingDefinitions = map[string]generatorStarSpacingMode{
	"before":  {before: true},
	"after":   {after: true},
	"both":    {before: true, after: true},
	"neither": {},
}

// generatorStarSpacingDefinition is optionToDefinition: a string option
// names a definition, and an object option overrides defaults.
func generatorStarSpacingDefinition(option any, defaults generatorStarSpacingMode) generatorStarSpacingMode {
	switch o := option.(type) {
	case string:
		if o == "" {
			return defaults
		}
		return generatorStarSpacingDefinitions[o]
	case map[string]any:
		mode := defaults
		if b, ok := o["before"].(bool); ok {
			mode.before = b
		}
		if b, ok := o["after"].(bool); ok {
			mode.after = b
		}
		return mode
	}
	return defaults
}

// generatorStarSpacingIsStar reports whether a token is the punctuator *.
func generatorStarSpacingIsStar(t *linter.Token) bool {
	return t.Value == "*" && t.Type == "Punctuator"
}

// generatorStarSpacingMessageID returns the message of a missing or an
// unexpected space on a side of the star.
func generatorStarSpacingMessageID(spaceRequired bool, side string) string {
	prefix := "unexpected"
	if spaceRequired {
		prefix = "missing"
	}
	if side == "before" {
		return prefix + "Before"
	}
	return prefix + "After"
}

// generatorStarSpacing ports generator-star-spacing.
func generatorStarSpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	option := ctx.Option(0)
	if option == nil {
		option = map[string]any{}
	}
	defaults := generatorStarSpacingDefinition(option, generatorStarSpacingDefinitions["before"])
	var named, anonymous, method any
	if o, ok := option.(map[string]any); ok {
		named, anonymous, method = o["named"], o["anonymous"], o["method"]
	}
	modes := map[string]generatorStarSpacingMode{
		"named":     generatorStarSpacingDefinition(named, defaults),
		"anonymous": generatorStarSpacingDefinition(anonymous, defaults),
		"method":    generatorStarSpacingDefinition(method, defaults),
	}

	checkSpacing := func(kind, side string, leftToken, rightToken *linter.Token) {
		required := modes[kind].before
		if side == "after" {
			required = modes[kind].after
		}
		if (rightToken.Range[0] != leftToken.Range[1]) == required {
			return
		}
		after := leftToken.Value == "*"
		node := rightToken
		if after {
			node = leftToken
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: generatorStarSpacingMessageID(required, side),
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if required {
					if after {
						return linter.Fixes(f.InsertTextAfter(node, " "))
					}
					return linter.Fixes(f.InsertTextBefore(node, " "))
				}
				return linter.Fixes(f.RemoveRange(ast.Range{leftToken.Range[1], rightToken.Range[0]}))
			},
		})
	}

	checkFunction := func(node ast.Node, generator bool, id ast.Node) {
		if !generator {
			return
		}
		parent := node.GetParent()
		_, isMethodDefinition := parent.(*ast.MethodDefinition)
		prop, isProperty := parent.(*ast.Property)
		isMethod := isMethodDefinition || (isProperty && prop.Method)
		var starOwner ast.Node = node
		if isMethod {
			starOwner = parent
		}
		starToken := sc.GetFirstToken(starOwner, linter.Filter(generatorStarSpacingIsStar))
		prevToken := sc.GetTokenBefore(starToken)
		nextToken := sc.GetTokenAfter(starToken)

		kind := "named"
		if isMethod {
			kind = "method"
		} else if id == nil {
			kind = "anonymous"
		}
		if !(kind == "method" && starToken == sc.GetFirstToken(parent)) {
			checkSpacing(kind, "before", prevToken, starToken)
		}
		checkSpacing(kind, "after", starToken, nextToken)
	}

	return linter.Listeners{
		"FunctionDeclaration": func(n ast.Node) {
			node := n.(*ast.FunctionDeclaration)
			checkFunction(node, node.Generator, node.ID)
		},
		"FunctionExpression": func(n ast.Node) {
			node := n.(*ast.FunctionExpression)
			checkFunction(node, node.Generator, node.ID)
		},
	}
}

// yieldStarSpacing ports yield-star-spacing.
func yieldStarSpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	// A side that an object option leaves out is undefined upstream, which
	// differs from either result of isSpaceBetweenTokens, so the rule
	// reports that side as an unexpected space.
	var before, after *bool
	t, f := true, false
	switch o := ctx.Option(0).(type) {
	case map[string]any:
		if b, ok := o["before"].(bool); ok {
			before = &b
		}
		if b, ok := o["after"].(bool); ok {
			after = &b
		}
	default:
		s, _ := o.(string)
		switch s {
		case "before":
			before, after = &t, &f
		case "both":
			before, after = &t, &t
		case "neither":
			before, after = &f, &f
		default:
			before, after = &f, &t
		}
	}

	checkSpacing := func(side string, mode *bool, leftToken, rightToken *linter.Token) {
		if mode != nil && sc.IsSpaceBetweenTokens(leftToken, rightToken) == *mode {
			return
		}
		isAfter := leftToken.Value == "*"
		spaceRequired := mode != nil && *mode
		node := rightToken
		if isAfter {
			node = leftToken
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: generatorStarSpacingMessageID(spaceRequired, side),
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if spaceRequired {
					if isAfter {
						return linter.Fixes(f.InsertTextAfter(node, " "))
					}
					return linter.Fixes(f.InsertTextBefore(node, " "))
				}
				return linter.Fixes(f.RemoveRange(ast.Range{leftToken.Range[1], rightToken.Range[0]}))
			},
		})
	}

	return linter.Listeners{
		"YieldExpression": func(n ast.Node) {
			node := n.(*ast.YieldExpression)
			if !node.Delegate {
				return
			}
			tokens := sc.GetFirstTokens(node, linter.Count(3))
			checkSpacing("before", before, tokens[0], tokens[1])
			checkSpacing("after", after, tokens[1], tokens[2])
		},
	}
}

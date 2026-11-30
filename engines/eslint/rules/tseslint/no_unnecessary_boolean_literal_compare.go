package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unnecessary-boolean-literal-compare", noUnnecessaryBooleanLiteralCompare) }

type noUnnecessaryBooleanLiteralCompareOptions struct {
	AllowComparingNullableBooleansToFalse                  bool `json:"allowComparingNullableBooleansToFalse"`
	AllowComparingNullableBooleansToTrue                   bool `json:"allowComparingNullableBooleansToTrue"`
	AllowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing bool `json:"allowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing"`
}

type booleanComparison struct {
	booleanLiteral              string
	expression                  ast.Node
	negated                     bool
	expressionIsNullableBoolean bool
}

// reportNoStrictNullChecks reports the noStrictNullCheck message at line
// 0, column 0, as the rules that need strictNullChecks do.
func reportNoStrictNullChecks(ctx *linter.RuleContext) {
	start := ast.Position{Line: 0, Column: 0}
	ctx.Report(linter.ReportDescriptor{Loc: &linter.ReportLoc{Start: start, End: &start}, MessageID: "noStrictNullCheck"})
}

// noUnnecessaryBooleanLiteralCompare ports
// no-unnecessary-boolean-literal-compare.
func noUnnecessaryBooleanLiteralCompare(ctx *linter.RuleContext) linter.Listeners {
	var options noUnnecessaryBooleanLiteralCompareOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	if !tu.IsStrictCompilerOptionEnabled(services.Program.CompilerOptions(), "strictNullChecks") && !options.AllowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing {
		reportNoStrictNullChecks(ctx)
	}

	isBooleanType := func(t *tsapi.Type) bool {
		return tu.HasTypeFlags(t, tsapi.TypeFlagsBoolean|tsapi.TypeFlagsBooleanLiteral)
	}
	// isNullableBoolean reports whether a type is a union of nullish types
	// and boolean types with at least one of each.
	isNullableBoolean := func(t *tsapi.Type) bool {
		if t.Flags()&tsapi.TypeFlagsUnion == 0 {
			return false
		}
		types := t.Types()
		var nonNullish []*tsapi.Type
		for _, part := range types {
			if !tu.HasTypeFlags(part, tsapi.TypeFlagsUndefined|tsapi.TypeFlagsNull) {
				nonNullish = append(nonNullish, part)
			}
		}
		if len(nonNullish) == 0 || len(nonNullish) == len(types) {
			return false
		}
		for _, part := range nonNullish {
			if !isBooleanType(part) {
				return false
			}
		}
		return true
	}
	deconstructComparison := func(node *ast.BinaryExpression) *booleanComparison {
		var positive bool
		switch node.Operator {
		case "!=", "!==":
		case "==", "===":
			positive = true
		default:
			return nil
		}
		for _, pair := range [][2]ast.Node{{node.Right, node.Left}, {node.Left, node.Right}} {
			against, expression := pair[0], pair[1]
			lit, ok := against.(*ast.Literal)
			if !ok {
				continue
			}
			value, ok := lit.Value.(bool)
			if !ok {
				continue
			}
			literal := "false"
			if value {
				literal = "true"
			}
			return &booleanComparison{booleanLiteral: literal, expression: expression, negated: !positive}
		}
		return nil
	}
	getBooleanComparison := func(node *ast.BinaryExpression) *booleanComparison {
		comparison := deconstructComparison(node)
		if comparison == nil {
			return nil
		}
		constraintType, isTypeParameter := tu.GetConstraintInfo(services.Checker(), services.GetTypeAtLocation(comparison.expression))
		if isTypeParameter && constraintType == nil {
			return nil
		}
		if isBooleanType(constraintType) {
			return comparison
		}
		if isNullableBoolean(constraintType) {
			comparison.expressionIsNullableBoolean = true
			return comparison
		}
		return nil
	}
	parenthesize := func(text string) string { return "(" + text + ")" }

	return linter.Listeners{
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			comparison := getBooleanComparison(node)
			if comparison == nil {
				return
			}
			if comparison.expressionIsNullableBoolean {
				if comparison.booleanLiteral == "true" && options.AllowComparingNullableBooleansToTrue {
					return
				}
				if comparison.booleanLiteral == "false" && options.AllowComparingNullableBooleansToFalse {
					return
				}
			}
			var messageID string
			switch {
			case comparison.expressionIsNullableBoolean && comparison.booleanLiteral == "true" && comparison.negated:
				messageID = "comparingNullableToTrueNegated"
			case comparison.expressionIsNullableBoolean && comparison.booleanLiteral == "true":
				messageID = "comparingNullableToTrueDirect"
			case comparison.expressionIsNullableBoolean:
				messageID = "comparingNullableToFalse"
			case comparison.negated:
				messageID = "negated"
			default:
				messageID = "direct"
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: messageID,
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					var mutatedNode ast.Node = node
					parentNegation, isWrappedInUnaryNegation := node.Parent.(*ast.UnaryExpression)
					isWrappedInUnaryNegation = isWrappedInUnaryNegation && parentNegation.Operator == "!"
					if isWrappedInUnaryNegation {
						mutatedNode = parentNegation
					}
					// Whether the truth table of the replaced expression is
					// negated, leaving out the nullish cases.
					isOverallNegated := isWrappedInUnaryNegation != comparison.negated != (comparison.booleanLiteral == "false")
					replacementText := sc.GetText(comparison.expression)
					mayNeedParentheses := !tsutil.IsStrongPrecedenceNode(comparison.expression)
					if !isOverallNegated && comparison.expressionIsNullableBoolean && !tsutil.IsConditionalTest(mutatedNode) {
						if mayNeedParentheses {
							replacementText = parenthesize(replacementText)
						}
						replacementText += " ?? false"
						mayNeedParentheses = true
					} else {
						// In maybeNullish === false, nullish values have the
						// truth table of true.
						if comparison.expressionIsNullableBoolean && comparison.booleanLiteral == "false" {
							if mayNeedParentheses {
								replacementText = parenthesize(replacementText)
							}
							replacementText += " ?? true"
							mayNeedParentheses = true
						}
						if isOverallNegated {
							if mayNeedParentheses {
								replacementText = parenthesize(replacementText)
							}
							replacementText = "!" + replacementText
							mayNeedParentheses = false
						}
					}
					if mayNeedParentheses && tsutil.IsWeakPrecedenceParent(mutatedNode) {
						replacementText = parenthesize(replacementText)
					}
					return linter.Fixes(f.ReplaceText(mutatedNode, replacementText))
				},
			})
		},
	}
}

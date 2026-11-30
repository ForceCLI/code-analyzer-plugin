package tseslint

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("restrict-plus-operands", restrictPlusOperands) }

type restrictPlusOperandsOptions struct {
	AllowAny                bool `json:"allowAny"`
	AllowBoolean            bool `json:"allowBoolean"`
	AllowNullish            bool `json:"allowNullish"`
	AllowNumberAndString    bool `json:"allowNumberAndString"`
	AllowRegExp             bool `json:"allowRegExp"`
	SkipCompoundAssignments bool `json:"skipCompoundAssignments"`
}

// restrictPlusOperands ports restrict-plus-operands.
func restrictPlusOperands(ctx *linter.RuleContext) linter.Listeners {
	var options restrictPlusOperandsOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	var stringLikes []string
	for _, allowed := range []struct {
		on   bool
		name string
	}{
		{options.AllowAny, "`any`"},
		{options.AllowBoolean, "`boolean`"},
		{options.AllowNullish, "`null`"},
		{options.AllowRegExp, "`RegExp`"},
		{options.AllowNullish, "`undefined`"},
	} {
		if allowed.on {
			stringLikes = append(stringLikes, allowed.name)
		}
	}
	stringLike := "string"
	switch len(stringLikes) {
	case 0:
	case 1:
		stringLike = "string, allowing a string + " + stringLikes[0]
	default:
		stringLike = "string, allowing a string + any of: " + strings.Join(stringLikes, ", ")
	}

	getTypeConstrained := func(node ast.Node) *tsapi.Type {
		return checker.GetBaseTypeOfLiteralType(tu.GetConstrainedTypeAtLocation(services, node))
	}
	checkPlusOperands := func(node, left, right ast.Node) {
		leftType := getTypeConstrained(left)
		rightType := getTypeConstrained(right)
		if leftType == rightType && tu.HasTypeFlags(leftType, tsapi.TypeFlagsBigIntLike|tsapi.TypeFlagsNumberLike|tsapi.TypeFlagsStringLike) {
			return
		}
		hadIndividualComplaint := false
		for _, side := range []struct {
			node            ast.Node
			base, otherType *tsapi.Type
		}{{left, leftType, rightType}, {right, rightType, leftType}} {
			if isTypeFlagSetInUnion(side.base, tsapi.TypeFlagsESSymbolLike|tsapi.TypeFlagsNever|tsapi.TypeFlagsUnknown) ||
				(!options.AllowAny && isTypeFlagSetInUnion(side.base, tsapi.TypeFlagsAny)) ||
				(!options.AllowBoolean && isTypeFlagSetInUnion(side.base, tsapi.TypeFlagsBooleanLike)) ||
				(!options.AllowNullish && tu.IsTypeFlagSet(side.base, tsapi.TypeFlagsNull|tsapi.TypeFlagsUndefined)) {
				ctx.Report(linter.ReportDescriptor{Node: side.node, MessageID: "invalid", Data: map[string]any{"type": checker.TypeToString(side.base), "stringLike": stringLike}})
				hadIndividualComplaint = true
				continue
			}
			// RegExps also have the flags of any and of objects.
			for _, subBaseType := range tu.UnionConstituents(side.base) {
				var invalid bool
				if tu.GetTypeName(checker, subBaseType) == "RegExp" {
					invalid = !options.AllowRegExp || tu.HasTypeFlags(side.otherType, tsapi.TypeFlagsNumberLike)
				} else {
					invalid = (!options.AllowAny && tu.IsTypeAnyType(subBaseType)) || isDeeplyObjectType(subBaseType)
				}
				if invalid {
					ctx.Report(linter.ReportDescriptor{Node: side.node, MessageID: "invalid", Data: map[string]any{"type": checker.TypeToString(subBaseType), "stringLike": stringLike}})
					hadIndividualComplaint = true
				}
			}
		}
		if hadIndividualComplaint {
			return
		}
		for _, pair := range [][2]*tsapi.Type{{leftType, rightType}, {rightType, leftType}} {
			base, other := pair[0], pair[1]
			if !options.AllowNumberAndString && isTypeFlagSetInUnion(base, tsapi.TypeFlagsStringLike) && isTypeFlagSetInUnion(other, tsapi.TypeFlagsNumberLike|tsapi.TypeFlagsBigIntLike) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "mismatched", Data: map[string]any{
					"left": checker.TypeToString(leftType), "right": checker.TypeToString(rightType), "stringLike": stringLike,
				}})
				return
			}
			if isTypeFlagSetInUnion(base, tsapi.TypeFlagsNumberLike) && isTypeFlagSetInUnion(other, tsapi.TypeFlagsBigIntLike) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "bigintAndNumber", Data: map[string]any{
					"left": checker.TypeToString(leftType), "right": checker.TypeToString(rightType),
				}})
				return
			}
		}
	}
	listeners := linter.Listeners{
		"BinaryExpression[operator='+']": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			checkPlusOperands(node, node.Left, node.Right)
		},
	}
	if !options.SkipCompoundAssignments {
		listeners["AssignmentExpression[operator='+=']"] = func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			checkPlusOperands(node, node.Left, node.Right)
		}
	}
	return listeners
}

// isDeeplyObjectType reports whether every constituent of an intersection,
// or of a union, is an object type.
func isDeeplyObjectType(t *tsapi.Type) bool {
	parts := tu.UnionConstituents(t)
	if t.Flags()&tsapi.TypeFlagsIntersection != 0 {
		parts = tu.IntersectionConstituents(t)
	}
	for _, part := range parts {
		if !tu.IsObjectType(part) {
			return false
		}
	}
	return true
}

func isTypeFlagSetInUnion(t *tsapi.Type, flags tsapi.TypeFlags) bool {
	for _, sub := range tu.UnionConstituents(t) {
		if tu.HasTypeFlags(sub, flags) {
			return true
		}
	}
	return false
}

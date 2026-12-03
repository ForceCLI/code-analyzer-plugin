package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unsafe-class-instance-assignment", noUnsafeClassInstanceAssignment) }

// noUnsafeClassInstanceAssignment ports no-unsafe-class-instance-assignment
// (typescript-eslint 8.74.0): a value whose type is structurally assignable
// to a class instance type but was not created by the class's constructor
// (an object literal, or a value of another type), where the contextual
// type expects the class instance.
func noUnsafeClassInstanceAssignment(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()

	getClassTarget := func(t *tsapi.Type) *tsapi.Type {
		if !tu.IsObjectType(t) {
			return nil
		}
		target := t
		if tu.IsTypeReference(t) {
			target = t.Target()
		}
		if tu.IsObjectFlagSet(target, tsapi.ObjectFlagsClass) {
			return target
		}
		return nil
	}

	getNominalClass := func(t *tsapi.Type) *tsapi.Type {
		var found *tsapi.Type
		tu.MatchesTypeOrBaseType(checker, func(candidate *tsapi.Type) bool {
			if getClassTarget(candidate) != nil {
				found = candidate
			}
			return found != nil
		}, t)
		return found
	}

	resolveConstraint := func(t *tsapi.Type) *tsapi.Type {
		if tu.IsTypeFlagSet(t, tsapi.TypeFlagsInstantiable) {
			return checker.GetBaseConstraintOfType(t)
		}
		return t
	}

	var containsClassIn func(t *tsapi.Type, seen map[*tsapi.Type]bool) bool
	containsClassIn = func(t *tsapi.Type, seen map[*tsapi.Type]bool) bool {
		if seen[t] {
			return false
		}
		seen[t] = true
		resolved := resolveConstraint(t)
		if resolved == nil {
			return false
		}
		if resolved.Flags()&(tsapi.TypeFlagsUnion|tsapi.TypeFlagsIntersection) != 0 {
			return slices.ContainsFunc(resolved.Types(), func(part *tsapi.Type) bool { return containsClassIn(part, seen) })
		}
		if getNominalClass(resolved) != nil {
			return true
		}
		if tu.IsTypeReference(resolved) && slices.ContainsFunc(checker.GetTypeArguments(resolved), func(argument *tsapi.Type) bool { return containsClassIn(argument, seen) }) {
			return true
		}
		for _, info := range checker.GetIndexInfosOfType(resolved) {
			if containsClassIn(info.ValueType(), seen) {
				return true
			}
		}
		return false
	}
	containsClass := func(t *tsapi.Type) bool { return containsClassIn(t, map[*tsapi.Type]bool{}) }

	isInstanceOf := func(source, classType *tsapi.Type) bool {
		classTarget := getClassTarget(classType)
		return slices.ContainsFunc(tu.IntersectionConstituents(source), func(part *tsapi.Type) bool {
			return tu.IsObjectType(part) && tu.IsObjectFlagSet(part, tsapi.ObjectFlagsMapped) ||
				tu.MatchesTypeOrBaseType(checker, func(t *tsapi.Type) bool { return getClassTarget(t) == classTarget }, part)
		})
	}

	var findViolation func(source, target *tsapi.Type, shallow bool) *tsapi.Type
	findFirstViolation := func(n int, find func(i int) *tsapi.Type) *tsapi.Type {
		for i := 0; i < n; i++ {
			if violation := find(i); violation != nil {
				return violation
			}
		}
		return nil
	}
	findViolation = func(source, target *tsapi.Type, shallow bool) *tsapi.Type {
		resolvedSource := resolveConstraint(source)
		resolvedTarget := resolveConstraint(target)
		if resolvedSource == nil || resolvedTarget == nil || resolvedSource == resolvedTarget ||
			tu.IsTypeFlagSet(resolvedSource, tsapi.TypeFlagsAny|tsapi.TypeFlagsUnknown|tsapi.TypeFlagsNever) ||
			!containsClass(resolvedTarget) {
			return nil
		}
		if resolvedSource.IsUnion() {
			var parts []*tsapi.Type
			for _, part := range resolvedSource.Types() {
				if checker.IsTypeAssignableTo(part, resolvedTarget) {
					parts = append(parts, part)
				}
			}
			return findFirstViolation(len(parts), func(i int) *tsapi.Type { return findViolation(parts[i], resolvedTarget, shallow) })
		}
		if !tu.IsObjectType(resolvedSource) &&
			!(resolvedSource.IsIntersection() && !checker.IsTypeAssignableTo(resolvedSource, checker.GetNeverType())) {
			return nil
		}
		if resolvedTarget.IsUnion() {
			var candidates []*tsapi.Type
			for _, part := range resolvedTarget.Types() {
				if checker.IsTypeAssignableTo(resolvedSource, part) {
					candidates = append(candidates, part)
				}
			}
			if len(candidates) == 0 || slices.ContainsFunc(candidates, func(candidate *tsapi.Type) bool { return !containsClass(candidate) }) {
				return nil
			}
			var first *tsapi.Type
			for i, candidate := range candidates {
				violation := findViolation(resolvedSource, candidate, shallow)
				if violation == nil {
					return nil
				}
				if i == 0 {
					first = violation
				}
			}
			return first
		}
		if resolvedTarget.IsIntersection() {
			parts := resolvedTarget.Types()
			return findFirstViolation(len(parts), func(i int) *tsapi.Type { return findViolation(resolvedSource, parts[i], shallow) })
		}
		if nominalClass := getNominalClass(resolvedTarget); nominalClass != nil && !isInstanceOf(resolvedSource, nominalClass) {
			return nominalClass
		}
		if shallow {
			return nil
		}
		if tu.IsTypeReference(resolvedSource) && tu.IsTypeReference(resolvedTarget) && resolvedSource.Target() == resolvedTarget.Target() {
			sourceArguments := checker.GetTypeArguments(resolvedSource)
			targetArguments := checker.GetTypeArguments(resolvedTarget)
			if len(targetArguments) > len(sourceArguments) {
				targetArguments = targetArguments[:len(sourceArguments)]
			}
			return findFirstViolation(len(targetArguments), func(i int) *tsapi.Type {
				return findViolation(sourceArguments[i], targetArguments[i], false)
			})
		}
		indexTypes := []func(*tsapi.Type) *tsapi.Type{checker.GetNumberIndexType, checker.GetStringIndexType}
		return findFirstViolation(len(indexTypes), func(i int) *tsapi.Type {
			sourceIndexType := indexTypes[i](resolvedSource)
			targetIndexType := indexTypes[i](resolvedTarget)
			if sourceIndexType == nil || targetIndexType == nil {
				return nil
			}
			return findViolation(sourceIndexType, targetIndexType, false)
		})
	}

	checkSite := func(node ast.Node) {
		switch node.(type) {
		case *ast.ArrowFunctionExpression, *ast.ConditionalExpression, *ast.FunctionExpression, *ast.LogicalExpression, *ast.SequenceExpression:
			return
		}
		contextualType := checker.GetContextualType(services.ESTreeNodeToTSNode(node), tsapi.ContextFlagsNone)
		if contextualType == nil {
			return
		}
		_, isObject := node.(*ast.ObjectExpression)
		_, isArray := node.(*ast.ArrayExpression)
		violation := findViolation(services.GetTypeAtLocation(node), contextualType, isObject || isArray)
		if violation == nil {
			return
		}
		messageID := "nonInstance"
		if isObject {
			messageID = "objectLiteral"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"type": checker.TypeToString(violation)}})
	}

	checkArguments := func(args []ast.Node) {
		for _, argument := range args {
			if _, ok := argument.(*ast.SpreadElement); !ok {
				checkSite(argument)
			}
		}
	}
	checkValue := func(value ast.Node) {
		if value != nil {
			checkSite(value)
		}
	}

	return linter.Listeners{
		"ArrayExpression": func(n ast.Node) {
			for _, element := range n.(*ast.ArrayExpression).Elements {
				if _, ok := element.(*ast.SpreadElement); element != nil && !ok {
					checkSite(element)
				}
			}
		},
		"ArrowFunctionExpression": func(n ast.Node) {
			if body := n.(*ast.ArrowFunctionExpression).Body; body.Type() != "BlockStatement" {
				checkSite(body)
			}
		},
		"AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			switch node.Operator {
			case "=", "&&=", "??=", "||=":
				checkSite(node.Right)
			}
		},
		"AssignmentPattern": func(n ast.Node) {
			checkSite(n.(*ast.AssignmentPattern).Right)
		},
		"CallExpression": func(n ast.Node) {
			checkArguments(n.(*ast.CallExpression).Arguments)
		},
		"ConditionalExpression": func(n ast.Node) {
			node := n.(*ast.ConditionalExpression)
			checkSite(node.Consequent)
			checkSite(node.Alternate)
		},
		"JSXExpressionContainer": func(n ast.Node) {
			if expression := n.(*ast.JSXExpressionContainer).Expression; expression.Type() != "JSXEmptyExpression" {
				checkSite(expression)
			}
		},
		"LogicalExpression": func(n ast.Node) {
			node := n.(*ast.LogicalExpression)
			checkSite(node.Left)
			checkSite(node.Right)
		},
		"NewExpression": func(n ast.Node) {
			checkArguments(n.(*ast.NewExpression).Arguments)
		},
		"ObjectExpression > Property": func(n ast.Node) {
			checkSite(n.(*ast.Property).Value)
		},
		"PropertyDefinition": func(n ast.Node) {
			checkValue(n.(*ast.PropertyDefinition).Value)
		},
		"AccessorProperty": func(n ast.Node) {
			checkValue(n.(*ast.AccessorProperty).Value)
		},
		"ReturnStatement": func(n ast.Node) {
			checkValue(n.(*ast.ReturnStatement).Argument)
		},
		"SequenceExpression": func(n ast.Node) {
			expressions := n.(*ast.SequenceExpression).Expressions
			checkSite(expressions[len(expressions)-1])
		},
		"TSAsExpression": func(n ast.Node) {
			checkSite(n.(*ast.TSAsExpression).Expression)
		},
		"TSSatisfiesExpression": func(n ast.Node) {
			checkSite(n.(*ast.TSSatisfiesExpression).Expression)
		},
		"TSTypeAssertion": func(n ast.Node) {
			checkSite(n.(*ast.TSTypeAssertion).Expression)
		},
		"VariableDeclarator": func(n ast.Node) {
			checkValue(n.(*ast.VariableDeclarator).Init)
		},
		"YieldExpression": func(n ast.Node) {
			checkValue(n.(*ast.YieldExpression).Argument)
		},
	}
}

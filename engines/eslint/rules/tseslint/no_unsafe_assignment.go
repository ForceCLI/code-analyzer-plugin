package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unsafe-assignment", noUnsafeAssignment) }

// comparisonType is no-unsafe-assignment's ComparisonType.
type comparisonType int

const (
	// comparisonNone does no assignment comparison.
	comparisonNone comparisonType = iota
	// comparisonBasic compares with the receiver's type.
	comparisonBasic
	// comparisonContextual compares with the sender's contextual type.
	comparisonContextual
)

// noUnsafeAssignment ports no-unsafe-assignment.
func noUnsafeAssignment(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	isNoImplicitThis := tu.IsStrictCompilerOptionEnabled(services.Program.CompilerOptions(), "noImplicitThis")

	createData := func(sender, receiver *tsapi.Type) map[string]any {
		if receiver != nil {
			return map[string]any{
				"receiver": "`" + checker.TypeToString(receiver) + "`",
				"sender":   "`" + checker.TypeToString(sender) + "`",
			}
		}
		if tu.IsIntrinsicErrorType(sender) {
			return map[string]any{"sender": "error typed"}
		}
		return map[string]any{"sender": "`any`"}
	}

	var checkArrayDestructure func(receiverNode *ast.ArrayPattern, senderType *tsapi.Type, senderNode *tsapi.Node) bool
	var checkObjectDestructure func(receiverNode *ast.ObjectPattern, senderType *tsapi.Type, senderNode *tsapi.Node) bool

	// Each check returns whether it reported.
	checkArrayDestructure = func(receiverNode *ast.ArrayPattern, senderType *tsapi.Type, senderNode *tsapi.Node) bool {
		// const [x] = ([] as any[]);
		if tu.IsTypeAnyArrayType(senderType, checker) {
			ctx.Report(linter.ReportDescriptor{Node: receiverNode, MessageID: "unsafeArrayPattern", Data: createData(senderType, nil)})
			return false
		}
		if !tsapi.IsTupleType(senderType) {
			return true
		}
		tupleElements := checker.GetTypeArguments(senderType)
		// const [x] = [1 as any];
		didReport := false
		for receiverIndex, receiverElement := range receiverNode.Elements {
			if receiverElement == nil {
				continue
			}
			// A rest element is not assigned one element.
			if receiverElement.Type() == "RestElement" {
				continue
			}
			if receiverIndex >= len(tupleElements) {
				continue
			}
			elementType := tupleElements[receiverIndex]
			// any is checked first so that [[[x]]] = [any] is reported.
			if tu.IsTypeAnyType(elementType) {
				ctx.Report(linter.ReportDescriptor{Node: receiverElement, MessageID: "unsafeArrayPatternFromTuple", Data: createData(elementType, nil)})
				didReport = true
			} else if p, ok := receiverElement.(*ast.ArrayPattern); ok {
				didReport = checkArrayDestructure(p, elementType, senderNode)
			} else if p, ok := receiverElement.(*ast.ObjectPattern); ok {
				didReport = checkObjectDestructure(p, elementType, senderNode)
			}
		}
		return didReport
	}

	checkObjectDestructure = func(receiverNode *ast.ObjectPattern, senderType *tsapi.Type, senderNode *tsapi.Node) bool {
		properties := map[string]*tsapi.Type{}
		for _, property := range checker.GetPropertiesOfType(senderType) {
			properties[property.Name] = checker.GetTypeOfSymbolAtLocation(property, senderNode)
		}
		didReport := false
		for _, p := range receiverNode.Properties {
			receiverProperty, ok := p.(*ast.Property)
			if !ok {
				// A rest element is not checked.
				continue
			}
			var key string
			switch k := receiverProperty.Key.(type) {
			case *ast.Identifier:
				if receiverProperty.Computed {
					continue
				}
				key = k.Name
			case *ast.Literal:
				key = jsvalue.ToString(k.Value)
			case *ast.TemplateLiteral:
				if !receiverProperty.Computed || len(k.Quasis) != 1 {
					continue
				}
				cooked := k.Quasis[0].(*ast.TemplateElement).Value.Cooked
				if cooked == nil {
					panic(linter.TypeError("cooked can only be null inside a TaggedTemplateExpression, which is not possible here"))
				}
				key = *cooked
			default:
				// The name is not known statically.
				continue
			}
			propertyType, ok := properties[key]
			if !ok || propertyType == nil {
				continue
			}
			// any is checked first so that {x: {y: z}} = {x: any} is
			// reported.
			if tu.IsTypeAnyType(propertyType) {
				ctx.Report(linter.ReportDescriptor{Node: receiverProperty.Value, MessageID: "unsafeObjectPattern", Data: createData(propertyType, nil)})
				didReport = true
			} else if v, ok := receiverProperty.Value.(*ast.ArrayPattern); ok {
				didReport = checkArrayDestructure(v, propertyType, senderNode)
			} else if v, ok := receiverProperty.Value.(*ast.ObjectPattern); ok {
				didReport = checkObjectDestructure(v, propertyType, senderNode)
			}
		}
		return didReport
	}

	checkArrayDestructureHelper := func(receiverNode, senderNode ast.Node) bool {
		p, ok := receiverNode.(*ast.ArrayPattern)
		if !ok {
			return false
		}
		return checkArrayDestructure(p, services.GetTypeAtLocation(senderNode), services.ESTreeNodeToTSNode(senderNode))
	}
	checkObjectDestructureHelper := func(receiverNode, senderNode ast.Node) bool {
		p, ok := receiverNode.(*ast.ObjectPattern)
		if !ok {
			return false
		}
		return checkObjectDestructure(p, services.GetTypeAtLocation(senderNode), services.ESTreeNodeToTSNode(senderNode))
	}

	checkAssignment := func(receiverNode, senderNode ast.Node, reportingNode ast.Node, comparison comparisonType) bool {
		var receiverType *tsapi.Type
		if comparison == comparisonContextual {
			receiverType = tu.GetContextualType(checker, services.ESTreeNodeToTSNode(receiverNode))
		}
		if receiverType == nil {
			receiverType = services.GetTypeAtLocation(receiverNode)
		}
		senderType := services.GetTypeAtLocation(senderNode)
		if tu.IsTypeAnyType(senderType) {
			// any may be assigned to unknown.
			if tu.IsTypeUnknownType(receiverType) {
				return false
			}
			messageID := "anyAssignment"
			if !isNoImplicitThis {
				// var foo = this
				if thisExpression := tsutil.GetThisExpression(senderNode); thisExpression != nil && tu.IsTypeAnyType(tu.GetConstrainedTypeAtLocation(services, thisExpression)) {
					messageID = "anyAssignmentThis"
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: reportingNode, MessageID: messageID, Data: createData(senderType, nil)})
			return true
		}
		if comparison == comparisonNone {
			return false
		}
		result := tu.IsUnsafeAssignment(senderType, receiverType, checker, senderNode)
		if result == nil {
			return false
		}
		ctx.Report(linter.ReportDescriptor{Node: reportingNode, MessageID: "unsafeAssignment", Data: createData(result.Sender, result.Receiver)})
		return true
	}

	// A type annotation gives a type to compare with; without one the
	// variable's type is inferred from the value.
	getComparisonType := func(typeAnnotation ast.Node) comparisonType {
		if typeAnnotation != nil {
			return comparisonBasic
		}
		return comparisonNone
	}

	checkAssignmentAndPatterns := func(left, right, reportingNode ast.Node, comparison comparisonType) {
		didReport := checkAssignment(left, right, reportingNode, comparison)
		if !didReport {
			didReport = checkArrayDestructureHelper(left, right)
		}
		if !didReport {
			checkObjectDestructureHelper(left, right)
		}
	}

	return linter.Listeners{
		"AccessorProperty[value != null]": func(n ast.Node) {
			node := n.(*ast.AccessorProperty)
			checkAssignment(node.Key, node.Value, node, getComparisonType(node.TypeAnnotation))
		},
		`AssignmentExpression[operator = "="], AssignmentPattern`: func(n ast.Node) {
			// The variable already has a type to compare with.
			switch node := n.(type) {
			case *ast.AssignmentExpression:
				checkAssignmentAndPatterns(node.Left, node.Right, node, comparisonBasic)
			case *ast.AssignmentPattern:
				checkAssignmentAndPatterns(node.Left, node.Right, node, comparisonBasic)
			}
		},
		"PropertyDefinition[value != null]": func(n ast.Node) {
			node := n.(*ast.PropertyDefinition)
			checkAssignment(node.Key, node.Value, node, getComparisonType(node.TypeAnnotation))
		},
		"VariableDeclarator[init != null]": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			checkAssignmentAndPatterns(node.ID, node.Init, node, getComparisonType(patternTypeAnnotation(node.ID)))
		},
		// The properties of object patterns are checked with their
		// assignments.
		":not(ObjectPattern) > Property": func(n ast.Node) {
			node := n.(*ast.Property)
			switch node.Value.Type() {
			case "AssignmentPattern", "TSEmptyBodyFunctionExpression":
				return
			}
			checkAssignment(node.Key, node.Value, node, comparisonContextual)
		},
		"ArrayExpression > SpreadElement": func(n ast.Node) {
			node := n.(*ast.SpreadElement)
			restType := services.GetTypeAtLocation(node.Argument)
			if tu.IsTypeAnyType(restType) || tu.IsTypeAnyArrayType(restType, checker) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unsafeArraySpread", Data: createData(restType, nil)})
			}
		},
		"JSXAttribute[value != null]": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			value, ok := node.Value.(*ast.JSXExpressionContainer)
			if !ok || value.Expression.Type() == "JSXEmptyExpression" {
				return
			}
			checkAssignment(node.Name, value.Expression, value.Expression, comparisonContextual)
		},
	}
}

// patternTypeAnnotation is the typeAnnotation of a binding name or
// pattern, or nil.
func patternTypeAnnotation(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.Identifier:
		return n.TypeAnnotation
	case *ast.ArrayPattern:
		return n.TypeAnnotation
	case *ast.ObjectPattern:
		return n.TypeAnnotation
	}
	return nil
}

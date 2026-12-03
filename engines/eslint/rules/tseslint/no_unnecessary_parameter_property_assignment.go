package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	register("no-unnecessary-parameter-property-assignment", noUnnecessaryParameterPropertyAssignment)
}

type unnecessaryAssignment struct {
	name string
	node ast.Node
}

type parameterPropertyReportInfo struct {
	assignedBeforeConstructor map[string]bool
	assignedBeforeUnnecessary map[string]bool
	unnecessaryAssignments    []unnecessaryAssignment
}

// noUnnecessaryParameterPropertyAssignment ports
// no-unnecessary-parameter-property-assignment.
func noUnnecessaryParameterPropertyAssignment(ctx *linter.RuleContext) linter.Listeners {
	var stack []*parameterPropertyReportInfo
	getPropertyName := func(node ast.Node) string {
		m, ok := node.(*ast.MemberExpression)
		if !ok || m.Object.Type() != "ThisExpression" {
			return ""
		}
		if id, ok := m.Property.(*ast.Identifier); ok && !m.Computed {
			return id.Name
		}
		if m.Computed {
			s, _ := tsutil.GetStaticStringValue(m.Property)
			return s
		}
		return ""
	}
	var findParentFunction func(node ast.Node) ast.Node
	findParentFunction = func(node ast.Node) ast.Node {
		if node == nil || tsutil.IsFunction(node) {
			return node
		}
		return findParentFunction(node.GetParent())
	}
	var findParentPropertyDefinition func(node ast.Node) ast.Node
	findParentPropertyDefinition = func(node ast.Node) ast.Node {
		if node == nil || node.Type() == "PropertyDefinition" {
			return node
		}
		return findParentPropertyDefinition(node.GetParent())
	}
	isConstructorFunctionExpression := func(node ast.Node) bool {
		return node != nil && node.Type() == "FunctionExpression" && tsutil.IsConstructor(node.GetParent())
	}
	isReferenceFromParameter := func(node *ast.Identifier) bool {
		for _, ref := range ctx.SourceCode.GetScope(node).References {
			if id, ok := ref.Identifier.(*ast.Identifier); ok && id.Name == node.Name {
				return ref.Resolved != nil && len(ref.Resolved.Defs) > 0 && ref.Resolved.Defs[0].Type == scope.DefParameter
			}
		}
		return false
	}
	isParameterPropertyWithName := func(node ast.Node, name string) bool {
		p, ok := node.(*ast.TSParameterProperty)
		if !ok {
			return false
		}
		switch param := p.Parameter.(type) {
		case *ast.Identifier:
			return param.Name == name
		case *ast.AssignmentPattern:
			id, ok := param.Left.(*ast.Identifier)
			return ok && id.Name == name
		}
		return false
	}
	var getIdentifier func(node ast.Node) *ast.Identifier
	getIdentifier = func(node ast.Node) *ast.Identifier {
		switch n := node.(type) {
		case *ast.Identifier:
			return n
		case *ast.TSAsExpression:
			return getIdentifier(n.Expression)
		case *ast.TSNonNullExpression:
			return getIdentifier(n.Expression)
		}
		return nil
	}
	isArrowIIFE := func(node ast.Node) bool {
		return node.Type() == "ArrowFunctionExpression" && node.GetParent().Type() == "CallExpression"
	}
	return linter.Listeners{
		"ClassBody": func(ast.Node) {
			stack = append(stack, &parameterPropertyReportInfo{assignedBeforeConstructor: map[string]bool{}, assignedBeforeUnnecessary: map[string]bool{}})
		},
		"ClassBody:exit": func(ast.Node) {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			for _, a := range top.unnecessaryAssignments {
				if top.assignedBeforeConstructor[a.name] {
					continue
				}
				ctx.Report(linter.ReportDescriptor{Node: a.node, MessageID: "unnecessaryAssign"})
			}
		},
		"MethodDefinition[kind='constructor'] > FunctionExpression AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			functionNode := findParentFunction(node)
			if functionNode != nil && isArrowIIFE(functionNode) {
				functionNode = findParentFunction(functionNode.GetParent())
			}
			if !isConstructorFunctionExpression(functionNode) {
				return
			}
			top := stack[len(stack)-1]
			// A write to the parameter before this.x = x means that the
			// assignment may copy another value than the parameter property
			// was initialized with.
			if left, ok := node.Left.(*ast.Identifier); ok {
				if isReferenceFromParameter(left) {
					top.assignedBeforeUnnecessary[left.Name] = true
				}
				return
			}
			leftName := getPropertyName(node.Left)
			if leftName == "" {
				return
			}
			switch node.Operator {
			case "??=", "&&=", "=", "||=":
			default:
				top.assignedBeforeUnnecessary[leftName] = true
				return
			}
			rightID := getIdentifier(node.Right)
			if rightID == nil || leftName != rightID.Name || !isReferenceFromParameter(rightID) {
				return
			}
			hasParameterProperty := false
			for _, param := range functionNode.(*ast.FunctionExpression).Params {
				if isParameterPropertyWithName(param, rightID.Name) {
					hasParameterProperty = true
				}
			}
			if hasParameterProperty && !top.assignedBeforeUnnecessary[leftName] {
				top.unnecessaryAssignments = append(top.unnecessaryAssignments, unnecessaryAssignment{name: leftName, node: node})
			}
		},
		"PropertyDefinition AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			name := getPropertyName(node.Left)
			if name == "" {
				return
			}
			functionNode := findParentFunction(node)
			if functionNode != nil {
				if !isArrowIIFE(functionNode) {
					return
				}
				pd := findParentPropertyDefinition(node)
				if pd == nil || pd.(*ast.PropertyDefinition).Value != functionNode.GetParent() {
					return
				}
			}
			stack[len(stack)-1].assignedBeforeConstructor[name] = true
		},
	}
}

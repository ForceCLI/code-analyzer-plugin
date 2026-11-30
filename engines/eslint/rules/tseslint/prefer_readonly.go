package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-readonly", preferReadonly) }

type preferReadonlyOptions struct {
	OnlyInlineLambdas bool `json:"onlyInlineLambdas"`
}

const preferReadonlyFunctionScopeBoundaries = "ArrowFunctionExpression, FunctionDeclaration, FunctionExpression, MethodDefinition"

// preferReadonly ports prefer-readonly.
func preferReadonly(ctx *linter.RuleContext) linter.Listeners {
	var options preferReadonlyOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	sc := ctx.SourceCode
	var classScopeStack []*preferReadonlyClassScope

	isDestructuringAssignment := func(node *tsapi.Node) bool {
		current := node.Parent
		for current != nil {
			parent := current.Parent
			if parent == nil {
				break
			}
			if parent.Kind == tsapi.KindObjectLiteralExpression || parent.Kind == tsapi.KindArrayLiteralExpression || parent.Kind == tsapi.KindSpreadAssignment ||
				(parent.Kind == tsapi.KindSpreadElement && parent.Parent != nil && parent.Parent.Kind == tsapi.KindArrayLiteralExpression) {
				current = parent
			} else if parent.Kind == tsapi.KindBinaryExpression && current.Kind != tsapi.KindPropertyAccessExpression {
				binary := parent.AsBinaryExpression()
				return binary.Left == current && binary.OperatorToken.Kind == tsapi.KindEqualsToken
			} else {
				break
			}
		}
		return false
	}
	handlePropertyAccessExpression := func(node, parent *tsapi.Node, classScope *preferReadonlyClassScope) {
		if parent.Kind == tsapi.KindBinaryExpression {
			binary := parent.AsBinaryExpression()
			if binary.Left == node && tu.IsAssignmentKind(binary.OperatorToken.Kind) {
				classScope.addVariableModification(node)
			}
			return
		}
		if parent.Kind == tsapi.KindDeleteExpression || isDestructuringAssignment(node) {
			classScope.addVariableModification(node)
			return
		}
		var operator tsapi.Kind
		var operand *tsapi.Node
		switch parent.Kind {
		case tsapi.KindPostfixUnaryExpression:
			operator, operand = parent.AsPostfixUnaryExpression().Operator, parent.AsPostfixUnaryExpression().Operand
		case tsapi.KindPrefixUnaryExpression:
			operator, operand = parent.AsPrefixUnaryExpression().Operator, parent.AsPrefixUnaryExpression().Operand
		default:
			return
		}
		if operator == tsapi.KindPlusPlusToken || operator == tsapi.KindMinusMinusToken {
			classScope.addVariableModification(operand)
		}
	}
	isFunctionScopeBoundaryInStack := func(node ast.Node) bool {
		if len(classScopeStack) == 0 {
			return false
		}
		tsNode := services.ESTreeNodeToTSNode(node)
		if tsNode.Kind == tsapi.KindConstructor {
			return false
		}
		return tu.IsFunctionScopeBoundary(tsNode)
	}
	getTypeAnnotationForViolatingNode := func(node ast.Node, t, initializerType *tsapi.Type) (string, bool) {
		annotation := checker.TypeToString(t)
		if tu.HasTypeFlags(initializerType, tsapi.TypeFlagsEnumLiteral) {
			variable := astutils.FindVariable(sc.GetScope(node), annotation)
			if variable == nil {
				return "", false
			}
			var definition ast.Node
			for _, def := range variable.Defs {
				if def.IsTypeDefinition() {
					definition = def.Node
					break
				}
			}
			if definition == nil {
				return "", false
			}
			if services.GetTypeAtLocation(definition) != t {
				return "", false
			}
		}
		return annotation, true
	}

	return linter.Listeners{
		preferReadonlyFunctionScopeBoundaries + ":exit": func(node ast.Node) {
			if tsutil.IsConstructor(node) {
				classScopeStack[len(classScopeStack)-1].exitConstructor()
			} else if isFunctionScopeBoundaryInStack(node) {
				classScopeStack[len(classScopeStack)-1].exitNonConstructor()
			}
		},
		"ClassDeclaration, ClassExpression": func(node ast.Node) {
			classScopeStack = append(classScopeStack, newPreferReadonlyClassScope(checker, services.ESTreeNodeToTSNode(node), options.OnlyInlineLambdas))
		},
		"ClassDeclaration, ClassExpression:exit": func(ast.Node) {
			finalized := classScopeStack[len(classScopeStack)-1]
			classScopeStack = classScopeStack[:len(classScopeStack)-1]
			for _, violatingNode := range finalized.finalizeUnmodifiedPrivateNonReadonlys() {
				esNode := services.TSNodeToESTreeNode(violatingNode)
				nameNode := services.TSNodeToESTreeNode(violatingNode.Name())
				descriptor := linter.ReportDescriptor{
					MessageID: "preferReadonly",
					Data:      map[string]any{"name": sc.GetText(nameNode)},
				}
				switch n := esNode.(type) {
				case *ast.MethodDefinition, *ast.PropertyDefinition, *ast.TSAbstractMethodDefinition:
					descriptor.Loc = linter.LocOf(getMemberHeadLoc(sc, esNode))
				case *ast.TSParameterProperty:
					name, _ := nameNode.(*ast.Identifier)
					nodeName := ""
					if name != nil {
						nodeName = name.Name
					}
					descriptor.Loc = linter.LocOf(getParameterPropertyHeadLoc(sc, n, nodeName))
				default:
					descriptor.Node = esNode
				}
				typeAnnotation, hasTypeAnnotation := "", false
				if property, ok := esNode.(*ast.PropertyDefinition); ok && property.TypeAnnotation == nil && property.Value != nil {
					if name, ok := nameNode.(*ast.Identifier); ok && finalized.memberHasConstructorModifications(name.Name) {
						violatingType := services.GetTypeAtLocation(esNode)
						initializerType := services.GetTypeAtLocation(property.Value)
						if initializerType != violatingType && tu.HasTypeFlags(initializerType, tsapi.TypeFlagsLiteral) {
							typeAnnotation, hasTypeAnnotation = getTypeAnnotationForViolatingNode(esNode, violatingType, initializerType)
						}
					}
				}
				descriptor.Fix = func(f *linter.RuleFixer) []linter.Fix {
					var target linter.Ranged = nameNode
					if property, ok := esNode.(*ast.PropertyDefinition); ok && property.Computed {
						target = sc.GetTokenBefore(nameNode)
					}
					fixes := linter.Fixes(f.InsertTextBefore(target, "readonly "))
					if hasTypeAnnotation {
						fixes = append(fixes, f.InsertTextAfter(nameNode, ": "+typeAnnotation))
					}
					return fixes
				}
				ctx.Report(descriptor)
			}
		},
		preferReadonlyFunctionScopeBoundaries: func(node ast.Node) {
			if tsutil.IsConstructor(node) {
				classScopeStack[len(classScopeStack)-1].enterConstructor(services.ESTreeNodeToTSNode(node))
			} else if isFunctionScopeBoundaryInStack(node) {
				classScopeStack[len(classScopeStack)-1].enterNonConstructor()
			}
		},
		"MemberExpression": func(n ast.Node) {
			if len(classScopeStack) == 0 {
				return
			}
			node := n.(*ast.MemberExpression)
			classScope := classScopeStack[len(classScopeStack)-1]
			tsNode := services.ESTreeNodeToTSNode(node)
			if !node.Computed {
				handlePropertyAccessExpression(tsNode, tsNode.Parent, classScope)
				return
			}
			if tsNode.Kind == tsapi.KindElementAccessExpression && tsNode.Parent.Kind == tsapi.KindBinaryExpression {
				binary := tsNode.Parent.AsBinaryExpression()
				if binary.Left == tsNode && tu.IsAssignmentKind(binary.OperatorToken.Kind) {
					if memberName, ok := tsutil.GetStaticMemberAccessValue(node, sc); ok {
						classScope.addVariableModificationByName(tsNode.Expression(), memberName)
					}
				}
			}
		},
	}
}

const (
	outsideConstructor          = -1
	directlyInsideConstructor   = 0
	typeToClassClassAndInstance = 0
	typeToClassClass            = 1
	typeToClassInstance         = 2
	typeToClassNone             = 3
)

// orderedMembers maps member names to their declarations in the order in
// which the names were first set, as a JavaScript Map does.
type orderedMembers struct {
	names []string
	nodes map[string]*tsapi.Node
}

func (m *orderedMembers) set(name string, node *tsapi.Node) {
	if m.nodes == nil {
		m.nodes = map[string]*tsapi.Node{}
	}
	if _, ok := m.nodes[name]; !ok {
		m.names = append(m.names, name)
	}
	m.nodes[name] = node
}

func (m *orderedMembers) delete(name string) {
	if _, ok := m.nodes[name]; !ok {
		return
	}
	delete(m.nodes, name)
	for i, n := range m.names {
		if n == name {
			m.names = append(m.names[:i:i], m.names[i+1:]...)
			break
		}
	}
}

func (m *orderedMembers) values() []*tsapi.Node {
	out := make([]*tsapi.Node, 0, len(m.names))
	for _, name := range m.names {
		out = append(out, m.nodes[name])
	}
	return out
}

// preferReadonlyClassScope is upstream's ClassScope.
type preferReadonlyClassScope struct {
	checker                                    *tsapi.Checker
	onlyInlineLambdas                          bool
	classType                                  *tsapi.Type
	constructorScopeDepth                      int
	memberVariableModifications                map[string]bool
	memberVariableWithConstructorModifications map[string]bool
	privateModifiableMembers                   orderedMembers
	privateModifiableStatics                   orderedMembers
	staticVariableModifications                map[string]bool
}

func newPreferReadonlyClassScope(checker *tsapi.Checker, classNode *tsapi.Node, onlyInlineLambdas bool) *preferReadonlyClassScope {
	s := &preferReadonlyClassScope{
		checker:                     checker,
		onlyInlineLambdas:           onlyInlineLambdas,
		constructorScopeDepth:       outsideConstructor,
		memberVariableModifications: map[string]bool{},
		memberVariableWithConstructorModifications: map[string]bool{},
		staticVariableModifications:                map[string]bool{},
	}
	classType := checker.GetTypeAtLocation(classNode)
	if classType.Flags()&tsapi.TypeFlagsIntersection != 0 {
		s.classType = classType.Types()[0]
	} else {
		s.classType = classType
	}
	for _, member := range classNode.Members() {
		if member.Kind == tsapi.KindPropertyDeclaration {
			s.addDeclaredVariable(member)
		}
	}
	return s
}

func (s *preferReadonlyClassScope) addDeclaredVariable(node *tsapi.Node) {
	flags := tsapi.CombinedModifierFlags(node)
	if !(flags&tsapi.ModifierFlagsPrivate != 0 || node.Name().Kind == tsapi.KindPrivateIdentifier) || flags&(tsapi.ModifierFlagsAccessor|tsapi.ModifierFlagsReadonly) != 0 {
		return
	}
	if s.onlyInlineLambdas {
		if initializer := node.Initializer(); initializer != nil && initializer.Kind != tsapi.KindArrowFunction {
			return
		}
	}
	memberName, ok := preferReadonlyMemberName(node.Name())
	if !ok {
		return
	}
	if flags&tsapi.ModifierFlagsStatic != 0 {
		s.privateModifiableStatics.set(memberName, node)
	} else {
		s.privateModifiableMembers.set(memberName, node)
	}
}

func (s *preferReadonlyClassScope) addVariableModification(node *tsapi.Node) {
	access := node.AsPropertyAccessExpression()
	s.addVariableModificationByName(access.Expression, access.Name().Text())
}

func (s *preferReadonlyClassScope) addVariableModificationByName(expression *tsapi.Node, memberName string) {
	modifierType := s.checker.GetTypeAtLocation(expression)
	relation := s.getTypeToClassRelation(modifierType)
	if relation == typeToClassInstance && s.constructorScopeDepth == directlyInsideConstructor {
		s.memberVariableWithConstructorModifications[memberName] = true
		return
	}
	if relation == typeToClassInstance || relation == typeToClassClassAndInstance {
		s.memberVariableModifications[memberName] = true
	}
	if relation == typeToClassClass || relation == typeToClassClassAndInstance {
		s.staticVariableModifications[memberName] = true
	}
}

func (s *preferReadonlyClassScope) enterConstructor(node *tsapi.Node) {
	s.constructorScopeDepth = directlyInsideConstructor
	for _, parameter := range node.Parameters() {
		if tsapi.CombinedModifierFlags(parameter)&tsapi.ModifierFlagsPrivate != 0 {
			s.addDeclaredVariable(parameter)
		}
	}
}

func (s *preferReadonlyClassScope) enterNonConstructor() {
	if s.constructorScopeDepth != outsideConstructor {
		s.constructorScopeDepth++
	}
}

func (s *preferReadonlyClassScope) exitConstructor() {
	s.constructorScopeDepth = outsideConstructor
}

func (s *preferReadonlyClassScope) exitNonConstructor() {
	if s.constructorScopeDepth != outsideConstructor {
		s.constructorScopeDepth--
	}
}

func (s *preferReadonlyClassScope) finalizeUnmodifiedPrivateNonReadonlys() []*tsapi.Node {
	for name := range s.memberVariableModifications {
		s.privateModifiableMembers.delete(name)
	}
	for name := range s.staticVariableModifications {
		s.privateModifiableStatics.delete(name)
	}
	return append(s.privateModifiableMembers.values(), s.privateModifiableStatics.values()...)
}

func (s *preferReadonlyClassScope) getTypeToClassRelation(t *tsapi.Type) int {
	if t.Flags()&tsapi.TypeFlagsIntersection != 0 {
		result := typeToClassNone
		for _, subType := range t.Types() {
			switch s.getTypeToClassRelation(subType) {
			case typeToClassClass:
				if result == typeToClassInstance {
					return typeToClassClassAndInstance
				}
				result = typeToClassClass
			case typeToClassInstance:
				if result == typeToClassClass {
					return typeToClassClassAndInstance
				}
				result = typeToClassInstance
			}
		}
		return result
	}
	if t.Flags()&tsapi.TypeFlagsUnion != 0 {
		// A union of a class or instance with another type prevents access
		// to private members, so the union is of classes or instances.
		return s.getTypeToClassRelation(t.Types()[0])
	}
	if t.Symbol() == nil || !tu.TypeIsOrHasBaseType(s.checker, t, s.classType) {
		return typeToClassNone
	}
	if tu.IsObjectType(t) && tu.IsObjectFlagSet(t, tsapi.ObjectFlagsAnonymous) {
		return typeToClassClass
	}
	return typeToClassInstance
}

func (s *preferReadonlyClassScope) memberHasConstructorModifications(name string) bool {
	return s.memberVariableWithConstructorModifications[name]
}

// preferReadonlyMemberName is prefer-readonly's getMemberName.
func preferReadonlyMemberName(name *tsapi.Node) (string, bool) {
	switch name.Kind {
	case tsapi.KindIdentifier, tsapi.KindPrivateIdentifier, tsapi.KindStringLiteral, tsapi.KindNoSubstitutionTemplateLiteral, tsapi.KindNumericLiteral:
		return name.Text(), true
	case tsapi.KindComputedPropertyName:
		expression := name.Expression()
		if expression.Kind == tsapi.KindNumericLiteral {
			return expression.Text(), true
		}
		if expression.Kind == tsapi.KindPropertyAccessExpression {
			object := expression.Expression()
			if object.Kind == tsapi.KindIdentifier && object.Text() == "Symbol" {
				return tsapi.NodeText(expression), true
			}
		}
	}
	return "", false
}

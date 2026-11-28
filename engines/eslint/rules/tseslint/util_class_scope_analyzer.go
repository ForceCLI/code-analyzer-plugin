package tseslint

import (
	"reflect"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// classMember ports Member of dist/util/class-scope-analyzer.
type classMember struct {
	node       ast.Node
	key        string
	name       string
	nameNode   ast.Node
	writeCount int
	readCount  int
}

// memberName is the result of extractNameForMember and its helpers.
type memberName struct {
	codeName string
	key      string
	nameNode ast.Node
}

func privateKey(node *ast.PrivateIdentifier) string {
	return "#private@@" + node.Name
}

func extractComputedName(node ast.Node) *memberName {
	switch n := node.(type) {
	case *ast.Literal:
		name := "null"
		if n.Value != nil || n.Regex != nil || n.Bigint != "" {
			name = tsutil.LiteralString(n)
		}
		return &memberName{codeName: name, key: name, nameNode: n}
	case *ast.TemplateLiteral:
		if len(n.Expressions) == 0 {
			name := n.Quasis[0].(*ast.TemplateElement).Value.Raw
			return &memberName{codeName: name, key: name, nameNode: n}
		}
	}
	return nil
}

func extractNonComputedName(node ast.Node) *memberName {
	switch n := node.(type) {
	case *ast.PrivateIdentifier:
		return &memberName{codeName: "#" + n.Name, key: privateKey(n), nameNode: n}
	case *ast.Identifier:
		return &memberName{codeName: n.Name, key: n.Name, nameNode: n}
	}
	return nil
}

func extractNameForMember(node ast.Node) *memberName {
	if p, ok := node.(*ast.TSParameterProperty); ok {
		identifier := p.Parameter
		if a, ok := identifier.(*ast.AssignmentPattern); ok {
			identifier = a.Left
		}
		return extractNonComputedName(identifier)
	}
	key := tsutil.MemberKey(node)
	if tsutil.IsComputed(node) || key.Type() == "Literal" {
		return extractComputedName(key)
	}
	return extractNonComputedName(key)
}

func extractNameForMemberExpression(node *ast.MemberExpression) *memberName {
	if node.Computed {
		return extractComputedName(node.Property)
	}
	return extractNonComputedName(node.Property)
}

func newClassMember(node ast.Node) *classMember {
	name := extractNameForMember(node)
	if name == nil {
		return nil
	}
	return &classMember{node: node, key: name.key, name: name.codeName, nameNode: name.nameNode}
}

func (m *classMember) isAccessor() bool {
	switch n := m.node.(type) {
	case *ast.MethodDefinition:
		return n.Kind == "set" || n.Kind == "get"
	case *ast.TSAbstractMethodDefinition:
		return n.Kind == "set" || n.Kind == "get"
	case *ast.AccessorProperty, *ast.TSAbstractAccessorProperty:
		return true
	}
	return false
}

func (m *classMember) isHashPrivate() bool {
	key := tsutil.MemberKey(m.node)
	return key != nil && key.Type() == "PrivateIdentifier"
}

func (m *classMember) isPrivate() bool {
	v, _ := m.node.Prop("accessibility")
	return v == "private"
}

func (m *classMember) isStatic() bool {
	v, _ := m.node.Prop("static")
	return v == true
}

func (m *classMember) isUsed() bool {
	return m.readCount > 0 || (m.writeCount > 0 && m.isAccessor())
}

// memberMap is a JavaScript Map of members by key: setting an existing key
// replaces the member and keeps its position.
type memberMap struct {
	keys  []string
	items map[string]*classMember
}

func (m *memberMap) set(member *classMember) {
	if m.items == nil {
		m.items = map[string]*classMember{}
	}
	if _, ok := m.items[member.key]; !ok {
		m.keys = append(m.keys, member.key)
	}
	m.items[member.key] = member
}

func (m *memberMap) get(key string) *classMember {
	return m.items[key]
}

func (m *memberMap) values() []*classMember {
	out := make([]*classMember, 0, len(m.keys))
	for _, k := range m.keys {
		out = append(out, m.items[k])
	}
	return out
}

func isWriteOnlyUsage(node, parent ast.Node) bool {
	var left ast.Node
	switch p := parent.(type) {
	case *ast.AssignmentExpression:
		left = p.Left
	case *ast.ForInStatement:
		left = p.Left
	case *ast.ForOfStatement:
		left = p.Left
	case *ast.AssignmentPattern:
		left = p.Left
	default:
		return false
	}
	if left != node {
		return false
	}
	if a, ok := parent.(*ast.AssignmentExpression); ok && a.Operator != "=" {
		return parentType(parent) == "ExpressionStatement"
	}
	return true
}

func countReference(identifierParent ast.Node, member *classMember) {
	grandparent := identifierParent.GetParent()
	if isWriteOnlyUsage(identifierParent, grandparent) {
		member.writeCount++
		return
	}
	greatGrandparent := grandparent.GetParent()
	greatType := ""
	if greatGrandparent != nil {
		greatType = greatGrandparent.Type()
	}
	switch g := grandparent.(type) {
	case *ast.UpdateExpression:
		if greatType == "ExpressionStatement" {
			member.writeCount++
			return
		}
	case *ast.Property:
		if greatType == "ObjectPattern" && g.Value == identifierParent {
			member.writeCount++
			return
		}
	case *ast.RestElement, *ast.ArrayPattern:
		member.writeCount++
		return
	}
	member.readCount++
}

// thisScope ports ThisScope and its subclasses IntermediateScope and
// ClassScope (isClass) of the class scope analyzer.
type thisScope struct {
	isStaticThisContext bool
	childScopes         []*thisScope
	sm                  *scope.ScopeManager
	upper               *thisScope
	thisContext         *thisScope

	isClass   bool
	className string
	hasName   bool
	theClass  ast.Node
	instance  memberMap
	static    memberMap
}

func newIntermediateScope(sm *scope.ScopeManager, upper *thisScope, node ast.Node) *thisScope {
	s := &thisScope{sm: sm, upper: upper}
	switch n := node.(type) {
	case *ast.Program:
		return s
	case *ast.StaticBlock:
		s.thisContext, s.isStaticThisContext = upper, true
		return s
	default:
		parent := n.GetParent()
		switch p := parent.(type) {
		case *ast.MethodDefinition:
			if p.Value == node {
				s.thisContext, s.isStaticThisContext = upper, p.Static
				return s
			}
		case *ast.PropertyDefinition:
			if p.Value == node {
				s.thisContext, s.isStaticThisContext = upper, p.Static
				return s
			}
		}
		params, _ := node.Prop("params")
		list, _ := params.([]ast.Node)
		if upper != nil && len(list) > 0 {
			if id, ok := list[0].(*ast.Identifier); ok && id.Name == "this" {
				if ta, ok := id.TypeAnnotation.(*ast.TSTypeAnnotation); ok {
					if ref, ok := ta.TypeAnnotation.(*ast.TSTypeReference); ok {
						if name, ok := ref.TypeName.(*ast.Identifier); ok {
							if context := upper.findClassScopeWithName(name.Name); context != nil {
								s.thisContext = context
								return s
							}
						}
					}
				}
			}
		}
	}
	return s
}

func newClassScope(theClass ast.Node, upper *thisScope, sm *scope.ScopeManager) *thisScope {
	s := &thisScope{sm: sm, upper: upper, isClass: true, theClass: theClass}
	s.thisContext = s
	if id, _ := theClass.Prop("id"); id != nil {
		if ident, ok := id.(*ast.Identifier); ok {
			s.className, s.hasName = ident.Name, true
		}
	}
	body, _ := theClass.Prop("body")
	classBody, _ := body.(*ast.ClassBody)
	if classBody == nil {
		return s
	}
	for _, memberNode := range classBody.Body {
		switch memberNode.Type() {
		case "MethodDefinition":
			if m := memberNode.(*ast.MethodDefinition); m.Kind == "constructor" {
				params, _ := m.Value.Prop("params")
				list, _ := params.([]ast.Node)
				for _, parameter := range list {
					if parameter.Type() != "TSParameterProperty" {
						continue
					}
					if member := newClassMember(parameter); member != nil {
						s.instance.set(member)
					}
				}
				continue
			}
			fallthrough
		case "AccessorProperty", "PropertyDefinition", "TSAbstractAccessorProperty", "TSAbstractMethodDefinition", "TSAbstractPropertyDefinition":
			member := newClassMember(memberNode)
			if member == nil {
				continue
			}
			if member.isStatic() {
				s.static.set(member)
			} else {
				s.instance.set(member)
			}
		}
	}
	return s
}

func (s *thisScope) findClassScopeWithName(name string) *thisScope {
	for current := s; current != nil; current = current.upper {
		if current.isClass && current.hasName && current.className == name {
			return current
		}
	}
	return nil
}

func (s *thisScope) findNearestScope(node ast.Node) *scope.Scope {
	current := node
	for {
		found := s.sm.Acquire(current, false)
		if current.GetParent() == nil {
			return found
		}
		current = current.GetParent()
		if found != nil {
			return found
		}
	}
}

func (s *thisScope) findVariableInScope(node ast.Node, name string) *scope.Variable {
	for current := s.findNearestScope(node); current != nil; current = current.Upper {
		if v := current.Set[name]; v != nil {
			return v
		}
	}
	return nil
}

// objectClass is the class whose members a member expression's object
// refers to, and whether it refers to the instance or static members.
type objectClass struct {
	thisContext *thisScope
	static      bool
}

func (s *thisScope) getObjectClass(node *ast.MemberExpression) *objectClass {
	switch object := node.Object.(type) {
	case *ast.ThisExpression:
		if s.thisContext == nil {
			return nil
		}
		return &objectClass{thisContext: s.thisContext, static: s.isStaticThisContext}
	case *ast.Identifier:
		if context := s.findClassScopeWithName(object.Name); context != nil {
			return &objectClass{thisContext: context, static: true}
		}
		variable := s.findVariableInScope(node, object.Name)
		if variable == nil || len(variable.Defs) == 0 {
			return nil
		}
		firstDef := variable.Defs[0]
		if declarator, ok := firstDef.Node.(*ast.VariableDeclarator); ok {
			if declarator.Init == nil || declarator.Init.Type() != "ThisExpression" {
				return nil
			}
			for _, ref := range variable.References {
				if ref.IsWrite() && !ref.Init {
					return nil
				}
			}
			return &objectClass{thisContext: s.thisContext, static: s.isStaticThisContext}
		}
		var typeAnnotation ast.Node
		if v, ok := firstDef.Name.Prop("typeAnnotation"); ok && v != nil {
			if ta, ok := v.(*ast.TSTypeAnnotation); ok {
				typeAnnotation = ta.TypeAnnotation
			}
		}
		if typeAnnotation == nil {
			return nil
		}
		if ref, ok := typeAnnotation.(*ast.TSTypeReference); ok {
			if name, ok := ref.TypeName.(*ast.Identifier); ok {
				if context := s.findClassScopeWithName(name.Name); context != nil {
					return &objectClass{thisContext: context}
				}
			}
		}
		if query, ok := typeAnnotation.(*ast.TSTypeQuery); ok {
			if name, ok := query.ExprName.(*ast.Identifier); ok {
				if context := s.findClassScopeWithName(name.Name); context != nil {
					return &objectClass{thisContext: context, static: true}
				}
			}
		}
	}
	return nil
}

// visit dispatches a node as the scope manager's Visitor does without
// visitChildrenEvenIfSelectorExists: a node with a handler is left to the
// handler.
func (s *thisScope) visit(node ast.Node) {
	if node == nil || reflect.ValueOf(node).IsNil() {
		return
	}
	switch n := node.(type) {
	case *ast.AssignmentExpression:
		s.visitChildren(n)
		if n.Right.Type() == "ThisExpression" {
			if pattern, ok := n.Left.(*ast.ObjectPattern); ok {
				s.handleThisDestructuring(pattern)
			}
		}
	case *ast.AssignmentPattern:
		s.visitChildren(n)
		if n.Right.Type() == "ThisExpression" {
			if pattern, ok := n.Left.(*ast.ObjectPattern); ok {
				s.handleThisDestructuring(pattern)
			}
		}
	case *ast.ClassDeclaration, *ast.ClassExpression:
		classScope := newClassScope(n, s, s.sm)
		s.childScopes = append(s.childScopes, classScope)
		classScope.visitChildren(n)
	case *ast.FunctionDeclaration, *ast.FunctionExpression, *ast.StaticBlock:
		intermediate := newIntermediateScope(s.sm, s, n)
		s.childScopes = append(s.childScopes, intermediate)
		intermediate.visitChildren(n)
	case *ast.MemberExpression:
		s.visitChildren(n)
		if n.Property.Type() == "PrivateIdentifier" {
			return
		}
		propertyName := extractNameForMemberExpression(n)
		if propertyName == nil {
			return
		}
		objectClass := s.getObjectClass(n)
		if objectClass == nil || objectClass.thisContext == nil {
			return
		}
		members := &objectClass.thisContext.instance
		if objectClass.static {
			members = &objectClass.thisContext.static
		}
		if member := members.get(propertyName.key); member != nil {
			countReference(n, member)
		}
	case *ast.PrivateIdentifier:
		s.visitChildren(n)
		switch p := n.Parent.(type) {
		case *ast.MethodDefinition:
			if p.Key == ast.Node(n) {
				return
			}
		case *ast.PropertyDefinition:
			if p.Key == ast.Node(n) {
				return
			}
		}
		key := privateKey(n)
		for current := s; current != nil; current = current.upper {
			if current.thisContext != nil {
				member := current.thisContext.instance.get(key)
				if member == nil {
					member = current.thisContext.static.get(key)
				}
				if member != nil {
					countReference(n.Parent, member)
					return
				}
			}
		}
	case *ast.VariableDeclarator:
		s.visitChildren(n)
		if n.Init != nil && n.Init.Type() == "ThisExpression" {
			if pattern, ok := n.ID.(*ast.ObjectPattern); ok {
				s.handleThisDestructuring(pattern)
			}
		}
	default:
		s.visitChildren(node)
	}
}

func (s *thisScope) visitChildren(node ast.Node) {
	node.EachChild(s.visit)
}

func (s *thisScope) handleThisDestructuring(pattern *ast.ObjectPattern) {
	if s.thisContext == nil {
		return
	}
	for _, prop := range pattern.Properties {
		p, ok := prop.(*ast.Property)
		if !ok || p.Computed {
			continue
		}
		key, ok := p.Key.(*ast.Identifier)
		if !ok {
			continue
		}
		members := &s.thisContext.instance
		if s.isStaticThisContext {
			members = &s.thisContext.static
		}
		if member := members.get(key.Name); member != nil {
			countReference(key, member)
		}
	}
}

// analyzeClassMemberUsage ports analyzeClassMemberUsage: the class scopes
// of a program, in the order of a depth-first traversal of the scopes.
func analyzeClassMemberUsage(program *ast.Program, sm *scope.ScopeManager) []*thisScope {
	root := newIntermediateScope(sm, nil, program)
	root.visit(program)
	var classes []*thisScope
	var traverse func(*thisScope)
	traverse = func(current *thisScope) {
		if current.isClass {
			classes = append(classes, current)
		}
		for _, child := range current.childScopes {
			traverse(child)
		}
	}
	traverse(root)
	return classes
}

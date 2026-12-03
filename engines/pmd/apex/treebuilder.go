package apex

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/summit"
)

// treeBuilder mirrors PMD's ApexTreeBuilder.kt; the functions keep the names
// of the Kotlin functions.
type treeBuilder struct {
	doc      *document
	comments *commentBuilder
}

type buildError struct{ msg string }

func (e *buildError) Error() string { return e.msg }

func (b *treeBuilder) fail(format string, args ...any) {
	panic(&buildError{msg: fmt.Sprintf(format, args...)})
}

// buildTree mirrors ApexTreeBuilder.buildTree.
func (b *treeBuilder) buildTree(cu *summit.CompilationUnit) (root *Node, err error) {
	defer func() {
		if r := recover(); r != nil {
			if be, ok := r.(*buildError); ok {
				root, err = nil, be
				return
			}
			panic(r)
		}
	}()
	baseNode := b.build(cu, nil)
	if baseNode == nil {
		b.fail("Unable to build tree")
	}
	root = &Node{Kind: "ApexFile", wrap: wrapRoot, single: cu}
	root.region = textRegion{0, b.doc.length}
	root.hasRegion = true
	root.addChild(baseNode)

	b.generateAdditional(root)
	b.postProcessTree(root)
	b.comments.addFormalComments(b.doc)
	return root, nil
}

// postProcessTree mirrors ApexTreeBuilder.postProcessTree: a post-order
// traversal that computes text regions and records comment information. The
// root is visited without the per-node processing, as
// ApexVisitor.visit(ASTApexFile) does.
func (b *treeBuilder) postProcessTree(root *Node) {
	var visit func(n *Node)
	visit = func(n *Node) {
		for _, c := range n.Children {
			visit(c)
		}
		if n == root {
			return
		}
		b.calculateTextRegion(n)
		switch n.Kind {
		case "CatchBlockStatement":
			n.containsComment = b.comments.containsComments(n)
		case "UserInterface", "Property", "UserClass", "FieldDeclaration", "Method":
			b.comments.buildFormalComment(n)
		}
	}
	visit(root)
}

func (b *treeBuilder) build(node summit.Node, parent *Node) *Node {
	switch n := node.(type) {
	case nil:
		return nil
	case *summit.CompilationUnit:
		// ApexTreeBuilder.buildCompilationUnit
		if n.TypeDeclaration != nil {
			return b.build(n.TypeDeclaration, parent)
		}
		if n.AnonymousUnit != nil {
			return b.build(n.AnonymousUnit, parent)
		}
		return nil
	case *summit.AnonymousUnit:
		return b.withChildren(newSingle("AnonymousBlock", n), n)
	case summit.TypeDeclaration:
		return b.buildTypeDeclaration(n)
	case *summit.EnumValue:
		return b.buildEnumValue(n)
	case *summit.MethodDeclaration:
		return b.buildMethodDeclaration(n, parent)
	case *summit.PropertyDeclaration:
		return b.buildPropertyDeclaration(n)
	case *summit.FieldDeclarationGroup:
		return b.buildFieldDeclarationGroup(n)
	case *summit.FieldDeclaration:
		return b.buildFieldDeclaration(n)
	case *summit.CompoundStatement:
		return b.withChildren(newSingle("BlockStatement", n), n)
	case *summit.ExpressionStatement:
		return b.withChildren(newSingle("ExpressionStatement", n), n)
	case *summit.AssignExpression:
		return b.withChildren(newSingle("AssignmentExpression", n), n)
	case *summit.ArrayExpression:
		return b.buildArrayExpression(n)
	case *summit.LiteralExpression:
		return b.withChildren(newSingle("LiteralExpression", n), n)
	case *summit.CastExpression:
		return b.withChildren(newSingle("CastExpression", n), n)
	case *summit.BinaryExpression:
		return b.buildBinaryExpression(n)
	case *summit.UnaryExpression:
		return b.buildUnaryExpression(n)
	case *summit.SuperExpression:
		return b.withChildren(newSingle("SuperVariableExpression", n), n)
	case *summit.ThisExpression:
		return b.withChildren(newSingle("ThisVariableExpression", n), n)
	case *summit.TypeRefExpression:
		return b.withChildren(newSingle("ClassRefExpression", n), n)
	case *summit.FieldExpression:
		return b.buildFieldExpression(n)
	case *summit.VariableExpression:
		return b.buildVariableExpression(n)
	case *summit.CallExpression:
		return b.buildCallExpression(n)
	case *summit.TernaryExpression:
		return b.buildTernaryExpression(n)
	case *summit.NewExpression:
		return b.build(n.Initializer, parent)
	case *summit.SoqlExpression:
		return b.withChildren(newSingle("SoqlExpression", n), n)
	case *summit.SoslExpression:
		return b.withChildren(newSingle("SoslExpression", n), n)
	case *summit.SoqlOrSoslBinding:
		return b.withChildren(newSingle("BindExpressions", n), n)
	case *summit.ConstructorInitializer:
		return b.buildConstructorInitializer(n)
	case *summit.ValuesInitializer:
		return b.buildValuesInitializer(n)
	case *summit.MapInitializer:
		return b.buildMapInitializer(n)
	case *summit.SizedArrayInitializer:
		return b.withChildren(newSingle("NewListInitExpression", n), n)
	case *summit.DmlStatement:
		return b.buildDmlStatement(n)
	case *summit.IfStatement:
		return b.buildIfStatement(n)
	case *summit.VariableDeclarationStatement:
		return b.buildVariableDeclarationGroup(n.Group)
	case *summit.VariableDeclarationGroup:
		return b.buildVariableDeclarationGroup(n)
	case *summit.VariableDeclaration:
		return b.buildVariableDeclaration(n)
	case *summit.EnhancedForLoopStatement:
		return b.buildEnhancedForLoopStatement(n)
	case *summit.DoWhileLoopStatement:
		return b.buildDoWhileLoopStatement(n)
	case *summit.WhileLoopStatement:
		return b.buildWhileLoopStatement(n)
	case *summit.ForLoopStatement:
		return b.buildForLoopStatement(n)
	case *summit.SwitchStatement:
		return b.withChildren(newSingle("SwitchStatement", n), n)
	case summit.When:
		return b.buildSwitchWhen(n)
	case *summit.ReturnStatement:
		return b.withChildren(newSingle("ReturnStatement", n), n)
	case *summit.RunAsStatement:
		return b.withChildren(newSingle("RunAsBlockStatement", n), n)
	case *summit.ThrowStatement:
		return b.withChildren(newSingle("ThrowStatement", n), n)
	case *summit.TryStatement:
		return b.buildTryStatement(n)
	case *summit.CatchBlock:
		return b.buildCatchBlock(n)
	case *summit.BreakStatement:
		return b.withChildren(newSingle("BreakStatement", n), n)
	case *summit.ContinueStatement:
		return b.withChildren(newSingle("ContinueStatement", n), n)
	case *summit.ParameterDeclaration:
		return b.buildParameterDeclaration(n)
	case *summit.AnnotationModifier:
		return b.withChildren(newSingle("Annotation", n), n)
	case *summit.ElementArgument:
		return b.withChildren(newSingle("AnnotationParameter", n), n)
	case summit.ElementValue, *summit.Identifier, *summit.KeywordModifier, *summit.TypeRef:
		return nil
	}
	b.fail("No adapter exists for type %T", node)
	return nil
}

func (b *treeBuilder) withChildren(n *Node, s summit.Node) *Node {
	b.buildChildren(s, n, nil)
	return n
}

func (b *treeBuilder) buildAndSetParent(node summit.Node, parent *Node) *Node {
	c := b.build(node, parent)
	if c != nil {
		parent.addChild(c)
	}
	return c
}

// buildChildren builds a wrapper for each child of node, skipping those for
// which exclude returns true.
func (b *treeBuilder) buildChildren(node summit.Node, parent *Node, exclude func(summit.Node) bool) {
	for _, c := range node.Children() {
		if exclude != nil && exclude(c) {
			continue
		}
		b.buildAndSetParent(c, parent)
	}
}

func isModifierOf(mods []summit.Modifier) func(summit.Node) bool {
	return func(n summit.Node) bool {
		for _, m := range mods {
			if summit.Node(m) == n {
				return true
			}
		}
		return false
	}
}

func (b *treeBuilder) buildTypeDeclaration(node summit.TypeDeclaration) *Node {
	var n *Node
	switch node.(type) {
	case *summit.ClassDeclaration:
		n = newSingle("UserClass", node)
	case *summit.InterfaceDeclaration:
		n = newSingle("UserInterface", node)
	case *summit.EnumDeclaration:
		n = newSingle("UserEnum", node)
	case *summit.TriggerDeclaration:
		n = newSingle("UserTrigger", node)
	}
	n.addChild(b.buildModifiers(node.GetModifiers()))
	if td, ok := node.(*summit.TriggerDeclaration); ok {
		// 1. Add the methods defined in the trigger.
		for _, m := range td.Body {
			if md, ok := m.(*summit.MethodDeclaration); ok {
				if c := b.buildMethodDeclaration(md, n); c != nil {
					n.addChild(c)
				}
			}
		}
		// 2. Create a synthetic "invoke" method for the trigger body.
		invoke := &Node{Kind: "Method", wrap: wrapMethod, method: &methodInfo{
			name:         "invoke",
			internalName: triggerInvoke,
			returnType:   "void",
		}}
		n.addChild(invoke)
		// 3. Add the expected modifier node.
		invoke.addChild(b.buildModifiers(nil))
		// 4. Add the rest of the body without a block statement.
		for _, m := range td.Body {
			if _, ok := m.(*summit.MethodDeclaration); !ok {
				b.buildAndSetParent(m, invoke)
			}
		}
	} else {
		b.buildChildren(node, n, isModifierOf(node.GetModifiers()))
	}
	return n
}

func methodFromNode(node *summit.MethodDeclaration) *methodInfo {
	name := node.ID.String
	internal := name
	if node.IsAnonymousInitializationCode() {
		internal = staticInitID
	} else if node.IsConstructor {
		internal = constructorID
	}
	m := &methodInfo{
		name:         name,
		internalName: internal,
		returnType:   caseNormalizedTypeIfPrimitive(node.ReturnType.AsCodeString()),
		loc:          node.SourceLocation(),
	}
	for _, p := range node.ParameterDeclarations {
		m.parameterTypes = append(m.parameterTypes, caseNormalizedTypeIfPrimitive(p.Type.AsCodeString()))
	}
	return m
}

func (b *treeBuilder) buildMethodDeclaration(node *summit.MethodDeclaration, parent *Node) *Node {
	if node.IsAnonymousInitializationCode() && !summit.HasKeyword(node, summit.KeywordStatic) {
		return b.build(node.Body, parent)
	}
	n := &Node{Kind: "Method", wrap: wrapMethod, method: methodFromNode(node), single: node}
	// Getters and setters default to the property's modifiers.
	mods := node.Modifiers
	if len(node.Modifiers) == 0 && parent != nil && parent.Kind == "Property" {
		mods = parent.single.(*summit.PropertyDeclaration).Modifiers
	}
	n.addChild(b.buildModifiers(mods))
	b.buildChildren(node, n, isModifierOf(node.Modifiers))
	return n
}

func (b *treeBuilder) buildPropertyDeclaration(node *summit.PropertyDeclaration) *Node {
	n := newSingle("Property", node)
	n.addChild(b.buildModifiers(node.Modifiers))
	b.buildChildren(node, n, isModifierOf(node.Modifiers))
	return n
}

func (b *treeBuilder) buildFieldDeclarationGroup(node *summit.FieldDeclarationGroup) *Node {
	n := newSingle("FieldDeclarationStatements", node)
	n.addChild(b.buildModifiers(node.Modifiers))
	b.buildChildren(node, n, isModifierOf(node.Modifiers))
	return n
}

func (b *treeBuilder) buildEnumValue(node *summit.EnumValue) *Node {
	enum := node.Parent().(*summit.EnumDeclaration)
	return &Node{Kind: "Field", wrap: wrapField, many: []summit.Node{enum, node.ID}, field: &fieldInfo{
		name:     node.ID,
		typeName: enum.ID.AsCodeString(),
		isEnum:   true,
	}}
}

// emptyVariableExpression builds the VariableExpression that PMD adds to a
// declaration for the declared name.
func (b *treeBuilder) emptyVariableExpression(id *summit.Identifier) *Node {
	v := newSingle("VariableExpression", id)
	v.addChild(b.buildReferenceExpression(nil, nil, "NONE", false))
	return v
}

func (b *treeBuilder) buildFieldDeclaration(node *summit.FieldDeclaration) *Node {
	n := newSingle("FieldDeclaration", node)
	b.buildChildren(node, n, nil)
	n.addChild(b.emptyVariableExpression(node.ID))
	return n
}

func (b *treeBuilder) buildArrayExpression(node *summit.ArrayExpression) *Node {
	kind := "ArrayLoadExpression"
	if a, ok := node.Parent().(*summit.AssignExpression); ok && summit.Node(a.Target) == summit.Node(node) {
		kind = "ArrayStoreExpression"
	}
	return b.withChildren(newSingle(kind, node), node)
}

func (b *treeBuilder) buildBinaryExpression(node *summit.BinaryExpression) *Node {
	var kind string
	switch node.Op {
	case summit.OpInstanceOf:
		kind = "InstanceOfExpression"
	case summit.OpGreaterThanOrEqual, summit.OpGreaterThan, summit.OpLessThan, summit.OpLessThanOrEqual,
		summit.OpEqual, summit.OpNotEqual, summit.OpAlternativeNotEqual, summit.OpExactlyEqual,
		summit.OpExactlyNotEqual, summit.OpLogicalAnd, summit.OpLogicalOr:
		kind = "BooleanExpression"
	default:
		kind = "BinaryExpression"
	}
	return b.withChildren(newSingle(kind, node), node)
}

func (b *treeBuilder) buildUnaryExpression(node *summit.UnaryExpression) *Node {
	kind := "PrefixExpression"
	if node.Op == summit.UnaryPostIncrement || node.Op == summit.UnaryPostDecrement {
		kind = "PostfixExpression"
	}
	return b.withChildren(newSingle(kind, node), node)
}

func (b *treeBuilder) buildFieldExpression(node *summit.FieldExpression) *Node {
	if v, ok := node.Obj.(*summit.VariableExpression); ok && strings.ToLower(v.ID.String) == "trigger" {
		return newSingle("TriggerVariableExpression", node)
	}
	receiver, components, isSafe := flattenExpression(node, nil)
	n := newSingle("VariableExpression", components[len(components)-1])
	n.addChild(b.buildReferenceExpression(components[:len(components)-1], receiver, referenceTypeOf(node), isSafe))
	return n
}

func (b *treeBuilder) buildVariableExpression(node *summit.VariableExpression) *Node {
	receiver, components, isSafe := flattenExpression(node, nil)
	n := newSingle("VariableExpression", components[len(components)-1])
	n.addChild(b.buildReferenceExpression(components[:len(components)-1], receiver, referenceTypeOf(node), isSafe))
	return n
}

func (b *treeBuilder) buildCallExpression(node *summit.CallExpression) *Node {
	switch strings.ToLower(node.ID.String) {
	case "this":
		return b.withChildren(newSingle("ThisMethodCallExpression", node), node)
	case "super":
		return b.withChildren(newSingle("SuperMethodCallExpression", node), node)
	}
	receiver, components, isSafe := flattenExpression(node.Receiver, nil)
	n := newSingle("MethodCallExpression", node)
	n.receiverComponents = components
	n.addChild(b.buildReferenceExpression(components, receiver, "METHOD", isSafe || node.IsSafe))
	b.buildChildren(node, n, func(c summit.Node) bool {
		return node.Receiver != nil && c == summit.Node(node.Receiver)
	})
	return n
}

// flattenExpression mirrors ApexTreeBuilder.flattenExpression: it turns a
// chain of field and variable expressions into a list of identifiers and the
// remaining receiver expression.
func flattenExpression(node summit.Expression, components []*summit.Identifier) (summit.Expression, []*summit.Identifier, bool) {
	switch n := node.(type) {
	case *summit.FieldExpression:
		components = append([]*summit.Identifier{n.Field}, components...)
		if n.IsSafe {
			return n.Obj, components, true
		}
		return flattenExpression(n.Obj, components)
	case *summit.VariableExpression:
		return nil, append([]*summit.Identifier{n.ID}, components...), false
	}
	if node == nil {
		return nil, components, false
	}
	return node, components, false
}

func (b *treeBuilder) buildReferenceExpression(components []*summit.Identifier, receiver summit.Node, referenceType string, isSafe bool) *Node {
	var n *Node
	if receiver == nil && len(components) == 0 {
		n = newNode("EmptyReferenceExpression", wrapEmpty)
	} else {
		nodes := make([]summit.Node, len(components))
		for i, c := range components {
			nodes[i] = c
		}
		n = newMany("ReferenceExpression", nodes)
		n.referenceType = referenceType
		n.safe = isSafe
	}
	if receiver != nil {
		b.buildAndSetParent(receiver, n)
	}
	return n
}

func referenceTypeOf(expr summit.Expression) string {
	if a, ok := expr.Parent().(*summit.AssignExpression); ok && summit.Node(a.Target) == summit.Node(expr) {
		return "STORE"
	}
	return "LOAD"
}

func (b *treeBuilder) buildTernaryExpression(node *summit.TernaryExpression) *Node {
	n := newSingle("TernaryExpression", node)
	n.addChild(b.buildCondition(node.Condition))
	b.buildChildren(node, n, func(c summit.Node) bool { return c == summit.Node(node.Condition) })
	return n
}

func (b *treeBuilder) buildConstructorInitializer(node *summit.ConstructorInitializer) *Node {
	var kind string
	switch strings.ToLower(node.Type.Components[0].ID.String) {
	case "list":
		kind = "NewListInitExpression"
	case "map":
		kind = "NewMapInitExpression"
	case "set":
		kind = "NewSetInitExpression"
	default:
		if len(node.Args) > 0 {
			if _, ok := node.Args[0].(*summit.AssignExpression); ok {
				kind = "NewKeyValueObjectExpression"
				break
			}
		}
		kind = "NewObjectExpression"
	}
	return b.withChildren(newSingle(kind, node), node)
}

func (b *treeBuilder) buildValuesInitializer(node *summit.ValuesInitializer) *Node {
	var kind string
	switch strings.ToLower(node.Type.Components[0].ID.String) {
	case "map":
		kind = "NewMapLiteralExpression"
	case "set":
		kind = "NewSetLiteralExpression"
	default:
		kind = "NewListLiteralExpression"
	}
	return b.withChildren(newSingle(kind, node), node)
}

func (b *treeBuilder) buildMapInitializer(node *summit.MapInitializer) *Node {
	n := newSingle("NewMapLiteralExpression", node)
	for _, p := range node.Pairs {
		e := newMany("MapEntryNode", []summit.Node{p[0], p[1]})
		b.buildAndSetParent(p[0], e)
		b.buildAndSetParent(p[1], e)
		n.addChild(e)
	}
	return n
}

func (b *treeBuilder) buildDmlStatement(node *summit.DmlStatement) *Node {
	kinds := map[summit.DmlKind]string{
		summit.DmlInsert:   "DmlInsertStatement",
		summit.DmlUpdate:   "DmlUpdateStatement",
		summit.DmlDelete:   "DmlDeleteStatement",
		summit.DmlUndelete: "DmlUndeleteStatement",
		summit.DmlUpsert:   "DmlUpsertStatement",
		summit.DmlMerge:    "DmlMergeStatement",
	}
	return b.withChildren(newSingle(kinds[node.Kind], node), node)
}

// wrapBody wraps the body of a control statement in a BlockStatement if it
// is not one.
func (b *treeBuilder) wrapBody(body summit.Statement, parent *Node) *Node {
	if c, ok := body.(*summit.CompoundStatement); ok {
		return b.build(c, parent)
	}
	n := newSingle("BlockStatement", body)
	b.buildAndSetParent(body, n)
	return n
}

func (b *treeBuilder) buildIfStatement(node *summit.IfStatement) *Node {
	var ifBlocks []*summit.IfStatement
	var elseBlock summit.Statement = node
	for {
		s, ok := elseBlock.(*summit.IfStatement)
		if !ok {
			break
		}
		ifBlocks = append(ifBlocks, s)
		elseBlock = s.ElseStatement
	}
	n := newSingle("IfElseBlockStatement", node)
	n.hasElseStatement = elseBlock != nil
	for _, ifBlock := range ifBlocks {
		ib := newSingle("IfBlockStatement", ifBlock)
		ib.addChild(b.buildCondition(ifBlock.Condition))
		ib.addChild(b.wrapBody(ifBlock.ThenStatement, ib))
		n.addChild(ib)
	}
	if elseBlock != nil {
		n.addChild(b.wrapBody(elseBlock, n))
	}
	return n
}

func (b *treeBuilder) buildVariableDeclarationGroup(node *summit.VariableDeclarationGroup) *Node {
	n := newSingle("VariableDeclarationStatements", node)
	n.addChild(b.buildModifiers(node.Modifiers))
	b.buildChildren(node, n, isModifierOf(node.Modifiers))
	return n
}

func (b *treeBuilder) buildVariableDeclaration(node *summit.VariableDeclaration) *Node {
	n := newSingle("VariableDeclaration", node)
	b.buildChildren(node, n, nil)
	n.addChild(b.emptyVariableExpression(node.ID))
	return n
}

func (b *treeBuilder) buildEnhancedForLoopStatement(node *summit.EnhancedForLoopStatement) *Node {
	n := newSingle("ForEachStatement", node)
	n.addChild(b.buildVariableDeclarationGroup(node.Element))
	if len(node.Element.Declarations) != 1 {
		b.fail("Expected enhanced-for to declare a single variable")
	}
	n.addChild(b.emptyVariableExpression(node.Element.Declarations[0].ID))
	n.addChild(b.wrapBody(node.Body, n))
	b.buildChildren(node, n, func(c summit.Node) bool {
		return c == summit.Node(node.Element) || c == summit.Node(node.Body)
	})
	return n
}

func (b *treeBuilder) buildDoWhileLoopStatement(node *summit.DoWhileLoopStatement) *Node {
	n := newSingle("DoLoopStatement", node)
	n.addChild(b.buildCondition(node.Condition))
	n.addChild(b.wrapBody(node.Body, n))
	b.buildChildren(node, n, func(c summit.Node) bool {
		return c == summit.Node(node.Condition) || c == summit.Node(node.Body)
	})
	return n
}

func (b *treeBuilder) buildWhileLoopStatement(node *summit.WhileLoopStatement) *Node {
	n := newSingle("WhileLoopStatement", node)
	n.addChild(b.buildCondition(node.Condition))
	n.addChild(b.wrapBody(node.Body, n))
	b.buildChildren(node, n, func(c summit.Node) bool {
		return c == summit.Node(node.Condition) || c == summit.Node(node.Body)
	})
	return n
}

func (b *treeBuilder) buildForLoopStatement(node *summit.ForLoopStatement) *Node {
	n := newSingle("ForLoopStatement", node)
	if node.DeclarationGroup != nil {
		n.addChild(b.buildVariableDeclarationGroup(node.DeclarationGroup))
	}
	if node.Condition != nil {
		n.addChild(b.buildCondition(node.Condition))
	}
	for _, e := range node.Initializations {
		init := newSingle("Expression", e)
		b.buildAndSetParent(e, init)
		n.addChild(init)
	}
	n.addChild(b.wrapBody(node.Body, n))
	b.buildChildren(node, n, func(c summit.Node) bool {
		if node.DeclarationGroup != nil && c == summit.Node(node.DeclarationGroup) {
			return true
		}
		if node.Condition != nil && c == summit.Node(node.Condition) {
			return true
		}
		for _, e := range node.Initializations {
			if c == summit.Node(e) {
				return true
			}
		}
		return c == summit.Node(node.Body)
	})
	return n
}

func (b *treeBuilder) buildSwitchWhen(node summit.When) *Node {
	switch w := node.(type) {
	case *summit.WhenValue:
		n := newSingle("ValueWhenBlock", w)
		for _, v := range w.Values {
			var c *Node
			switch v.(type) {
			case *summit.LiteralExpression, *summit.UnaryExpression:
				c = newSingle("LiteralCase", v)
				b.buildAndSetParent(v, c)
			case *summit.VariableExpression:
				c = newSingle("IdentifierCase", v)
			default:
				b.fail("Invalid when value type")
			}
			n.addChild(c)
		}
		b.buildChildren(w, n, func(c summit.Node) bool {
			for _, v := range w.Values {
				if c == summit.Node(v) {
					return true
				}
			}
			return false
		})
		return n
	case *summit.WhenType:
		return b.withChildren(newSingle("TypeWhenBlock", w), w)
	case *summit.WhenElse:
		return b.withChildren(newSingle("ElseWhenBlock", w), w)
	}
	return nil
}

func (b *treeBuilder) buildTryStatement(node *summit.TryStatement) *Node {
	n := newSingle("TryCatchFinallyBlockStatement", node)
	b.buildAndSetParent(node.Body, n)
	b.buildChildren(node, n, func(c summit.Node) bool { return c == summit.Node(node.Body) })
	return n
}

func (b *treeBuilder) buildCatchBlock(node *summit.CatchBlock) *Node {
	n := newSingle("CatchBlockStatement", node)
	b.buildChildren(node, n, func(c summit.Node) bool { return c == summit.Node(node.Exception) })
	return n
}

func (b *treeBuilder) buildParameterDeclaration(node *summit.ParameterDeclaration) *Node {
	n := newSingle("Parameter", node)
	n.addChild(b.buildModifiers(node.Modifiers))
	b.buildChildren(node, n, isModifierOf(node.Modifiers))
	return n
}

func (b *treeBuilder) buildCondition(condition summit.Node) *Node {
	n := newSingle("StandardCondition", condition)
	b.buildAndSetParent(condition, n)
	return n
}

func (b *treeBuilder) buildModifiers(modifiers []summit.Modifier) *Node {
	nodes := make([]summit.Node, len(modifiers))
	for i, m := range modifiers {
		nodes[i] = m
	}
	n := newMany("ModifierNode", nodes)
	for _, m := range modifiers {
		b.buildAndSetParent(m, n)
	}
	return n
}

// generateAdditional mirrors ApexTreeBuilder.generateAdditional: it adds
// Field nodes for field declarations and properties, then sorts the children
// of each type so that the modifier node comes first, then the fields.
func (b *treeBuilder) generateAdditional(root *Node) {
	for _, n := range findDescendants(root, "FieldDeclarationStatements") {
		b.generateFieldsForGroup(n)
	}
	for _, n := range findDescendants(root, "Property") {
		b.generateFieldsForProperty(n)
	}
	for _, n := range findDescendantsMatching(root, (*Node).isBaseApexClass) {
		sortUserClassChildren(n)
	}
}

func sortUserClassChildren(n *Node) {
	rank := func(c *Node) int {
		switch c.Kind {
		case "ModifierNode":
			return 1
		case "Field":
			return 2
		}
		return 3
	}
	sort.SliceStable(n.Children, func(i, j int) bool { return rank(n.Children[i]) < rank(n.Children[j]) })
}

// findDescendants returns the descendants of root of a kind in document
// order, followed by root itself if it has that kind.
func findDescendants(root *Node, kind string) []*Node {
	return findDescendantsMatching(root, func(n *Node) bool { return n.Kind == kind })
}

func findDescendantsMatching(root *Node, match func(*Node) bool) []*Node {
	var out []*Node
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, c := range n.Children {
			if match(c) {
				out = append(out, c)
			}
			walk(c)
		}
	}
	walk(root)
	if match(root) {
		out = append(out, root)
	}
	return out
}

func (b *treeBuilder) generateFieldsForGroup(n *Node) {
	var parent *Node
	switch {
	case n.Parent.isBaseApexClass():
		parent = n.Parent
	case n.Parent.Kind == "Method" && n.Parent.method.internalName == triggerInvoke:
		parent = n.Parent.Parent
	case n.Parent.Kind == "AnonymousBlock":
		parent = n.Parent
	default:
		b.fail("Unexpected apex tree - field declaration %s cannot appear here", n.Kind)
	}
	group := n.single.(*summit.FieldDeclarationGroup)
	for _, decl := range group.Declarations {
		f := newField(decl.Type(), decl.ID, decl.Initializer)
		f.addChild(b.buildModifiers(decl.GetModifiers()))
		parent.addChild(f)
	}
}

func (b *treeBuilder) generateFieldsForProperty(n *Node) {
	prop := n.single.(*summit.PropertyDeclaration)
	f := newField(prop.Type, prop.ID, nil)
	f.addChild(b.buildModifiers(prop.Modifiers))
	n.addChild(f)
}

func newField(typeRef *summit.TypeRef, name *summit.Identifier, value summit.Expression) *Node {
	nodes := []summit.Node{typeRef, name}
	if value != nil {
		nodes = append(nodes, value)
	}
	return &Node{Kind: "Field", wrap: wrapField, many: nodes, field: &fieldInfo{
		name:     name,
		value:    value,
		typeName: caseNormalizedTypeIfPrimitive(typeRef.AsCodeString()),
	}}
}

// calculateTextRegion mirrors the calculateTextRegion methods of the PMD
// node classes. Summit columns start at 0 and PMD columns at 1.
func (b *treeBuilder) calculateTextRegion(n *Node) {
	switch n.wrap {
	case wrapSingle:
		b.setRegionFromLocation(n, n.single.SourceLocation())
		if n.Kind == "BlockStatement" && n.RealLoc() && n.hasRegion {
			n.curlyBrace = b.doc.charAt(n.region.start) == '{'
		}
	case wrapMany:
		b.setRegionFromLocation(n, unionOfLocations(n.many))
	case wrapField:
		if !n.field.isEnum {
			b.setRegionFromLocation(n, unionOfLocations(n.many))
		}
		b.setRegionFromLocation(n, n.field.name.SourceLocation())
	case wrapMethod:
		b.setRegionFromLocation(n, n.method.loc)
	}
}

func (b *treeBuilder) setRegionFromLocation(n *Node, loc summit.SourceLocation) {
	if loc.IsUnknown() {
		return
	}
	start := b.doc.offsetAtLineColumn(loc.StartLine, loc.StartColumn+1)
	end := b.doc.offsetAtLineColumn(loc.EndLine, loc.EndColumn+1)
	if start < 0 || end < start {
		b.fail("Invalid region for %s at %s", n.Kind, loc)
	}
	n.region = textRegion{start, end}
	n.hasRegion = true
}

// unionOfLocations mirrors AbstractApexNode.Many.calculateTextRegion: the
// earliest start and the latest end of the known locations.
func unionOfLocations(nodes []summit.Node) summit.SourceLocation {
	var u summit.SourceLocation
	for _, node := range nodes {
		loc := node.SourceLocation()
		if loc.IsUnknown() {
			continue
		}
		if u.StartLine == 0 || loc.StartLine < u.StartLine || loc.StartLine == u.StartLine && loc.StartColumn < u.StartColumn {
			u.StartLine, u.StartColumn = loc.StartLine, loc.StartColumn
		}
		if u.EndLine == 0 || loc.EndLine > u.EndLine || loc.EndLine == u.EndLine && loc.EndColumn > u.EndColumn {
			u.EndLine, u.EndColumn = loc.EndLine, loc.EndColumn
		}
	}
	if u.EndLine == 0 {
		return summit.Unknown
	}
	return u
}

// textRegionOf mirrors AbstractApexNode.getTextRegion: a node without a
// location of its own takes its parent's region.
func (n *Node) textRegionOf() (textRegion, error) {
	if n.hasRegion {
		return n.region, nil
	}
	if !n.RealLoc() {
		if n.Parent == nil {
			return textRegion{}, fmt.Errorf("Unable to determine location of %s", n.Kind)
		}
		r, err := n.Parent.textRegionOf()
		if err != nil {
			return r, err
		}
		n.region, n.hasRegion = r, true
		return r, nil
	}
	return textRegion{}, fmt.Errorf("Unable to determine location of %s", n.Kind)
}

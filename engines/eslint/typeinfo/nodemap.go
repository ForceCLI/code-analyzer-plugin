package typeinfo

import (
	"unicode/utf8"

	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// This file pairs the ESTree nodes that skyfire gives a TypeScript file
// with the nodes of TypeScript's syntax tree of the same file, as
// typescript-estree's esTreeNodeToTSNodeMap and tsNodeToESTreeNodeMap do.
// typescript-estree records the pairs while it converts the TypeScript
// tree; this port pairs the trees afterwards: an ESTree node is paired
// with a TypeScript node of a kind that typescript-estree converts to its
// type and that starts where it starts, and ends where it ends (see
// tsKinds and pairOf for the exceptions).

// tsKinds lists, for each ESTree type, the kinds of the TypeScript nodes
// that typescript-estree converts to it. Among the nodes of these kinds
// with the ESTree node's range, the outermost is its pair, as the
// converter maps an ESTree node to the TypeScript node it converts, and
// the inner nodes of the same range (a parenthesized expression's
// expression, the expression of an expression statement without a
// semicolon) are converted to other ESTree nodes.
var tsKinds = map[string][]tsapi.Kind{
	"AccessorProperty":           {tsapi.KindPropertyDeclaration},
	"ArrayExpression":            {tsapi.KindArrayLiteralExpression},
	"ArrayPattern":               {tsapi.KindArrayBindingPattern, tsapi.KindArrayLiteralExpression},
	"ArrowFunctionExpression":    {tsapi.KindArrowFunction},
	"AssignmentExpression":       {tsapi.KindBinaryExpression},
	"AssignmentPattern":          {tsapi.KindParameter, tsapi.KindBindingElement, tsapi.KindBinaryExpression, tsapi.KindShorthandPropertyAssignment},
	"AwaitExpression":            {tsapi.KindAwaitExpression},
	"BinaryExpression":           {tsapi.KindBinaryExpression},
	"BlockStatement":             {tsapi.KindBlock},
	"BreakStatement":             {tsapi.KindBreakStatement},
	"CallExpression":             {tsapi.KindCallExpression},
	"CatchClause":                {tsapi.KindCatchClause},
	"ChainExpression":            {tsapi.KindPropertyAccessExpression, tsapi.KindElementAccessExpression, tsapi.KindCallExpression, tsapi.KindNonNullExpression},
	"ClassDeclaration":           {tsapi.KindClassDeclaration},
	"ClassExpression":            {tsapi.KindClassExpression},
	"ConditionalExpression":      {tsapi.KindConditionalExpression},
	"ContinueStatement":          {tsapi.KindContinueStatement},
	"DebuggerStatement":          {tsapi.KindDebuggerStatement},
	"Decorator":                  {tsapi.KindDecorator},
	"DoWhileStatement":           {tsapi.KindDoStatement},
	"EmptyStatement":             {tsapi.KindEmptyStatement},
	"ExportAllDeclaration":       {tsapi.KindExportDeclaration},
	"ExportDefaultDeclaration":   {tsapi.KindExportAssignment, tsapi.KindFunctionDeclaration, tsapi.KindClassDeclaration, tsapi.KindInterfaceDeclaration, tsapi.KindEnumDeclaration, tsapi.KindModuleDeclaration, tsapi.KindTypeAliasDeclaration, tsapi.KindVariableStatement},
	"ExportNamedDeclaration":     {tsapi.KindExportDeclaration, tsapi.KindFunctionDeclaration, tsapi.KindClassDeclaration, tsapi.KindVariableStatement, tsapi.KindInterfaceDeclaration, tsapi.KindTypeAliasDeclaration, tsapi.KindEnumDeclaration, tsapi.KindModuleDeclaration, tsapi.KindImportEqualsDeclaration},
	"ExportSpecifier":            {tsapi.KindExportSpecifier},
	"ExpressionStatement":        {tsapi.KindExpressionStatement},
	"ForInStatement":             {tsapi.KindForInStatement},
	"ForOfStatement":             {tsapi.KindForOfStatement},
	"ForStatement":               {tsapi.KindForStatement},
	"FunctionDeclaration":        {tsapi.KindFunctionDeclaration},
	"FunctionExpression":         {tsapi.KindFunctionExpression},
	"Identifier":                 {tsapi.KindIdentifier},
	"IfStatement":                {tsapi.KindIfStatement},
	"ImportAttribute":            {tsapi.KindImportAttribute},
	"ImportDeclaration":          {tsapi.KindImportDeclaration},
	"ImportDefaultSpecifier":     {tsapi.KindImportClause},
	"ImportExpression":           {tsapi.KindCallExpression},
	"ImportNamespaceSpecifier":   {tsapi.KindNamespaceImport},
	"ImportSpecifier":            {tsapi.KindImportSpecifier},
	"JSXAttribute":               {tsapi.KindJsxAttribute},
	"JSXClosingElement":          {tsapi.KindJsxClosingElement},
	"JSXClosingFragment":         {tsapi.KindJsxClosingFragment},
	"JSXElement":                 {tsapi.KindJsxElement, tsapi.KindJsxSelfClosingElement},
	"JSXEmptyExpression":         {tsapi.KindJsxExpression},
	"JSXExpressionContainer":     {tsapi.KindJsxExpression},
	"JSXFragment":                {tsapi.KindJsxFragment},
	"JSXIdentifier":              {tsapi.KindIdentifier, tsapi.KindThisKeyword},
	"JSXMemberExpression":        {tsapi.KindPropertyAccessExpression},
	"JSXNamespacedName":          {tsapi.KindJsxNamespacedName},
	"JSXOpeningElement":          {tsapi.KindJsxOpeningElement, tsapi.KindJsxSelfClosingElement},
	"JSXOpeningFragment":         {tsapi.KindJsxOpeningFragment},
	"JSXSpreadAttribute":         {tsapi.KindJsxSpreadAttribute},
	"JSXSpreadChild":             {tsapi.KindJsxExpression},
	"JSXText":                    {tsapi.KindJsxText},
	"LabeledStatement":           {tsapi.KindLabeledStatement},
	"Literal":                    {tsapi.KindStringLiteral, tsapi.KindNumericLiteral, tsapi.KindBigIntLiteral, tsapi.KindRegularExpressionLiteral, tsapi.KindTrueKeyword, tsapi.KindFalseKeyword, tsapi.KindNullKeyword},
	"LogicalExpression":          {tsapi.KindBinaryExpression},
	"MemberExpression":           {tsapi.KindPropertyAccessExpression, tsapi.KindElementAccessExpression},
	"MetaProperty":               {tsapi.KindMetaProperty},
	"MethodDefinition":           {tsapi.KindMethodDeclaration, tsapi.KindConstructor, tsapi.KindGetAccessor, tsapi.KindSetAccessor},
	"NewExpression":              {tsapi.KindNewExpression},
	"ObjectExpression":           {tsapi.KindObjectLiteralExpression},
	"ObjectPattern":              {tsapi.KindObjectBindingPattern, tsapi.KindObjectLiteralExpression},
	"PrivateIdentifier":          {tsapi.KindPrivateIdentifier},
	"Program":                    {tsapi.KindSourceFile},
	"Property":                   {tsapi.KindPropertyAssignment, tsapi.KindShorthandPropertyAssignment, tsapi.KindMethodDeclaration, tsapi.KindGetAccessor, tsapi.KindSetAccessor, tsapi.KindBindingElement, tsapi.KindImportAttribute},
	"PropertyDefinition":         {tsapi.KindPropertyDeclaration},
	"RestElement":                {tsapi.KindParameter, tsapi.KindBindingElement, tsapi.KindSpreadElement, tsapi.KindSpreadAssignment},
	"ReturnStatement":            {tsapi.KindReturnStatement},
	"SequenceExpression":         {tsapi.KindBinaryExpression},
	"SpreadElement":              {tsapi.KindSpreadElement, tsapi.KindSpreadAssignment},
	"StaticBlock":                {tsapi.KindClassStaticBlockDeclaration},
	"Super":                      {tsapi.KindSuperKeyword},
	"SwitchCase":                 {tsapi.KindCaseClause, tsapi.KindDefaultClause},
	"SwitchStatement":            {tsapi.KindSwitchStatement},
	"TSAbstractAccessorProperty": {tsapi.KindPropertyDeclaration},
	"TSAbstractKeyword":          {tsapi.KindAbstractKeyword},
	"TSAbstractMethodDefinition": {tsapi.KindMethodDeclaration, tsapi.KindGetAccessor, tsapi.KindSetAccessor, tsapi.KindConstructor},
	"TSAbstractPropertyDefinition": {
		tsapi.KindPropertyDeclaration,
	},
	"TSAnyKeyword":                    {tsapi.KindAnyKeyword},
	"TSArrayType":                     {tsapi.KindArrayType},
	"TSAsExpression":                  {tsapi.KindAsExpression},
	"TSAsyncKeyword":                  {tsapi.KindAsyncKeyword},
	"TSBigIntKeyword":                 {tsapi.KindBigIntKeyword},
	"TSBooleanKeyword":                {tsapi.KindBooleanKeyword},
	"TSCallSignatureDeclaration":      {tsapi.KindCallSignature},
	"TSClassImplements":               {tsapi.KindExpressionWithTypeArguments},
	"TSConditionalType":               {tsapi.KindConditionalType},
	"TSConstructSignatureDeclaration": {tsapi.KindConstructSignature},
	"TSConstructorType":               {tsapi.KindConstructorType},
	"TSDeclareFunction":               {tsapi.KindFunctionDeclaration},
	"TSDeclareKeyword":                {tsapi.KindDeclareKeyword},
	"TSEnumDeclaration":               {tsapi.KindEnumDeclaration},
	"TSEnumMember":                    {tsapi.KindEnumMember},
	"TSExportAssignment":              {tsapi.KindExportAssignment},
	"TSExportKeyword":                 {tsapi.KindExportKeyword},
	"TSExternalModuleReference":       {tsapi.KindExternalModuleReference},
	"TSFunctionType":                  {tsapi.KindFunctionType},
	"TSImportEqualsDeclaration":       {tsapi.KindImportEqualsDeclaration},
	"TSImportType":                    {tsapi.KindImportType},
	"TSIndexSignature":                {tsapi.KindIndexSignature},
	"TSIndexedAccessType":             {tsapi.KindIndexedAccessType},
	"TSInferType":                     {tsapi.KindInferType},
	"TSInstantiationExpression":       {tsapi.KindExpressionWithTypeArguments},
	"TSInterfaceDeclaration":          {tsapi.KindInterfaceDeclaration},
	"TSInterfaceHeritage":             {tsapi.KindExpressionWithTypeArguments},
	"TSIntersectionType":              {tsapi.KindIntersectionType},
	"TSIntrinsicKeyword":              {tsapi.KindIntrinsicKeyword},
	"TSLiteralType":                   {tsapi.KindLiteralType, tsapi.KindTemplateLiteralType},
	"TSMappedType":                    {tsapi.KindMappedType},
	"TSMethodSignature":               {tsapi.KindMethodSignature, tsapi.KindGetAccessor, tsapi.KindSetAccessor},
	"TSModuleBlock":                   {tsapi.KindModuleBlock},
	"TSModuleDeclaration":             {tsapi.KindModuleDeclaration},
	"TSNamedTupleMember":              {tsapi.KindNamedTupleMember},
	"TSNamespaceExportDeclaration":    {tsapi.KindNamespaceExportDeclaration},
	"TSNeverKeyword":                  {tsapi.KindNeverKeyword},
	"TSNonNullExpression":             {tsapi.KindNonNullExpression},
	"TSNullKeyword":                   {tsapi.KindNullKeyword},
	"TSNumberKeyword":                 {tsapi.KindNumberKeyword},
	"TSObjectKeyword":                 {tsapi.KindObjectKeyword},
	"TSOptionalType":                  {tsapi.KindOptionalType},
	"TSParameterProperty":             {tsapi.KindParameter},
	"TSPrivateKeyword":                {tsapi.KindPrivateKeyword},
	"TSPropertySignature":             {tsapi.KindPropertySignature},
	"TSProtectedKeyword":              {tsapi.KindProtectedKeyword},
	"TSPublicKeyword":                 {tsapi.KindPublicKeyword},
	"TSQualifiedName":                 {tsapi.KindQualifiedName, tsapi.KindPropertyAccessExpression},
	"TSReadonlyKeyword":               {tsapi.KindReadonlyKeyword},
	"TSRestType":                      {tsapi.KindRestType},
	"TSSatisfiesExpression":           {tsapi.KindSatisfiesExpression},
	"TSStaticKeyword":                 {tsapi.KindStaticKeyword},
	"TSStringKeyword":                 {tsapi.KindStringKeyword},
	"TSSymbolKeyword":                 {tsapi.KindSymbolKeyword},
	"TSTemplateLiteralType":           {tsapi.KindTemplateLiteralType},
	"TSThisType":                      {tsapi.KindThisType},
	"TSTupleType":                     {tsapi.KindTupleType},
	"TSTypeAliasDeclaration":          {tsapi.KindTypeAliasDeclaration},
	"TSTypeAssertion":                 {tsapi.KindTypeAssertionExpression},
	"TSTypeLiteral":                   {tsapi.KindTypeLiteral},
	"TSTypeOperator":                  {tsapi.KindTypeOperator},
	"TSTypeParameter":                 {tsapi.KindTypeParameter},
	"TSTypePredicate":                 {tsapi.KindTypePredicate},
	"TSTypeQuery":                     {tsapi.KindTypeQuery, tsapi.KindImportType},
	"TSTypeReference":                 {tsapi.KindTypeReference, tsapi.KindExpressionWithTypeArguments},
	"TSUndefinedKeyword":              {tsapi.KindUndefinedKeyword},
	"TSUnionType":                     {tsapi.KindUnionType},
	"TSUnknownKeyword":                {tsapi.KindUnknownKeyword},
	"TSVoidKeyword":                   {tsapi.KindVoidKeyword},
	"TaggedTemplateExpression":        {tsapi.KindTaggedTemplateExpression},
	"TemplateElement":                 {tsapi.KindTemplateHead, tsapi.KindTemplateMiddle, tsapi.KindTemplateTail, tsapi.KindNoSubstitutionTemplateLiteral, tsapi.KindTemplateSpan},
	"TemplateLiteral":                 {tsapi.KindTemplateExpression, tsapi.KindNoSubstitutionTemplateLiteral},
	"ThisExpression":                  {tsapi.KindThisKeyword},
	"ThrowStatement":                  {tsapi.KindThrowStatement},
	"TryStatement":                    {tsapi.KindTryStatement},
	"UnaryExpression":                 {tsapi.KindPrefixUnaryExpression, tsapi.KindTypeOfExpression, tsapi.KindVoidExpression, tsapi.KindDeleteExpression},
	"UpdateExpression":                {tsapi.KindPrefixUnaryExpression, tsapi.KindPostfixUnaryExpression},
	"VariableDeclaration":             {tsapi.KindVariableStatement, tsapi.KindVariableDeclarationList},
	"VariableDeclarator":              {tsapi.KindVariableDeclaration},
	"WhileStatement":                  {tsapi.KindWhileStatement},
	"WithStatement":                   {tsapi.KindWithStatement},
	"YieldExpression":                 {tsapi.KindYieldExpression},
}

// typeAnnotated lists the ESTree types whose range typescript-estree
// extends over their type annotation (and a `?` before it) after it
// converts them, so that they end after the TypeScript node they come
// from.
var typeAnnotated = map[string]bool{
	"Identifier":    true,
	"ArrayPattern":  true,
	"ObjectPattern": true,
	"RestElement":   true,
}

// nodeMap holds the pairs of a file's ESTree nodes and TypeScript nodes.
type nodeMap struct {
	esToTS map[ast.Node]*tsapi.Node
	tsToES map[*tsapi.Node]ast.Node
	// derived holds the ESTree nodes that typescript-estree creates while
	// it converts the TypeScript node of another ESTree node, from the
	// same TypeScript node, and does not register for it in
	// tsNodeToESTreeNodeMap.
	derived map[ast.Node]bool
}

type tsSpan struct {
	node *tsapi.Node
	end  int
}

// newNodeMap pairs the nodes of an ESTree program with those of the
// TypeScript file of the same text.
func newNodeMap(program *ast.Program, file *tsapi.SourceFile, text string) *nodeMap {
	offsets := newOffsetTable(text)
	starts := map[int][]tsSpan{}
	var visit func(n *tsapi.Node) bool
	visit = func(n *tsapi.Node) bool {
		start := offsets.toUTF16(tsapi.TokenStart(n))
		starts[start] = append(starts[start], tsSpan{node: n, end: offsets.toUTF16(n.End())})
		n.ForEachChild(visit)
		return false
	}
	file.AsNode().ForEachChild(visit)

	m := &nodeMap{esToTS: map[ast.Node]*tsapi.Node{}, tsToES: map[*tsapi.Node]ast.Node{}, derived: map[ast.Node]bool{}}
	m.esToTS[program] = file.AsNode()
	m.tsToES[file.AsNode()] = program
	ast.Walk(program, func(n ast.Node) bool {
		if n == ast.Node(program) {
			return true
		}
		if t := m.pairOf(n, starts); t != nil {
			m.esToTS[n] = t
			if t == m.esToTS[n.GetParent()] && !isExport(n.GetParent()) || n.Type() == "TSNullKeyword" || n.Type() == "TSTypeParameterInstantiation" || isModuleName(n) || isModuleNamePart(n) || isImportTypeOption(n) || n.GetParent().Type() == "JSXNamespacedName" {
				m.derived[n] = true
			}
		}
		return true
	}, func(n ast.Node) {
		// typescript-estree maps a TypeScript node back to the first ESTree
		// node converted from it, and converts the children of a node
		// before it registers the node.
		t := m.esToTS[n]
		if t == nil || m.derived[n] {
			return
		}
		if mod, ok := n.(*ast.TSModuleDeclaration); ok && isExport(mod.GetParent()) {
			// typescript-estree registers the innermost declaration of an
			// exported nested namespace (namespace A.B {}) for the module
			// declaration, and the outermost for the export.
			if inner := innermostModule(t); inner != t {
				if _, ok := m.tsToES[inner]; !ok {
					m.tsToES[inner] = n
				}
				return
			}
		}
		if _, ok := m.tsToES[t]; !ok {
			m.tsToES[t] = n
		}
		// typescript-estree converts a computed property name ([a]) to the
		// node of its expression and registers that node for it.
		if p := t.Parent; p != nil && p.Kind == tsapi.KindComputedPropertyName && p.Expression() == t {
			if _, ok := m.tsToES[p]; !ok {
				m.tsToES[p] = n
			}
		}
		switch n := n.(type) {
		case *ast.ExportNamedDeclaration:
			if d, ok := n.Declaration.(*ast.TSModuleDeclaration); ok {
				if outer := m.esToTS[d]; outer != nil && outer != t {
					if _, ok := m.tsToES[outer]; !ok {
						m.tsToES[outer] = n
					}
				}
			}
		case *ast.ChainExpression:
			m.mapChainBack(n, t)
		case *ast.Property:
			m.mapDefaultBindingBack(t)
		case *ast.ExportSpecifier:
			// The exported name is converted before the local name, which
			// the visitor keys put first.
			if m.esToTS[n.Local] == m.esToTS[n.Exported] && m.esToTS[n.Local] != nil {
				m.tsToES[m.esToTS[n.Local]] = n.Exported
			}
		}
	})
	return m
}

// pairOf returns the TypeScript node that typescript-estree converts to
// the ESTree node n. Its parent has been paired.
func (m *nodeMap) pairOf(n ast.Node, starts map[int][]tsSpan) *tsapi.Node {
	parent := n.GetParent()
	switch n.Type() {
	case "FunctionExpression", "TSEmptyBodyFunctionExpression":
		// The value of a method, accessor or constructor is created from
		// the TypeScript method declaration.
		switch parent.Type() {
		case "MethodDefinition", "TSAbstractMethodDefinition":
			return m.esToTS[parent]
		case "Property":
			if p := parent.(*ast.Property); p.Method || p.Kind == "get" || p.Kind == "set" {
				return m.esToTS[parent]
			}
		}
	case "ClassBody", "TSInterfaceBody", "TSEnumBody":
		return m.esToTS[parent]
	case "TSImportType":
		// typeof import('x') is a TSTypeQuery around a TSImportType, both
		// created from the TypeScript import type.
		if t := m.esToTS[parent]; t != nil && parent.Type() == "TSTypeQuery" && t.Kind == tsapi.KindImportType {
			return t
		}
	case "ObjectExpression", "Property":
		if t := m.importTypeOptionPair(n); t != nil {
			return t
		}
	case "JSXEmptyExpression":
		// typescript-estree creates it from the JsxExpression without an
		// expression, between the braces.
		return m.esToTS[parent]
	case "TSTypeAnnotation", "TSTypeParameterDeclaration":
		// typescript-estree creates them without a TypeScript node.
		return nil
	case "TSTypeParameterInstantiation":
		// The type arguments are created from the node they belong to; those
		// of a class's superclass from the expression of the extends
		// clause.
		if c, ok := parent.(*ast.ClassDeclaration); ok && c.SuperTypeArguments == n {
			return superClassNode(c.SuperClass, starts)
		}
		if c, ok := parent.(*ast.ClassExpression); ok && c.SuperTypeArguments == n {
			return superClassNode(c.SuperClass, starts)
		}
		return m.esToTS[parent]
	case "ImportDefaultSpecifier":
		// The default import is created from the import clause, which also
		// holds the named imports.
		if t := m.esToTS[parent]; t != nil && t.Kind == tsapi.KindImportDeclaration {
			return t.ImportClause()
		}
		return nil
	case "AssignmentPattern":
		if parent.Type() == "TSParameterProperty" {
			return m.esToTS[parent]
		}
		// The default value of a property of an object pattern ({ a: b =
		// 1 }) is created from the binding element of the property.
		if p, ok := parent.(*ast.Property); ok && p.Value == n {
			if t := m.esToTS[parent]; t != nil && t.Kind == tsapi.KindBindingElement {
				return t
			}
		}
	case "Identifier":
		if t := m.importTypeOptionPair(n); t != nil {
			return t
		}
		// A constructor has no name node; its key is created from the
		// constructor declaration.
		if t := m.esToTS[parent]; t != nil && t.Kind == tsapi.KindConstructor {
			if p, ok := parent.(*ast.MethodDefinition); ok && p.Key == n {
				return t
			}
			if p, ok := parent.(*ast.TSAbstractMethodDefinition); ok && p.Key == n {
				return t
			}
		}
	case "TSModuleBlock":
		// The body of a nested namespace (namespace A.B {}) is the body of
		// the innermost module declaration.
		if t := m.esToTS[parent]; t != nil && t.Kind == tsapi.KindModuleDeclaration {
			if body := innermostModule(t).Body(); body != nil {
				return body
			}
		}
	case "TSQualifiedName":
		// typescript-estree creates the qualified name of a nested
		// namespace from the identifier of its right side.
		if q := n.(*ast.TSQualifiedName); isModuleNamePart(n) {
			for _, c := range starts[q.Right.GetRange()[0]] {
				if c.node.Kind == tsapi.KindIdentifier {
					return c.node
				}
			}
		}
	}
	switch parent.Type() {
	case "ExportNamedDeclaration", "ExportDefaultDeclaration":
		// The declaration of an export is the TypeScript declaration with
		// the export modifier, which the export statement comes from too;
		// the export of a nested namespace comes from the innermost module
		// declaration, and the namespace from the outermost.
		if t := m.esToTS[parent]; t != nil && t.Kind != tsapi.KindExportDeclaration && t.Kind != tsapi.KindExportAssignment {
			if n.Type() == "TSModuleDeclaration" {
				for t.Parent != nil && t.Parent.Kind == tsapi.KindModuleDeclaration && t.Parent.Body() == t {
					t = t.Parent
				}
			}
			return t
		}
	}
	r := n.GetRange()
	kinds := tsKinds[n.Type()]
	candidates := starts[r[0]]
	for _, c := range candidates {
		if c.end == r[1] && hasKind(kinds, c.node.Kind) {
			if isExport(n) && c.node.Kind == tsapi.KindModuleDeclaration {
				return innermostModule(c.node)
			}
			return c.node
		}
	}
	if isExport(n) {
		// The range of a declaration with decorators before the export
		// keyword (@d export class A {}) starts at the first decorator, and
		// the export's at the keyword.
		for _, c := range candidates {
			if c.node.Kind == tsapi.KindExportKeyword && c.node.Parent != nil && hasKind(kinds, c.node.Parent.Kind) {
				return c.node.Parent
			}
		}
	}
	if typeAnnotated[n.Type()] {
		for _, c := range candidates {
			if c.end < r[1] && hasKind(kinds, c.node.Kind) {
				return c.node
			}
		}
	}
	return nil
}

// importTypeOfOptions returns the import type whose options object
// (import('x', { with: { ... } })) contains n, or nil.
func importTypeOfOptions(n ast.Node) *ast.TSImportType {
	for child, parent := n, n.GetParent(); parent != nil; child, parent = parent, parent.GetParent() {
		switch p := parent.(type) {
		case *ast.TSImportType:
			if p.Options == child {
				return p
			}
			return nil
		case *ast.ObjectExpression, *ast.Property:
		default:
			return nil
		}
	}
	return nil
}

// isImportTypeOption reports whether n is an object, property or name of
// the options of an import type, which typescript-estree creates from the
// import type's nodes without mapping those back.
func isImportTypeOption(n ast.Node) bool {
	switch n.Type() {
	case "ObjectExpression", "Property", "Identifier":
		return n.GetParent() != nil && (importTypeOfOptions(n) != nil || isImportTypeOptionsObject(n))
	}
	return false
}

func isImportTypeOptionsObject(n ast.Node) bool {
	p, ok := n.GetParent().(*ast.TSImportType)
	return ok && p.Options == n
}

// importTypeOptionPair pairs the nodes of an import type's options as
// typescript-estree does: the options object, its property and the
// property's key with the import type, the property's value with the
// import attributes. Other nodes are paired by their range.
func (m *nodeMap) importTypeOptionPair(n ast.Node) *tsapi.Node {
	parent := n.GetParent()
	if p, ok := parent.(*ast.TSImportType); ok && p.Options == n {
		return m.esToTS[parent]
	}
	imp := importTypeOfOptions(n)
	if imp == nil {
		return nil
	}
	t := m.esToTS[imp]
	if t == nil || t.Kind != tsapi.KindImportType {
		return nil
	}
	switch p := parent.(type) {
	case *ast.ObjectExpression:
		if ast.Node(p) == imp.Options {
			return t
		}
	case *ast.Property:
		if p.GetParent() == imp.Options {
			if p.Key == n {
				return t
			}
			if p.Value == n {
				if attributes := t.AsImportTypeNode().Attributes; attributes != nil {
					return attributes
				}
			}
		}
	}
	return nil
}

// mapChainBack maps the nodes of an optional chain back as
// typescript-estree does. It converts each member access, call and
// non-null assertion of the chain that is optional, or has an optional
// one below it, to a ChainExpression around the node, and registers that
// ChainExpression for its TypeScript node; the conversion of the next
// node up the chain then discards the ChainExpression and keeps the node.
// The ChainExpression of the tree is the one of the top node. The
// discarded ChainExpressions are not part of the tree, so the TypeScript
// nodes they were registered for are not mapped back.
func (m *nodeMap) mapChainBack(chain *ast.ChainExpression, t *tsapi.Node) {
	m.tsToES[t] = chain
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		var child ast.Node
		optional := false
		switch n := n.(type) {
		case *ast.MemberExpression:
			child, optional = n.Object, n.Optional
		case *ast.CallExpression:
			child, optional = n.Callee, n.Optional
		case *ast.TSNonNullExpression:
			child = n.Expression
		default:
			return false
		}
		if visit(child) {
			optional = true
		}
		if optional && n != chain.Expression {
			if t := m.esToTS[n]; t != nil && m.tsToES[t] == n {
				delete(m.tsToES, t)
			}
		}
		return optional
	}
	visit(chain.Expression)
}

// mapDefaultBindingBack removes the reverse pairs of the name of a
// binding element of an object binding pattern that has a property name
// and a default value ({ a: { b } = {} }). typescript-estree converts the
// name for the property's value, then replaces the value with an
// assignment pattern whose left side converts the name again; the first
// conversion, which is not in the tree, is the one registered for the
// TypeScript nodes of the name.
func (m *nodeMap) mapDefaultBindingBack(t *tsapi.Node) {
	if t.Kind != tsapi.KindBindingElement || t.Parent == nil || t.Parent.Kind != tsapi.KindObjectBindingPattern {
		return
	}
	element := t.AsBindingElement()
	if element.Initializer == nil || element.PropertyName == nil {
		return
	}
	var visit func(n *tsapi.Node) bool
	visit = func(n *tsapi.Node) bool {
		delete(m.tsToES, n)
		n.ForEachChild(visit)
		return false
	}
	visit(t.Name())
}

// superClassNode returns the expression with type arguments of a class's
// extends clause.
func superClassNode(superClass ast.Node, starts map[int][]tsSpan) *tsapi.Node {
	if superClass == nil {
		return nil
	}
	for _, c := range starts[superClass.GetRange()[0]] {
		if c.node.Kind == tsapi.KindExpressionWithTypeArguments {
			return c.node
		}
	}
	return nil
}

// isModuleName reports whether n is the identifier that names a
// namespace or module, which typescript-estree creates without mapping it
// back. The global of declare global is converted as other nodes are and
// maps back.
func isModuleName(n ast.Node) bool {
	m, ok := n.GetParent().(*ast.TSModuleDeclaration)
	return ok && m.ID == n && n.Type() == "Identifier" && m.Kind != "global"
}

// isModuleNamePart reports whether n is a part of the qualified name of a
// nested namespace (namespace A.B {}), which typescript-estree creates
// from the identifiers of the nested module declarations without mapping
// those back.
func isModuleNamePart(n ast.Node) bool {
	child, parent := n, n.GetParent()
	for {
		q, ok := parent.(*ast.TSQualifiedName)
		if !ok {
			break
		}
		if q.Left != child && q.Right != child {
			return false
		}
		child, parent = parent, parent.GetParent()
	}
	if child == n && n.Type() != "TSQualifiedName" {
		return false
	}
	mod, ok := parent.(*ast.TSModuleDeclaration)
	return ok && mod.ID == child
}

// innermostModule returns the module declaration whose body is not a
// module declaration, following the bodies of nested namespaces.
func innermostModule(t *tsapi.Node) *tsapi.Node {
	for t.Kind == tsapi.KindModuleDeclaration {
		body := t.Body()
		if body == nil || body.Kind != tsapi.KindModuleDeclaration {
			break
		}
		t = body
	}
	return t
}

// isExport reports whether n is an export declaration, whose declaration
// typescript-estree registers before the export.
func isExport(n ast.Node) bool {
	if n == nil {
		return false
	}
	t := n.Type()
	return t == "ExportNamedDeclaration" || t == "ExportDefaultDeclaration"
}

func hasKind(kinds []tsapi.Kind, kind tsapi.Kind) bool {
	for _, k := range kinds {
		if k == kind {
			return true
		}
	}
	return false
}

// offsetTable converts between byte offsets, which TypeScript's Go
// positions are, and UTF-16 offsets, which ESTree ranges are.
type offsetTable struct {
	// utf16 is the UTF-16 offset of each byte offset, nil for ASCII text.
	utf16 []int
	// bytes is the byte offset of each UTF-16 offset, nil for ASCII text.
	bytes []int
}

func newOffsetTable(text string) offsetTable {
	ascii := true
	for i := 0; i < len(text); i++ {
		if text[i] >= utf8.RuneSelf {
			ascii = false
			break
		}
	}
	if ascii {
		return offsetTable{}
	}
	t := offsetTable{utf16: make([]int, len(text)+1)}
	u := 0
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		units := 1
		if r >= 0x10000 {
			units = 2
		}
		for j := 0; j < size; j++ {
			t.utf16[i+j] = u
		}
		for k := 0; k < units; k++ {
			t.bytes = append(t.bytes, i)
		}
		u += units
		i += size
	}
	t.utf16[len(text)] = u
	t.bytes = append(t.bytes, len(text))
	return t
}

func (t offsetTable) toUTF16(offset int) int {
	if t.utf16 == nil || offset < 0 || offset >= len(t.utf16) {
		return offset
	}
	return t.utf16[offset]
}

func (t offsetTable) toByte(offset int) int {
	if t.bytes == nil || offset < 0 || offset >= len(t.bytes) {
		return offset
	}
	return t.bytes[offset]
}

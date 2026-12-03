// Package tsutil ports the helpers of @typescript-eslint/eslint-plugin
// 8.74.0 (dist/util) and @typescript-eslint/utils 8.74.0 (ast-utils) that
// several of the plugin's rules use.
package tsutil

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// IsDefinitionFile reports whether a file name is that of a declaration
// file (*.d.ts, *.d.cts, *.d.mts, *.d.<anything>.ts).
func IsDefinitionFile(fileName string) bool {
	lower := strings.ToLower(fileName)
	for _, ext := range []string{".d.ts", ".d.cts", ".d.mts"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return definitionFilePattern.MatchString(lower)
}

var definitionFilePattern = regexp.MustCompile(`\.d\.(ts|cts|mts|.*\.ts)$`)

// UpperCaseFirst upper cases the first character of a string.
func UpperCaseFirst(s string) string {
	if s == "" {
		return s
	}
	u := utf16.Encode([]rune(s))
	first := string(utf16.Decode(u[:1]))
	return strings.ToUpper(first) + string(utf16.Decode(u[1:]))
}

// FormatWordList joins words with commas and "and" before the last one.
func FormatWordList(words []string) string {
	switch len(words) {
	case 0:
		return ""
	case 1:
		return words[0]
	}
	return strings.Join(words[:len(words)-1], ", ") + " and " + words[len(words)-1]
}

// GetNameFromIndexSignature returns the name of an index signature's
// parameter, or "(index signature)".
func GetNameFromIndexSignature(node *ast.TSIndexSignature) string {
	for _, p := range node.Parameters {
		if id, ok := p.(*ast.Identifier); ok {
			return id.Name
		}
	}
	return "(index signature)"
}

// MemberNameType is the kind of a member name (MemberNameType).
type MemberNameType int

const (
	MemberNamePrivate MemberNameType = iota + 1
	MemberNameQuoted
	MemberNameNormal
	MemberNameExpression
)

// MemberKey returns the key of a member node (a class member, property,
// or type element), or nil.
func MemberKey(member ast.Node) ast.Node {
	v, ok := member.Prop("key")
	if !ok {
		return nil
	}
	key, _ := v.(ast.Node)
	return key
}

// IsComputed reports whether a node's computed property is true.
func IsComputed(node ast.Node) bool {
	v, _ := node.Prop("computed")
	b, _ := v.(bool)
	return b
}

// GetNameFromMember returns the name of a class member or type element
// and the kind of name (getNameFromMember).
func GetNameFromMember(member ast.Node, sc *linter.SourceCode) (string, MemberNameType) {
	key := MemberKey(member)
	switch k := key.(type) {
	case *ast.Identifier:
		return k.Name, MemberNameNormal
	case *ast.PrivateIdentifier:
		return "#" + k.Name, MemberNamePrivate
	case *ast.Literal:
		name := LiteralString(k)
		if RequiresQuoting(name) {
			return `"` + name + `"`, MemberNameQuoted
		}
		return name, MemberNameNormal
	}
	r := key.GetRange()
	return sc.Slice(r[0], r[1]), MemberNameExpression
}

// LiteralString returns String(literal.value), with the regular
// expression and bigint forms.
func LiteralString(lit *ast.Literal) string {
	switch {
	case lit.Regex != nil:
		return "/" + lit.Regex.Pattern + "/" + lit.Regex.Flags
	case lit.Bigint != "":
		s, _ := astutils.GetStaticStringValue(lit)
		return s
	}
	return jsvalue.ToString(lit.Value)
}

// RequiresQuoting reports whether a property name needs quotes to be an
// identifier (@typescript-eslint/type-utils requiresQuoting with
// ScriptTarget.ESNext). TypeScript checks UTF-16 code units, so names
// with characters outside the Basic Multilingual Plane need quotes.
func RequiresQuoting(name string) bool {
	units := utf16.Encode([]rune(name))
	if len(units) == 0 {
		return true
	}
	if !IsIdentifierStart(rune(units[0])) {
		return true
	}
	for _, u := range units[1:] {
		if !IsIdentifierPart(rune(u)) {
			return true
		}
	}
	return false
}

// IsIdentifierStart is TypeScript's isIdentifierStart for ESNext.
func IsIdentifierStart(ch rune) bool {
	if ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch == '$' || ch == '_' {
		return true
	}
	if ch < 0x7f || ch >= 0xd800 && ch <= 0xdfff {
		return false
	}
	return unicode.In(ch, unicode.L, unicode.Nl, unicode.Other_ID_Start) && !unicode.In(ch, unicode.Pattern_Syntax, unicode.Pattern_White_Space)
}

// IsIdentifierPart is TypeScript's isIdentifierPart for ESNext.
func IsIdentifierPart(ch rune) bool {
	if ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' || ch == '$' || ch == '_' {
		return true
	}
	if ch < 0x7f || ch >= 0xd800 && ch <= 0xdfff {
		return false
	}
	if ch == 0x200c || ch == 0x200d {
		return true
	}
	return unicode.In(ch, unicode.L, unicode.Nl, unicode.Other_ID_Start, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc, unicode.Other_ID_Continue) && !unicode.In(ch, unicode.Pattern_Syntax, unicode.Pattern_White_Space)
}

// TypeNodeRequiresParentheses reports whether a type node needs
// parentheses inside an array or union type.
func TypeNodeRequiresParentheses(node ast.Node, text string) bool {
	switch node.Type() {
	case "TSFunctionType", "TSConstructorType", "TSConditionalType":
		return true
	case "TSUnionType":
		return strings.HasPrefix(text, "|")
	case "TSIntersectionType":
		return strings.HasPrefix(text, "&")
	}
	return false
}

// IsParenthesized is @typescript-eslint/utils' isParenthesized(node,
// sourceCode): eslint-utils' isParenthesized with one pair.
func IsParenthesized(node ast.Node, sc *linter.SourceCode) bool {
	return astutils.IsParenthesized(1, node, sc)
}

// IsStartOfArrowFunctionBody is the plugin's isStartOfArrowFunctionBody:
// whether node, unparenthesized, starts the expression body of an arrow
// function.
func IsStartOfArrowFunctionBody(node ast.Node, sc *linter.SourceCode) bool {
	current := node
	for {
		if IsParenthesized(current, sc) {
			return false
		}
		parent := current.GetParent()
		if parent == nil {
			return false
		}
		if arrow, ok := parent.(*ast.ArrowFunctionExpression); ok && arrow.Body == current {
			return true
		}
		if parent.GetRange()[0] != current.GetRange()[0] {
			return false
		}
		current = parent
	}
}

// IsStartOfArrowFunctionBodyNeedingParentheses is the plugin's
// isStartOfArrowFunctionBodyNeedingParentheses: whether node starts an
// arrow function's expression body with firstToken an opening brace,
// which would then start a block.
func IsStartOfArrowFunctionBodyNeedingParentheses(node ast.Node, firstToken *linter.Token, sc *linter.SourceCode) bool {
	return astutils.IsOpeningBraceToken(firstToken) && IsStartOfArrowFunctionBody(node, sc)
}

// IsStartOfExpressionStatementNeedingParentheses is the plugin's
// isStartOfExpressionStatementNeedingParentheses: whether node starts an
// expression statement with firstToken `{`, `class` or `function`, which
// would then start a block or a declaration.
func IsStartOfExpressionStatementNeedingParentheses(node ast.Node, firstToken *linter.Token) bool {
	switch firstToken.Value {
	case "{", "class", "function":
		return astutils.IsStartOfExpressionStatement(node)
	}
	return false
}

// GetAwaitTokenRemovalRange is the plugin's getAwaitTokenRemovalRange: the
// await keyword and what follows it up to the next token or comment.
func GetAwaitTokenRemovalRange(sc *linter.SourceCode, awaitToken *linter.Token) ast.Range {
	removal := ast.Range{awaitToken.Range[0], awaitToken.Range[1]}
	if next := sc.GetTokenAfter(awaitToken, linter.IncludeComments()); next != nil {
		removal[1] = next.Range[0]
	}
	return removal
}

// IsParenlessArrowFunction reports whether an arrow function has one
// parameter without parentheses.
func IsParenlessArrowFunction(node *ast.ArrowFunctionExpression, sc *linter.SourceCode) bool {
	return len(node.Params) == 1 && !IsParenthesized(node.Params[0], sc)
}

// GetStaticMemberAccessValue returns the key that a member access or a
// member declaration uses at runtime, when it is known statically
// (getStaticMemberAccessValue). astutils.GetStaticValue gives no value
// for symbols, so a symbol key is unknown here, where upstream returns the
// symbol.
func GetStaticMemberAccessValue(node ast.Node, sc *linter.SourceCode) (string, bool) {
	var key ast.Node
	if m, ok := node.(*ast.MemberExpression); ok {
		key = m.Property
	} else {
		key = MemberKey(node)
	}
	if key == nil {
		return "", false
	}
	if !IsComputed(node) {
		switch k := key.(type) {
		case *ast.Identifier:
			return k.Name, true
		case *ast.PrivateIdentifier:
			return k.Name, true
		}
	}
	result := astutils.GetStaticValue(key, sc.GetScope(node))
	if result == nil {
		return "", false
	}
	return jsvalue.ToString(result.Value), true
}

// IsStaticMemberAccessOfValue reports whether a member access or member
// declaration uses one of the keys statically.
func IsStaticMemberAccessOfValue(node ast.Node, sc *linter.SourceCode, values ...string) bool {
	v, ok := GetStaticMemberAccessValue(node, sc)
	if !ok {
		return false
	}
	for _, value := range values {
		if v == value {
			return true
		}
	}
	return false
}

// GetStaticStringValue is getStaticStringValue.
func GetStaticStringValue(node ast.Node) (string, bool) {
	return astutils.GetStaticStringValue(node)
}

// GetTextWithParentheses returns the text of a node with its enclosing
// pair of parentheses, if any.
func GetTextWithParentheses(sc *linter.SourceCode, node ast.Node) string {
	before, after := 0, 0
	if IsParenthesized(node, sc) {
		open := sc.GetTokenBefore(node, linter.Filter(astutils.IsOpeningParenToken))
		closing := sc.GetTokenAfter(node, linter.Filter(astutils.IsClosingParenToken))
		r := node.GetRange()
		before = r[0] - open.Range[0]
		after = closing.Range[1] - r[1]
	}
	return sc.GetText(node, before, after)
}

// IsAssignee reports whether a node is the target of an assignment,
// delete, update or a destructuring assignment (isAssignee).
func IsAssignee(node ast.Node) bool {
	parent := node.GetParent()
	if parent == nil {
		return false
	}
	switch p := parent.(type) {
	case *ast.AssignmentExpression:
		if p.Left == node {
			return true
		}
	case *ast.UnaryExpression:
		if p.Operator == "delete" && p.Argument == node {
			return true
		}
	case *ast.UpdateExpression:
		if p.Argument == node {
			return true
		}
	case *ast.ArrayPattern, *ast.RestElement:
		return true
	case *ast.Property:
		if p.Value == node && p.Parent != nil && p.Parent.Type() == "ObjectExpression" && IsAssignee(p.Parent) {
			return true
		}
	case *ast.TSNonNullExpression, *ast.TSAsExpression, *ast.TSTypeAssertion, *ast.TSSatisfiesExpression:
		return IsAssignee(parent)
	}
	return false
}

// IsReferenceToGlobalFunction reports whether the first reference named
// calleeName in the scope of node resolves to no declared variable
// (isReferenceToGlobalFunction).
func IsReferenceToGlobalFunction(calleeName string, node ast.Node, sc *linter.SourceCode) bool {
	// The reference is not always in the scope of the node: a `switch`
	// discriminant belongs to the switch scope but is referenced from the
	// scope that contains the `switch`.
	nodeRange := node.GetRange()
	for s := sc.GetScope(node); s != nil; s = s.Upper {
		for _, ref := range s.References {
			identifierRange := ref.Identifier.GetRange()
			if identifierName(ref.Identifier) == calleeName && identifierRange[0] >= nodeRange[0] && identifierRange[1] <= nodeRange[1] {
				return ref.Resolved == nil || len(ref.Resolved.Defs) == 0
			}
		}
	}
	return true
}

func identifierName(node ast.Node) string {
	switch n := node.(type) {
	case *ast.Identifier:
		return n.Name
	case *ast.JSXIdentifier:
		return n.Name
	}
	return ""
}

// IsTypeKeyword reports whether a token is the `type` keyword (an
// Identifier token).
func IsTypeKeyword(t *linter.Token) bool {
	return t != nil && t.Type == "Identifier" && t.Value == "type"
}

// IsImportKeyword reports whether a token is the `import` keyword.
func IsImportKeyword(t *linter.Token) bool {
	return t != nil && t.Type == "Keyword" && t.Value == "import"
}

// IsNonNullAssertionPunctuator reports whether a token is `!`.
func IsNonNullAssertionPunctuator(t *linter.Token) bool {
	return t != nil && t.Type == "Punctuator" && t.Value == "!"
}

// IsOptionalChainPunctuator reports whether a token is `?.`.
func IsOptionalChainPunctuator(t *linter.Token) bool {
	return t != nil && t.Type == "Punctuator" && t.Value == "?."
}

// IsFunction reports whether a node is a function declaration or
// expression (@typescript-eslint/utils isFunction).
func IsFunction(node ast.Node) bool {
	if node == nil {
		return false
	}
	switch node.Type() {
	case "ArrowFunctionExpression", "FunctionDeclaration", "FunctionExpression":
		return true
	}
	return false
}

// IsFunctionType reports whether a node is a TypeScript function-like
// type or declaration without a body (isFunctionType).
func IsFunctionType(node ast.Node) bool {
	if node == nil {
		return false
	}
	switch node.Type() {
	case "TSCallSignatureDeclaration", "TSConstructorType", "TSConstructSignatureDeclaration", "TSDeclareFunction", "TSEmptyBodyFunctionExpression", "TSFunctionType", "TSMethodSignature":
		return true
	}
	return false
}

// IsFunctionOrFunctionType is isFunctionOrFunctionType.
func IsFunctionOrFunctionType(node ast.Node) bool {
	return IsFunction(node) || IsFunctionType(node)
}

// IsSetter reports whether a node is a setter method or property.
func IsSetter(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.MethodDefinition:
		return n.Kind == "set"
	case *ast.Property:
		return n.Kind == "set"
	}
	return false
}

// IsLoop reports whether a node is a loop statement.
func IsLoop(node ast.Node) bool {
	if node == nil {
		return false
	}
	switch node.Type() {
	case "DoWhileStatement", "ForStatement", "ForInStatement", "ForOfStatement", "WhileStatement":
		return true
	}
	return false
}

// IsTypeAssertion reports whether a node is `x as T` or `<T>x`.
func IsTypeAssertion(node ast.Node) bool {
	if node == nil {
		return false
	}
	return node.Type() == "TSAsExpression" || node.Type() == "TSTypeAssertion"
}

// IsClassOrTypeElement is isClassOrTypeElement.
func IsClassOrTypeElement(node ast.Node) bool {
	if node == nil {
		return false
	}
	switch node.Type() {
	case "PropertyDefinition", "FunctionExpression", "MethodDefinition", "TSAbstractPropertyDefinition", "TSAbstractMethodDefinition", "TSEmptyBodyFunctionExpression", "TSIndexSignature", "TSCallSignatureDeclaration", "TSConstructSignatureDeclaration", "TSMethodSignature", "TSPropertySignature":
		return true
	}
	return false
}

// IsConstructor reports whether a node is a constructor method.
func IsConstructor(node ast.Node) bool {
	m, ok := node.(*ast.MethodDefinition)
	return ok && m.Kind == "constructor"
}

// openingParenOfParams is getOpeningParenOfParams of getFunctionHeadLoc.
func openingParenOfParams(node ast.Node, sc *linter.SourceCode) *linter.Token {
	if arrow, ok := node.(*ast.ArrowFunctionExpression); ok && len(arrow.Params) == 1 {
		arg := sc.GetFirstToken(arrow.Params[0])
		before := sc.GetTokenBefore(arg)
		if before != nil && astutils.IsOpeningParenToken(before) {
			return before
		}
		return arg
	}
	if id := astutils.FunctionID(node); id != nil {
		return sc.GetTokenAfter(id, linter.Filter(astutils.IsOpeningParenToken))
	}
	return sc.GetFirstToken(node, linter.Filter(astutils.IsOpeningParenToken))
}

// GetFunctionHeadLoc returns the location of a function's head for
// reports: typescript-eslint's getFunctionHeadLoc, which leaves out the
// decorators of class members.
func GetFunctionHeadLoc(node ast.Node, sc *linter.SourceCode) ast.SourceLocation {
	parent := node.GetParent()
	var start, end ast.Position
	switch parent.Type() {
	case "MethodDefinition", "PropertyDefinition":
		decorators := Decorators(parent)
		if len(decorators) > 0 {
			start = sc.GetTokenAfter(decorators[len(decorators)-1]).Loc.Start
		} else {
			start = parent.GetLoc().Start
		}
		end = openingParenOfParams(node, sc).Loc.Start
	case "Property":
		start = parent.GetLoc().Start
		end = openingParenOfParams(node, sc).Loc.Start
	default:
		if arrow, ok := node.(*ast.ArrowFunctionExpression); ok {
			token := sc.GetTokenBefore(arrow.Body, linter.Filter(astutils.IsArrowToken))
			start, end = token.Loc.Start, token.Loc.End
		} else {
			start = node.GetLoc().Start
			end = openingParenOfParams(node, sc).Loc.Start
		}
	}
	return ast.SourceLocation{Start: start, End: end}
}

// Decorators returns the decorators of a node.
func Decorators(node ast.Node) []ast.Node {
	v, _ := node.Prop("decorators")
	list, _ := v.([]ast.Node)
	return list
}

// HasOverloadSignatures reports whether a function declaration or method
// has overload signatures (hasOverloadSignatures).
func HasOverloadSignatures(node ast.Node, sc *linter.SourceCode) bool {
	parent := node.GetParent()
	switch parent.Type() {
	case "ExportDefaultDeclaration":
		for _, member := range bodyOf(parent.GetParent()) {
			if d, ok := member.(*ast.ExportDefaultDeclaration); ok && d.Declaration != nil && d.Declaration.Type() == "TSDeclareFunction" {
				return true
			}
		}
		return false
	case "ExportNamedDeclaration":
		name, nameOK := functionDeclarationName(node, sc)
		for _, member := range bodyOf(parent.GetParent()) {
			if d, ok := member.(*ast.ExportNamedDeclaration); ok && d.Declaration != nil && d.Declaration.Type() == "TSDeclareFunction" {
				other, otherOK := functionDeclarationName(d.Declaration, sc)
				if other == name && otherOK == nameOK {
					return true
				}
			}
		}
		return false
	}
	name, nameOK := functionDeclarationName(node, sc)
	for _, member := range bodyOf(parent) {
		overload := member.Type() == "TSDeclareFunction"
		if m, ok := member.(*ast.MethodDefinition); ok {
			if fn, ok := m.Value.(interface{ Prop(string) (any, bool) }); ok {
				body, _ := fn.Prop("body")
				if b, ok := body.(ast.Node); !ok || b == nil {
					overload = true
				}
			}
		}
		if overload {
			other, otherOK := functionDeclarationName(member, sc)
			if other == name && otherOK == nameOK {
				return true
			}
		}
	}
	return false
}

func bodyOf(node ast.Node) []ast.Node {
	if node == nil {
		return nil
	}
	v, _ := node.Prop("body")
	list, _ := v.([]ast.Node)
	return list
}

// functionDeclarationName is getFunctionDeclarationName; the second result
// is false for an unknown (undefined) name.
func functionDeclarationName(node ast.Node, sc *linter.SourceCode) (string, bool) {
	switch n := node.(type) {
	case *ast.FunctionDeclaration:
		if id, ok := n.ID.(*ast.Identifier); ok {
			return id.Name, true
		}
		return "", false
	case *ast.TSDeclareFunction:
		if id, ok := n.ID.(*ast.Identifier); ok {
			return id.Name, true
		}
		return "", false
	}
	return GetStaticMemberAccessValue(node, sc)
}

// OperatorPrecedence values of TypeScript's OperatorPrecedence.
const (
	PrecedenceInvalid        = -1
	PrecedenceComma          = 0
	PrecedenceSpread         = 1
	PrecedenceYield          = 2
	PrecedenceAssignment     = 3
	PrecedenceConditional    = 4
	PrecedenceCoalesce       = 4
	PrecedenceLogicalOR      = 5
	PrecedenceLogicalAND     = 6
	PrecedenceBitwiseOR      = 7
	PrecedenceBitwiseXOR     = 8
	PrecedenceBitwiseAND     = 9
	PrecedenceEquality       = 10
	PrecedenceRelational     = 11
	PrecedenceShift          = 12
	PrecedenceAdditive       = 13
	PrecedenceMultiplicative = 14
	PrecedenceExponentiation = 15
	PrecedenceUnary          = 16
	PrecedenceUpdate         = 17
	PrecedenceLeftHandSide   = 18
	PrecedenceMember         = 19
	PrecedencePrimary        = 20
)

// GetBinaryOperatorPrecedence is getBinaryOperatorPrecedence for operator
// strings.
func GetBinaryOperatorPrecedence(operator string) int {
	switch operator {
	case "-", "+":
		return PrecedenceAdditive
	case "!=", "!==", "==", "===":
		return PrecedenceEquality
	case "??":
		return PrecedenceCoalesce
	case "*", "/", "%":
		return PrecedenceMultiplicative
	case "**":
		return PrecedenceExponentiation
	case "&":
		return PrecedenceBitwiseAND
	case "&&":
		return PrecedenceLogicalAND
	case "^":
		return PrecedenceBitwiseXOR
	case "<", "<=", ">", ">=", "in", "instanceof":
		return PrecedenceRelational
	case "<<", ">>", ">>>":
		return PrecedenceShift
	case "|":
		return PrecedenceBitwiseOR
	case "||":
		return PrecedenceLogicalOR
	}
	return -1
}

// GetOperatorPrecedenceForNode is getOperatorPrecedenceForNode. As
// upstream, "==" counts as an assignment operator and "=" has no
// precedence.
func GetOperatorPrecedenceForNode(node ast.Node) int {
	switch n := node.(type) {
	case *ast.SpreadElement, *ast.RestElement:
		return PrecedenceSpread
	case *ast.YieldExpression, *ast.ArrowFunctionExpression:
		return PrecedenceYield
	case *ast.ConditionalExpression:
		return PrecedenceConditional
	case *ast.SequenceExpression:
		return PrecedenceComma
	case *ast.AssignmentExpression:
		return assignmentOrBinaryPrecedence(n.Operator)
	case *ast.BinaryExpression:
		return assignmentOrBinaryPrecedence(n.Operator)
	case *ast.LogicalExpression:
		return assignmentOrBinaryPrecedence(n.Operator)
	case *ast.TSTypeAssertion, *ast.TSNonNullExpression, *ast.UnaryExpression, *ast.AwaitExpression:
		return PrecedenceUnary
	case *ast.UpdateExpression:
		if n.Prefix {
			return PrecedenceUnary
		}
		return PrecedenceUpdate
	case *ast.ChainExpression:
		return GetOperatorPrecedenceForNode(n.Expression)
	case *ast.CallExpression:
		return PrecedenceLeftHandSide
	case *ast.NewExpression:
		if len(n.Arguments) > 0 {
			return PrecedenceMember
		}
		return PrecedenceLeftHandSide
	case *ast.TaggedTemplateExpression, *ast.MemberExpression, *ast.MetaProperty:
		return PrecedenceMember
	case *ast.TSAsExpression:
		return PrecedenceRelational
	case *ast.ThisExpression, *ast.Super, *ast.Identifier, *ast.PrivateIdentifier, *ast.Literal, *ast.ArrayExpression, *ast.ObjectExpression, *ast.FunctionExpression, *ast.ClassExpression, *ast.TemplateLiteral, *ast.JSXElement, *ast.JSXFragment:
		return PrecedencePrimary
	}
	return PrecedenceInvalid
}

func assignmentOrBinaryPrecedence(operator string) int {
	switch operator {
	case "==", "+=", "-=", "**=", "*=", "/=", "%=", "<<=", ">>=", ">>>=", "&=", "^=", "|=", "||=", "&&=", "??=":
		return PrecedenceAssignment
	}
	return GetBinaryOperatorPrecedence(operator)
}

// GetNameLocationInGlobalDirectiveComment is
// getNameLocationInGlobalDirectiveComment.
func GetNameLocationInGlobalDirectiveComment(sc *linter.SourceCode, comment *linter.Token, name string) ast.SourceLocation {
	return astutils.GetNameLocationInGlobalDirectiveComment(sc, comment, name)
}

// ForEachChildESTree calls callback on node and its descendants in
// visitor key order until it returns true (forEachChildESTree).
func ForEachChildESTree(node ast.Node, callback func(ast.Node) bool) bool {
	if callback(node) {
		return true
	}
	found := false
	node.EachChild(func(child ast.Node) {
		if !found && child != nil && ForEachChildESTree(child, callback) {
			found = true
		}
	})
	return found
}

// GetThisExpression is getThisExpression: the `this` at the start of a
// chain of member accesses and calls, or nil.
func GetThisExpression(node ast.Node) ast.Node {
	for {
		switch n := node.(type) {
		case *ast.CallExpression:
			node = n.Callee
		case *ast.ThisExpression:
			return n
		case *ast.MemberExpression:
			node = n.Object
		case *ast.ChainExpression:
			node = n.Expression
		default:
			return nil
		}
	}
}

// GetParentFunctionNode is getParentFunctionNode: the nearest enclosing
// arrow function, function declaration or function expression, or nil.
func GetParentFunctionNode(node ast.Node) ast.Node {
	for current := node.GetParent(); current != nil; current = current.GetParent() {
		switch current.(type) {
		case *ast.ArrowFunctionExpression, *ast.FunctionDeclaration, *ast.FunctionExpression:
			return current
		}
	}
	return nil
}

// JSONStringify is JSON.stringify of a string.
func JSONStringify(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				b.WriteString(`\u00`)
				b.WriteByte("0123456789abcdef"[r>>4])
				b.WriteByte("0123456789abcdef"[r&0xF])
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

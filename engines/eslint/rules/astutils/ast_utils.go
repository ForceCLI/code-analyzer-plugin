package astutils

import (
	"math"
	"math/big"
	"regexp"
	"strings"
	"unicode"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// This file ports more of ESLint 9.39.5's lib/rules/utils/ast-utils.js and
// lib/shared/ast-utils.js.

var (
	anyLoopPattern                = regexp.MustCompile(`^(?:DoWhile|For|ForIn|ForOf|While)Statement$`)
	arrayMethodWithThisArgPattern = regexp.MustCompile(`^(?:every|filter|find(?:Last)?(?:Index)?|flatMap|forEach|map|some)$`)
	arrayOrTypedArrayPattern      = regexp.MustCompile(`Array$`)
	bindOrCallOrApplyPattern      = regexp.MustCompile(`^(?:bind|call|apply)$`)
	thisTagPattern                = regexp.MustCompile(`(?m)^[\s*]*@this`)
	// BreakableTypePattern matches the types of statements that break
	// can leave.
	BreakableTypePattern = regexp.MustCompile(`^(?:(?:Do)?While|For(?:In|Of)?|Switch)Statement$`)
	// LineBreakPattern matches one line break (LINEBREAK_MATCHER).
	LineBreakPattern = regexp.MustCompile("\r\n|[\r\n  ]")
	// ShebangPattern matches a #! line (SHEBANG_MATCHER).
	ShebangPattern = regexp.MustCompile(`^#!([^\r\n]+)`)
	// CommentsIgnorePattern matches the comments that rules about
	// comments ignore (COMMENTS_IGNORE_PATTERN).
	CommentsIgnorePattern   = regexp.MustCompile(`^\s*(?:eslint|jshint\s+|jslint\s+|istanbul\s+|globals?\s+|exported\s+|jscs)`)
	eslintDirectivePattern  = regexp.MustCompile(`^(?:eslint[- ]|(?:globals?|exported) )`)
	decimalIntegerPattern   = regexp.MustCompile(`^(?:0|0[0-7]*[89]\d*|[1-9](?:_?\d)*)$`)
	octalOrNonOctalDecimalP = regexp.MustCompile(`(?s)^(?:[^\\]|\\.)*\\(?:[1-9]|0\d)`)
)

// Linebreaks are the line break sequences (LINEBREAKS).
var Linebreaks = map[string]bool{"\r\n": true, "\r": true, "\n": true, " ": true, " ": true}

// StatementListParents are the types of nodes that hold a list of
// statements (STATEMENT_LIST_PARENTS).
var StatementListParents = map[string]bool{"Program": true, "BlockStatement": true, "StaticBlock": true, "SwitchCase": true}

// EcmascriptGlobals maps the builtin globals of the latest ECMAScript
// version to whether they are writable (ECMASCRIPT_GLOBALS).
var EcmascriptGlobals = func() map[string]bool {
	m := map[string]bool{}
	for _, g := range scope.GlobalsForEcmaVersion(linter.LatestEcmaVersion) {
		m[g.Name] = g.Value == "writable" || g.Value == "true"
	}
	return m
}()

// CreateGlobalLinebreakMatcher returns the pattern that matches every line
// break.
func CreateGlobalLinebreakMatcher() *regexp.Regexp { return LineBreakPattern }

func isModifyingReference(reference *scope.Reference, index int, references []*scope.Reference) bool {
	identifier := reference.Identifier
	modifyingDifferentIdentifier := index == 0 || references[index-1].Identifier != identifier
	return identifier != nil && !reference.Init && reference.IsWrite() && modifyingDifferentIdentifier
}

// GetModifyingReferences returns the references that write a variable
// other than its initialization.
func GetModifyingReferences(references []*scope.Reference) []*scope.Reference {
	var result []*scope.Reference
	for i, r := range references {
		if isModifyingReference(r, i, references) {
			result = append(result, r)
		}
	}
	return result
}

func startsWithUpperCase(s string) bool {
	for _, r := range s {
		return r != unicode.ToLower(r)
	}
	return false
}

func identifierName(node ast.Node) (string, bool) {
	if id, ok := node.(*ast.Identifier); ok {
		return id.Name, true
	}
	return "", false
}

// FunctionID returns the id of a function or class node, or nil.
func FunctionID(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.FunctionDeclaration:
		return n.ID
	case *ast.FunctionExpression:
		return n.ID
	case *ast.ArrowFunctionExpression:
		return n.ID
	case *ast.TSDeclareFunction:
		return n.ID
	case *ast.ClassDeclaration:
		return n.ID
	case *ast.ClassExpression:
		return n.ID
	}
	return nil
}

// FunctionParams returns the parameters of a function node.
func FunctionParams(node ast.Node) []ast.Node {
	switch n := node.(type) {
	case *ast.FunctionDeclaration:
		return n.Params
	case *ast.FunctionExpression:
		return n.Params
	case *ast.ArrowFunctionExpression:
		return n.Params
	}
	return nil
}

// FunctionBody returns the body of a function node.
func FunctionBody(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.FunctionDeclaration:
		return n.Body
	case *ast.FunctionExpression:
		return n.Body
	case *ast.ArrowFunctionExpression:
		return n.Body
	}
	return nil
}

// FunctionFlags returns the async and generator flags of a function node.
func FunctionFlags(node ast.Node) (async, generator bool) {
	switch n := node.(type) {
	case *ast.FunctionDeclaration:
		return n.Async, n.Generator
	case *ast.FunctionExpression:
		return n.Async, n.Generator
	case *ast.ArrowFunctionExpression:
		return n.Async, n.Generator
	}
	return false, false
}

func isES5Constructor(node ast.Node) bool {
	name, ok := identifierName(FunctionID(node))
	return ok && startsWithUpperCase(name)
}

// GetUpperFunction returns the nearest function node that contains node,
// node included, or nil.
func GetUpperFunction(node ast.Node) ast.Node {
	for current := node; current != nil; current = current.GetParent() {
		if anyFunctionPattern.MatchString(current.Type()) {
			return current
		}
	}
	return nil
}

// IsLoop reports whether node is a loop statement.
func IsLoop(node ast.Node) bool {
	return node != nil && anyLoopPattern.MatchString(node.Type())
}

// IsInLoop reports whether node is inside a loop of its function.
func IsInLoop(node ast.Node) bool {
	for current := node; current != nil && !IsFunction(current); current = current.GetParent() {
		if IsLoop(current) {
			return true
		}
	}
	return false
}

// IsNullOrUndefined reports whether node is null, undefined or a void
// expression.
func IsNullOrUndefined(node ast.Node) bool {
	if IsNullLiteral(node) || IsSpecificID(node, "undefined") {
		return true
	}
	u, ok := node.(*ast.UnaryExpression)
	return ok && u.Operator == "void"
}

// IsCallee reports whether node is the callee of a call expression.
func IsCallee(node ast.Node) bool {
	call, ok := node.GetParent().(*ast.CallExpression)
	return ok && call.Callee == node
}

// IsSpecificMemberAccessMatch is IsSpecificMemberAccess with patterns:
// objectName and propertyName, when not nil, test the names.
func IsSpecificMemberAccessMatch(node ast.Node, objectName, propertyName *regexp.Regexp) bool {
	member, ok := SkipChainExpression(node).(*ast.MemberExpression)
	if !ok {
		return false
	}
	if objectName != nil {
		name, ok := identifierName(member.Object)
		if !ok || !objectName.MatchString(name) {
			return false
		}
	}
	if propertyName != nil {
		name, ok := GetStaticPropertyName(member)
		if !ok || !propertyName.MatchString(name) {
			return false
		}
	}
	return true
}

// EqualLiteralValue reports whether two literals have the same value.
func EqualLiteralValue(left, right *ast.Literal) bool {
	if left.Regex != nil || right.Regex != nil {
		return left.Regex != nil && right.Regex != nil && left.Regex.Pattern == right.Regex.Pattern && left.Regex.Flags == right.Regex.Flags
	}
	if left.Bigint != "" || right.Bigint != "" {
		return left.Bigint == right.Bigint
	}
	return StrictEquals(left.Value, right.Value)
}

// StrictEquals compares two literal values as JavaScript's === does.
func StrictEquals(a, b any) bool {
	switch x := a.(type) {
	case float64:
		y, ok := b.(float64)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case nil:
		return b == nil
	}
	return false
}

// IsSameReference reports whether two expressions reference the same
// value: a = a, a.b = a.b, a[0] = a[0], a['b'] = a.b. With
// disableStaticComputedKey, a.b and a["b"] differ.
func IsSameReference(left, right ast.Node, disableStaticComputedKey bool) bool {
	if left.Type() != right.Type() {
		if c, ok := left.(*ast.ChainExpression); ok {
			return IsSameReference(c.Expression, right, disableStaticComputedKey)
		}
		if c, ok := right.(*ast.ChainExpression); ok {
			return IsSameReference(left, c.Expression, disableStaticComputedKey)
		}
		return false
	}
	switch l := left.(type) {
	case *ast.Super, *ast.ThisExpression:
		return true
	case *ast.Identifier:
		return l.Name == right.(*ast.Identifier).Name
	case *ast.PrivateIdentifier:
		return l.Name == right.(*ast.PrivateIdentifier).Name
	case *ast.Literal:
		return EqualLiteralValue(l, right.(*ast.Literal))
	case *ast.ChainExpression:
		return IsSameReference(l.Expression, right.(*ast.ChainExpression).Expression, disableStaticComputedKey)
	case *ast.MemberExpression:
		r := right.(*ast.MemberExpression)
		if !disableStaticComputedKey {
			if nameA, ok := GetStaticPropertyName(l); ok {
				nameB, okB := GetStaticPropertyName(r)
				return IsSameReference(l.Object, r.Object, disableStaticComputedKey) && okB && nameA == nameB
			}
		}
		return l.Computed == r.Computed &&
			IsSameReference(l.Object, r.Object, disableStaticComputedKey) &&
			IsSameReference(l.Property, r.Property, disableStaticComputedKey)
	}
	return false
}

// IsReflectApply reports whether node is Reflect.apply.
func IsReflectApply(node ast.Node) bool {
	return IsSpecificMemberAccess(node, "Reflect", "apply")
}

// IsArrayFromMethod reports whether node is Array.from or the from method
// of a typed array.
func IsArrayFromMethod(node ast.Node) bool {
	return IsSpecificMemberAccessMatch(node, arrayOrTypedArrayPattern, regexp.MustCompile(`^from$`))
}

// IsMethodWhichHasThisArg reports whether node is an array method whose
// second argument is thisArg.
func IsMethodWhichHasThisArg(node ast.Node) bool {
	return IsSpecificMemberAccessMatch(node, nil, arrayMethodWithThisArgPattern)
}

// Not returns the negation of a token predicate.
func Not(f func(*linter.Token) bool) func(*linter.Token) bool {
	return func(t *linter.Token) bool { return !f(t) }
}

func hasJSDocThisTag(node ast.Node, sc *linter.SourceCode) bool {
	if c := sc.GetJSDocComment(node); c != nil && thisTagPattern.MatchString(c.Value) {
		return true
	}
	for _, c := range sc.GetCommentsBefore(node) {
		if thisTagPattern.MatchString(c.Value) {
			return true
		}
	}
	return false
}

func isPunctuator(token *linter.Token, value string) bool {
	return token != nil && token.Value == value && token.Type == "Punctuator"
}

// IsEqToken reports whether a token is "=".
func IsEqToken(t *linter.Token) bool { return isPunctuator(t, "=") }

// IsArrowToken reports whether a token is "=>".
func IsArrowToken(t *linter.Token) bool { return isPunctuator(t, "=>") }

// IsCommaToken reports whether a token is ",".
func IsCommaToken(t *linter.Token) bool { return isPunctuator(t, ",") }

// IsDotToken reports whether a token is ".".
func IsDotToken(t *linter.Token) bool { return isPunctuator(t, ".") }

// IsQuestionDotToken reports whether a token is "?.".
func IsQuestionDotToken(t *linter.Token) bool { return isPunctuator(t, "?.") }

// IsSemicolonToken reports whether a token is ";".
func IsSemicolonToken(t *linter.Token) bool { return isPunctuator(t, ";") }

// IsColonToken reports whether a token is ":".
func IsColonToken(t *linter.Token) bool { return isPunctuator(t, ":") }

// IsOpeningBracketToken reports whether a token is "[".
func IsOpeningBracketToken(t *linter.Token) bool { return isPunctuator(t, "[") }

// IsClosingBracketToken reports whether a token is "]".
func IsClosingBracketToken(t *linter.Token) bool { return isPunctuator(t, "]") }

// IsClosingBraceToken reports whether a token is "}".
func IsClosingBraceToken(t *linter.Token) bool { return isPunctuator(t, "}") }

// IsCommentToken reports whether a token is a comment.
func IsCommentToken(t *linter.Token) bool {
	return t.Type == "Line" || t.Type == "Block" || t.Type == "Shebang"
}

// IsKeywordToken reports whether a token is a keyword.
func IsKeywordToken(t *linter.Token) bool { return t.Type == "Keyword" }

// IsTokenOnSameLine reports whether the left token ends on the line where
// the right token starts.
func IsTokenOnSameLine(left, right linter.Locatable) bool {
	return left.GetLoc().End.Line == right.GetLoc().Start.Line
}

// GetOpeningParenOfParams returns the "(" token of a function's
// parameters, or the parameter of an arrow function without parentheses.
func GetOpeningParenOfParams(node ast.Node, sc *linter.SourceCode) *linter.Token {
	if arrow, ok := node.(*ast.ArrowFunctionExpression); ok && len(arrow.Params) == 1 {
		argToken := sc.GetFirstToken(arrow.Params[0])
		maybeParen := sc.GetTokenBefore(argToken)
		if maybeParen != nil && IsOpeningParenToken(maybeParen) {
			return maybeParen
		}
		return argToken
	}
	if id := FunctionID(node); id != nil {
		return sc.GetTokenAfter(id, linter.Filter(IsOpeningParenToken))
	}
	return sc.GetFirstToken(node, linter.Filter(IsOpeningParenToken))
}

// IsLogicalExpression reports whether node is a && or || expression.
func IsLogicalExpression(node ast.Node) bool {
	l, ok := node.(*ast.LogicalExpression)
	return ok && (l.Operator == "&&" || l.Operator == "||")
}

// IsCoalesceExpression reports whether node is a ?? expression.
func IsCoalesceExpression(node ast.Node) bool {
	l, ok := node.(*ast.LogicalExpression)
	return ok && l.Operator == "??"
}

// IsMixedLogicalAndCoalesceExpressions reports whether one node is a
// logical expression and the other a coalesce expression.
func IsMixedLogicalAndCoalesceExpressions(left, right ast.Node) bool {
	return (IsLogicalExpression(left) && IsCoalesceExpression(right)) ||
		(IsCoalesceExpression(left) && IsLogicalExpression(right))
}

// IsLogicalAssignmentOperator reports whether operator is &&=, ||= or ??=.
func IsLogicalAssignmentOperator(operator string) bool {
	return operator == "&&=" || operator == "||=" || operator == "??="
}

// GetSwitchCaseColonToken returns the colon token of a SwitchCase.
func GetSwitchCaseColonToken(node *ast.SwitchCase, sc *linter.SourceCode) *linter.Token {
	if node.Test != nil {
		return sc.GetTokenAfter(node.Test, linter.Filter(IsColonToken))
	}
	return sc.GetFirstToken(node, linter.Skip(1))
}

// GetModuleExportName returns the name of an Identifier or string Literal
// in a module export name position.
func GetModuleExportName(node ast.Node) string {
	if id, ok := node.(*ast.Identifier); ok {
		return id.Name
	}
	if lit, ok := node.(*ast.Literal); ok {
		s, _ := lit.Value.(string)
		return s
	}
	return ""
}

// getBooleanValue returns the truthiness of a literal; ok is false when it
// is unknown.
func getBooleanValue(node *ast.Literal) (value, ok bool) {
	if node.Value == nil {
		if node.Raw == "null" {
			return false, true
		}
		if node.Regex != nil {
			return true, true
		}
		return false, false
	}
	return ToBoolean(node.Value), true
}

func isLogicalIdentity(node ast.Node, operator string) bool {
	switch n := node.(type) {
	case *ast.Literal:
		v, ok := getBooleanValue(n)
		return (operator == "||" && ok && v) || (operator == "&&" && ok && !v)
	case *ast.UnaryExpression:
		return operator == "&&" && n.Operator == "void"
	case *ast.LogicalExpression:
		return operator == n.Operator && (isLogicalIdentity(n.Left, operator) || isLogicalIdentity(n.Right, operator))
	case *ast.AssignmentExpression:
		return (n.Operator == "||=" || n.Operator == "&&=") && operator == n.Operator[:len(n.Operator)-1] && isLogicalIdentity(n.Right, operator)
	}
	return false
}

// IsReferenceToGlobalVariable reports whether an identifier refers to a
// global variable without a declaration in the code.
func IsReferenceToGlobalVariable(s *scope.Scope, node ast.Node) bool {
	for _, ref := range s.References {
		if ref.Identifier == node {
			return ref.Resolved != nil && ref.Resolved.Scope.Type == scope.TypeGlobal && len(ref.Resolved.Defs) == 0
		}
	}
	return false
}

// IsConstant reports whether the truthiness of node is constant (in a
// boolean position), or whether its value converted to a string or number
// is constant (otherwise).
func IsConstant(s *scope.Scope, node ast.Node, inBooleanPosition bool) bool {
	if node == nil {
		return true
	}
	switch n := node.(type) {
	case *ast.Literal, *ast.ArrowFunctionExpression, *ast.FunctionExpression:
		return true
	case *ast.ClassExpression, *ast.ObjectExpression:
		return true
	case *ast.TemplateLiteral:
		if inBooleanPosition {
			for _, q := range n.Quasis {
				if te, ok := q.(*ast.TemplateElement); ok && te.Value.Cooked != nil && len(*te.Value.Cooked) > 0 {
					return true
				}
			}
		}
		for _, e := range n.Expressions {
			if !IsConstant(s, e, false) {
				return false
			}
		}
		return true
	case *ast.ArrayExpression:
		if !inBooleanPosition {
			for _, e := range n.Elements {
				if !IsConstant(s, e, false) {
					return false
				}
			}
		}
		return true
	case *ast.UnaryExpression:
		if n.Operator == "void" || (n.Operator == "typeof" && inBooleanPosition) {
			return true
		}
		if n.Operator == "!" {
			return IsConstant(s, n.Argument, true)
		}
		return IsConstant(s, n.Argument, false)
	case *ast.BinaryExpression:
		return IsConstant(s, n.Left, false) && IsConstant(s, n.Right, false) && n.Operator != "in"
	case *ast.LogicalExpression:
		isLeftConstant := IsConstant(s, n.Left, inBooleanPosition)
		isRightConstant := IsConstant(s, n.Right, inBooleanPosition)
		isLeftShortCircuit := isLeftConstant && isLogicalIdentity(n.Left, n.Operator)
		isRightShortCircuit := inBooleanPosition && isRightConstant && isLogicalIdentity(n.Right, n.Operator)
		return (isLeftConstant && isRightConstant) || isLeftShortCircuit || isRightShortCircuit
	case *ast.NewExpression:
		return inBooleanPosition
	case *ast.AssignmentExpression:
		if n.Operator == "=" {
			return IsConstant(s, n.Right, inBooleanPosition)
		}
		if (n.Operator == "||=" || n.Operator == "&&=") && inBooleanPosition {
			return isLogicalIdentity(n.Right, n.Operator[:len(n.Operator)-1])
		}
		return false
	case *ast.SequenceExpression:
		return IsConstant(s, n.Expressions[len(n.Expressions)-1], inBooleanPosition)
	case *ast.SpreadElement:
		return IsConstant(s, n.Argument, inBooleanPosition)
	case *ast.CallExpression:
		if IsSpecificID(n.Callee, "Boolean") {
			if len(n.Arguments) == 0 || IsConstant(s, n.Arguments[0], true) {
				return IsReferenceToGlobalVariable(s, n.Callee)
			}
		}
		return false
	case *ast.Identifier:
		return n.Name == "undefined" && IsReferenceToGlobalVariable(s, n)
	}
	return false
}

// IsTopLevelExpressionStatement reports whether node is an
// ExpressionStatement at the top level of a file, function body or
// TypeScript module block.
func IsTopLevelExpressionStatement(node ast.Node) bool {
	if node.Type() != "ExpressionStatement" {
		return false
	}
	parent := node.GetParent()
	switch parent.Type() {
	case "Program", "TSModuleBlock":
		return true
	case "BlockStatement":
		return IsFunction(parent.GetParent())
	}
	return false
}

// IsDirective reports whether node is part of a directive prologue.
func IsDirective(node ast.Node) bool {
	s, ok := node.(*ast.ExpressionStatement)
	return ok && s.Directive != nil
}

// IsStartOfExpressionStatement reports whether node is at the start of an
// ancestor ExpressionStatement.
func IsStartOfExpressionStatement(node ast.Node) bool {
	start := node.GetRange()[0]
	for ancestor := node.GetParent(); ancestor != nil && ancestor.GetRange()[0] == start; ancestor = ancestor.GetParent() {
		if ancestor.Type() == "ExpressionStatement" {
			return true
		}
	}
	return false
}

var (
	nspBreakOrContinue = map[string]bool{"BreakStatement": true, "ContinueStatement": true}
	nspDeclarations    = map[string]bool{"ExportAllDeclaration": true, "ExportNamedDeclaration": true, "ImportDeclaration": true}
	nspNodeTypeByKw    = map[string]string{"break": "BreakStatement", "continue": "ContinueStatement", "debugger": "DebuggerStatement", "do": "DoWhileStatement", "else": "IfStatement", "return": "ReturnStatement", "yield": "YieldExpression"}
	nspPunctuators     = map[string]bool{":": true, ";": true, "{": true, "=>": true, "++": true, "--": true}
	nspStatements      = map[string]bool{"DoWhileStatement": true, "ForInStatement": true, "ForOfStatement": true, "ForStatement": true, "IfStatement": true, "WhileStatement": true, "WithStatement": true}
	nspTSTypeNodeTypes = map[string]bool{"TSAsExpression": true, "TSSatisfiesExpression": true, "TSTypeAliasDeclaration": true, "TSTypeAnnotation": true}
)

func propNode(node ast.Node, name string) ast.Node {
	if node == nil {
		return nil
	}
	v, _ := node.Prop(name)
	n, _ := v.(ast.Node)
	return n
}

func isInType(node ast.Node) bool {
	for current := node; ; {
		parent := current.GetParent()
		if parent == nil {
			break
		}
		if nspTSTypeNodeTypes[parent.Type()] && propNode(parent, "typeAnnotation") == current {
			return true
		}
		current = parent
	}
	return false
}

func parentType(n ast.Node) string {
	if n == nil || n.GetParent() == nil {
		return ""
	}
	return n.GetParent().Type()
}

// NeedsPrecedingSemicolon reports whether a "(", "[" or "`" inserted at
// node would continue the previous statement without a semicolon.
func NeedsPrecedingSemicolon(sc *linter.SourceCode, node ast.Node) bool {
	prevToken := sc.GetTokenBefore(node)
	if prevToken == nil || (prevToken.Type == "Punctuator" && nspPunctuators[prevToken.Value]) {
		return false
	}
	prevNode := sc.GetNodeByRangeIndex(prevToken.Range[0])
	prevParent := prevNode.GetParent()
	if prevNode.Type() == "TSDeclareFunction" ||
		parentType(prevNode) == "TSImportEqualsDeclaration" ||
		(prevParent != nil && parentType(prevParent) == "TSImportEqualsDeclaration") ||
		nspTSTypeNodeTypes[prevNode.Type()] ||
		isInType(prevNode) {
		return false
	}
	if IsClosingParenToken(prevToken) {
		return !nspStatements[prevNode.Type()]
	}
	if IsClosingBraceToken(prevToken) {
		if prevNode.Type() == "BlockStatement" && parentType(prevNode) == "FunctionExpression" && parentType(prevParent) != "MethodDefinition" {
			return true
		}
		return (prevNode.Type() == "ClassBody" && parentType(prevNode) == "ClassExpression") || prevNode.Type() == "ObjectExpression"
	}
	if prevToken.Type == "Identifier" || prevToken.Type == "Keyword" {
		if d, ok := prevParent.(*ast.VariableDeclarator); ok && d.Init == nil {
			return false
		}
		if nspBreakOrContinue[parentType(prevNode)] {
			return false
		}
		return prevNode.Type() != nspNodeTypeByKw[prevToken.Value]
	}
	if prevToken.Type == "String" {
		return !nspDeclarations[parentType(prevNode)]
	}
	return true
}

// IsImportAttributeKey reports whether node is the key of an import
// attribute, in a static or dynamic import.
func IsImportAttributeKey(node ast.Node) bool {
	parent := node.GetParent()
	if attr, ok := parent.(*ast.ImportAttribute); ok && attr.Key == node {
		return true
	}
	prop, ok := parent.(*ast.Property)
	if !ok || prop.Computed || !(prop.Key == node || (prop.Value == node && prop.Shorthand && !prop.Method)) {
		return false
	}
	object, ok := prop.GetParent().(*ast.ObjectExpression)
	if !ok {
		return false
	}
	switch p := object.GetParent().(type) {
	case *ast.ImportExpression:
		return p.Options == ast.Node(object)
	case *ast.Property:
		if p.Value == ast.Node(object) {
			return IsImportAttributeKey(p.Key)
		}
	}
	return false
}

// IsStringLiteral reports whether node is a string literal or a template
// literal.
func IsStringLiteral(node ast.Node) bool {
	if lit, ok := node.(*ast.Literal); ok {
		_, isString := lit.Value.(string)
		return isString
	}
	return node.Type() == "TemplateLiteral"
}

// IsBreakableStatement reports whether node is a loop or switch statement.
func IsBreakableStatement(node ast.Node) bool {
	return BreakableTypePattern.MatchString(node.Type())
}

// IsSurroundedBy reports whether val starts and ends with character.
func IsSurroundedBy(val, character string) bool {
	return strings.HasPrefix(val, character) && strings.HasSuffix(val, character) && val != ""
}

// IsDirectiveComment reports whether a comment is an ESLint directive
// comment.
func IsDirectiveComment(node *linter.Token) bool {
	comment := jsvalue.Trim(node.Value)
	return (node.Type == "Line" && strings.HasPrefix(comment, "eslint-")) ||
		(node.Type == "Block" && eslintDirectivePattern.MatchString(comment))
}

// GetTrailingStatement returns the statement at the end of an if, loop,
// labeled or with statement, or nil.
func GetTrailingStatement(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.IfStatement:
		if n.Alternate != nil {
			return n.Alternate
		}
		return n.Consequent
	case *ast.LabeledStatement:
		return n.Body
	case *ast.ForStatement:
		return n.Body
	case *ast.ForInStatement:
		return n.Body
	case *ast.WhileStatement:
		return n.Body
	case *ast.WithStatement:
		return n.Body
	}
	return nil
}

// GetVariableByName finds a variable by name in a scope and its upper
// scopes.
func GetVariableByName(initScope *scope.Scope, name string) *scope.Variable {
	for s := initScope; s != nil; s = s.Upper {
		if v := s.Set[name]; v != nil {
			return v
		}
	}
	return nil
}

// IsDefaultThisBinding reports whether this in a function node (or a
// StaticBlock, or the value of a PropertyDefinition) is the default
// binding.
func IsDefaultThisBinding(node ast.Node, sc *linter.SourceCode, capIsConstructor bool) bool {
	if pd, ok := node.GetParent().(*ast.PropertyDefinition); ok && pd.Value == node {
		return false
	}
	if node.Type() == "StaticBlock" {
		return false
	}
	if node.Type() == "FunctionDeclaration" || node.Type() == "FunctionExpression" {
		for _, p := range FunctionParams(node) {
			if IsSpecificID(p, "this") {
				return false
			}
		}
	}
	if (capIsConstructor && isES5Constructor(node)) || hasJSDocThisTag(node, sc) {
		return false
	}
	isAnonymous := FunctionID(node) == nil
	current := node
	for current != nil {
		parent := current.GetParent()
		switch p := parent.(type) {
		case *ast.LogicalExpression, *ast.ConditionalExpression, *ast.ChainExpression:
			current = parent
		case *ast.ReturnStatement:
			fn := GetUpperFunction(p)
			if fn == nil || !IsCallee(fn) {
				return true
			}
			current = fn.GetParent()
		case *ast.ArrowFunctionExpression:
			if current != p.Body || !IsCallee(p) {
				return true
			}
			current = p.GetParent()
		case *ast.Property:
			return p.Value != current
		case *ast.PropertyDefinition:
			return p.Value != current
		case *ast.MethodDefinition:
			return p.Value != current
		case *ast.AssignmentExpression, *ast.AssignmentPattern:
			left := propNode(p, "left")
			if left.Type() == "MemberExpression" {
				return false
			}
			if name, ok := identifierName(left); capIsConstructor && isAnonymous && ok && startsWithUpperCase(name) {
				return false
			}
			return true
		case *ast.VariableDeclarator:
			name, ok := identifierName(p.ID)
			return !(capIsConstructor && isAnonymous && p.Init == current && ok && startsWithUpperCase(name))
		case *ast.MemberExpression:
			if p.Object == current && IsSpecificMemberAccessMatch(p, nil, bindOrCallOrApplyPattern) {
				var maybeCallee ast.Node = p
				if p.GetParent().Type() == "ChainExpression" {
					maybeCallee = p.GetParent()
				}
				if !IsCallee(maybeCallee) {
					return true
				}
				args := maybeCallee.GetParent().(*ast.CallExpression).Arguments
				return !(len(args) >= 1 && !IsNullOrUndefined(args[0]))
			}
			return true
		case *ast.CallExpression:
			if IsReflectApply(p.Callee) {
				return len(p.Arguments) != 3 || p.Arguments[0] != current || IsNullOrUndefined(p.Arguments[1])
			}
			if IsArrayFromMethod(p.Callee) {
				return len(p.Arguments) != 3 || p.Arguments[1] != current || IsNullOrUndefined(p.Arguments[2])
			}
			if IsMethodWhichHasThisArg(p.Callee) {
				return len(p.Arguments) != 2 || p.Arguments[0] != current || IsNullOrUndefined(p.Arguments[1])
			}
			return true
		default:
			return true
		}
	}
	return true
}

// eslintVisitorKeyTypes are the node types of eslint-visitor-keys 4.2.1.
var eslintVisitorKeyTypes = map[string]bool{}

func init() {
	for _, t := range strings.Fields(`ArrayExpression ArrayPattern ArrowFunctionExpression AssignmentExpression AssignmentPattern AwaitExpression BinaryExpression BlockStatement BreakStatement CallExpression CatchClause ChainExpression ClassBody ClassDeclaration ClassExpression ConditionalExpression ContinueStatement DebuggerStatement DoWhileStatement EmptyStatement ExperimentalRestProperty ExperimentalSpreadProperty ExportAllDeclaration ExportDefaultDeclaration ExportNamedDeclaration ExportSpecifier ExpressionStatement ForInStatement ForOfStatement ForStatement FunctionDeclaration FunctionExpression Identifier IfStatement ImportAttribute ImportDeclaration ImportDefaultSpecifier ImportExpression ImportNamespaceSpecifier ImportSpecifier JSXAttribute JSXClosingElement JSXClosingFragment JSXElement JSXEmptyExpression JSXExpressionContainer JSXFragment JSXIdentifier JSXMemberExpression JSXNamespacedName JSXOpeningElement JSXOpeningFragment JSXSpreadAttribute JSXSpreadChild JSXText LabeledStatement Literal LogicalExpression MemberExpression MetaProperty MethodDefinition NewExpression ObjectExpression ObjectPattern PrivateIdentifier Program Property PropertyDefinition RestElement ReturnStatement SequenceExpression SpreadElement StaticBlock Super SwitchCase SwitchStatement TaggedTemplateExpression TemplateElement TemplateLiteral ThisExpression ThrowStatement TryStatement UnaryExpression UpdateExpression VariableDeclaration VariableDeclarator WhileStatement WithStatement YieldExpression`) {
		eslintVisitorKeyTypes[t] = true
	}
}

// GetPrecedence returns the precedence level of an expression node.
func GetPrecedence(node ast.Node) int {
	operator := ""
	switch n := node.(type) {
	case *ast.SequenceExpression:
		return 0
	case *ast.AssignmentExpression, *ast.ArrowFunctionExpression, *ast.YieldExpression:
		return 1
	case *ast.ConditionalExpression:
		return 3
	case *ast.LogicalExpression:
		switch n.Operator {
		case "||", "??":
			return 4
		case "&&":
			return 5
		}
		operator = n.Operator
	case *ast.BinaryExpression:
		operator = n.Operator
	case *ast.UnaryExpression, *ast.AwaitExpression:
		return 16
	case *ast.UpdateExpression:
		return 17
	case *ast.CallExpression, *ast.ChainExpression, *ast.ImportExpression:
		return 18
	case *ast.NewExpression:
		return 19
	default:
		if eslintVisitorKeyTypes[node.Type()] {
			return 20
		}
		return -1
	}
	switch operator {
	case "|":
		return 6
	case "^":
		return 7
	case "&":
		return 8
	case "==", "!=", "===", "!==":
		return 9
	case "<", "<=", ">", ">=", "in", "instanceof":
		return 10
	case "<<", ">>", ">>>":
		return 11
	case "+", "-":
		return 12
	case "*", "/", "%":
		return 13
	case "**":
		return 15
	}
	return 16
}

// IsEmptyBlock reports whether node is a block without statements.
func IsEmptyBlock(node ast.Node) bool {
	b, ok := node.(*ast.BlockStatement)
	return ok && len(b.Body) == 0
}

// IsEmptyFunction reports whether node is a function with an empty body.
func IsEmptyFunction(node ast.Node) bool {
	return IsFunction(node) && IsEmptyBlock(FunctionBody(node))
}

// GetDirectivePrologue returns the directives at the start of a Program or
// function.
func GetDirectivePrologue(node ast.Node) []ast.Node {
	var statements []ast.Node
	switch n := node.(type) {
	case *ast.Program:
		statements = n.Body
	case *ast.FunctionDeclaration, *ast.FunctionExpression, *ast.ArrowFunctionExpression:
		b, ok := FunctionBody(n).(*ast.BlockStatement)
		if !ok {
			return nil
		}
		statements = b.Body
	default:
		return nil
	}
	var directives []ast.Node
	for _, s := range statements {
		es, ok := s.(*ast.ExpressionStatement)
		if !ok || es.Expression.Type() != "Literal" {
			break
		}
		directives = append(directives, s)
	}
	return directives
}

// IsDecimalInteger reports whether node is a decimal integer literal, after
// which a dot would be a decimal point.
func IsDecimalInteger(node ast.Node) bool {
	lit, ok := node.(*ast.Literal)
	if !ok {
		return false
	}
	_, isNumber := lit.Value.(float64)
	return isNumber && decimalIntegerPattern.MatchString(lit.Raw)
}

// IsDecimalIntegerNumericToken reports whether a token is a decimal
// integer.
func IsDecimalIntegerNumericToken(token *linter.Token) bool {
	return token.Type == "Numeric" && decimalIntegerPattern.MatchString(token.Value)
}

// GetFunctionNameWithKind returns the kind and name of a function, such as
// "method 'foo'" or "arrow function".
func GetFunctionNameWithKind(node ast.Node) string {
	parent := node.GetParent()
	var tokens []string
	static, computed := false, false
	var key ast.Node
	switch p := parent.(type) {
	case *ast.MethodDefinition:
		static, computed, key = p.Static, p.Computed, p.Key
	case *ast.PropertyDefinition:
		static, computed, key = p.Static, p.Computed, p.Key
	case *ast.Property:
		computed, key = p.Computed, p.Key
	}
	if parent.Type() == "MethodDefinition" || parent.Type() == "PropertyDefinition" || node.Type() == "TSPropertySignature" || node.Type() == "TSMethodSignature" {
		if static {
			tokens = append(tokens, "static")
		}
		if !computed && key != nil && key.Type() == "PrivateIdentifier" {
			tokens = append(tokens, "private")
		}
	}
	async, generator := FunctionFlags(node)
	if async {
		tokens = append(tokens, "async")
	}
	if generator {
		tokens = append(tokens, "generator")
	}
	kind := ""
	switch p := parent.(type) {
	case *ast.Property:
		kind = p.Kind
	case *ast.MethodDefinition:
		kind = p.Kind
	}
	switch {
	case parent.Type() == "Property" || parent.Type() == "MethodDefinition":
		if kind == "constructor" {
			return "constructor"
		}
		switch kind {
		case "get":
			tokens = append(tokens, "getter")
		case "set":
			tokens = append(tokens, "setter")
		default:
			tokens = append(tokens, "method")
		}
	case node.Type() == "TSMethodSignature":
		switch node.(*ast.TSMethodSignature).Kind {
		case "get":
			tokens = append(tokens, "getter")
		case "set":
			tokens = append(tokens, "setter")
		default:
			tokens = append(tokens, "method")
		}
	case parent.Type() == "PropertyDefinition":
		tokens = append(tokens, "method")
	default:
		if node.Type() == "ArrowFunctionExpression" {
			tokens = append(tokens, "arrow")
		}
		tokens = append(tokens, "function")
	}
	switch {
	case parent.Type() == "Property" || parent.Type() == "MethodDefinition" || parent.Type() == "PropertyDefinition":
		if pid, ok := key.(*ast.PrivateIdentifier); ok && !computed {
			tokens = append(tokens, "#"+pid.Name)
		} else if name, ok := GetStaticPropertyName(parent); ok {
			tokens = append(tokens, "'"+name+"'")
		} else if name, ok := identifierName(FunctionID(node)); ok {
			tokens = append(tokens, "'"+name+"'")
		}
	case node.Type() == "TSMethodSignature":
		name, ok := GetStaticPropertyName(node)
		if !ok {
			name = "null"
		}
		tokens = append(tokens, "'"+name+"'")
	default:
		if name, ok := identifierName(FunctionID(node)); ok {
			tokens = append(tokens, "'"+name+"'")
		}
	}
	return strings.Join(tokens, " ")
}

// GetFunctionHeadLoc returns the location of the head of a function for
// reporting: from the start of the function or its property to the "(" of
// its parameters, or the arrow of an arrow function.
func GetFunctionHeadLoc(node ast.Node, sc *linter.SourceCode) ast.SourceLocation {
	parent := node.GetParent()
	switch parent.Type() {
	case "Property", "MethodDefinition", "PropertyDefinition", "TSPropertySignature", "TSMethodSignature":
		return ast.SourceLocation{Start: parent.GetLoc().Start, End: GetOpeningParenOfParams(node, sc).Loc.Start}
	}
	if arrow, ok := node.(*ast.ArrowFunctionExpression); ok {
		arrowToken := sc.GetTokenBefore(arrow.Body, linter.Filter(IsArrowToken))
		return arrowToken.Loc
	}
	return ast.SourceLocation{Start: node.GetLoc().Start, End: GetOpeningParenOfParams(node, sc).Loc.Start}
}

// GetNextLocation returns the location after loc, or false at the end of
// the code.
func GetNextLocation(sc *linter.SourceCode, loc ast.Position) (ast.Position, bool) {
	if loc.Column < jsvalue.UTF16Len(sc.Lines[loc.Line-1]) {
		return ast.Position{Line: loc.Line, Column: loc.Column + 1}, true
	}
	if loc.Line < len(sc.Lines) {
		return ast.Position{Line: loc.Line + 1, Column: 0}, true
	}
	return ast.Position{}, false
}

// GetParenthesisedText returns the text of a node with the parentheses
// around it.
func GetParenthesisedText(sc *linter.SourceCode, node ast.Node) string {
	left, right := sc.GetFirstToken(node), sc.GetLastToken(node)
	for {
		before, after := sc.GetTokenBefore(left), sc.GetTokenAfter(right)
		if before == nil || before.Type != "Punctuator" || before.Value != "(" || after == nil || after.Type != "Punctuator" || after.Value != ")" {
			break
		}
		left, right = before, after
	}
	return sc.Slice(left.Range[0], right.Range[1])
}

// CouldBeError reports whether node may evaluate to an Error object.
func CouldBeError(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.Identifier, *ast.CallExpression, *ast.NewExpression, *ast.MemberExpression, *ast.TaggedTemplateExpression,
		*ast.YieldExpression, *ast.AwaitExpression, *ast.ChainExpression:
		return true
	case *ast.AssignmentExpression:
		switch n.Operator {
		case "=", "&&=":
			return CouldBeError(n.Right)
		case "||=", "??=":
			return CouldBeError(n.Left) || CouldBeError(n.Right)
		}
		return false
	case *ast.SequenceExpression:
		return len(n.Expressions) != 0 && CouldBeError(n.Expressions[len(n.Expressions)-1])
	case *ast.LogicalExpression:
		if n.Operator == "&&" {
			return CouldBeError(n.Right)
		}
		return CouldBeError(n.Left) || CouldBeError(n.Right)
	case *ast.ConditionalExpression:
		return CouldBeError(n.Consequent) || CouldBeError(n.Alternate)
	}
	return false
}

// IsNumericLiteral reports whether node is a number or bigint literal.
func IsNumericLiteral(node ast.Node) bool {
	lit, ok := node.(*ast.Literal)
	if !ok {
		return false
	}
	_, isNumber := lit.Value.(float64)
	return isNumber || lit.Bigint != ""
}

// tokenizeFragment returns the tokens and comments of a fragment of code,
// as espree.tokenize does, or false when it cannot be tokenized.
func tokenizeFragment(text string) (tokens []ast.Token, comments []ast.Comment, ok bool) {
	// The fragment is parsed inside parentheses so that an expression
	// that cannot be a statement, such as a function without a name,
	// can be tokenized.
	program, err := estree.Parse("("+text+"\n)", estree.Options{JSX: false, SourceType: "module", Flavor: estree.FlavorESTree})
	if err != nil {
		program, err = estree.Parse(text, estree.Options{SourceType: "module", Flavor: estree.FlavorESTree})
		if err != nil {
			return simpleTokens(text)
		}
		return program.Tokens, program.Comments, true
	}
	toks := program.Tokens
	if len(toks) < 2 {
		return nil, nil, false
	}
	toks = toks[1 : len(toks)-1]
	shift := func(r ast.Range) ast.Range { return ast.Range{r[0] - 1, r[1] - 1} }
	for i := range toks {
		toks[i].Range = shift(toks[i].Range)
	}
	comments = program.Comments
	for i := range comments {
		comments[i].Range = shift(comments[i].Range)
	}
	return toks, comments, true
}

var wordPattern = regexp.MustCompile(`^[A-Za-z_$][\w$]*`)

// esKeywords are the words espree tokenizes as Keyword.
var esKeywords = map[string]bool{}

func init() {
	for _, k := range strings.Fields("await break case catch class const continue debugger default delete do else export extends finally for function if import in instanceof new return super switch this throw try typeof var void while with yield enum") {
		esKeywords[k] = true
	}
}

// punctuators are espree's punctuator tokens, longest first.
var punctuators = strings.Fields(">>>= ... === !== **= <<= >>= >>> &&= ||= ??= => == != <= >= && || ?? ?. ++ -- += -= *= /= %= &= |= ^= ** << >> { } ( ) [ ] ; , < > + - * / % & | ^ ! ~ ? : = . @ #")

// simpleTokens tokenizes a fragment that does not parse, such as a lone
// keyword ("catch", "do"), a lone operator ("+") or a private name
// ("#b"), as espree.tokenize does. It knows words, private names and
// punctuators only, and reports false for anything else.
func simpleTokens(text string) ([]ast.Token, []ast.Comment, bool) {
	var tokens []ast.Token
	for i := 0; i < len(text); {
		c := text[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if c == '#' {
			if m := wordPattern.FindString(text[i+1:]); m != "" {
				tokens = append(tokens, ast.Token{Type: "PrivateIdentifier", Value: m, Range: ast.Range{i, i + 1 + len(m)}})
				i += 1 + len(m)
				continue
			}
		}
		if m := wordPattern.FindString(text[i:]); m != "" {
			typ := "Identifier"
			switch {
			case esKeywords[m]:
				typ = "Keyword"
			case m == "true" || m == "false":
				typ = "Boolean"
			case m == "null":
				typ = "Null"
			}
			tokens = append(tokens, ast.Token{Type: typ, Value: m, Range: ast.Range{i, i + len(m)}})
			i += len(m)
			continue
		}
		matched := false
		for _, p := range punctuators {
			if strings.HasPrefix(text[i:], p) {
				tokens = append(tokens, ast.Token{Type: "Punctuator", Value: p, Range: ast.Range{i, i + len(p)}})
				i += len(p)
				matched = true
				break
			}
		}
		if !matched {
			return nil, nil, false
		}
	}
	return tokens, nil, len(tokens) > 0
}

// AdjacentToken is a token for CanTokensBeAdjacent: its type and value.
type AdjacentToken struct {
	Type, Value string
}

// TokenOf returns the AdjacentToken of a token.
func TokenOf(t *linter.Token) AdjacentToken { return AdjacentToken{Type: t.Type, Value: t.Value} }

// LastTokenOf returns the last token or comment of a fragment of code.
func LastTokenOf(text string) (AdjacentToken, bool) {
	tokens, comments, ok := tokenizeFragment(text)
	if !ok {
		return AdjacentToken{}, false
	}
	var t *AdjacentToken
	start := -1
	if len(tokens) > 0 {
		last := tokens[len(tokens)-1]
		t, start = &AdjacentToken{Type: last.Type, Value: last.Value}, last.Range[0]
	}
	if len(comments) > 0 {
		c := comments[len(comments)-1]
		if t == nil || c.Range[0] > start {
			t = &AdjacentToken{Type: c.Type, Value: c.Value}
		}
	}
	if t == nil {
		return AdjacentToken{}, false
	}
	return *t, true
}

// FirstTokenOf returns the first token or comment of a fragment of code.
func FirstTokenOf(text string) (AdjacentToken, bool) {
	tokens, comments, ok := tokenizeFragment(text)
	if !ok {
		return AdjacentToken{}, false
	}
	var t *AdjacentToken
	start := math.MaxInt
	if len(tokens) > 0 {
		first := tokens[0]
		t, start = &AdjacentToken{Type: first.Type, Value: first.Value}, first.Range[0]
	}
	if len(comments) > 0 {
		c := comments[0]
		if t == nil || c.Range[0] < start {
			t = &AdjacentToken{Type: c.Type, Value: c.Value}
		}
	}
	if t == nil {
		return AdjacentToken{}, false
	}
	return *t, true
}

// CanTokensBeAdjacent reports whether two tokens can be placed next to
// each other without merging into one token. Use LastTokenOf and
// FirstTokenOf for fragments of code; a fragment that cannot be tokenized
// cannot be placed next to anything.
func CanTokensBeAdjacent(left, right AdjacentToken) bool {
	if left.Type == "Shebang" || left.Type == "Hashbang" {
		return false
	}
	if left.Type == "Punctuator" || right.Type == "Punctuator" {
		if left.Type == "Punctuator" && right.Type == "Punctuator" {
			plus := func(v string) bool { return v == "+" || v == "++" }
			minus := func(v string) bool { return v == "-" || v == "--" }
			return !((plus(left.Value) && plus(right.Value)) || (minus(left.Value) && minus(right.Value)))
		}
		if left.Type == "Punctuator" && left.Value == "/" {
			return right.Type != "Block" && right.Type != "Line" && right.Type != "RegularExpression"
		}
		return true
	}
	if left.Type == "String" || right.Type == "String" || left.Type == "Template" || right.Type == "Template" {
		return true
	}
	if left.Type != "Numeric" && right.Type == "Numeric" && strings.HasPrefix(right.Value, ".") {
		return true
	}
	if left.Type == "Block" || right.Type == "Block" || right.Type == "Line" {
		return true
	}
	return right.Type == "PrivateIdentifier"
}

// GetNameLocationInGlobalDirectiveComment returns the location of a name in
// a /*global */ comment.
func GetNameLocationInGlobalDirectiveComment(sc *linter.SourceCode, comment *linter.Token, name string) ast.SourceLocation {
	namePattern := regexp.MustCompile(`[\s,]` + regexp.QuoteMeta(name) + `(?:$|[\s,:])`)
	value := comment.Value
	// Byte offsets are converted to UTF-16 offsets below.
	from := strings.Index(value, "global") + 6
	matchIndex := -1
	if from <= len(value) {
		if loc := namePattern.FindStringIndex(value[from:]); loc != nil {
			matchIndex = from + loc[0]
		}
	}
	offset := 0
	if matchIndex >= 0 {
		offset = jsvalue.UTF16Len(value[:matchIndex]) + 1
	}
	start := sc.GetLocFromIndex(comment.Range[0] + 2 + offset)
	width := 1
	if matchIndex >= 0 {
		width = jsvalue.UTF16Len(name)
	}
	return ast.SourceLocation{Start: start, End: ast.Position{Line: start.Line, Column: start.Column + width}}
}

// HasOctalOrNonOctalDecimalEscapeSequence reports whether a raw string
// contains an octal escape sequence or \8 or \9.
func HasOctalOrNonOctalDecimalEscapeSequence(rawString string) bool {
	return octalOrNonOctalDecimalP.MatchString(rawString)
}

// IsStaticTemplateLiteral reports whether node is a template literal
// without expressions.
func IsStaticTemplateLiteral(node ast.Node) bool {
	t, ok := node.(*ast.TemplateLiteral)
	return ok && len(t.Expressions) == 0
}

// ToBoolean converts a literal value as JavaScript's Boolean() does.
func ToBoolean(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	case *big.Int:
		return x != nil && x.Sign() != 0
	}
	return true
}

// Package astutils ports the helpers of ESLint 9.39.5's
// lib/rules/utils/ast-utils.js that the ported rules use.
package astutils

import (
	"math/big"
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var anyFunctionPattern = regexp.MustCompile(`^(?:Function(?:Declaration|Expression)|ArrowFunctionExpression)$`)

// IsFunction reports whether node is a function declaration, function
// expression or arrow function.
func IsFunction(node ast.Node) bool {
	return node != nil && anyFunctionPattern.MatchString(node.Type())
}

// IsNullLiteral reports whether node is the literal null.
func IsNullLiteral(node ast.Node) bool {
	lit, ok := node.(*ast.Literal)
	return ok && lit.Value == nil && lit.Regex == nil && lit.Bigint == ""
}

// GetStaticStringValue returns the string value of a literal or of a
// template literal without expressions, or false.
func GetStaticStringValue(node ast.Node) (string, bool) {
	switch n := node.(type) {
	case *ast.Literal:
		switch {
		case n.Regex != nil:
			// String(RegExp)
			return "/" + n.Regex.Pattern + "/" + n.Regex.Flags, true
		case n.Bigint != "":
			if v, ok := n.Value.(*big.Int); ok && v != nil {
				return v.String(), true
			}
			return n.Bigint, true
		case n.Value == nil:
			return "null", true
		}
		return jsvalue.ToString(n.Value), true
	case *ast.TemplateLiteral:
		if len(n.Expressions) == 0 && len(n.Quasis) == 1 {
			if q, ok := n.Quasis[0].(*ast.TemplateElement); ok && q.Value.Cooked != nil {
				return *q.Value.Cooked, true
			}
		}
	}
	return "", false
}

// GetStaticPropertyName returns the name of the property of a property,
// member access or class member when it is known without evaluating code,
// or false.
func GetStaticPropertyName(node ast.Node) (string, bool) {
	var prop ast.Node
	computed := false
	switch n := node.(type) {
	case nil:
		return "", false
	case *ast.ChainExpression:
		return GetStaticPropertyName(n.Expression)
	case *ast.Property:
		prop, computed = n.Key, n.Computed
	case *ast.PropertyDefinition:
		prop, computed = n.Key, n.Computed
	case *ast.MethodDefinition:
		prop, computed = n.Key, n.Computed
	case *ast.TSPropertySignature:
		prop, computed = n.Key, n.Computed
	case *ast.TSMethodSignature:
		prop, computed = n.Key, n.Computed
	case *ast.MemberExpression:
		prop, computed = n.Property, n.Computed
	}
	if prop == nil {
		return "", false
	}
	if id, ok := prop.(*ast.Identifier); ok && !computed {
		return id.Name, true
	}
	return GetStaticStringValue(prop)
}

// SkipChainExpression returns the expression of a ChainExpression, or
// node.
func SkipChainExpression(node ast.Node) ast.Node {
	if c, ok := node.(*ast.ChainExpression); ok {
		return c.Expression
	}
	return node
}

// IsSpecificID reports whether node is an identifier with the given name.
func IsSpecificID(node ast.Node, name string) bool {
	id, ok := node.(*ast.Identifier)
	return ok && id.Name == name
}

// IsSpecificMemberAccess reports whether node is a member access of
// objectName.propertyName; an empty name matches any.
func IsSpecificMemberAccess(node ast.Node, objectName, propertyName string) bool {
	member, ok := SkipChainExpression(node).(*ast.MemberExpression)
	if !ok {
		return false
	}
	if objectName != "" && !IsSpecificID(member.Object, objectName) {
		return false
	}
	if propertyName != "" {
		name, ok := GetStaticPropertyName(member)
		if !ok || name != propertyName {
			return false
		}
	}
	return true
}

// IsOpeningBraceToken reports whether a token is "{".
func IsOpeningBraceToken(token *linter.Token) bool {
	return token.Value == "{" && token.Type == "Punctuator"
}

// IsOpeningParenToken reports whether a token is "(".
func IsOpeningParenToken(token *linter.Token) bool {
	return token.Value == "(" && token.Type == "Punctuator"
}

// IsClosingParenToken reports whether a token is ")".
func IsClosingParenToken(token *linter.Token) bool {
	return token.Value == ")" && token.Type == "Punctuator"
}

// EqualTokens reports whether two nodes have the same tokens.
func EqualTokens(left, right ast.Node, sc *linter.SourceCode) bool {
	tokensL := sc.GetTokens(left)
	tokensR := sc.GetTokens(right)
	if len(tokensL) != len(tokensR) {
		return false
	}
	for i := range tokensL {
		if tokensL[i].Type != tokensR[i].Type || tokensL[i].Value != tokensR[i].Value {
			return false
		}
	}
	return true
}

// IsParenthesised reports whether node is directly inside parentheses.
func IsParenthesised(sc *linter.SourceCode, node ast.Node) bool {
	previous, next := sc.GetTokenBefore(node), sc.GetTokenAfter(node)
	return previous != nil && next != nil &&
		previous.Value == "(" && previous.Range[1] <= node.GetRange()[0] &&
		next.Value == ")" && next.Range[0] >= node.GetRange()[1]
}

// AreBracesNecessary reports whether the braces of a block with one
// statement are needed: the statement is a lexical declaration, or an if
// without else that an else after the block would attach to.
func AreBracesNecessary(node *ast.BlockStatement, sc *linter.SourceCode) bool {
	isLexicalDeclaration := func(n ast.Node) bool {
		if v, ok := n.(*ast.VariableDeclaration); ok {
			switch v.Kind {
			case "let", "const", "using", "await using":
				return true
			}
			return false
		}
		return n.Type() == "FunctionDeclaration" || n.Type() == "ClassDeclaration"
	}
	isFollowedByElseKeyword := func(n ast.Node) bool {
		next := sc.GetTokenAfter(n)
		return next != nil && next.Value == "else" && next.Type == "Keyword"
	}
	var hasUnsafeIf func(n ast.Node) bool
	hasUnsafeIf = func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.IfStatement:
			if x.Alternate == nil {
				return true
			}
			return hasUnsafeIf(x.Alternate)
		case *ast.ForStatement:
			return hasUnsafeIf(x.Body)
		case *ast.ForInStatement:
			return hasUnsafeIf(x.Body)
		case *ast.ForOfStatement:
			return hasUnsafeIf(x.Body)
		case *ast.LabeledStatement:
			return hasUnsafeIf(x.Body)
		case *ast.WithStatement:
			return hasUnsafeIf(x.Body)
		case *ast.WhileStatement:
			return hasUnsafeIf(x.Body)
		}
		return false
	}
	statement := node.Body[0]
	return isLexicalDeclaration(statement) || (hasUnsafeIf(statement) && isFollowedByElseKeyword(node))
}

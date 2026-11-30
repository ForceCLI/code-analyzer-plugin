package tsutil

import "github.com/microsoft/typescript-go/pkg/tsapi"

// GetOperatorPrecedence is getOperatorPrecedence: the precedence of a
// TypeScript node of a kind, with the operator token's kind for a binary
// expression. TypeScript 7's parser gives no CommaListExpression, which
// upstream gives Comma.
func GetOperatorPrecedence(nodeKind, operatorKind tsapi.Kind, hasArguments bool) int {
	switch nodeKind {
	case tsapi.KindSpreadElement:
		return PrecedenceSpread
	case tsapi.KindYieldExpression:
		return PrecedenceYield
	case tsapi.KindConditionalExpression:
		return PrecedenceConditional
	case tsapi.KindBinaryExpression:
		switch operatorKind {
		case tsapi.KindAmpersandAmpersandEqualsToken, tsapi.KindAmpersandEqualsToken, tsapi.KindAsteriskAsteriskEqualsToken,
			tsapi.KindAsteriskEqualsToken, tsapi.KindBarBarEqualsToken, tsapi.KindBarEqualsToken, tsapi.KindCaretEqualsToken,
			tsapi.KindEqualsToken, tsapi.KindGreaterThanGreaterThanEqualsToken, tsapi.KindGreaterThanGreaterThanGreaterThanEqualsToken,
			tsapi.KindLessThanLessThanEqualsToken, tsapi.KindMinusEqualsToken, tsapi.KindPercentEqualsToken, tsapi.KindPlusEqualsToken,
			tsapi.KindQuestionQuestionEqualsToken, tsapi.KindSlashEqualsToken:
			return PrecedenceAssignment
		case tsapi.KindCommaToken:
			return PrecedenceComma
		}
		return GetBinaryOperatorKindPrecedence(operatorKind)
	case tsapi.KindTypeAssertionExpression, tsapi.KindNonNullExpression, tsapi.KindPrefixUnaryExpression, tsapi.KindTypeOfExpression,
		tsapi.KindVoidExpression, tsapi.KindDeleteExpression, tsapi.KindAwaitExpression:
		return PrecedenceUnary
	case tsapi.KindPostfixUnaryExpression:
		return PrecedenceUpdate
	case tsapi.KindCallExpression:
		return PrecedenceLeftHandSide
	case tsapi.KindNewExpression:
		if hasArguments {
			return PrecedenceMember
		}
		return PrecedenceLeftHandSide
	case tsapi.KindTaggedTemplateExpression, tsapi.KindPropertyAccessExpression, tsapi.KindElementAccessExpression, tsapi.KindMetaProperty:
		return PrecedenceMember
	case tsapi.KindAsExpression, tsapi.KindSatisfiesExpression:
		return PrecedenceRelational
	case tsapi.KindThisKeyword, tsapi.KindSuperKeyword, tsapi.KindIdentifier, tsapi.KindPrivateIdentifier, tsapi.KindNullKeyword,
		tsapi.KindTrueKeyword, tsapi.KindFalseKeyword, tsapi.KindNumericLiteral, tsapi.KindBigIntLiteral, tsapi.KindStringLiteral,
		tsapi.KindArrayLiteralExpression, tsapi.KindObjectLiteralExpression, tsapi.KindFunctionExpression, tsapi.KindArrowFunction,
		tsapi.KindClassExpression, tsapi.KindRegularExpressionLiteral, tsapi.KindNoSubstitutionTemplateLiteral, tsapi.KindTemplateExpression,
		tsapi.KindParenthesizedExpression, tsapi.KindOmittedExpression, tsapi.KindJsxElement, tsapi.KindJsxSelfClosingElement,
		tsapi.KindJsxFragment:
		return PrecedencePrimary
	}
	return PrecedenceInvalid
}

// GetBinaryOperatorKindPrecedence is getBinaryOperatorPrecedence for the
// kind of an operator token.
func GetBinaryOperatorKindPrecedence(kind tsapi.Kind) int {
	switch kind {
	case tsapi.KindMinusToken, tsapi.KindPlusToken:
		return PrecedenceAdditive
	case tsapi.KindEqualsEqualsEqualsToken, tsapi.KindEqualsEqualsToken, tsapi.KindExclamationEqualsEqualsToken, tsapi.KindExclamationEqualsToken:
		return PrecedenceEquality
	case tsapi.KindQuestionQuestionToken:
		return PrecedenceCoalesce
	case tsapi.KindAsteriskToken, tsapi.KindPercentToken, tsapi.KindSlashToken:
		return PrecedenceMultiplicative
	case tsapi.KindAsteriskAsteriskToken:
		return PrecedenceExponentiation
	case tsapi.KindAmpersandToken:
		return PrecedenceBitwiseAND
	case tsapi.KindAmpersandAmpersandToken:
		return PrecedenceLogicalAND
	case tsapi.KindCaretToken:
		return PrecedenceBitwiseXOR
	case tsapi.KindAsKeyword, tsapi.KindGreaterThanEqualsToken, tsapi.KindGreaterThanToken, tsapi.KindInKeyword,
		tsapi.KindInstanceOfKeyword, tsapi.KindLessThanEqualsToken, tsapi.KindLessThanToken:
		return PrecedenceRelational
	case tsapi.KindGreaterThanGreaterThanGreaterThanToken, tsapi.KindGreaterThanGreaterThanToken, tsapi.KindLessThanLessThanToken:
		return PrecedenceShift
	case tsapi.KindBarToken:
		return PrecedenceBitwiseOR
	case tsapi.KindBarBarToken:
		return PrecedenceLogicalOR
	}
	return PrecedenceInvalid
}

// IsHigherPrecedenceThanAwait is the plugin's isHigherPrecedenceThanAwait:
// whether a TypeScript node binds tighter than an await expression, so
// that `await` can be put before it without parentheses.
func IsHigherPrecedenceThanAwait(node *tsapi.Node) bool {
	operator := tsapi.KindUnknown
	if node.Kind == tsapi.KindBinaryExpression {
		operator = node.AsBinaryExpression().OperatorToken.Kind
	}
	return GetOperatorPrecedence(node.Kind, operator, false) > GetOperatorPrecedence(tsapi.KindAwaitExpression, tsapi.KindUnknown, false)
}

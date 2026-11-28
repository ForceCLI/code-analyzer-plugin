package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// This file holds what the security rules ApexBadCrypto,
// ApexDangerousMethods, ApexInsecureEndpoint, ApexOpenRedirect,
// ApexSharingViolations, ApexSOQLInjection, ApexSuggestUsingNamedCred,
// ApexXSSFromEscapeFalse and ApexXSSFromURLParam share.

// hasJavaLineTerminator reports whether s contains a character that "."
// of a java.util.regex.Pattern does not match without DOTALL: \n, \r,
// U+0085, U+2028 or U+2029.
func hasJavaLineTerminator(s string) bool {
	return strings.ContainsAny(s, "\n\r\u0085  ")
}

// isJavaWhitespace reports whether c is matched by \s of a
// java.util.regex.Pattern without UNICODE_CHARACTER_CLASS.
func isJavaWhitespace(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\x0B', '\f', '\r':
		return true
	}
	return false
}

// hasPrefixFoldASCII reports whether s starts with prefix, comparing ASCII
// letters without regard to case, as a Pattern with CASE_INSENSITIVE (and
// without UNICODE_CASE) compares them. prefix must be lower case ASCII.
func hasPrefixFoldASCII(s, prefix string) bool {
	return len(s) >= len(prefix) && lowerASCII(s[:len(prefix)]) == prefix
}

// lowerASCII converts the ASCII letters of s to lower case and leaves the
// other characters as they are.
func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// isStringLiteral reports ASTLiteralExpression.isString().
func isStringLiteral(n *apex.Node) bool {
	return n != nil && n.Kind == "LiteralExpression" && n.BoolAttr("String")
}

// userClasses returns the nodes RuleTargetSelector.forTypes(ASTUserClass)
// visits: every class of the file, nested ones included.
func userClasses(root *apex.Node) []*apex.Node {
	return root.DescendantsCrossing("UserClass")
}

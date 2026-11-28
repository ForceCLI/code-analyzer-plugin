package rules

import (
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// This file ports the helpers the AppExchange Apex rules of
// sfca-pmd-rules 1.0.0 share: com.salesforce.security.pmd.apex.utils
// .PMDApexUtils, the parts of com.salesforce.security.pmd.utils
// .SecretsInPackageUtils the Apex rules use, and
// com.salesforce.security.pmd.apex.DetectHardcodedCredentialsBase.

// appExchangeClassPrefix is the package of the AppExchange Apex rule
// classes.
const appExchangeClassPrefix = "com.salesforce.security.pmd.apex."

// controllerAnnotations is PMDApexUtils.CONTROLLER_ANNOTATIONS.
var controllerAnnotations = []string{
	"AuraEnabled", "RemoteAction", "HttpPost", "HttpGet", "HttpPatch",
	"HttpDelete", "HttpPut", "InvocableMethod", "NamespaceAccessible",
}

// isATrigger is PMDApexUtils.isATrigger: the file name ends with
// ".trigger" (case-sensitive).
func isATrigger(fileName string) bool {
	return strings.HasSuffix(fileName, ".trigger")
}

// isTestBlock is PMDApexUtils.isTestBlock: the node is not in a file
// named *.trigger, and its method, its class or its outermost class is a
// test, or its class implements HttpCalloutMock.
//
// When the node has no enclosing class (trigger code in a file that is
// not named *.trigger), the Java method throws a NullPointerException
// reading the class's interfaces; the port takes the node as not in a
// test.
func isTestBlock(n *apex.Node, file string) bool {
	if isATrigger(file) {
		return false
	}
	if method := n.FirstAncestor("Method"); method != nil && isTestMethodOrClass(method) {
		return true
	}
	class := n.FirstAncestor("UserClass")
	if class == nil {
		return false
	}
	if isTestMethodOrClass(class) {
		return true
	}
	for _, name := range class.ListAttr("InterfaceNames") {
		if strings.EqualFold(name, "HttpCalloutMock") {
			return true
		}
	}
	var outermost *apex.Node
	for _, a := range n.Ancestors() {
		if a.Kind == "UserClass" {
			outermost = a
		}
	}
	return isTestMethodOrClass(outermost)
}

// isMethodInvokedInsideAController is
// PMDApexUtils.isMethodInvokedInsideAController: the call is in a method
// that is global or has one of the controller annotations.
func isMethodInvokedInsideAController(call *apex.Node) bool {
	method := call.FirstAncestor("Method")
	if method == nil {
		return false
	}
	modifiers := method.Modifiers()
	if modifiers == nil {
		return false
	}
	if modifiers.BoolAttr("Global") {
		return true
	}
	for _, a := range modifiers.ChildrenOf("Annotation") {
		for _, name := range controllerAnnotations {
			if strings.EqualFold(a.Attr("Name"), name) {
				return true
			}
		}
	}
	return false
}

// authFieldMappings is SecretsInPackageUtils.AUTH_FIELD_MAPPINGS_LIST.
var authFieldMappings = []string{
	"KEY", "ACCESS", "PASS", "ENCRYPT", "TOKEN", "HASH", "SECRET",
	"SIGNATURE", "SIGN", "AUTH", "AUTHORIZATION", "AUTHENTICATION",
	"AUTHENTICATE", "BEARER", "CRED", "REFRESH", "CERT", "PRIVATE",
	"PUBLIC", "JWT",
}

// stringsToIgnore is SecretsInPackageUtils.STRINGS_TO_IGNORE.
var stringsToIgnore = []string{
	"OAUTH", "BEARER", "AUTHORIZATION", "BASIC", "AES128", "AES256",
	"AES192", "HMAC", "CODE", "GRANT_TYPE", "CLIENT_SECRET",
	"REFRESH_TOKEN", "API KEY", "/AUTH", "/LOGIN", "/OAUTH", "AUTH-TOKEN",
	"TRUE", "FALSE", "TOKEN", "\"", "'",
}

// potentialSecretVars is DetectHardcodedCredentialsBase
// .LIST_OF_POTENTIAL_SECRET_VARS.
var potentialSecretVars = []string{
	"APIKEY", "API_KEY", "API-KEY", "PASSWORD", "PASSWD", "ENCRYPT",
	"TOKEN", "HASH", "SECRET", "SIGNATURE", "AUTHN", "AUTHZ", "OAUTH",
	"AUTHORIZATION", "AUTHENTICATION", "AUTHENTICATE", "BEARER", "CREDS",
	"CREDENTIAL", "REFRESHTOKEN", "REFRESH_TOKEN", "CERT", "PRIVATE",
	"SYMMETRICKEY", "SYMMETRIC_KEY", "ASYMMETRIC_KEY", "ASYMMETRICKEY",
	"JWT", "SALT", "COOKIE", "SESSIONID", "SESSION_ID", "CREDITCARD",
	"CREDIT_CARD",
}

// hardcodedCredentialsFoundMessage is DetectHardcodedCredentialsBase
// .HARDCODED_CREDENTIALS_FOUND_MESSAGE, a String.format pattern (with two
// spaces before "matched").
func hardcodedCredentialsFoundMessage(varName, token string) string {
	return "Hard coded credentials assigned to variable: " + varName + "  matched the token: " + token
}

// isAPartialMatchInList is SecretsInPackageUtils.isAPartialMatchInList:
// the upper case string contains one of the strings.
func isAPartialMatchInList(s string, list []string) bool {
	upper := strings.ToUpper(s)
	for _, each := range list {
		if strings.Contains(upper, each) {
			return true
		}
	}
	return false
}

// notAnInterestingString is SecretsInPackageUtils.notAnInterestingString:
// the stripped upper case string is at most three UTF-16 units long or one
// of the strings to ignore.
func notAnInterestingString(value string) bool {
	next := strings.ToUpper(javaStrip(value))
	if len(utf16.Encode([]rune(next))) <= 3 {
		return true
	}
	for _, s := range stringsToIgnore {
		if next == s {
			return true
		}
	}
	return false
}

// isAnAuthToken is DetectHardcodedCredentialsBase.isAnAuthToken: the first
// potential secret name the upper case variable name contains, or "".
func isAnAuthToken(varName string) string {
	upper := strings.ToUpper(varName)
	for _, each := range potentialSecretVars {
		if strings.Contains(upper, each) {
			return each
		}
	}
	return ""
}

// javaStrip is String.strip: leading and trailing characters for which
// Character.isWhitespace is true are removed.
func javaStrip(s string) string {
	return strings.TrimFunc(s, javaIsWhitespace)
}

// javaIsWhitespace is Character.isWhitespace: a Unicode space, line or
// paragraph separator other than the non-breaking spaces, or one of the
// controls \t, \n, \u000B, \f, \r and \u001C to \u001F.
func javaIsWhitespace(r rune) bool {
	switch r {
	case ' ', ' ', ' ':
		return false
	case '\t', '\n', '\u000b', '\f', '\r', '\u001c', '\u001d', '\u001e', '\u001f':
		return true
	}
	return unicode.In(r, unicode.Zs, unicode.Zl, unicode.Zp)
}

// hardcodedStringLiterals returns the string literals below the node, not
// crossing find boundaries, whose image is not empty, whose parent is not
// a method call and which are interesting strings: the literals the
// DetectHardcodedCredentialsIn* rules report one violation for each.
func hardcodedStringLiterals(n *apex.Node) []*apex.Node {
	var out []*apex.Node
	for _, l := range n.Descendants("LiteralExpression") {
		if !l.BoolAttr("String") || l.Image() == "" {
			continue
		}
		if l.Parent.Kind == "MethodCallExpression" {
			continue
		}
		if notAnInterestingString(l.Image()) {
			continue
		}
		out = append(out, l)
	}
	return out
}

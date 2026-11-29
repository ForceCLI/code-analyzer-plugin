package pmd

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	pmdxml "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xml"
)

// detectSecretsInCustomObjectsClass is the class of the AppExchange rule
// ProtectSensitiveData.
const detectSecretsInCustomObjectsClass = "com.salesforce.security.pmd.xml.DetectSecretsInCustomObjects"

// The lists of SecretsInPackageUtils (sfca-pmd-rules 1.0.0,
// com.salesforce.security.pmd.utils).
var (
	privacyFieldMappings = []string{
		"SSN", "SOCIALSECURITY", "SOCIAL_SECURITY", "NATIONALID", "NATIONAL_ID", "NATIONAL_IDENTIFIER",
		"NATIONALIDENTIFIER", "DRIVERSLICENSE", "DRIVERS_LICENSE", "DRIVER_LICENSE", "DRIVERLICENSE",
		"PASSPORT", "AADHAAR", "AADHAR",
	}
	authFieldMappings = []string{
		"KEY", "ACCESS", "PASS", "ENCRYPT", "TOKEN", "HASH", "SECRET", "SIGNATURE", "SIGN", "AUTH",
		"AUTHORIZATION", "AUTHENTICATION", "AUTHENTICATE", "BEARER", "CRED", "REFRESH", "CERT",
		"PRIVATE", "PUBLIC", "JWT",
	}
	potentialSecretVarsList = []string{
		"APIKEY", "API_KEY", "API-KEY", "PASSWORD", "PASSWD", "ENCRYPT", "TOKEN", "HASH", "SECRET",
		"SIGNATURE", "AUTHN", "AUTHZ", "OAUTH", "AUTHORIZATION", "AUTHENTICATION", "AUTHENTICATE",
		"BEARER", "CREDS", "CREDENTIAL", "REFRESHTOKEN", "REFRESH_TOKEN", "CERT", "PRIVATE",
		"SYMMETRICKEY", "SYMMETRIC_KEY", "ASYMMETRIC_KEY", "ASYMMETRICKEY", "JWT", "SALT", "COOKIE",
		"SESSIONID", "SESSION_ID", "CREDITCARD", "CREDIT_CARD",
	}
)

// isAPotentialSecret is SecretsInPackageUtils.isAPotentialSecret.
func isAPotentialSecret(name string) bool {
	return isAPartialMatchInList(name, potentialSecretVarsList)
}

// javaUpperCase is String.toUpperCase: full case mapping, so that "ß"
// becomes "SS".
func javaUpperCase(s string) string {
	return cases.Upper(language.Und).String(s)
}

// isAPartialMatchInList is SecretsInPackageUtils.isAPartialMatchInList.
func isAPartialMatchInList(s string, list []string) bool {
	upper := javaUpperCase(s)
	return slices.ContainsFunc(list, func(e string) bool { return strings.Contains(upper, e) })
}

// detectSecretsInCustomObjects is DetectSecretsInCustomObjects.apply: for
// a custom field's file (*.field-meta.xml), the messages of the
// violations it reports on the root node.  A field whose name contains an
// authentication word is reported in a custom object, and in a custom
// metadata type or custom setting with public visibility; a field whose
// name contains a word for personal data is reported unless its type is
// EncryptedText.  The object is read from <objectName>.object-meta.xml in
// the folder above the field's folder.
func detectSecretsInCustomObjects(file string, root *pmdxml.Node) []string {
	fieldFileName, err := filepath.Abs(file)
	if err != nil {
		fieldFileName = file
	}
	if !strings.HasSuffix(fieldFileName, ".field-meta.xml") {
		return nil
	}
	var messages []string
	fieldName := replaceFirst(fieldFileMetaSuffix, filepath.Base(fieldFileName))
	if isAPartialMatchInList(fieldName, authFieldMappings) {
		messages = append(messages, doObjectVisibilityCheck(fieldFileName, fieldName)...)
	}
	if isAPartialMatchInList(fieldName, privacyFieldMappings) {
		if hasChildText(root, "CustomField", "type", func(text string) bool { return text != "EncryptedText" }) {
			messages = append(messages, fieldName+" is a potential privacy field and is not an EncryptedText")
		}
	}
	return messages
}

// The patterns of the String.replaceFirst calls, in which "." matches any
// character.
var (
	fieldFileMetaSuffix  = regexp.MustCompile(`.field-meta.xml`)
	objectFileMetaSuffix = regexp.MustCompile(`.object-meta.xml`)
)

func replaceFirst(re *regexp.Regexp, s string) string {
	if loc := re.FindStringIndex(s); loc != nil {
		return s[:loc[0]] + s[loc[1]:]
	}
	return s
}

func doObjectVisibilityCheck(fieldFileName, fieldName string) []string {
	objectDir := filepath.Dir(filepath.Dir(fieldFileName))
	if objectDir == filepath.Dir(objectDir) {
		// The object's folder would be the file system root, whose name
		// (File.getName) is empty; such an object name ends with neither
		// suffix.
		return nil
	}
	objectFileName := filepath.Join(objectDir, filepath.Base(objectDir)+".object-meta.xml")
	objectName := replaceFirst(objectFileMetaSuffix, filepath.Base(objectFileName))
	if strings.HasSuffix(objectName, "__mdt") || isCustomSettingsObject(objectFileName) {
		if isObjectVisibilityPublic(objectFileName) {
			return []string{fieldName + " is a potential auth token in the object: " + objectName + " with public visibility"}
		}
	} else if strings.HasSuffix(objectName, "__c") {
		return []string{fieldName + " is a potential auth token in a custom object: " + objectName}
	}
	return nil
}

// isCustomSettingsObject evaluates /CustomObject/customSettingsType on the
// object's file.
func isCustomSettingsObject(objectFileName string) bool {
	doc := parseObjectFile(objectFileName)
	return doc != nil && hasChildText(doc, "CustomObject", "customSettingsType", nil)
}

// isObjectVisibilityPublic evaluates
// /CustomObject/visibility[text()="Public"] on the object's file.
func isObjectVisibilityPublic(objectFileName string) bool {
	doc := parseObjectFile(objectFileName)
	return doc != nil && hasChildText(doc, "CustomObject", "visibility", func(text string) bool { return text == "Public" })
}

// parseObjectFile parses a file as the rule's parseDocument does, with a
// DocumentBuilderFactory that is not namespace aware.  A file that cannot
// be read or parsed gives nil: the rule then takes the expression as not
// found.
func parseObjectFile(name string) *pmdxml.Node {
	data, err := os.ReadFile(name)
	if err != nil {
		return nil
	}
	doc, err := pmdxml.ParseWithOptions(decodeUTF8(data), pmdxml.ParseOptions{NamespaceUnaware: true})
	if err != nil {
		return nil
	}
	return doc
}

// hasChildText evaluates the XPath 1.0 expression
// /<rootName>/<childName>[text() <op> value] that the rule evaluates with
// javax.xml.xpath: whether the root element is named rootName and has a
// child element named childName with a text node for which test holds.
// A nil test only asks for the child element.  XPath's text nodes join
// adjacent DOM text and CDATA nodes.
//
// Names are compared with the qualified name of the elements, as XPath
// compares them in a document parsed without namespaces.  The rule
// evaluates /CustomField/type on PMD's own document, which is parsed with
// namespaces, so that upstream never finds the type of a field whose file
// declares the metadata namespace, as every field file of a Salesforce
// project does; the port compares names the same way for both documents
// (see PORT_NOTES.md, "Upstream bugs not reproduced").
func hasChildText(doc *pmdxml.Node, rootName, childName string, test func(text string) bool) bool {
	root := doc.DocumentElement()
	if root == nil || root.Name != rootName {
		return false
	}
	for _, child := range root.Children {
		if child.Type != pmdxml.ElementNode || child.Name != childName {
			continue
		}
		if test == nil {
			return true
		}
		for _, text := range xpathTextNodes(child) {
			if test(text) {
				return true
			}
		}
	}
	return false
}

// xpathTextNodes returns the string values of the text nodes XPath sees
// among the children of an element: each run of adjacent DOM text and
// CDATA nodes is one text node.
func xpathTextNodes(el *pmdxml.Node) []string {
	var texts []string
	inRun := false
	for _, c := range el.Children {
		if !c.IsText() {
			inRun = false
			continue
		}
		if inRun {
			texts[len(texts)-1] += c.Value
		} else {
			texts = append(texts, c.Value)
			inRun = true
		}
	}
	return texts
}

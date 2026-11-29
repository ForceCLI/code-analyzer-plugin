package pmd

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/vf"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// The Java rules of Visualforce: PMD's three rules of
// category/visualforce/security.xml (in package vf) and the six Java rules
// of sfca/rulesets/AppExchange_visualforce.xml (below).
const (
	vfCsrfClass                        = "net.sourceforge.pmd.lang.visualforce.rule.security.VfCsrfRule"
	vfHtmlStyleTagXssClass             = "net.sourceforge.pmd.lang.visualforce.rule.security.VfHtmlStyleTagXssRule"
	vfUnescapeElClass                  = "net.sourceforge.pmd.lang.visualforce.rule.security.VfUnescapeElRule"
	detectCreateElementScriptTagClass  = "com.salesforce.security.pmd.visualforce.DetectCreateElementScriptTag"
	detectHardcodedSecretsInAttrsClass = "com.salesforce.security.pmd.visualforce.DetectHardcodedSecretsInAttributes"
	cssNotInStaticResourcesApexClass   = "com.salesforce.security.pmd.visualforce.CSSNotInStaticResourcesApexStylesheet"
	cssNotInStaticResourcesLinkClass   = "com.salesforce.security.pmd.visualforce.CSSNotInStaticResourcesUsingLinkRel"
	jsNotInStaticResourceScriptClass   = "com.salesforce.security.pmd.visualforce.JsNotInStaticResourceHtmlScript"
	jsNotInStaticResourceIncludeClass  = "com.salesforce.security.pmd.visualforce.JsNotInStaticResourceIncludeScript"
)

var vfJavaRules = map[string]bool{
	vfCsrfClass:                        true,
	vfHtmlStyleTagXssClass:             true,
	vfUnescapeElClass:                  true,
	detectCreateElementScriptTagClass:  true,
	detectHardcodedSecretsInAttrsClass: true,
	cssNotInStaticResourcesApexClass:   true,
	cssNotInStaticResourcesLinkClass:   true,
	jsNotInStaticResourceScriptClass:   true,
	jsNotInStaticResourceIncludeClass:  true,
}

// vfTypeOptions are the language properties apexDirectories and
// objectsDirectories of Visualforce. code-analyzer sets neither, so PMD
// takes them from the environment variables PMD_VISUALFORCE_APEX_DIRECTORIES
// and PMD_VISUALFORCE_OBJECTS_DIRECTORIES (LanguageProcessorRegistry), or
// uses their defaults. classes keeps the parsed Apex classes.
func vfTypeOptions(classes *vf.ClassCache) vf.TypeOptions {
	opts := vf.TypeOptions{Classes: classes, ReadFile: func(path string) (string, error) {
		data, err := os.ReadFile(path)
		return decodeUTF8(data), err
	}}
	list := func(v string) []string {
		items, _ := propertyTypeByName("List[String]").parse(v)
		out := []string{}
		for _, item := range items.([]any) {
			out = append(out, item.(string))
		}
		return out
	}
	if v, ok := os.LookupEnv("PMD_VISUALFORCE_APEX_DIRECTORIES"); ok {
		opts.ApexDirectories = list(v)
	}
	if v, ok := os.LookupEnv("PMD_VISUALFORCE_OBJECTS_DIRECTORIES"); ok {
		opts.ObjectsDirectories = list(v)
	}
	return opts
}

// parseVF parses the text of a Visualforce file and gives its identifiers
// and literals their data types, as PMD's VfParser does. The error is a
// vf.FileError.
func parseVF(text, file string, classes *vf.ClassCache) (*vf.Node, error) {
	root, err := vf.Parse(vf.NormalizeText(text))
	if err == nil {
		err = vf.ResolveTypes(root, file, vfTypeOptions(classes))
	}
	if err != nil {
		return nil, err
	}
	return root, nil
}

// runVFFile runs the rules on one Visualforce file and returns the
// violations and the processing errors. PMD records no suppression
// comments for Visualforce, so NOPMD suppresses nothing. classes keeps
// the Apex classes the type resolution parses (nil for this file only).
func runVFFile(file string, rules []*rule, classes *vf.ClassCache) (violations []pmdViolation, perrs []processingError) {
	defer func() {
		if r := recover(); r != nil {
			violations = nil
			perrs = []processingError{{File: file, Message: fmt.Sprintf("Exception: %v", r)}}
		}
	}()
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, []processingError{{File: file, Message: "IOException: " + err.Error()}}
	}
	root, err := parseVF(decodeUTF8(data), file, classes)
	if err != nil {
		return nil, []processingError{{File: file, Message: err.(vf.FileError).ProcessingError(file)}}
	}
	var doc *xpath.Document[*vf.Node]
	document := func() *xpath.Document[*vf.Node] {
		if doc == nil {
			doc = vf.NewXPathDocument(root, filepath.Base(file))
		}
		return doc
	}
	for _, r := range rules {
		var findings []vf.Finding
		var ruleErr error
		if r.query != nil {
			nodes, err := xpath.Select(r.query, document())
			if err != nil {
				ruleErr = fmt.Errorf("PmdXPathException: rule %s: %v", r.info.Name, err)
			}
			for _, n := range nodes {
				findings = append(findings, vf.Finding{Node: n})
			}
		} else {
			findings = runVFJavaRule(r.info.Def.Class, root)
		}
		var ruleViolations []pmdViolation
		errNode := ""
		for _, f := range findings {
			var message string
			if f.Message != "" {
				message, ruleErr = r.format(f.Message, nil)
			} else {
				message, ruleErr = r.message([]string{vfMessageArg(f.Node)})
			}
			if ruleErr != nil {
				errNode = f.Node.XPathName()
				break
			}
			n := f.Node
			var suppressed bool
			suppressed, ruleErr = r.suppressedByProperties(message, func(q *xpath.Query) (bool, error) {
				return xpath.Matches(q, document(), n)
			})
			if ruleErr != nil {
				break
			}
			if suppressed {
				continue
			}
			ruleViolations = append(ruleViolations, pmdViolation{
				Rule:        r.info.Name,
				Message:     message,
				File:        file,
				BeginLine:   n.BeginLine,
				BeginColumn: n.BeginColumn,
				EndLine:     n.EndLine,
				EndColumn:   n.EndColumn,
			})
		}
		if ruleErr != nil {
			perrs = append(perrs, r.ruleError(file, root.XPathName(), errNode, ruleErr))
			continue
		}
		violations = append(violations, ruleViolations...)
	}
	return violations, perrs
}

func runVFJavaRule(class string, root *vf.Node) []vf.Finding {
	switch class {
	case vfCsrfClass:
		return vf.VfCsrf(root)
	case vfHtmlStyleTagXssClass:
		return vf.VfHtmlStyleTagXss(root)
	case vfUnescapeElClass:
		return vf.VfUnescapeEl(root)
	case detectCreateElementScriptTagClass:
		return detectCreateElementScriptTag(root)
	case detectHardcodedSecretsInAttrsClass:
		return detectHardcodedSecretsInAttributes(root)
	case cssNotInStaticResourcesApexClass:
		return staticResourceRule(root, staticResourceRules[0])
	case cssNotInStaticResourcesLinkClass:
		return staticResourceRule(root, staticResourceRules[1])
	case jsNotInStaticResourceScriptClass:
		return staticResourceRule(root, staticResourceRules[2])
	case jsNotInStaticResourceIncludeClass:
		return staticResourceRule(root, staticResourceRules[3])
	}
	return nil
}

// vfMessageArg is the argument XPathRule gives the rule's message: the
// node's image, or else its Name attribute, or "null".
func vfMessageArg(n *vf.Node) string {
	if n.HasImage && n.Image != "" {
		return n.Image
	}
	for _, g := range n.Getters() {
		if g.Name == "Name" {
			return g.Value
		}
	}
	return "null"
}

// createElementPatterns are DetectCreateElementScriptTag's patterns
// "createElement.*['\"]script" and "createElement.*['\"]link" with
// CASE_INSENSITIVE (ASCII letters only) and DOTALL.
var createElementPatterns = []*regexp.Regexp{
	regexp.MustCompile(`[cC][rR][eE][aA][tT][eE][eE][lL][eE][mM][eE][nN][tT](?s:.*)['"][sS][cC][rR][iI][pP][tT]`),
	regexp.MustCompile(`[cC][rR][eE][aA][tT][eE][eE][lL][eE][mM][eE][nN][tT](?s:.*)['"][lL][iI][nN][kK]`),
}

// detectCreateElementScriptTag is DetectCreateElementScriptTag
// (pmd-rules/src/main/java/com/salesforce/security/pmd/visualforce/): a
// script element whose source text, from <script to its end, has
// createElement followed by a quoted "script" or "link", once per script.
func detectCreateElementScriptTag(root *vf.Node) []vf.Finding {
	var out []vf.Finding
	for _, n := range root.Descendants(vf.HtmlScript) {
		text := n.Text()
		for _, p := range createElementPatterns {
			if p.MatchString(text) {
				out = append(out, vf.Finding{Node: n, Message: "Detected dynamic script or dynamic CSS creation using document.createElement"})
				break
			}
		}
	}
	return out
}

const hardcodedSecretsInVFAttrs = "Potential hardcoded secrets detected in component attributes"

// detectHardcodedSecretsInAttributes is DetectHardcodedSecretsInAttributes:
// each attribute of an element whose name starts with "c:" (any case)
// whose name is a potential secret, and the default attribute of an
// apex:attribute (any case) whose type is absent or "string" in double
// quotes (any case) and whose name attribute's value is a potential
// secret. An apex:attribute without a name, or whose name value does not
// start with text, is not a secret; upstream fails on it with a
// NullPointerException (PORT_NOTES.md).
func detectHardcodedSecretsInAttributes(root *vf.Node) []vf.Finding {
	var out []vf.Finding
	for _, n := range vf.Elements(root) {
		switch {
		case strings.HasPrefix(javaUpperCase(n.Name), "C:"):
			for _, attr := range n.ChildrenOf(vf.Attribute) {
				if isAPotentialSecret(attr.Name) {
					out = append(out, vf.Finding{Node: attr, Message: hardcodedSecretsInVFAttrs})
				}
			}
		case strings.EqualFold(n.Name, "apex:attribute"):
			if typ := namedAttribute(n, "type"); typ != nil {
				if !strings.EqualFold(typ.FirstChild(vf.AttributeValue).Text(), `"string"`) {
					continue
				}
			}
			def := namedAttribute(n, "default")
			if def == nil || def.Text() == "" {
				continue
			}
			name := namedAttribute(n, "name")
			if name == nil {
				continue
			}
			value := name.Children[0]
			if len(value.Children) == 0 || !value.Children[0].HasImage {
				continue
			}
			if isAPotentialSecret(value.Children[0].Image) {
				out = append(out, vf.Finding{Node: def, Message: hardcodedSecretsInVFAttrs})
			}
		}
	}
	return out
}

// namedAttribute returns the first attribute of the element whose name is
// name (case-sensitive), or nil.
func namedAttribute(n *vf.Node, name string) *vf.Node {
	for _, attr := range n.ChildrenOf(vf.Attribute) {
		if attr.Name == name {
			return attr
		}
	}
	return nil
}

// staticResourceRuleDef describes one of the four AppExchange rules that
// require resources to be loaded from static resources: the node kind and
// element name it checks, the attribute that names the resource, and
// whether Google Maps URLs are allowed.
type staticResourceRuleDef struct {
	kind       vf.NodeKind
	element    string
	attribute  string
	stylesheet bool
	googleMaps bool
	message    string
}

var staticResourceRules = []staticResourceRuleDef{
	{kind: vf.Element, element: "apex:stylesheet", attribute: "value", message: "CSS Should be loaded from static resources"},
	{kind: vf.Element, element: "link", attribute: "href", stylesheet: true, message: "CSS Should be loaded from static resources"},
	{kind: vf.HtmlScript, attribute: "src", googleMaps: true, message: "Javascript should always be loaded from static resources"},
	{kind: vf.Element, element: "apex:includescript", attribute: "value", googleMaps: true, message: "Javascript should always be loaded from static resources"},
}

// staticResourceRule is CSSNotInStaticResourcesApexStylesheet,
// CSSNotInStaticResourcesUsingLinkRel, JsNotInStaticResourceHtmlScript and
// JsNotInStaticResourceIncludeScript: for each element of the name (any
// case; a link only with a rel attribute whose text is "stylesheet") the
// value of its first attribute of the attribute name (case-sensitive) is
// reported when it is a text that is not a path on the same host (starting
// with "/" but not "//", or "../") or a Google Maps URL, or when it starts
// with an EL expression whose first expression starts with an identifier
// other than URLFOR or $Resource (any case). An EL expression without
// tokens other than comments is not reported; upstream fails on it with a
// NullPointerException (PORT_NOTES.md).
func staticResourceRule(root *vf.Node, def staticResourceRuleDef) []vf.Finding {
	var out []vf.Finding
	for _, n := range root.Descendants(def.kind) {
		if def.kind == vf.Element && !strings.EqualFold(n.Name, def.element) {
			continue
		}
		if def.stylesheet && !hasStylesheetRel(n) {
			continue
		}
		attr := namedAttribute(n, def.attribute)
		if attr == nil {
			continue
		}
		value := attr.FirstChild(vf.AttributeValue)
		if len(attr.Descendants(vf.Expression)) == 0 {
			if text := value.FirstChild(vf.Text); text != nil && !allowedResourceText(text.Image, def.googleMaps) {
				out = append(out, vf.Finding{Node: text, Message: def.message})
			}
			continue
		}
		first := value.Children[0]
		if first.Kind == vf.Text {
			if !allowedResourceText(first.Image, def.googleMaps) {
				out = append(out, vf.Finding{Node: first, Message: def.message})
			}
			continue
		}
		expression := value.Descendants(vf.Expression)[0]
		if len(expression.Children) == 0 || expression.Children[0].Kind != vf.Identifier {
			continue
		}
		image := expression.Children[0].Image
		if !strings.EqualFold(image, "URLFOR") && !strings.EqualFold(image, "$Resource") {
			out = append(out, vf.Finding{Node: value, Message: def.message})
		}
	}
	return out
}

// hasStylesheetRel reports whether the element has a rel attribute with a
// text "stylesheet" (case-sensitive), as CSSNotInStaticResourcesUsingLinkRel
// counts them.
func hasStylesheetRel(n *vf.Node) bool {
	for _, attr := range n.ChildrenOf(vf.Attribute) {
		if attr.Name != "rel" {
			continue
		}
		for _, t := range attr.Descendants(vf.Text) {
			if t.Image == "stylesheet" {
				return true
			}
		}
	}
	return false
}

func allowedResourceText(value string, googleMaps bool) bool {
	if googleMaps && (strings.HasPrefix(value, "https://maps.googleapis.com/") || strings.HasPrefix(value, "//maps.googleapis.com/")) {
		return true
	}
	return (strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//")) || strings.HasPrefix(value, "../")
}

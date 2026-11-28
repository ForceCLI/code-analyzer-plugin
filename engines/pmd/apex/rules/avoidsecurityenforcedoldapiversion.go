package rules

import (
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
	pmdxml "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xml"
)

// avoidSecurityEnforcedOldApiVersion is
// DetectInsecureUseOfWithSecurityEnforced (AppExchange): a SOQL query, or
// a string literal, outside test code that contains "WITH
// SECURITY_ENFORCED" (any case, any white space between the words), in a
// file whose "<file>-meta.xml" has exactly one /ApexClass/apiVersion
// element with a value below 48.
//
// The Java rule's visit method of a SOQL query does not visit its
// children, so string literals in its bind expressions are not checked;
// the port does the same.
type avoidSecurityEnforcedOldApiVersion struct{}

func init() {
	Register(&Definition{
		Class: appExchangeClassPrefix + "DetectInsecureUseOfWithSecurityEnforced",
		New:   func(Properties) (Rule, error) { return avoidSecurityEnforcedOldApiVersion{}, nil },
	})
}

// withSecurityEnforcedPattern is WITH_SECURITY_ENFORCED_PATTERN,
// "WITH\\s+SECURITY_ENFORCED" with CASE_INSENSITIVE, used with
// Matcher.find.
var withSecurityEnforcedPattern = regexp.MustCompile(asciiFold("WITH") + javaSpace + `+` + asciiFold("SECURITY_ENFORCED"))

const securityEnforcedOldVersion = `SOQL uses "WITH SECURITY_ENFORCED" with API version less than 48.0`

func (avoidSecurityEnforcedOldApiVersion) Apply(root *apex.Node, ctx *Context) {
	// The API version is read once per file; the Java rule reads the
	// metadata file again for each match, with the same result.
	version := -1
	unsupported := func() bool {
		if version < 0 {
			version = 0
			if isUnsupportedAPIVersion(ctx.File) {
				version = 1
			}
		}
		return version == 1
	}
	root.Walk(func(n *apex.Node) bool {
		switch n.Kind {
		case "SoqlExpression":
			if !isTestBlock(n, ctx.File) && withSecurityEnforcedPattern.MatchString(n.Attr("Query")) && unsupported() {
				ctx.AddViolationWithMessage(n, securityEnforcedOldVersion)
			}
			return false
		case "LiteralExpression":
			if !isTestBlock(n, ctx.File) && n.BoolAttr("String") && withSecurityEnforcedPattern.MatchString(n.Image()) && unsupported() {
				ctx.AddViolationWithMessage(n, securityEnforcedOldVersion)
			}
			return false
		}
		return true
	})
}

// isUnsupportedAPIVersion is
// DetectInsecureUseOfWithSecurityEnforced.isUnsupportedAPIVersion: the
// file "<file>-meta.xml", parsed by a DocumentBuilder that is not
// namespace aware, has exactly one element /ApexClass/apiVersion whose
// text, read with Double.valueOf and truncated to an int, is below 48. A
// file that cannot be read or parsed, or a value that is not a number,
// gives false, as the Java method's catch block does.
func isUnsupportedAPIVersion(file string) bool {
	data, err := os.ReadFile(file + "-meta.xml")
	if err != nil || !utf8.Valid(data) {
		// The JDK's parser rejects bytes that are not UTF-8 in a document
		// without an encoding declaration.
		return false
	}
	doc, err := pmdxml.ParseWithOptions(string(data), pmdxml.ParseOptions{NamespaceUnaware: true})
	if err != nil {
		return false
	}
	root := doc.DocumentElement()
	if root == nil || root.Name != "ApexClass" {
		return false
	}
	var versions []*pmdxml.Node
	for _, c := range root.Children {
		if c.Type == pmdxml.ElementNode && c.Name == "apiVersion" {
			versions = append(versions, c)
		}
	}
	if len(versions) != 1 {
		return false
	}
	v, ok := javaDoubleValueOf(textContent(versions[0]))
	if !ok {
		return false
	}
	return javaDoubleToInt(v) < 48
}

// textContent is Node.getTextContent of a DOM element: the text of its
// text and CDATA descendants, in document order.
func textContent(n *pmdxml.Node) string {
	var b strings.Builder
	var walk func(*pmdxml.Node)
	walk = func(p *pmdxml.Node) {
		for _, c := range p.Children {
			switch {
			case c.IsText():
				b.WriteString(c.Value)
			case c.Type == pmdxml.ElementNode:
				walk(c)
			}
		}
	}
	walk(n)
	return b.String()
}

// javaFloatLiteral is the syntax Double.valueOf accepts after trimming.
var javaFloatLiteral = regexp.MustCompile(`^[+-]?(NaN|Infinity|(([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?|0[xX]([0-9a-fA-F]+\.?[0-9a-fA-F]*|\.[0-9a-fA-F]+)[pP][+-]?[0-9]+)[fFdD]?)$`)

// javaDoubleValueOf is Double.valueOf: the string trimmed of characters up
// to U+0020, as a decimal or hexadecimal floating point literal with an
// optional type suffix, or NaN or Infinity with an optional sign.
func javaDoubleValueOf(s string) (float64, bool) {
	s = JavaTrim(s)
	if !javaFloatLiteral.MatchString(s) {
		return 0, false
	}
	body := strings.TrimLeft(s, "+-")
	neg := strings.HasPrefix(s, "-")
	var f float64
	switch body {
	case "NaN":
		return math.NaN(), true
	case "Infinity":
		f = math.Inf(1)
	default:
		body = strings.TrimRight(body, "fFdD")
		if strings.HasPrefix(body, "0x") || strings.HasPrefix(body, "0X") {
			if !strings.ContainsAny(body, "pP") {
				return 0, false
			}
		}
		var err error
		f, err = strconv.ParseFloat(body, 64)
		if err != nil && !strings.Contains(err.Error(), "value out of range") {
			return 0, false
		}
	}
	if neg {
		f = -f
	}
	return f, true
}

// javaDoubleToInt is Double.intValue: NaN is 0, values beyond the int
// range are its limits, others are truncated toward zero.
func javaDoubleToInt(f float64) int {
	switch {
	case math.IsNaN(f):
		return 0
	case f >= math.MaxInt32:
		return math.MaxInt32
	case f <= math.MinInt32:
		return math.MinInt32
	}
	return int(f)
}

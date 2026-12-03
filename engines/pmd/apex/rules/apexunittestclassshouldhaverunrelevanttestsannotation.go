package rules

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/text/encoding/ianaindex"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// apexUnitTestClassShouldHaveRunRelevantTestsAnnotation is
// ApexUnitTestClassShouldHaveRunRelevantTestsAnnotationRule (category
// bestpractices, PMD 7.28.0): a test class whose @IsTest annotation has
// neither critical=true nor a non-empty testFor value, unless the
// apiVersion of the class's -meta.xml file is below 66.0, where these
// annotation parameters do not exist.
type apexUnitTestClassShouldHaveRunRelevantTestsAnnotation struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.bestpractices.ApexUnitTestClassShouldHaveRunRelevantTestsAnnotationRule",
		New: func(Properties) (Rule, error) {
			return apexUnitTestClassShouldHaveRunRelevantTestsAnnotation{}, nil
		},
	})
}

// runRelevantTestsMinAPIVersion is the first API version with the critical
// and testFor parameters of @IsTest.
const runRelevantTestsMinAPIVersion = 66.0

func (apexUnitTestClassShouldHaveRunRelevantTestsAnnotation) Apply(root *apex.Node, ctx *Context) {
	// ASTApexFile.getApiVersion reads the file once per tree.
	var version float64
	versionKnown, versionRead := false, false
	unitTestVisitor{
		visitTestClass: func(class *apex.Node) {
			if !versionRead {
				version, versionKnown = apiVersionFromMetaXML(ctx.File)
				versionRead = true
			}
			if versionKnown && version < runRelevantTestsMinAPIVersion {
				return
			}
			if m := class.Modifiers(); m != nil {
				for _, a := range m.ChildrenOf("Annotation") {
					if a.Attr("Name") != "IsTest" {
						continue
					}
					for _, p := range a.ChildrenOf("AnnotationParameter") {
						name := p.Attr("Name")
						if strings.EqualFold(name, "critical") && p.AnnotationParameterBooleanValue() {
							return
						}
						if strings.EqualFold(name, "testFor") && p.Attr("Value") != "" {
							return
						}
					}
				}
			}
			ctx.AddViolation(class)
		},
	}.walk(root)
}

// apiVersionFromMetaXML is ASTApexFile.readApiVersionFromMetaXml: the text
// of the first element named apiVersion (ignoring namespaces) in the
// regular file named by the source's path followed by "-meta.xml", trimmed
// and read with Double.parseDouble. ok is false when the file does not
// exist, does not parse (a document type declaration is an error, as
// PMD's XML parser disallows it), has no apiVersion element, or the text is
// not a number.
func apiVersionFromMetaXML(file string) (version float64, ok bool) {
	if file == "" {
		return 0, false
	}
	path := file + "-meta.xml"
	if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() {
		return 0, false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	text, found := firstElementText(data, "apiVersion")
	if !found {
		return 0, false
	}
	return javaDouble(strings.TrimFunc(text, func(r rune) bool { return r <= ' ' }))
}

// firstElementText returns the text content (DOM getTextContent: the text
// and CDATA of the element and its descendants) of the first element whose
// qualified name is name, after checking that the whole document is well
// formed.
func firstElementText(data []byte, name string) (string, bool) {
	d := xml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))))
	d.Strict = true
	d.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		enc, err := ianaindex.IANA.Encoding(label)
		if err != nil || enc == nil {
			return nil, fmt.Errorf("unsupported encoding %q", label)
		}
		return enc.NewDecoder().Reader(input), nil
	}
	var text strings.Builder
	// RawToken does not resolve namespace prefixes, as the
	// namespace-unaware DOM parser does not, and does not check that end
	// tags match.
	var open []xml.Name
	rooted := false // the root element has started
	depth := 0      // depth inside the first matching element, 0 outside it
	found, done := false, false
	for {
		tok, err := d.RawToken()
		if err == io.EOF {
			if len(open) > 0 || !rooted {
				return "", false
			}
			break
		}
		if err != nil {
			return "", false
		}
		switch t := tok.(type) {
		case xml.Directive:
			if bytes.HasPrefix(bytes.TrimSpace(t), []byte("DOCTYPE")) {
				return "", false
			}
		case xml.StartElement:
			if len(open) == 0 && rooted {
				return "", false
			}
			rooted = true
			open = append(open, t.Name)
			qname := t.Name.Local
			if t.Name.Space != "" {
				qname = t.Name.Space + ":" + t.Name.Local
			}
			switch {
			case depth > 0:
				depth++
			case !found && qname == name:
				found = true
				depth = 1
			}
		case xml.EndElement:
			if len(open) == 0 || open[len(open)-1] != t.Name {
				return "", false
			}
			open = open[:len(open)-1]
			if depth > 0 {
				depth--
				if depth == 0 {
					done = true
				}
			}
		case xml.CharData:
			if depth > 0 && !done {
				text.Write(t)
			}
		}
	}
	return text.String(), found
}

var (
	javaDecimalDouble = regexp.MustCompile(`^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?[fFdD]?$`)
	javaHexDouble     = regexp.MustCompile(`^[+-]?0[xX]([0-9a-fA-F]+\.?[0-9a-fA-F]*|\.[0-9a-fA-F]+)[pP][+-]?\d+[fFdD]?$`)
)

// javaDouble is Double.parseDouble: decimal and hexadecimal values with an
// optional type suffix, Infinity and NaN with an optional sign. Values too
// large for a double are infinite, as in Java.
func javaDouble(s string) (float64, bool) {
	unsigned := s
	if s != "" && (s[0] == '+' || s[0] == '-') {
		unsigned = s[1:]
	}
	switch unsigned {
	case "Infinity":
		if s[0] == '-' {
			return math.Inf(-1), true
		}
		return math.Inf(1), true
	case "NaN":
		return math.NaN(), true
	}
	if !javaDecimalDouble.MatchString(s) && !javaHexDouble.MatchString(s) {
		return 0, false
	}
	if strings.ContainsAny(s[len(s)-1:], "fFdD") {
		s = s[:len(s)-1]
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil && !math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

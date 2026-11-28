// Package pmd is the port of code-analyzer-pmd-engine 0.46.0.  It holds the
// AST dump of PmdEngine.generateAst; the trees themselves are in the
// language packages (engines/pmd/apex).
package pmd

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/summit"
)

// UnsupportedLanguageError is returned by GenerateAST for a language whose
// tree PMD builds and this port does not.
type UnsupportedLanguageError struct {
	Language string
	Reason   string
}

func (e *UnsupportedLanguageError) Error() string {
	return e.Reason
}

// GenerateAST returns the tree that PmdEngine.generateAst renders for a
// file: PMD 7.26.0's TreeExporter with the XML renderer, called by the
// "ast-dump" command of the PMD wrapper jar.  file is the absolute path of
// the file; it is read as UTF-8, as the engine asks.
//
// For Apex the result is the tree; apex.DumpXML writes the text PMD
// renders.  For the other languages PMD 7.26.0 produces no tree in
// code-analyzer 5.16.0, and the error has the message PMD reports:
//   - javascript: PMD's language id is "ecmascript", so the wrapper's
//     language lookup fails;
//   - html: the renderer rejects the name "#document" of the root node;
//   - xml: the renderer rejects the attribute name "XmlEncoding" of the
//     root node, because names that start with "xml" are reserved.  A file
//     that is not well-formed XML fails earlier, in the XML parser.
//
// Visualforce is not ported: the error is an *UnsupportedLanguageError.
func GenerateAST(language, file string) (*apex.Node, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	text := decodeUTF8(data)
	switch language {
	case "apex":
		root, err := apex.Parse(text, file)
		if err != nil {
			var parseErr *summit.ParseError
			if errors.As(err, &parseErr) {
				return nil, fmt.Errorf("Parse exception: com.google.summit.SummitAST$ParseException: %s", parseErr.Error())
			}
			return nil, err
		}
		return root, nil
	case "visualforce":
		return nil, &UnsupportedLanguageError{
			Language: language,
			Reason:   "This port of Code Analyzer cannot dump the AST of Visualforce files: it has no parser that builds PMD's Visualforce tree.",
		}
	case "html":
		return nil, errors.New("#document is not a valid XML name")
	case "xml":
		// PMD removes a byte order mark when it reads a file.
		if err := checkWellFormedXML(strings.TrimPrefix(text, "\ufeff")); err != nil {
			return nil, fmt.Errorf("Parse exception: %s", err.Error())
		}
		return nil, errors.New("XmlEncoding is not a valid XML name")
	}
	return nil, fmt.Errorf("Language not supported: %s", language)
}

// decodeUTF8 decodes bytes as Java's UTF-8 decoder does when it replaces
// malformed input: each ill-formed sequence (a lead byte and the
// continuation bytes that are valid after it) becomes one U+FFFD.  Go's
// conversion of a string to runes replaces each byte of it.
func decodeUTF8(data []byte) string {
	if utf8.Valid(data) {
		return string(data)
	}
	var b strings.Builder
	b.Grow(len(data))
	for i := 0; i < len(data); {
		r, size := utf8.DecodeRune(data[i:])
		if r != utf8.RuneError || size > 1 {
			b.Write(data[i : i+size])
			i += size
			continue
		}
		b.WriteRune(utf8.RuneError)
		i += maximalSubpart(data[i:])
	}
	return b.String()
}

// maximalSubpart returns the length of the ill-formed sequence at the start
// of data: the lead byte and the continuation bytes allowed after it, up to
// the first byte that cannot continue the sequence.
func maximalSubpart(data []byte) int {
	lead := data[0]
	var need int
	low, high := byte(0x80), byte(0xbf)
	switch {
	case lead >= 0xc2 && lead <= 0xdf:
		need = 1
	case lead == 0xe0:
		need, low = 2, 0xa0
	case lead >= 0xe1 && lead <= 0xef:
		// Java reads an encoded surrogate (ED A0-BF 80-BF) as one
		// malformed sequence of three bytes.
		need = 2
	case lead == 0xf0:
		need, low = 3, 0x90
	case lead == 0xf4:
		need, high = 3, 0x8f
	case lead >= 0xf1 && lead <= 0xf3:
		need = 3
	default:
		return 1
	}
	n := 1
	for ; n <= need && n < len(data); n++ {
		c := data[n]
		if c < low || c > high {
			break
		}
		low, high = 0x80, 0xbf
	}
	return n
}

// checkWellFormedXML reports whether PMD's XML parser, the JDK's parser
// with namespaces on and DTD loading off, would parse the text.  The checks
// are those encoding/xml makes (syntax, characters, entities) and those it
// leaves out: one root element, no text after it, matching end tags, bound
// namespace prefixes, no repeated attribute, the XML declaration first,
// and the entities declared in the internal DTD subset.  The messages are
// the port's, not those of the JDK's parser.  As in PMD, the encoding the
// XML declaration names is not used: the text was already decoded as
// UTF-8.
func checkWellFormedXML(text string) error {
	decoder := xml.NewDecoder(strings.NewReader(text))
	decoder.Strict = true
	decoder.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) { return input, nil }
	decoder.Entity = map[string]string{}
	fail := func(format string, args ...any) error {
		line, _ := decoder.InputPos()
		return fmt.Errorf("XML syntax error on line %d: %s", line, fmt.Sprintf(format, args...))
	}
	type element struct {
		name     xml.Name
		prefixes map[string]bool
	}
	var open []element
	bound := func(prefix string) bool {
		if prefix == "" || prefix == "xml" || prefix == "xmlns" {
			return true
		}
		for i := len(open) - 1; i >= 0; i-- {
			if open[i].prefixes[prefix] {
				return true
			}
		}
		return false
	}
	roots := 0
	for {
		offset := decoder.InputOffset()
		token, err := decoder.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch t := token.(type) {
		case xml.ProcInst:
			if strings.EqualFold(t.Target, "xml") && offset != 0 {
				return fail("the XML declaration is not at the start of the document")
			}
		case xml.Directive:
			for _, m := range internalEntity.FindAllStringSubmatch(string(t), -1) {
				if _, ok := decoder.Entity[m[1]]; !ok {
					decoder.Entity[m[1]] = m[2][1 : len(m[2])-1]
				}
			}
		case xml.StartElement:
			if len(open) == 0 {
				roots++
				if roots > 1 {
					return fail("more than one root element")
				}
			}
			e := element{name: t.Name, prefixes: map[string]bool{}}
			seen := map[xml.Name]bool{}
			for _, a := range t.Attr {
				if seen[a.Name] {
					return fail("attribute %s repeated", qualifiedName(a.Name))
				}
				seen[a.Name] = true
				if a.Name.Space == "xmlns" {
					e.prefixes[a.Name.Local] = true
				}
			}
			open = append(open, e)
			if !bound(t.Name.Space) {
				return fail("prefix %s of element %s is not bound", t.Name.Space, qualifiedName(t.Name))
			}
			for _, a := range t.Attr {
				if !bound(a.Name.Space) {
					return fail("prefix %s of attribute %s is not bound", a.Name.Space, qualifiedName(a.Name))
				}
			}
		case xml.EndElement:
			if len(open) == 0 || open[len(open)-1].name != t.Name {
				return fail("unexpected end element </%s>", qualifiedName(t.Name))
			}
			open = open[:len(open)-1]
		case xml.CharData:
			if len(open) == 0 && strings.TrimSpace(string(t)) != "" {
				return fail("text outside the root element")
			}
		}
	}
	if len(open) > 0 {
		return fail("element <%s> is not closed", qualifiedName(open[len(open)-1].name))
	}
	if roots == 0 {
		return fail("no root element")
	}
	return nil
}

// internalEntity matches a general entity declaration with a literal value
// in a DOCTYPE directive.
var internalEntity = regexp.MustCompile(`<!ENTITY\s+([^\s%]\S*)\s+("[^"]*"|'[^']*')\s*>`)

func qualifiedName(name xml.Name) string {
	if name.Space == "" {
		return name.Local
	}
	return name.Space + ":" + name.Local
}

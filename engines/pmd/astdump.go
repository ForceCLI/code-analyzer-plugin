// Package pmd is the port of the pmd engine of code-analyzer-pmd-engine
// 0.46.0: its configuration, the rules of PMD 7.26.0 and of the AppExchange
// rulesets it describes, the runs of the rules that are ported to Go, and
// the AST dump of PmdEngine.generateAst.  The trees are built in the
// language packages (engines/pmd/apex, engines/pmd/xml) and XPath rules
// are evaluated by engines/pmd/xpath.
package pmd

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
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
// the file; it is read as UTF-8, as the engine asks.  apex.DumpXML writes
// the text PMD renders for the tree.
//
// The port dumps only PMD's Apex tree.  For the other languages the error
// is an *UnsupportedLanguageError.  Upstream 5.16.0 fails for html, xml and
// javascript for reasons that are bugs (see PORT_NOTES.md); the port does
// not reproduce those errors.
func GenerateAST(language, file string) (*apex.Node, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	switch language {
	case "apex":
		root, err := apex.Parse(decodeUTF8(data), file)
		if err != nil {
			return nil, errors.New(apexParseErrorMessage(err))
		}
		return root, nil
	case "visualforce":
		return nil, unsupported(language, "Visualforce", "it has no parser that builds PMD's Visualforce tree")
	case "html":
		return nil, unsupported(language, "HTML", "it does not render PMD's HTML tree yet")
	case "xml":
		return nil, unsupported(language, "XML", "it does not render PMD's XML tree yet")
	case "javascript":
		return nil, unsupported(language, "JavaScript", "it does not render PMD's JavaScript tree yet")
	}
	return nil, fmt.Errorf("Language not supported: %s", language)
}

func unsupported(language, name, reason string) *UnsupportedLanguageError {
	return &UnsupportedLanguageError{
		Language: language,
		Reason:   "This port of Code Analyzer cannot dump the AST of " + name + " files: " + reason + ".",
	}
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

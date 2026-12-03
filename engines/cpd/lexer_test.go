package cpd

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The files of testdata/lexers are the tests of PMD 7.26.0's CPD lexers
// (pmd-apex, pmd-html, pmd-javascript, pmd-visualforce and pmd-xml,
// src/test/resources/.../cpd/testdata): each source file and the token
// table that CpdTextComparisonTest prints for it.

// tokenTable is CpdTextComparisonTest's format of a token stream.
func tokenTable(tokens *tokenSet) string {
	images := make(map[int32]string, len(tokens.images))
	for image, id := range tokens.images {
		images[id] = image
	}
	var b strings.Builder
	line := func(image string, bcol, ecol any) {
		start := b.Len()
		b.WriteString("    " + image)
		for b.Len() < start+40 {
			b.WriteByte(' ')
		}
		start = b.Len()
		b.WriteString("    " + toString(bcol))
		for b.Len() < start+14 {
			b.WriteByte(' ')
		}
		b.WriteString(toString(ecol) + "\n")
	}
	line("[Image] or [Truncated image[", "Bcol", "Ecol")
	curLine := int32(-1)
	for _, t := range tokens.entries {
		if t.isEOF() {
			b.WriteString("EOF\n")
			continue
		}
		if t.beginLine != curLine {
			curLine = t.beginLine
			b.WriteString("L" + strconv.Itoa(int(curLine)) + "\n")
		}
		line(escapeImage(images[t.identifier]), t.beginColumn, t.endColumn)
	}
	return b.String()
}

func toString(v any) string {
	switch v := v.(type) {
	case int32:
		return strconv.Itoa(int(v))
	case string:
		return v
	}
	return ""
}

var (
	otherNewlines = regexp.MustCompile("\r\n|[\n\v\f\r\u0085  ]")
	brackets      = regexp.MustCompile(`[\[\]]`)
)

// escapeImage is CpdTextComparisonTest.escapeImage.
func escapeImage(s string) string {
	escaped := strings.ReplaceAll(s, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, "\r\n", `\r\n`)
	escaped = strings.ReplaceAll(escaped, "\t", `\t`)
	escaped = otherNewlines.ReplaceAllString(escaped, `\n`)
	escaped = brackets.ReplaceAllString(escaped, `\$0`)
	units := []rune(escaped)
	truncated := escaped
	if len(units) > 34 {
		truncated = string(units[:34])
	}
	if strings.HasSuffix(truncated, `\`) && !strings.HasSuffix(truncated, `\\`) {
		truncated = truncated[:len(truncated)-1]
	}
	if len(truncated) < len(escaped) {
		return "[" + truncated + "["
	}
	return "[" + truncated + "]"
}

// tokenizeText tokenizes a text as CpdLexer.tokenize does for one file.
func tokenizeText(t *testing.T, l lexer, name, text string) (*tokenSet, error) {
	t.Helper()
	f := &tokenFactory{}
	if err := l.tokenize(newDocument(name, text), f); err != nil {
		return nil, err
	}
	tokens := newTokenSet()
	tokens.addFile(0, f)
	return tokens, nil
}

// lexerTestsNotRun are PMD's lexer tests whose sources skyfire does not
// parse.  The first two are TypeScript, which PMD's ECMAScript 5 lexer
// reads as tokens and skyfire's JavaScript parser rejects; the third
// holds the files of a TypeScript compiler test one after the other
// (JSON, then TypeScript).
var lexerTestsNotRun = map[string]bool{
	"ecmascript/templateStrings.js":  true,
	"ecmascript/SampleTypeScript.ts": true,
	"typescript/APISample_Watch.ts":  true,
}

// lexerTestsWithQuirks are PMD's lexer tests whose expected tokens show an
// upstream bug that the port does not reproduce; they run with quirks.
// MetaTag.html: PMD's region of the void element <meta> reaches into the
// nodes that follow it (upstream bug 31 of the pmd engine's PORT_NOTES.md).
// UnescapedTagInScript.html: PMD reads the content of a script as markup
// (upstream bug 30).
var lexerTestsWithQuirks = map[string]bool{
	"html/MetaTag.html":              true,
	"html/UnescapedTagInScript.html": true,
}

func TestLexers_produce_the_token_tables_of_PMDs_lexer_tests(t *testing.T) {
	lexersByFolder := map[string]lexer{
		"apex":        apexLexer{},
		"html":        htmlLexer{},
		"ecmascript":  ecmascriptLexer{},
		"typescript":  typescriptLexer{},
		"visualforce": visualforceLexer{},
		"xml":         xmlLexer{},
	}
	for folder, l := range lexersByFolder {
		sources, _ := filepath.Glob(filepath.Join("testdata", "lexers", folder, "*"))
		for _, source := range sources {
			if strings.HasSuffix(source, ".txt") {
				continue
			}
			name := folder + "/" + filepath.Base(source)
			t.Run(name, func(t *testing.T) {
				if lexerTestsNotRun[name] {
					t.Skip("skyfire does not parse this source")
				}
				if lexerTestsWithQuirks[name] {
					quirks = true
					defer func() { quirks = false }()
				}
				text, err := os.ReadFile(source)
				if err != nil {
					t.Fatal(err)
				}
				want, err := os.ReadFile(strings.TrimSuffix(source, filepath.Ext(source)) + ".txt")
				if err != nil {
					t.Fatal(err)
				}
				tokens, err := tokenizeText(t, l, source, string(text))
				if err != nil {
					t.Fatal(err)
				}
				got := tokenTable(tokens)
				if out := os.Getenv("CPD_LEXER_TEST_OUT"); out != "" {
					// Keeps the tables for comparing them with diff.
					_ = os.WriteFile(filepath.Join(out, folder+"_"+filepath.Base(source)+".txt"), []byte(got), 0o644)
				}
				if got != normalizeText(string(want)) {
					t.Errorf("the token table differs from %s; set CPD_LEXER_TEST_OUT to a folder to keep it", source)
				}
			})
		}
	}
}

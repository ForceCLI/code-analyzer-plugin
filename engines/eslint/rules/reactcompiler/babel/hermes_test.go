package babel

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
)

func TestHermes_gives_the_recorded_ast_for_the_corpus(t *testing.T) {
	checkHermesCorpus(t, loadCorpusSources(t), loadCorpusASTs(t), "BABEL_AST_ORACLE")
}

// TestHermes_gives_the_recorded_ast_for_an_extra_corpus checks a corpus
// recorded outside the repository with generate/record-babel-ast.js, in
// the folder that BABEL_HERMES_EXTRA_CORPUS names; BABEL_HERMES_EXTRA_ORACLE
// names its --full folder.
func TestHermes_gives_the_recorded_ast_for_an_extra_corpus(t *testing.T) {
	dir := os.Getenv("BABEL_HERMES_EXTRA_CORPUS")
	if dir == "" {
		t.Skip("BABEL_HERMES_EXTRA_CORPUS is not set")
	}
	var sources []corpusSource
	loadJSONFile(t, filepath.Join(dir, "sources.json"), &sources)
	var list []corpusAST
	loadJSONFile(t, filepath.Join(dir, "ast.json"), &list)
	asts := map[string]corpusAST{}
	for _, a := range list {
		asts[a.Name] = a
	}
	checkHermesCorpus(t, sources, asts, "BABEL_HERMES_EXTRA_ORACLE")
}

// hermesDifferences lists the corpus files on which parseHermes does not
// follow hermes-parser because of a bug in hermes-parser, with the cause.
// parseHermes must accept these files; the recorded AST is not compared.
var hermesDifferences = map[string]string{
	"hermes-cases/difference-bigint-two-separators.js": "getBigIntLiteralValue removes only the first numeric separator " +
		"(replace(/_/, '')), so BigInt() throws for a literal with two and hermes-parser rejects the file",
	"hermes-cases/difference-static-computed-prototype.js": "hermes-parser rejects a static method whose computed key is the " +
		"string literal \"prototype\" (\"prototype method must not be static\"); the language forbids only the literal name",
	"hermes-cases/difference-computed-constructor-field.js": "hermes-parser rejects a field whose computed key is the string " +
		"literal \"constructor\" (\"invalid class property name\"); the language forbids only the literal name",
	"hermes-cases/difference-async-arrow-comment.js": "hermes-parser leaves out of File.comments a comment between async " +
		"and the unparenthesized parameter of an arrow function",
}

func checkHermesCorpus(t *testing.T, sources []corpusSource, asts map[string]corpusAST, oracleEnv string) {
	t.Helper()
	matched, skipped, rejected := 0, 0, 0
	for _, src := range sources {
		rec, ok := asts[src.Name]
		if !ok || rec.Parser != "hermes" {
			continue
		}
		if _, err := estree.Parse(eslintText(src.Source), estree.Options{JSX: true, Flavor: estree.FlavorBabel, SourceType: "module"}); err != nil {
			skipped++
			if testing.Verbose() && !strings.HasPrefix(src.Name, "fixtures/") {
				t.Logf("%s: skipped: %v", src.Name, err)
			}
			continue
		}
		file, err := safeParseHermes(src.Source, src.Filename)
		if reason, ok := hermesDifferences[src.Name]; ok {
			if err != nil {
				t.Errorf("%s: parseHermes rejects the file (%v), which differs from hermes-parser because %s", src.Name, err, reason)
			}
			continue
		}
		if rec.Error != nil {
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Errorf("%s: hermes-parser rejects the file (%s), parseHermes accepts it", src.Name, *rec.Error)
				continue
			}
			rejected++
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", src.Name, err)
			continue
		}
		sum, text := canonicalSHA256(file)
		if sum != *rec.SHA256 {
			t.Errorf("%s: the AST differs: %s", src.Name, oracleDiff(oracleEnv, src.Name, text))
			continue
		}
		matched++
	}
	t.Logf("%d matched, %d rejected as recorded, %d skipped (code analyzer's parser rejects them)", matched, rejected, skipped)
}

func safeParseHermes(source, filename string) (file *Node, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	return parseHermes(source, filename)
}

// eslintText is the text that the linter gives skyfire: a #! line is a
// line comment.
func eslintText(source string) string {
	if len(source) >= 2 && source[:2] == "#!" {
		return "//" + source[2:]
	}
	return source
}

func TestHermes_accepts_a_bigint_with_two_numeric_separators(t *testing.T) {
	file, err := parseHermes("const n = 1_000_000n;", "a.js")
	if err != nil {
		t.Fatal(err)
	}
	lit := file.Child("program").Children("body")[0].Children("declarations")[0].Child("init")
	if got := JSON(lit, true); got != `{"end":20,"extra":{"raw":"1_000_000n","rawValue":"1000000"},"loc":{"end":{"column":20,"line":1},"start":{"column":10,"line":1}},"start":10,"type":"BigIntLiteral","value":"1000000"}` {
		t.Errorf("got %s", got)
	}
}

func TestHermes_keeps_a_comment_between_async_and_an_arrow_parameter(t *testing.T) {
	file, err := parseHermes("const f = async /* a */ x => x;", "a.js")
	if err != nil {
		t.Fatal(err)
	}
	comments := file.Children("comments")
	if len(comments) != 1 || comments[0].Str("value") != " a " {
		t.Errorf("got %s", JSON(comments, true))
	}
}

func TestHermes_accepts_computed_prototype_and_constructor_keys(t *testing.T) {
	for _, src := range []string{`class A { static ["prototype"]() {} }`, `class A { ["constructor"]; }`} {
		if _, err := parseHermes(src, "a.js"); err != nil {
			t.Errorf("%s: %v", src, err)
		}
	}
}

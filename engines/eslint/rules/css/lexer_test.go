package css

import (
	"testing"

	"github.com/octoberswimmer/skyfire/csstree"
)

func TestLexer_parses_every_syntax_definition_of_its_data(t *testing.T) {
	l := defaultLexer()
	check := func(what string, d *descriptor) {
		if d == nil || d.generic != nil {
			return
		}
		syntax, err := parseSyntax(d.source)
		if err != nil {
			t.Errorf("%s %q: %v", what, d.source, err)
			return
		}
		// The generated text of a parsed syntax parses to the same text.
		text := generateSyntax(syntax)
		again, err := parseSyntax(text)
		if err != nil || generateSyntax(again) != text {
			t.Errorf("%s: %q does not parse back", what, text)
		}
	}
	for name, d := range l.types {
		check("type "+name, d)
	}
	for name, d := range l.properties {
		check("property "+name, d)
	}
	for name, a := range l.atrules {
		check("prelude of @"+name, a.prelude)
		for dname, d := range a.descriptors {
			check("descriptor "+dname+" of @"+name, d)
		}
	}
}

func TestLexer_matches_property_values_given_as_text(t *testing.T) {
	l := defaultLexer()
	for _, c := range []struct {
		property, value string
		valid           bool
	}{
		{"color", "red", true},
		{"color", "inherit", true},
		{"color", "1px", false},
		{"width", "calc(1px + 2em)", true},
		{"width", "0", true},
		{"margin", "1px 2px 3px 4px 5px", false},
		{"grid-template-columns", "repeat(2, 1fr) minmax(10px, auto)", true},
		{"font", "italic bold 12px/30px Georgia, serif", true},
		{"-webkit-transition", "opacity 1s", true},
	} {
		err := l.matchProperty(c.property, matchValue{text: c.value})
		if (err == nil) != c.valid {
			t.Errorf("%s: %s: got %+v", c.property, c.value, err)
		}
	}
	if err := l.matchAtruleDescriptor("font-face", "unicode-range", &csstree.Raw{Value: "U+0025-00FF, u+4??"}); err != nil {
		t.Errorf("unicode-range: %+v", err)
	}
	if err := l.matchProperty("colr", matchValue{text: "red"}); err == nil || err.IsSyntaxMatch || err.Message != "Unknown property `colr`" {
		t.Errorf("unknown property: %+v", err)
	}
	if err := l.matchProperty("color", matchValue{text: "var(--x)"}); err == nil || err.Message != "Matching for a tree with var() is not supported" {
		t.Errorf("var(): %+v", err)
	}
}

func TestLexer_reports_the_mismatched_part_of_a_value_given_as_text(t *testing.T) {
	err := defaultLexer().matchProperty("width", matchValue{text: "1px\n  foo"})
	if err == nil || !err.IsSyntaxMatch {
		t.Fatalf("got %+v", err)
	}
	if err.CSS != "1px\n  foo" || err.MismatchOffset != 6 || err.MismatchLength != 3 ||
		err.Start != (csstree.Position{Offset: 6, Line: 2, Column: 3}) || err.End != (csstree.Position{Offset: 9, Line: 2, Column: 6}) || err.Syntax != "auto | <length-percentage [0,∞]> | min-content | max-content | fit-content | fit-content( <length-percentage [0,∞]> ) | <calc-size()> | <anchor-size()> | stretch | <-non-standard-size>" {
		t.Errorf("got %+v", err)
	}
}

// The escape \1F600 takes the space after it, so "1e3" continues the
// identifier.
func TestTokenize_gives_the_token_types_of_CSSTree(t *testing.T) {
	var kinds []int
	src := toU16(`a url(x) url("y") 1px 2% #f -- --x @m "s" 'b` + "\n" + `/* c */ <!-- --> \1F600 1e3`)
	tokenize(src, func(kind, start, end int) {
		if kind != tWhiteSpace {
			kinds = append(kinds, kind)
		}
	})
	want := []int{tIdent, tURL, tFunction, tString, tRightParenthesis, tDimension, tPercentage, tHash, tIdent, tIdent, tAtKeyword, tString, tBadString, tComment, tCDO, tCDC, tIdent}
	if len(kinds) != len(want) {
		t.Fatalf("got %v, want %v", kinds, want)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("got %v, want %v", kinds, want)
		}
	}
}

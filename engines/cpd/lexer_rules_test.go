package cpd

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// images returns the images of the tokens of a text, without the EOF.
func images(t *testing.T, l lexer, text string) []string {
	t.Helper()
	f := &tokenFactory{}
	if err := l.tokenize(newDocument("test", text), f); err != nil {
		t.Fatalf("tokenize %q: %v", text, err)
	}
	var result []string
	for _, tk := range f.tokens {
		result = append(result, f.images[tk.image])
	}
	return result
}

// spans returns "image@beginLine:beginColumn-endLine:endColumn" for each
// token of a text.
func spans(t *testing.T, l lexer, text string) []string {
	t.Helper()
	f := &tokenFactory{}
	if err := l.tokenize(newDocument("test", text), f); err != nil {
		t.Fatalf("tokenize %q: %v", text, err)
	}
	var result []string
	for _, tk := range f.tokens {
		result = append(result, fmt.Sprintf("%s@%d:%d-%d:%d", f.images[tk.image], tk.beginLine, tk.beginColumn, tk.endLine, tk.endColumn))
	}
	return result
}

func lexErrorOf(t *testing.T, l lexer, text string) string {
	t.Helper()
	err := l.tokenize(newDocument("test", text), &tokenFactory{})
	if err == nil {
		t.Fatalf("tokenize %q: no error", text)
	}
	return processingErrorMessage("F", err)
}

func expectImages(t *testing.T, l lexer, text string, want ...string) {
	t.Helper()
	if got := images(t, l, text); !slices.Equal(got, want) {
		t.Errorf("tokens of %q:\n got %q\nwant %q", text, got, want)
	}
}

func TestApexLexer_lower_cases_images_and_leaves_out_comments(t *testing.T) {
	expectImages(t, apexLexer{}, "Public CLASS Foo { /* c */ String S = 'AbC'; // x\n}",
		"public", "class", "foo", "{", "string", "s", "=", "'abc'", ";", "}")
}

func TestApexLexer_reads_the_tokens_of_apex_parser(t *testing.T) {
	expectImages(t, apexLexer{}, "System.runAs(u) { x = [FIND 'a' RETURNING Account]; d = 2020-01-01; }",
		"system.runas", "(", "u", ")", "{", "x", "=", "[find 'a'", "returning", "account", "]", ";",
		"d", "=", "2020-01-01", ";", "}")
}

func TestApexLexer_fails_on_the_percent_sign_as_apex_parser_does(t *testing.T) {
	want := "LexException: Lexical error in file 'F' at line 2, column 17: token recognition error at: '%'"
	if got := lexErrorOf(t, apexLexer{}, "class A {\n  Integer x = 5 % 2;\n}"); got != want {
		t.Errorf("error = %s", got)
	}
	if got := lexErrorOf(t, apexLexer{}, "class A {\n  Integer x = 5;x %= 2;\n}"); !strings.Contains(got, "line 2, column 19: token recognition error at: '%'") {
		t.Errorf("error = %s", got)
	}
}

func TestApexLexer_fails_on_the_escape_s_as_apex_parser_does(t *testing.T) {
	want := `LexException: Lexical error in file 'F' at line 1, column 12: token recognition error at: ''a\s'`
	if got := lexErrorOf(t, apexLexer{}, `String s = 'a\sb';`); got != want {
		t.Errorf("error = %s", got)
	}
}

func TestApexLexer_fails_on_the_nul_character_as_apex_parser_does(t *testing.T) {
	want := "LexException: Lexical error in file 'F' at line 1, column 3: token recognition error at: '\x00'"
	if got := lexErrorOf(t, apexLexer{}, "a \x00 b"); got != want {
		t.Errorf("error = %q", got)
	}
}

func TestApexLexer_fails_on_an_unterminated_string_with_the_text_read(t *testing.T) {
	want := `LexException: Lexical error in file 'F' at line 1, column 5: token recognition error at: ''ab\n'`
	if got := lexErrorOf(t, apexLexer{}, "x = 'ab\n"); got != want {
		t.Errorf("error = %s", got)
	}
}

func TestApexLexer_reads_a_multiline_string_as_apex_parser_reads_it(t *testing.T) {
	// apex-parser 5.3.0's MultilineStringLiteral: ''' and a line break, up
	// to the first ''' (checked with PMD 7.29.0's ApexCpdLexer).
	expectImages(t, apexLexer{}, "s = '''\none 'two' three\n''';",
		"s", "=", "'''\none 'two' three\n'''", ";")
	expectImages(t, apexLexer{}, "s = '''\r\nX \\N \\u00E9\r\n''';",
		"s", "=", "'''\nx \\n \\u00e9\n'''", ";")
	// Without a line break after ''' it is an empty string literal followed
	// by a string literal that starts with the third quote.
	expectImages(t, apexLexer{}, "s = '''x''';", "s", "=", "''", "'x'", "''", ";")
	// An escape that the rule does not accept makes it an empty string
	// literal followed by a string literal that fails at the escape.
	want := `LexException: Lexical error in file 'F' at line 1, column 7: token recognition error at: ''\na\q'`
	if got := lexErrorOf(t, apexLexer{}, "s = '''\na\\qb\n''';"); got != want {
		t.Errorf("error = %s", got)
	}
}

func TestApexLexer_leaves_out_the_tokens_between_CPD_OFF_and_CPD_ON(t *testing.T) {
	expectImages(t, apexLexer{}, "a; // CPD-OFF\nb; /* CPD-ON */ c;", "a", ";", "c", ";")
}

func TestApexLexer_reads_an_empty_block_comment_before_another_comment_as_a_comment(t *testing.T) {
	// apex-parser's DOC_COMMENT reads "/**/" followed by code and another
	// comment as one comment up to that comment's end (upstream bug).
	expectImages(t, apexLexer{}, "a /**/ b /* c */ d", "a", "b", "d")
}

func TestApexLexer_locates_tokens_after_characters_outside_the_BMP_in_UTF16_units(t *testing.T) {
	text := "s = '😀'; x;"
	want := []string{"s@1:1-1:2", "=@1:3-1:4", "'😀'@1:5-1:9", ";@1:9-1:10", "x@1:11-1:12", ";@1:12-1:13"}
	if got := spans(t, apexLexer{}, text); !slices.Equal(got, want) {
		t.Errorf("spans = %q", got)
	}
	// PMD takes ANTLR's code point offsets for UTF-16 offsets (upstream
	// bug); quirks reproduces it.
	quirks = true
	defer func() { quirks = false }()
	want = []string{"s@1:1-1:2", "=@1:3-1:4", "'😀'@1:5-1:8", ";@1:8-1:9", "x@1:10-1:11", ";@1:11-1:12"}
	if got := spans(t, apexLexer{}, text); !slices.Equal(got, want) {
		t.Errorf("spans with quirks = %q", got)
	}
}

func TestEcmascriptLexer_reads_a_template_literal_as_one_token(t *testing.T) {
	expectImages(t, ecmascriptLexer{}, "a = `x ${b + `y ${c}`} z`;", "a", "=", "`x ${b + `y ${c}`} z`", ";")
}

func TestEcmascriptLexer_splits_punctuators_and_numbers_as_ecmascript_5(t *testing.T) {
	expectImages(t, ecmascriptLexer{}, "f = (a) => a?.b ?? c ** g(...d);",
		"f", "=", "(", "a", ")", "=", ">", "a", "?", ".", "b", "?", "?", "c", "*", "*", "g", "(", ".", ".", ".", "d", ")", ";")
	expectImages(t, ecmascriptLexer{}, "x = 10n + 1_000 + 0b11 + 0x1F + 08 + .5e3;",
		"x", "=", "10", "n", "+", "1", "_000", "+", "0", "b11", "+", "0x1F", "+", "08", "+", ".5e3", ";")
}

func TestEcmascriptLexer_reads_line_terminators_after_return_as_tokens(t *testing.T) {
	want := []string{"function@1:1-1:9", "f@1:10-1:11", "(@1:11-1:12", ")@1:12-1:13", "{@1:14-1:15",
		"return@2:1-2:7", "\n@2:7-2:8", "\n@3:1-3:2", "x@4:3-4:4", "}@4:5-4:6"}
	if got := spans(t, ecmascriptLexer{}, "function f() {\nreturn\n\n  x }"); !slices.Equal(got, want) {
		t.Errorf("spans = %q", got)
	}
	// A comment takes the line terminators that follow it, and a block
	// comment ends the state.
	expectImages(t, ecmascriptLexer{}, "function f() { return // c\n\nx }", "function", "f", "(", ")", "{", "return", "x", "}")
	expectImages(t, ecmascriptLexer{}, "function f() { return /* c */\n\nx }", "function", "f", "(", ")", "{", "return", "x", "}")
}

func TestEcmascriptLexer_joins_a_line_terminator_with_the_increment_that_follows_it(t *testing.T) {
	want := []string{"a@1:1-1:2", "\n++@1:2-2:3", "b@2:3-2:4"}
	if got := spans(t, ecmascriptLexer{}, "a\n++b"); !slices.Equal(got, want) {
		t.Errorf("spans = %q", got)
	}
	expectImages(t, ecmascriptLexer{}, "a\n  ++b", "a", "++", "b")
}

func TestEcmascriptLexer_removes_line_continuations_from_string_literals(t *testing.T) {
	expectImages(t, ecmascriptLexer{}, "s = 'a \\\nb';", "s", "=", "'a b'", ";")
}

func TestEcmascriptLexer_reads_private_names_and_hashbang_lines(t *testing.T) {
	// PMD's lexer fails on '#' (upstream bug); the port reads the file.
	expectImages(t, ecmascriptLexer{}, "#!/usr/bin/env node\nclass A { #p = 1; m() { return this.#p; } }",
		"class", "A", "{", "#p", "=", "1", ";", "m", "(", ")", "{", "return", "this", ".", "#p", ";", "}", "}")
	quirks = true
	defer func() { quirks = false }()
	want := `LexException: Lexical error in file 'F' at line 1, column 11: "#" (35), after : "" (in lexical state DEFAULT)`
	if got := lexErrorOf(t, ecmascriptLexer{}, "class A { #p = 1; }"); got != want {
		t.Errorf("error = %s", got)
	}
}

func TestEcmascriptLexer_reads_decorators(t *testing.T) {
	expectImages(t, ecmascriptLexer{}, "class A { @api name; }", "class", "A", "{", "@", "api", "name", ";", "}")
}

func TestEcmascriptLexer_reports_a_file_skyfire_cannot_parse(t *testing.T) {
	want := "LexException: Lexical error in file 'F' at line 1, column 11: Expected \";\" but found \"b\""
	if got := lexErrorOf(t, ecmascriptLexer{}, "let a = 1 b"); got != want {
		t.Errorf("error = %s", got)
	}
}

func TestTypescriptLexer_reads_template_literals_character_by_character(t *testing.T) {
	expectImages(t, typescriptLexer{}, "s = `a\\n${b}c`;", "s", "=", "`", "a", "\\n", "${", "b", "}", "c", "`", ";")
}

func TestTypescriptLexer_splits_punctuators_and_numbers_as_its_grammar(t *testing.T) {
	expectImages(t, typescriptLexer{}, "x = a?.b ?? 1_000n + 0b11 + 0o17 + f(...y);",
		"x", "=", "a", "?", ".", "b", "?", "?", "1", "_000n", "+", "0b11", "+", "0o17", "+", "f", "(", "...", "y", ")", ";")
	expectImages(t, typescriptLexer{}, "let m: Map<string, Array<number>> = f(a => a);",
		"let", "m", ":", "Map", "<", "string", ",", "Array", "<", "number", ">>", "=", "f", "(", "a", "=>", "a", ")", ";")
}

func TestTypescriptLexer_leaves_out_the_hash_of_private_names(t *testing.T) {
	expectImages(t, typescriptLexer{}, "class A { #p = 1; }", "class", "A", "{", "p", "=", "1", ";", "}")
}

func TestTypescriptLexer_leaves_out_the_tokens_between_CPD_OFF_and_CPD_ON(t *testing.T) {
	expectImages(t, typescriptLexer{}, "a; // CPD-OFF\nb; /* CPD-ON */ c;", "a", ";", "c", ";")
}

func TestXmlLexer_reads_the_tokens_of_XMLLexer(t *testing.T) {
	text := "<?xml version=\"1.0\"?>\n<!DOCTYPE x>\n<a b='1' c = \"2\">\n  <!-- c -->x &amp; y&#169;<![CDATA[<z>]]><?pi d?><e/></a>\n"
	expectImages(t, xmlLexer{}, text,
		"<?xml ", "version", "=", `"1.0"`, "?>", "\n", "\n", "<", "a", "b", "=", "'1'", "c", "=", `"2"`, ">", "\n  ",
		"<!-- c -->", "x ", "&amp;", " y", "&#169;", "<![CDATA[<z>]]>", "<?pi d?>", "<", "e", "/>", "<", "/", "a", ">", "\n")
}

func TestXmlLexer_reports_the_error_of_XMLLexer_for_a_tag_it_cannot_read(t *testing.T) {
	want := "LexException: Lexical error in file 'F' at line 2, column 7: token recognition error at: '%'"
	if got := lexErrorOf(t, xmlLexer{}, "<a>\n  <b><%= x %></b>\n</a>"); got != want {
		t.Errorf("error = %s", got)
	}
}

func TestXmlLexer_reports_a_reference_that_XMLLexer_cannot_read(t *testing.T) {
	want := "LexException: Lexical error in file 'F' at line 1, column 4: token recognition error at: '&b '"
	if got := lexErrorOf(t, xmlLexer{}, "<a>&b c</a>"); got != want {
		t.Errorf("error = %s", got)
	}
}

func TestXmlLexer_reports_the_text_up_to_the_character_where_the_rules_fail(t *testing.T) {
	cases := []struct{ text, want string }{
		{"<a>&#12a;</a>", "line 1, column 4: token recognition error at: '&#12a'"},
		{"<a>&#x;</a>", "line 1, column 4: token recognition error at: '&#x;'"},
		{"<a>&#X41;</a>", "line 1, column 4: token recognition error at: '&#X'"},
		{"<a>\n\t<b>&\t</b>", `line 2, column 5: token recognition error at: '&\t'`},
		{"x&#12", "line 1, column 2: token recognition error at: '&#12'"},
		{`<a b="x<y">`, `line 1, column 6: token recognition error at: '"x<'`},
		{`<a b="x`, `line 1, column 6: token recognition error at: '"x'`},
		{"<a ?b>", "line 1, column 4: token recognition error at: '?b'"},
		{"<? x ?>", "line 1, column 2: token recognition error at: '? '"},
		{"<a <b>", "line 1, column 4: token recognition error at: '<'"},
	}
	for _, c := range cases {
		if got := lexErrorOf(t, xmlLexer{}, c.text); got != "LexException: Lexical error in file 'F' at "+c.want {
			t.Errorf("error of %q = %s", c.text, got)
		}
	}
}

func TestXmlLexer_fails_on_names_that_do_not_start_with_a_name_start_character(t *testing.T) {
	want := "LexException: Lexical error in file 'F' at line 2, column 4: token recognition error at: '1'"
	if got := lexErrorOf(t, xmlLexer{}, "<a>\n  <1b>x</1b>\n</a>\n"); got != want {
		t.Errorf("error = %s", got)
	}
	expectImages(t, xmlLexer{}, "<a.b-c:d_e·f/>", "<", "a.b-c:d_e·f", "/>")
}

func TestXmlLexer_reads_characters_that_XML_does_not_allow_as_text(t *testing.T) {
	expectImages(t, xmlLexer{}, "<a b=\"\x01\">x\x01y\x00\uFFFF</a>",
		"<", "a", "b", "=", "\"\x01\"", ">", "x\x01y\x00\uFFFF", "<", "/", "a", ">")
	want := "LexException: Lexical error in file 'F' at line 1, column 4: token recognition error at: '\x01'"
	if got := lexErrorOf(t, xmlLexer{}, "<a \x01/>"); got != want {
		t.Errorf("error = %q", got)
	}
}

func TestXmlLexer_skips_a_document_type_declaration_up_to_its_first_closing_angle_bracket(t *testing.T) {
	text := "<!DOCTYPE n [\n<!ENTITY a \"b\">\n]>\n<n>&a;</n>"
	expectImages(t, xmlLexer{}, text, "\n]>\n", "<", "n", ">", "&a;", "<", "/", "n", ">")
}

func TestXmlLexer_reads_the_longest_markup_token(t *testing.T) {
	// A comment or CDATA section with '>' inside is longer than the DTD
	// that ends at that '>'; one that is not closed falls back to the DTD,
	// or, without a '>', to '<' and an error at '!'.
	expectImages(t, xmlLexer{}, "<!-- a > b --><![CDATA[x > y]]><!---->",
		"<!-- a > b -->", "<![CDATA[x > y]]>", "<!---->")
	expectImages(t, xmlLexer{}, "<a/><!-- a > b\nc", "<", "a", "/>", " b\nc")
	want := "LexException: Lexical error in file 'F' at line 2, column 2: token recognition error at: '!'"
	if got := lexErrorOf(t, xmlLexer{}, "<a/>\n<!-- a b"); got != want {
		t.Errorf("error = %s", got)
	}
}

func TestXmlLexer_reads_processing_instructions_and_the_xml_declaration(t *testing.T) {
	expectImages(t, xmlLexer{}, "<?xml\tversion=\"1.0\"?><?xml?><?pi d?><?>",
		"<?xml\t", "version", "=", `"1.0"`, "?>", "<?xml?>", "<?pi d?>", "<", "?>")
	// A processing instruction that is not closed is the EOF token.
	expectImages(t, xmlLexer{}, "<a/>\n<?pi abc?", "<", "a", "/>", "\n")
}

func TestXmlLexer_reads_a_file_with_a_byte_order_mark_and_CRLF_line_breaks(t *testing.T) {
	text := "\uFEFF<?xml version=\"1.0\"?>\r\n<a\r\n b=\"1\">x\r\n</a>"
	want := []string{"<?xml @1:1-1:7", "version@1:7-1:14", "=@1:14-1:15", `"1.0"@1:15-1:20`, "?>@1:20-1:22", "\n@1:22-1:23",
		"<@2:1-2:2", "a@2:2-2:3", "b@3:2-3:3", "=@3:3-3:4", `"1"@3:4-3:7`, ">@3:7-3:8", "x\n@3:8-3:10",
		"<@4:1-4:2", "/@4:2-4:3", "a@4:3-4:4", ">@4:4-4:5"}
	if got := spans(t, xmlLexer{}, text); !slices.Equal(got, want) {
		t.Errorf("spans = %q", got)
	}
}

func TestXmlLexer_locates_tokens_after_characters_outside_the_BMP_in_UTF16_units(t *testing.T) {
	text := "<a>😀 x</a><𐀀/>"
	want := []string{"<@1:1-1:2", "a@1:2-1:3", ">@1:3-1:4", "😀 x@1:4-1:8", "<@1:8-1:9", "/@1:9-1:10", "a@1:10-1:11",
		">@1:11-1:12", "<@1:12-1:13", "𐀀@1:13-1:15", "/>@1:15-1:17"}
	if got := spans(t, xmlLexer{}, text); !slices.Equal(got, want) {
		t.Errorf("spans = %q", got)
	}
	// The column of an error counts code points, as ANTLR counts them.
	wantErr := "LexException: Lexical error in file 'F' at line 1, column 13: token recognition error at: '%'"
	if got := lexErrorOf(t, xmlLexer{}, "<a>😀😀</a><b %/>"); got != wantErr {
		t.Errorf("error = %s", got)
	}
	// PMD takes ANTLR's code point offsets for UTF-16 offsets (upstream
	// bug 1); quirks reproduces it.
	quirks = true
	defer func() { quirks = false }()
	want = []string{"<@1:1-1:2", "a@1:2-1:3", ">@1:3-1:4", "😀 x@1:4-1:7", "<@1:7-1:8", "/@1:8-1:9", "a@1:9-1:10",
		">@1:10-1:11", "<@1:11-1:12", "𐀀@1:12-1:13", "/>@1:13-1:15"}
	if got := spans(t, xmlLexer{}, text); !slices.Equal(got, want) {
		t.Errorf("spans with quirks = %q", got)
	}
}

func TestHtmlLexer_reads_script_content_as_text(t *testing.T) {
	// PMD reads the content of script as markup (upstream bug 30 of the
	// pmd engine's PORT_NOTES.md).
	expectImages(t, htmlLexer{}, "<script>if (a < b) { x('<p>'); }</script>",
		"#document", "script", "if (a < b) { x('<p>'); }", "/script")
}

// HtmlCpdLexerTest of PMD 7.29.0: recordsClosingTagsAtTheirSourceRanges,
// doesNotInventClosingTags and recordsClosingTagsAfterCharacterReferences.
// An element's token has the region of its start tag, and an end tag that
// closed it is a token "/<name>" at the end tag's region.
func TestHtmlLexer_records_start_and_end_tags_at_their_source_ranges(t *testing.T) {
	for _, q := range []bool{false, true} {
		quirks = q
		want := []string{"#document@1:1-1:39", "html@1:1-1:7", "body@1:7-1:13", "div@1:13-1:18", "x@1:18-1:19",
			"/div@1:19-1:25", "/body@1:25-1:32", "/html@1:32-1:39"}
		if got := spans(t, htmlLexer{}, "<html><body><div>x</div></body></html>"); !slices.Equal(got, want) {
			t.Errorf("quirks %v: spans = %q", q, got)
		}
		// With quirks the text has PMD's region, measured by its decoded
		// length (upstream bug 32 of the pmd engine).
		text := "&@1:18-1:23"
		if q {
			text = "&@1:18-1:19"
		}
		want = []string{"#document@1:1-1:43", "html@1:1-1:7", "body@1:7-1:13", "div@1:13-1:18", text,
			"/div@1:23-1:29", "/body@1:29-1:36", "/html@1:36-1:43"}
		if got := spans(t, htmlLexer{}, "<html><body><div>&amp;</div></body></html>"); !slices.Equal(got, want) {
			t.Errorf("quirks %v: spans = %q", q, got)
		}
		expectImages(t, htmlLexer{}, "<html><body><br><hr/><p>x</body></html>",
			"#document", "html", "body", "br", "hr", "p", "x", "/body", "/html")
	}
	quirks = false
}

// jsoup gives an element closed by the end tag of an enclosing element the
// end tag's range when their lower case names are equal, and a
// self-closing element no end range (checked with PMD 7.29.0's
// HtmlCpdLexer, internal/tokdump/CpdTokDump.java).
func TestHtmlLexer_records_end_tags_as_jsoup_tracks_them(t *testing.T) {
	want := []string{"#document@1:1-1:16", "a@1:1-1:4", "A@1:4-1:7", "x@1:7-1:8", "/A@1:8-1:12", "/a@1:8-1:12", "b@1:12-1:16"}
	for _, q := range []bool{false, true} {
		quirks = q
		if got := spans(t, htmlLexer{}, "<a><A>x</a><b/>"); !slices.Equal(got, want) {
			t.Errorf("quirks %v: spans = %q", q, got)
		}
	}
	quirks = false
}

func TestEcmascriptLexer_reads_a_division_after_this_as_a_division(t *testing.T) {
	// PMD's lexer reads a '/' after this, true, false, null or '}' as the
	// start of a regular expression (upstream bug).
	expectImages(t, ecmascriptLexer{}, "x = this / 2 / 1;", "x", "=", "this", "/", "2", "/", "1", ";")
}

func TestTypescriptLexer_keeps_the_braces_of_a_substitution_after_a_nested_template(t *testing.T) {
	// TypeScriptLexerBase sets its brace depth to 0 for the nested
	// template and does not restore it, so PMD ends the substitution at the
	// '}' of the arrow function's body (upstream bug).
	expectImages(t, typescriptLexer{}, "s = `${xs.map(x => { return `${x}`; })}`;",
		"s", "=", "`", "${", "xs", ".", "map", "(", "x", "=>", "{", "return", "`", "${", "x", "}", "`", ";", "}", ")", "}", "`", ";")
}

func TestHtmlLexer_reads_an_empty_file(t *testing.T) {
	// PMD 7.26.0 gave the document of an empty file a region that
	// FileLocation rejects, and the exception ended the CPD run of every
	// language; PMD 7.29.0 gives it the empty region.
	want := []string{"#document@1:1-1:1"}
	for _, q := range []bool{false, true} {
		quirks = q
		if got := spans(t, htmlLexer{}, ""); !slices.Equal(got, want) {
			t.Errorf("quirks %v: spans = %q", q, got)
		}
	}
	quirks = false
}

// Upstream bug 2: PMD's region of text after a comment ended by "--!>"
// lies outside the text, and the IndexOutOfBoundsException of
// HtmlCpdLexer ends the CPD run (sf 5.17.0 reports UnexpectedEngineError).
func TestHtmlLexer_reads_text_after_a_comment_ended_by_bang(t *testing.T) {
	text := "<p>a</p><!-- x --!>text"
	expectImages(t, htmlLexer{}, text, "#document", "p", "a", "/p", "#comment", "text")
	quirks = true
	defer func() { quirks = false }()
	want := "IndexOutOfBoundsException in HtmlCpdLexer (sf's CPD run fails)"
	if got := lexErrorOf(t, htmlLexer{}, text); !strings.Contains(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestEcmascriptLexer_reads_an_aura_library_file(t *testing.T) {
	// A top-level function() { ... } is not a program; PMD's lexer reads
	// its tokens, and the port parses it as an expression.
	want := []string{"function@1:1-1:9", "(@1:9-1:10", ")@1:10-1:11", "{@1:12-1:13", "return@2:5-2:11", "1@2:12-2:13", ";@2:13-2:14", "}@3:1-3:2"}
	if got := spans(t, ecmascriptLexer{}, "function() {\n    return 1;\n} // end"); !slices.Equal(got, want) {
		t.Errorf("spans = %q", got)
	}
}

func TestVisualforceLexer_reads_the_tokens_of_the_vf_token_manager(t *testing.T) {
	expectImages(t, visualforceLexer{}, "<apex:page>\n  <a href=\"{!URLFOR($Resource.x)}\" b='y'>t {!v}</a>\n</apex:page>\n",
		"<", "apex:page", ">", "<", "a", "href", "=", `"`, "{!", "URLFOR", "(", "$Resource", ".", "x", ")", "}", `"`,
		"b", "=", "'", "y", "'", ">", "t ", "{!", "v", "}", "</", "a", ">", "</", "apex:page", ">")
}

// Upstream bug 9: VfCpdLexer reads the content of a script as markup and
// fails on a "<" that does not start a tag. The port reads it as the
// parser does: one token for each char other than white space.
func TestVisualforceLexer_reads_script_content_as_the_parser_reads_it(t *testing.T) {
	text := "<a><script>if (a < b) {x();}</script></a>"
	expectImages(t, visualforceLexer{}, text,
		"<", "a", ">", "<script", ">", "i", "f", "(", "a", "<", "b", ")", "{x", "(", ")", ";", "}", "</script>", "</", "a", ">")
	quirks = true
	defer func() { quirks = false }()
	want := `LexException: Lexical error in file 'F' at line 1, column 20: "b" (98), after : "" (in lexical state DEFAULT)`
	if got := lexErrorOf(t, visualforceLexer{}, text); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Upstream bug 10: JavaEscapeTranslator replaces the backslashes before a
// unicode escape along with it. The port keeps them; the locations are
// PMD's, which end a token after an escape one char after its backslash.
func TestVisualforceLexer_keeps_the_backslashes_before_a_unicode_escape(t *testing.T) {
	// <p>, three backslashes and the escapes of A, B and C, </p>
	bs := `\`
	text := "<p>" + bs + bs + bs + "u0041 " + bs + "u0042" + bs + "u0043</p>"
	want := []string{"<@1:1-1:2", "p@1:2-1:3", ">@1:3-1:4", bs + bs + "A BC@1:4-1:20", "</@1:25-1:27", "p@1:27-1:28", ">@1:28-1:29"}
	if got := spans(t, visualforceLexer{}, text); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	quirks = true
	defer func() { quirks = false }()
	want[3] = "A BC@1:4-1:20"
	if got := spans(t, visualforceLexer{}, text); !slices.Equal(got, want) {
		t.Errorf("with quirks got %q, want %q", got, want)
	}
}

func TestVisualforceLexer_reports_the_errors_of_pmd(t *testing.T) {
	for text, want := range map[string]string{
		`<p>\uZZ</p>`: `MalformedSourceException: Source format error in file 'F' at line 1, column 4: Invalid unicode escape \uZZ</`,
		"<a>{!#}</a>": `LexException: Lexical error in file 'F' at line 1, column 6: "#" (35), after : "" (in lexical state ElTagState)`,
		"text<a/>":    `LexException: Lexical error in file 'F' at line 1, column 1: "t" (116), after : "" (in lexical state DEFAULT)`,
	} {
		if got := lexErrorOf(t, visualforceLexer{}, text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

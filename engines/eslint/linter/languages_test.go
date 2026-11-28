package linter

import (
	"testing"

	"github.com/octoberswimmer/skyfire/csstree"
	"github.com/octoberswimmer/skyfire/eshtml"
)

var languageTestRules = map[string]*Rule{
	"css-var": {
		Meta: RuleMeta{Messages: map[string]string{"m": "{{name}} in {{parent}}"}},
		Create: func(ctx *RuleContext) Listeners {
			return Listeners{"Function[name='var'] Identifier[name=/^--x-/]": func(n csstree.Node) {
				parent := ctx.SourceCode.CSSParent(n)
				ctx.Report(ReportDescriptor{Loc: CSSReportLoc(*n.GetLoc()), MessageID: "m", Data: map[string]any{
					"name": ctx.SourceCode.CSSText(n), "parent": parent.Type(),
				}})
			}}
		},
	},
	"html-tag": {
		Meta: RuleMeta{Messages: map[string]string{"m": "{{name}}"}},
		Create: func(ctx *RuleContext) Listeners {
			return Listeners{"Tag": func(n eshtml.Node) {
				tag := n.(*eshtml.Tag)
				ctx.Report(ReportDescriptor{Loc: HTMLReportLoc(tag.OpenStart.GetLoc()), MessageID: "m", Data: map[string]any{"name": tag.Name}})
			}}
		},
	},
}

func verifyLanguage(t *testing.T, language Language, rule, text string) []Message {
	t.Helper()
	config := &Config{
		LanguageOptions: LanguageOptions{Language: language},
		RuleDefinition:  func(id string) *Rule { return languageTestRules[id] },
		Rules:           []ConfiguredRule{{ID: rule, Severity: 2}},
	}
	result, err := (&Linter{}).Verify(text, config, VerifyOptions{Filename: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return result.Messages
}

func TestVerify_css_language_reports_csstree_locations_with_1_based_columns(t *testing.T) {
	messages := verifyLanguage(t, LanguageCSS, "css-var", ".a {\n  color: var(--x-one);\n}\n")
	if len(messages) != 1 {
		t.Fatalf("messages %+v", messages)
	}
	m := messages[0]
	if m.Message != "--x-one in Function" || m.Line != 2 || m.Column != 14 || m.EndLine != 2 || m.EndColumn != 21 {
		t.Errorf("message %+v", m)
	}
}

func TestVerify_css_language_applies_disable_directives_of_css_comments(t *testing.T) {
	text := ".a {\n  /* eslint-disable-next-line css-var */\n  color: var(--x-one);\n  top: var(--x-two);\n}\n/* global foo */\n"
	messages := verifyLanguage(t, LanguageCSS, "css-var", text)
	if len(messages) != 1 || messages[0].Message != "--x-two in Function" {
		t.Errorf("messages %+v", messages)
	}
}

func TestVerify_html_language_reports_tags_with_0_based_columns_and_html_comment_directives(t *testing.T) {
	text := "<template>\n  <!-- eslint-disable-next-line html-tag -->\n  <div></div>\n  <span></span>\n</template>"
	messages := verifyLanguage(t, LanguageHTML, "html-tag", text)
	if len(messages) != 2 || messages[0].Message != "template" || messages[1].Message != "span" || messages[1].Line != 4 || messages[1].Column != 3 {
		t.Errorf("messages %+v", messages)
	}
}

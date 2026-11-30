package linter

import (
	"encoding/json"
	"fmt"
	"github.com/octoberswimmer/skyfire/csstree"
	"github.com/octoberswimmer/skyfire/eshtml"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Rule is an ESLint rule: its metadata and the function that creates its
// listeners for a file.
type Rule struct {
	Meta   RuleMeta
	Create func(ctx *RuleContext) Listeners
	// DefaultOptions are the defaultOptions of a rule made with
	// typescript-eslint's RuleCreator, whose create function merges them
	// with the validated options. The rule's context has the merged
	// options.
	DefaultOptions []any
}

// RuleMeta is the part of a rule's meta that the linter uses.
type RuleMeta struct {
	// Type is "problem", "suggestion" or "layout".
	Type string
	// Fixable is "code", "whitespace" or empty.
	Fixable        string
	HasSuggestions bool
	Messages       map[string]string
	// DefaultOptions are merged with the configured options, as ESLint
	// does with meta.defaultOptions.
	DefaultOptions []any
	// DefaultOptionsJSON is the JSON of meta.defaultOptions. When it is
	// set, the merging of the options with their defaults keeps the order
	// of its object keys, which validation error messages show.
	DefaultOptionsJSON json.RawMessage
	// Schema is the JSON of meta.schema; empty or null when the rule has
	// none, which allows no options.
	Schema json.RawMessage
}

// Listeners maps selectors (and selectors with ":exit") to handlers of
// type func(ast.Node), and code path event names (onCodePathStart and
// the others) to functions whose parameters are the event's arguments.
type Listeners map[string]any

// RuleContext is the context ESLint gives a rule's create function.
type RuleContext struct {
	ID      string
	Options []any
	// ConfiguredOptions are the options of the configuration, before a
	// RuleCreator rule's defaultOptions are merged into Options: what
	// such a rule's create reads as context.options.
	ConfiguredOptions []any
	Settings          map[string]any
	LanguageOptions   *LanguageOptions
	// ParserOptions are languageOptions.parserOptions.
	ParserOptions    map[string]any
	Filename         string
	PhysicalFilename string
	Cwd              string
	SourceCode       *SourceCode

	report func(ReportDescriptor)
}

// Report reports a problem.
func (c *RuleContext) Report(d ReportDescriptor) {
	c.report(d)
}

// WithReport returns a copy of the context whose Report calls report. A
// rule that creates another rule's listeners with a context that changes
// its reports (typescript-eslint's noFixContext, a proxy of the context
// with another report) uses it.
func (c *RuleContext) WithReport(report func(ReportDescriptor)) *RuleContext {
	copied := *c
	copied.report = report
	return &copied
}

// Option returns the option at index, or nil.
func (c *RuleContext) Option(index int) any {
	if index < len(c.Options) {
		return c.Options[index]
	}
	return nil
}

// ObjectOption returns the option at index when it is an object, or an
// empty object.
func (c *RuleContext) ObjectOption(index int) map[string]any {
	if m, ok := c.Option(index).(map[string]any); ok {
		return m
	}
	return map[string]any{}
}

// DecodeOption decodes the option at index into v through JSON. It leaves
// v unchanged when there is no such option.
func (c *RuleContext) DecodeOption(index int, v any) error {
	if index >= len(c.Options) {
		return nil
	}
	data, err := json.Marshal(c.Options[index])
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// ReportLoc is the location of a report: a range, or a position without
// an end.
type ReportLoc struct {
	Start ast.Position
	End   *ast.Position
}

// LocOf returns the ReportLoc of a source location.
func LocOf(loc ast.SourceLocation) *ReportLoc {
	end := loc.End
	return &ReportLoc{Start: loc.Start, End: &end}
}

// LocAt returns a ReportLoc of a position without an end.
func LocAt(pos ast.Position) *ReportLoc {
	return &ReportLoc{Start: pos}
}

// ReportDescriptor is the argument of context.report().
type ReportDescriptor struct {
	// Node is the node or token the problem is about. Its location is
	// used when Loc is nil.
	Node      Locatable
	Loc       *ReportLoc
	MessageID string
	Message   string
	// Data holds the values of the {{ placeholders }} of the message.
	Data map[string]any
	// Fix returns the fixes of the problem, which are merged into one.
	Fix     func(fixer *RuleFixer) []Fix
	Suggest []SuggestionDescriptor
}

// SuggestionDescriptor is a suggestion of a report.
type SuggestionDescriptor struct {
	Desc      string
	MessageID string
	Data      map[string]any
	Fix       func(fixer *RuleFixer) []Fix
}

// Fix replaces the text of a range (UTF-16 offsets) with Text.
type Fix struct {
	Range ast.Range
	Text  string
}

// RuleFixer is a port of ESLint's RuleFixer: the functions that create the
// fixes of a report.
type RuleFixer struct{}

// InsertTextAfter inserts text after a node or token.
func (RuleFixer) InsertTextAfter(nodeOrToken Ranged, text string) Fix {
	return Fix{Range: ast.Range{nodeOrToken.GetRange()[1], nodeOrToken.GetRange()[1]}, Text: text}
}

// InsertTextAfterRange inserts text after a range.
func (RuleFixer) InsertTextAfterRange(r ast.Range, text string) Fix {
	return Fix{Range: ast.Range{r[1], r[1]}, Text: text}
}

// InsertTextBefore inserts text before a node or token.
func (RuleFixer) InsertTextBefore(nodeOrToken Ranged, text string) Fix {
	return Fix{Range: ast.Range{nodeOrToken.GetRange()[0], nodeOrToken.GetRange()[0]}, Text: text}
}

// InsertTextBeforeRange inserts text before a range.
func (RuleFixer) InsertTextBeforeRange(r ast.Range, text string) Fix {
	return Fix{Range: ast.Range{r[0], r[0]}, Text: text}
}

// ReplaceText replaces the text of a node or token.
func (RuleFixer) ReplaceText(nodeOrToken Ranged, text string) Fix {
	return Fix{Range: nodeOrToken.GetRange(), Text: text}
}

// ReplaceTextRange replaces the text of a range.
func (RuleFixer) ReplaceTextRange(r ast.Range, text string) Fix {
	return Fix{Range: r, Text: text}
}

// Remove removes a node or token.
func (RuleFixer) Remove(nodeOrToken Ranged) Fix {
	return Fix{Range: nodeOrToken.GetRange()}
}

// RemoveRange removes a range.
func (RuleFixer) RemoveRange(r ast.Range) Fix {
	return Fix{Range: r}
}

// Fixes is a helper for fix functions that return one fix.
func Fixes(fixes ...Fix) []Fix { return fixes }

// interpolate replaces the {{ name }} placeholders of text with data, as
// ESLint's interpolate does. Placeholders without data are kept.
func interpolate(text string, data map[string]any) string {
	if data == nil {
		return text
	}
	return placeholderPattern.ReplaceAllStringFunc(text, func(full string) string {
		term := jsvalue.Trim(full[2 : len(full)-2])
		if value, ok := data[term]; ok {
			return jsString(value)
		}
		return full
	})
}

func jsString(v any) string {
	return jsvalue.ToString(v)
}

// validateListener checks the type of a listener: node selectors take a
// node.
func validateListener(ruleID, name string, listener any) error {
	if isCodePathEvent(name) {
		return nil
	}
	switch listener.(type) {
	case func(ast.Node), func(), func(csstree.Node), func(eshtml.Node):
		return nil
	}
	return fmt.Errorf("the listener of rule '%s' for '%s' has type %T; selectors take func(ast.Node)", ruleID, name, listener)
}

func isCodePathEvent(name string) bool {
	switch name {
	case "onCodePathStart", "onCodePathEnd", "onCodePathSegmentStart", "onCodePathSegmentEnd",
		"onUnreachableCodePathSegmentStart", "onUnreachableCodePathSegmentEnd", "onCodePathSegmentLoop":
		return true
	}
	return false
}

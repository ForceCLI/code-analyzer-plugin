package linter

import (
	"encoding/json"
	"regexp"
	"sort"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Message is a problem that linting found, as ESLint's LintMessage.
type Message struct {
	// RuleID is empty for problems that are not of a rule, such as
	// parsing errors (ruleId null).
	RuleID string
	// Severity is 1 (warning) or 2 (error).
	Severity int
	Fatal    bool
	Message  string
	// MessageID is the messageId of the report, if it had one.
	MessageID string
	// Line and Column are 1-based. They are 0 when unknown.
	Line   int
	Column int
	// EndLine and EndColumn are 0 when the problem has no end.
	EndLine   int
	EndColumn int
	// HasEnd is true when the problem has an end, which may be at line 0
	// (a report at line 0, column 0).
	HasEnd bool
	// NodeType is the type of the reported node or token, or empty.
	NodeType     string
	Fix          *Fix
	Suggestions  []Suggestion
	Suppressions []Suppression
}

// Suggestion is a suggestion of a message.
type Suggestion struct {
	Desc      string
	MessageID string
	Data      map[string]any
	Fix       *Fix
}

// Suppression is a directive that suppresses a message.
type Suppression struct {
	Kind          string
	Justification string
}

var defaultErrorLoc = ast.SourceLocation{Start: ast.Position{Line: 1, Column: 0}, End: ast.Position{Line: 1, Column: 1}}

var placeholderPattern = regexp.MustCompile(`\{\{([^{}]+)\}\}`)

// ruleReplacements are the rules ESLint removed, from conf/replacements.json.
var ruleReplacements = map[string]string{
	"generator-star":                    "generator-star-spacing",
	"global-strict":                     "strict",
	"no-arrow-condition":                "no-confusing-arrow, no-constant-condition",
	"no-comma-dangle":                   "comma-dangle",
	"no-empty-class":                    "no-empty-character-class",
	"no-empty-label":                    "no-labels",
	"no-extra-strict":                   "strict",
	"no-reserved-keys":                  "quote-props",
	"no-space-before-semi":              "semi-spacing",
	"no-wrap-func":                      "no-extra-parens",
	"space-after-function-name":         "space-before-function-paren",
	"space-after-keywords":              "keyword-spacing",
	"space-before-function-parentheses": "space-before-function-paren",
	"space-before-keywords":             "keyword-spacing",
	"space-in-brackets":                 "object-curly-spacing, array-bracket-spacing, computed-property-spacing",
	"space-return-throw-case":           "keyword-spacing",
	"space-unary-word-ops":              "space-unary-ops",
	"spaced-line-comment":               "spaced-comment",
}

func createMissingRuleMessage(ruleID string) string {
	if replacement, ok := ruleReplacements[ruleID]; ok {
		return "Rule '" + ruleID + "' was removed and replaced by: " + replacement
	}
	return "Definition for rule '" + ruleID + "' was not found."
}

// lintingProblem is the descriptor of FileReport's addError, addFatal and
// addWarning.
type lintingProblem struct {
	ruleID  string
	message string
	loc     *ast.SourceLocation
}

func createLintingProblem(p lintingProblem, severity int) Message {
	loc := defaultErrorLoc
	if p.loc != nil {
		loc = *p.loc
	}
	message := p.message
	if message == "" {
		message = createMissingRuleMessage(p.ruleID)
	}
	return Message{
		RuleID:    p.ruleID,
		Message:   message,
		Line:      loc.Start.Line,
		Column:    loc.Start.Column + 1,
		EndLine:   loc.End.Line,
		EndColumn: loc.End.Column + 1,
		HasEnd:    true,
		Severity:  severity,
	}
}

// fileReport is a port of ESLint's FileReport: the problems of a file.
type fileReport struct {
	messages     []Message
	ruleMapper   func(string) *Rule
	sourceCode   *SourceCode
	disableFixes bool
}

func (r *fileReport) addError(p lintingProblem) {
	r.messages = append(r.messages, createLintingProblem(p, 2))
}

func (r *fileReport) addFatal(p lintingProblem) {
	m := createLintingProblem(p, 2)
	m.Fatal = true
	r.messages = append(r.messages, m)
}

func (r *fileReport) addWarning(p lintingProblem) {
	r.messages = append(r.messages, createLintingProblem(p, 1))
}

func compareFixesByRange(a, b Fix) bool {
	if a.Range[0] != b.Range[0] {
		return a.Range[0] < b.Range[0]
	}
	return a.Range[1] < b.Range[1]
}

// mergeFixes merges the fixes of a report into one fix that covers them.
func mergeFixes(fixes []Fix, sc *SourceCode) *Fix {
	if len(fixes) == 0 {
		return nil
	}
	if len(fixes) == 1 {
		f := fixes[0]
		return &f
	}
	sorted := append([]Fix{}, fixes...)
	sort.SliceStable(sorted, func(i, j int) bool { return compareFixesByRange(sorted[i], sorted[j]) })
	start := sorted[0].Range[0]
	end := sorted[len(sorted)-1].Range[1]
	text := ""
	lastPos := -1 << 53
	for _, fix := range sorted {
		if fix.Range[0] < lastPos {
			panic(assertionError("Fix objects must not be overlapped in a report."))
		}
		if fix.Range[0] >= 0 {
			text += sc.Slice(max(0, start, lastPos), fix.Range[0])
		}
		text += fix.Text
		lastPos = fix.Range[1]
	}
	text += sc.Slice(max(0, start, lastPos), end)
	return &Fix{Range: ast.Range{start, end}, Text: text}
}

func normalizeFixes(fix func(*RuleFixer) []Fix, sc *SourceCode) *Fix {
	if fix == nil {
		return nil
	}
	return mergeFixes(fix(&RuleFixer{}), sc)
}

func mapSuggestions(d ReportDescriptor, sc *SourceCode, messages map[string]string) []Suggestion {
	var result []Suggestion
	for _, s := range d.Suggest {
		desc := s.Desc
		if desc == "" {
			desc = messages[s.MessageID]
		}
		suggestion := Suggestion{
			Desc:      interpolate(desc, s.Data),
			MessageID: s.MessageID,
			Data:      s.Data,
			Fix:       normalizeFixes(s.Fix, sc),
		}
		// Suggestions without a fix are dropped.
		if suggestion.Fix != nil {
			result = append(result, suggestion)
		}
	}
	return result
}

func messagesJSON(messages map[string]string) string {
	data, _ := json.MarshalIndent(messages, "", "  ")
	return string(data)
}

func validateSuggestions(suggest []SuggestionDescriptor, messages map[string]string) {
	for _, s := range suggest {
		if s.MessageID != "" {
			if messages == nil {
				panic(TypeError("context.report() called with a suggest option with a messageId '" + s.MessageID + "', but no messages were present in the rule metadata."))
			}
			if _, ok := messages[s.MessageID]; !ok {
				panic(TypeError("context.report() called with a suggest option with a messageId '" + s.MessageID + "' which is not present in the 'messages' config: " + messagesJSON(messages)))
			}
			if s.Desc != "" {
				panic(TypeError("context.report() called with a suggest option that defines both a 'messageId' and an 'desc'. Please only pass one."))
			}
		} else if s.Desc == "" {
			panic(TypeError("context.report() called with a suggest option that doesn't have either a `desc` or `messageId`"))
		}
		if s.Fix == nil {
			panic(TypeError("context.report() called with a suggest option without a fix function."))
		}
	}
}

func computeMessage(d ReportDescriptor, messages map[string]string) string {
	if d.MessageID != "" {
		if messages == nil {
			panic(TypeError("context.report() called with a messageId, but no messages were present in the rule metadata."))
		}
		if d.Message != "" {
			panic(TypeError("context.report() called with a message and a messageId. Please only pass one."))
		}
		message, ok := messages[d.MessageID]
		if !ok {
			panic(TypeError("context.report() called with a messageId of '" + d.MessageID + "' which is not present in the 'messages' config: " + messagesJSON(messages)))
		}
		return message
	}
	if d.Message != "" {
		return d.Message
	}
	panic(TypeError("Missing `message` property in report() call; add a message that describes the linting problem."))
}

func nodeTypeOf(n Locatable) string {
	switch x := n.(type) {
	case ast.Node:
		if x != nil {
			return x.Type()
		}
	case *Token:
		if x != nil {
			return x.Type
		}
	}
	return ""
}

// addRuleMessage adds the problem a rule reports.
func (r *fileReport) addRuleMessage(ruleID string, severity int, d ReportDescriptor) *Message {
	rule := r.ruleMapper(ruleID)
	var messages map[string]string
	if rule != nil {
		messages = rule.Meta.Messages
	}
	if d.Node == nil || isNilValue(d.Node) {
		if d.Loc == nil {
			panic(assertionError("Node must be provided when reporting error if location is not provided"))
		}
	}
	message := computeMessage(d, messages)
	validateSuggestions(d.Suggest, messages)

	var loc ReportLoc
	if d.Loc != nil {
		loc = *d.Loc
	} else {
		l := d.Node.GetLoc()
		end := l.End
		loc = ReportLoc{Start: l.Start, End: &end}
	}
	problem := Message{
		RuleID:    ruleID,
		Severity:  severity,
		Message:   interpolate(message, d.Data),
		MessageID: d.MessageID,
		Line:      loc.Start.Line,
		Column:    loc.Start.Column + 1,
	}
	if d.Node != nil && !isNilValue(d.Node) {
		problem.NodeType = nodeTypeOf(d.Node)
	}
	if loc.End != nil {
		problem.EndLine = loc.End.Line
		problem.EndColumn = loc.End.Column + 1
		problem.HasEnd = true
	}
	if !r.disableFixes {
		problem.Fix = normalizeFixes(d.Fix, r.sourceCode)
		problem.Suggestions = mapSuggestions(d, r.sourceCode, messages)
	}
	r.messages = append(r.messages, problem)
	return &r.messages[len(r.messages)-1]
}

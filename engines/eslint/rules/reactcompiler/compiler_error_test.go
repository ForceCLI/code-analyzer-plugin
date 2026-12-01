package reactcompiler

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

type recordedPosition struct {
	Line   int  `json:"line"`
	Column int  `json:"column"`
	Index  *int `json:"index"`
}

type recordedLoc struct {
	Start    recordedPosition `json:"start"`
	End      recordedPosition `json:"end"`
	Filename string           `json:"filename"`
}

// locOf converts a recorded location: null, "generated" or an object.
func locOf(t *testing.T, raw json.RawMessage) *SourceLocation {
	t.Helper()
	s := strings.TrimSpace(string(raw))
	switch s {
	case "", "null":
		return nil
	case `"generated"`:
		return GeneratedSource
	}
	var r recordedLoc
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	pos := func(p recordedPosition) Position {
		out := Position{Line: p.Line, Column: p.Column}
		if p.Index != nil {
			out.Index, out.HasIndex = *p.Index, true
		}
		return out
	}
	return &SourceLocation{Start: pos(r.Start), End: pos(r.End), Filename: r.Filename}
}

func serializeLoc(loc *SourceLocation) any {
	if loc == nil {
		return nil
	}
	if loc.IsGenerated() {
		return "generated"
	}
	pos := func(p Position) map[string]any {
		out := map[string]any{"line": p.Line, "column": p.Column}
		if p.HasIndex {
			out["index"] = p.Index
		}
		return out
	}
	out := map[string]any{"start": pos(loc.Start), "end": pos(loc.End)}
	if loc.Filename != "" {
		out["filename"] = loc.Filename
	}
	return out
}

type recordedSuggestion struct {
	Op          int     `json:"op"`
	Range       [2]int  `json:"range"`
	Description string  `json:"description"`
	Text        *string `json:"text"`
}

type recordedDiagnosticDetail struct {
	Kind    string          `json:"kind"`
	Loc     json.RawMessage `json:"loc"`
	Message *string         `json:"message"`
}

type recordedDetail struct {
	Class       string                     `json:"class"`
	Category    string                     `json:"category"`
	Reason      string                     `json:"reason"`
	Description *string                    `json:"description"`
	Details     []recordedDiagnosticDetail `json:"details"`
	Loc         json.RawMessage            `json:"loc"`
	Suggestions []recordedSuggestion       `json:"suggestions"`
}

func detailOf(t *testing.T, r recordedDetail) ErrorDetail {
	t.Helper()
	var suggestions []CompilerSuggestion
	for _, s := range r.Suggestions {
		cs := CompilerSuggestion{Op: CompilerSuggestionOperation(s.Op), Range: s.Range, Description: s.Description}
		if s.Text != nil {
			cs.Text = *s.Text
		}
		suggestions = append(suggestions, cs)
	}
	if r.Class == "CompilerDiagnostic" {
		d := NewCompilerDiagnostic(CompilerDiagnosticOptions{
			Category:    ErrorCategory(r.Category),
			Reason:      r.Reason,
			Description: r.Description,
			Suggestions: suggestions,
		})
		for _, dd := range r.Details {
			d.WithDetails(CompilerDiagnosticDetail{
				Kind:    CompilerDiagnosticDetailKind(dd.Kind),
				Loc:     locOf(t, dd.Loc),
				Message: dd.Message,
			})
		}
		return d
	}
	return NewCompilerErrorDetail(CompilerErrorDetailOptions{
		Category:    ErrorCategory(r.Category),
		Reason:      r.Reason,
		Description: r.Description,
		Loc:         locOf(t, r.Loc),
		Suggestions: suggestions,
	})
}

type recordedFrame struct {
	Source     string            `json:"source"`
	Start      CodeFramePosition `json:"start"`
	End        CodeFramePosition `json:"end"`
	Message    string            `json:"message"`
	LinesAbove int               `json:"linesAbove"`
	LinesBelow int               `json:"linesBelow"`
	Output     string            `json:"output"`
	Error      *string           `json:"error"`
}

type recordedErrors struct {
	Rules []struct {
		Category    string `json:"category"`
		Severity    string `json:"severity"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Preset      string `json:"preset"`
	} `json:"rules"`
	Sources map[string]string `json:"sources"`
	Frames  []recordedFrame   `json:"frames"`
	Details []struct {
		Source          string          `json:"source"`
		Detail          recordedDetail  `json:"detail"`
		Severity        string          `json:"severity"`
		PrimaryLocation json.RawMessage `json:"primaryLocation"`
		String          string          `json:"string"`
		ESLintMessage   string          `json:"eslintMessage"`
		Message         *string         `json:"message"`
	} `json:"details"`
	Aggregates []struct {
		Source        string  `json:"source"`
		Details       []int   `json:"details"`
		Disabled      int     `json:"disabled"`
		String        string  `json:"string"`
		FullMessage   string  `json:"fullMessage"`
		ESLintMessage *string `json:"eslintMessage"`
		HasErrors     bool    `json:"hasErrors"`
		HasWarning    bool    `json:"hasWarning"`
		HasHints      bool    `json:"hasHints"`
	} `json:"aggregates"`
}

func frameKey(source string, start, end CodeFramePosition, opts CodeFrameOptions) string {
	return fmt.Sprintf("%s\x00%d:%d-%d:%d\x00%s\x00%d,%d", source, start.Line, start.Column, end.Line, end.Column,
		opts.Message, opts.LinesAbove, opts.LinesBelow)
}

// useRecordedCodeFrames makes CodeFrameColumns return the frames that
// @babel/code-frame printed for the recorded messages.
func useRecordedCodeFrames(t *testing.T, rec *recordedErrors) {
	t.Helper()
	frames := map[string]recordedFrame{}
	for _, f := range rec.Frames {
		frames[frameKey(rec.Sources[f.Source], f.Start, f.End,
			CodeFrameOptions{Message: f.Message, LinesAbove: f.LinesAbove, LinesBelow: f.LinesBelow})] = f
	}
	previous := CodeFrameColumns
	CodeFrameColumns = func(source string, start, end CodeFramePosition, opts CodeFrameOptions) (string, error) {
		f, ok := frames[frameKey(source, start, end, opts)]
		if !ok {
			t.Errorf("no recorded code frame for %d:%d-%d:%d %q", start.Line, start.Column, end.Line, end.Column, opts.Message)
		}
		if f.Error != nil {
			return "", fmt.Errorf("%s", *f.Error)
		}
		return f.Output, nil
	}
	t.Cleanup(func() { CodeFrameColumns = previous })
}

func loadRecordedErrors(t *testing.T) *recordedErrors {
	t.Helper()
	var rec recordedErrors
	loadJSON(t, "errors.json", &rec)
	if len(rec.Details) == 0 {
		t.Fatal("no recorded details")
	}
	return &rec
}

func TestLintRulesMatchTheCompilersRules(t *testing.T) {
	rec := loadRecordedErrors(t)
	if len(rec.Rules) != len(LintRules) {
		t.Fatalf("got %d rules, want %d", len(LintRules), len(rec.Rules))
	}
	for i, want := range rec.Rules {
		got := LintRules[i]
		if string(got.Category) != want.Category || string(got.Severity) != want.Severity || got.Name != want.Name ||
			got.Description != want.Description || string(got.Preset) != want.Preset {
			t.Errorf("rule %d: got %+v, want %+v", i, got, want)
		}
	}
}

func TestPrintErrorMessageMatchesTheRecordedMessages(t *testing.T) {
	rec := loadRecordedErrors(t)
	useRecordedCodeFrames(t, rec)
	for i, r := range rec.Details {
		d := detailOf(t, r.Detail)
		source := rec.Sources[r.Source]
		name := fmt.Sprintf("%d %s %s", i, r.Source, r.Detail.Reason)
		if got := string(d.Severity()); got != r.Severity {
			t.Errorf("%s: severity %q, want %q", name, got, r.Severity)
		}
		var wantLoc any
		if err := json.Unmarshal(r.PrimaryLocation, &wantLoc); err != nil {
			t.Fatal(err)
		}
		if got, want := toJSON(normalize(t, serializeLoc(d.PrimaryLocation()))), toJSON(wantLoc); got != want {
			t.Errorf("%s: primary location %s, want %s", name, got, want)
		}
		if got := d.String(); got != r.String {
			t.Errorf("%s: toString\n got %q\nwant %q", name, got, r.String)
		}
		if got := d.PrintErrorMessage(source, PrintErrorMessageOptions{ESLint: true}); got != r.ESLintMessage {
			t.Errorf("%s: eslint message\n got %q\nwant %q", name, got, r.ESLintMessage)
		}
		want := r.ESLintMessage
		if r.Message != nil {
			want = *r.Message
		}
		if got := d.PrintErrorMessage(source, PrintErrorMessageOptions{}); got != want {
			t.Errorf("%s: message\n got %q\nwant %q", name, got, want)
		}
	}
}

func TestCompilerErrorPrintsAllItsDetails(t *testing.T) {
	rec := loadRecordedErrors(t)
	useRecordedCodeFrames(t, rec)
	for i, a := range rec.Aggregates {
		err := NewCompilerError()
		for _, j := range a.Details {
			err.PushDetail(detailOf(t, rec.Details[j].Detail))
		}
		source := rec.Sources[a.Source]
		name := fmt.Sprintf("%d %s", i, a.Source)
		if len(err.DisabledDetails) != a.Disabled {
			t.Errorf("%s: %d disabled details, want %d", name, len(err.DisabledDetails), a.Disabled)
		}
		if got := err.String(); got != a.String {
			t.Errorf("%s: toString\n got %q\nwant %q", name, got, a.String)
		}
		if got := err.Error(); got != a.String {
			t.Errorf("%s: message\n got %q\nwant %q", name, got, a.String)
		}
		if got := err.PrintErrorMessage(source, PrintErrorMessageOptions{}); got != a.FullMessage {
			t.Errorf("%s: printErrorMessage\n got %q\nwant %q", name, got, a.FullMessage)
		}
		want := a.FullMessage
		if a.ESLintMessage != nil {
			want = *a.ESLintMessage
		}
		if got := err.PrintErrorMessage(source, PrintErrorMessageOptions{ESLint: true}); got != want {
			t.Errorf("%s: eslint printErrorMessage\n got %q\nwant %q", name, got, want)
		}
		if err.HasErrors() != a.HasErrors || err.HasWarning() != a.HasWarning || err.HasHints() != a.HasHints {
			t.Errorf("%s: hasErrors/hasWarning/hasHints %v %v %v, want %v %v %v", name,
				err.HasErrors(), err.HasWarning(), err.HasHints(), a.HasErrors, a.HasWarning, a.HasHints)
		}
	}
}

func TestPrintErrorMessageFallsBackWhenTheCodeFrameFails(t *testing.T) {
	previous := CodeFrameColumns
	t.Cleanup(func() { CodeFrameColumns = previous })
	CodeFrameColumns = func(string, CodeFramePosition, CodeFramePosition, CodeFrameOptions) (string, error) {
		return "", fmt.Errorf("Invalid position")
	}
	loc := &SourceLocation{Start: Position{Line: 1, Column: 0}, End: Position{Line: 1, Column: 1}}
	d := NewCompilerDiagnostic(CompilerDiagnosticOptions{Category: ErrorCategoryRefs, Reason: "R"}).
		WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: loc, Message: Str("m")})
	if got := d.PrintErrorMessage("x", PrintErrorMessageOptions{ESLint: true}); got != "Error: R\n\nm" {
		t.Errorf("diagnostic: got %q", got)
	}
	e := NewCompilerErrorDetail(CompilerErrorDetailOptions{Category: ErrorCategoryTodo, Reason: "R", Loc: loc})
	if got := e.PrintErrorMessage("x", PrintErrorMessageOptions{ESLint: true}); got != "Todo: R\n\n\n\n" {
		t.Errorf("detail: got %q", got)
	}
}

func TestAShortenedFrameWithoutAGutterFallsBackAsUpstreamsRangeErrorDoes(t *testing.T) {
	previous := CodeFrameColumns
	t.Cleanup(func() { CodeFrameColumns = previous })
	CodeFrameColumns = func(string, CodeFramePosition, CodeFramePosition, CodeFrameOptions) (string, error) {
		return "", nil
	}
	loc := &SourceLocation{Start: Position{Line: 40, Column: 0}, End: Position{Line: 52, Column: 1}}
	d := NewCompilerDiagnostic(CompilerDiagnosticOptions{Category: ErrorCategoryRefs, Reason: "R"}).
		WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: loc, Message: Str("m")})
	if got := d.PrintErrorMessage("x", PrintErrorMessageOptions{ESLint: true}); got != "Error: R\n\nm" {
		t.Errorf("got %q", got)
	}
}

func TestInvariantPanicsWithAnInvariantDiagnostic(t *testing.T) {
	err := RecoverCompilerError(func() {
		Invariant(true, InvariantOptions{Reason: "not raised"})
		Invariant(false, InvariantOptions{Reason: "Expected x", Description: Str("d"), Loc: GeneratedSource})
	})
	if err == nil || len(err.Details) != 1 {
		t.Fatalf("got %v", err)
	}
	d := err.Details[0].(*CompilerDiagnostic)
	if d.Category() != ErrorCategoryInvariant || *d.Options.Details[0].Message != "Expected x" || !d.PrimaryLocation().IsGenerated() {
		t.Errorf("got %+v", d.Options)
	}
	if got := err.Error(); got != "Invariant: Expected x. d." {
		t.Errorf("message %q", got)
	}
}

func TestThrowFunctionsSetTheirCategories(t *testing.T) {
	for _, c := range []struct {
		throw func(CompilerErrorDetailOptions)
		want  ErrorCategory
	}{
		{ThrowTodo, ErrorCategoryTodo},
		{ThrowInvalidJS, ErrorCategorySyntax},
		{ThrowInvalidConfig, ErrorCategoryConfig},
		{ThrowInvalidReact, ErrorCategoryRefs},
		{Throw, ErrorCategoryRefs},
	} {
		err := RecoverCompilerError(func() { c.throw(CompilerErrorDetailOptions{Category: ErrorCategoryRefs, Reason: "r"}) })
		if err == nil || err.Details[0].Category() != c.want {
			t.Errorf("got %v, want category %s", err, c.want)
		}
	}
}

func TestPushTurnsAGeneratedLocationIntoNull(t *testing.T) {
	err := NewCompilerError()
	d := err.Push(CompilerErrorDetailOptions{Category: ErrorCategoryTodo, Reason: "r", Loc: GeneratedSource})
	if d.Loc() != nil {
		t.Errorf("loc %v", d.Loc())
	}
}

func TestAnEmptyPrintedMessageIsTheMessageButNotTheString(t *testing.T) {
	err := NewCompilerError()
	err.PushErrorDetail(NewCompilerErrorDetail(CompilerErrorDetailOptions{Category: ErrorCategoryTodo, Reason: "r"}))
	empty := ""
	err.PrintedMessage = &empty
	if err.Error() != "" || err.String() != "Todo: r" {
		t.Errorf("message %q, string %q", err.Error(), err.String())
	}
}

package reactcompiler

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// ErrorSeverity is the severity of a lint rule (CompilerError.ts).
type ErrorSeverity string

const (
	ErrorSeverityError   ErrorSeverity = "Error"
	ErrorSeverityWarning ErrorSeverity = "Warning"
	ErrorSeverityHint    ErrorSeverity = "Hint"
	ErrorSeverityOff     ErrorSeverity = "Off"
)

// ErrorCategory is the kind of a compiler error; each category is reported
// by one lint rule (GetRuleForCategory).
type ErrorCategory string

// The categories in the order of their declaration, which is the order of
// LintRules.
const (
	ErrorCategoryHooks                        ErrorCategory = "Hooks"
	ErrorCategoryCapitalizedCalls             ErrorCategory = "CapitalizedCalls"
	ErrorCategoryStaticComponents             ErrorCategory = "StaticComponents"
	ErrorCategoryUseMemo                      ErrorCategory = "UseMemo"
	ErrorCategoryVoidUseMemo                  ErrorCategory = "VoidUseMemo"
	ErrorCategoryPreserveManualMemo           ErrorCategory = "PreserveManualMemo"
	ErrorCategoryMemoDependencies             ErrorCategory = "MemoDependencies"
	ErrorCategoryIncompatibleLibrary          ErrorCategory = "IncompatibleLibrary"
	ErrorCategoryImmutability                 ErrorCategory = "Immutability"
	ErrorCategoryGlobals                      ErrorCategory = "Globals"
	ErrorCategoryRefs                         ErrorCategory = "Refs"
	ErrorCategoryEffectDependencies           ErrorCategory = "EffectDependencies"
	ErrorCategoryEffectExhaustiveDependencies ErrorCategory = "EffectExhaustiveDependencies"
	ErrorCategoryEffectSetState               ErrorCategory = "EffectSetState"
	ErrorCategoryEffectDerivationsOfState     ErrorCategory = "EffectDerivationsOfState"
	ErrorCategoryErrorBoundaries              ErrorCategory = "ErrorBoundaries"
	ErrorCategoryPurity                       ErrorCategory = "Purity"
	ErrorCategoryRenderSetState               ErrorCategory = "RenderSetState"
	ErrorCategoryInvariant                    ErrorCategory = "Invariant"
	ErrorCategoryTodo                         ErrorCategory = "Todo"
	ErrorCategorySyntax                       ErrorCategory = "Syntax"
	ErrorCategoryUnsupportedSyntax            ErrorCategory = "UnsupportedSyntax"
	ErrorCategoryConfig                       ErrorCategory = "Config"
	ErrorCategoryGating                       ErrorCategory = "Gating"
	ErrorCategorySuppression                  ErrorCategory = "Suppression"
	ErrorCategoryFBT                          ErrorCategory = "FBT"
)

// ErrorCategories lists the categories in declaration order
// (Object.keys(ErrorCategory)).
var ErrorCategories = []ErrorCategory{
	ErrorCategoryHooks, ErrorCategoryCapitalizedCalls, ErrorCategoryStaticComponents, ErrorCategoryUseMemo,
	ErrorCategoryVoidUseMemo, ErrorCategoryPreserveManualMemo, ErrorCategoryMemoDependencies,
	ErrorCategoryIncompatibleLibrary, ErrorCategoryImmutability, ErrorCategoryGlobals, ErrorCategoryRefs,
	ErrorCategoryEffectDependencies, ErrorCategoryEffectExhaustiveDependencies, ErrorCategoryEffectSetState,
	ErrorCategoryEffectDerivationsOfState, ErrorCategoryErrorBoundaries, ErrorCategoryPurity,
	ErrorCategoryRenderSetState, ErrorCategoryInvariant, ErrorCategoryTodo, ErrorCategorySyntax,
	ErrorCategoryUnsupportedSyntax, ErrorCategoryConfig, ErrorCategoryGating, ErrorCategorySuppression,
	ErrorCategoryFBT,
}

// LintRulePreset is the preset of eslint-plugin-react-hooks that enables a
// rule.
type LintRulePreset string

const (
	LintRulePresetRecommended       LintRulePreset = "recommended"
	LintRulePresetRecommendedLatest LintRulePreset = "recommended-latest"
	LintRulePresetOff               LintRulePreset = "off"
)

// LintRule describes the lint rule of a category.
type LintRule struct {
	Category    ErrorCategory
	Severity    ErrorSeverity
	Name        string
	Description string
	Preset      LintRulePreset
}

var lintRules = map[ErrorCategory]LintRule{
	ErrorCategoryCapitalizedCalls: {Severity: ErrorSeverityError, Name: "capitalized-calls",
		Description: "Validates against calling capitalized functions/methods instead of using JSX",
		Preset:      LintRulePresetOff},
	ErrorCategoryConfig: {Severity: ErrorSeverityError, Name: "config",
		Description: "Validates the compiler configuration options",
		Preset:      LintRulePresetRecommended},
	ErrorCategoryEffectDependencies: {Severity: ErrorSeverityError, Name: "memoized-effect-dependencies",
		Description: "Validates that effect dependencies are memoized",
		Preset:      LintRulePresetOff},
	ErrorCategoryEffectExhaustiveDependencies: {Severity: ErrorSeverityError, Name: "exhaustive-effect-dependencies",
		Description: "Validates that effect dependencies are exhaustive and without extraneous values",
		Preset:      LintRulePresetOff},
	ErrorCategoryEffectDerivationsOfState: {Severity: ErrorSeverityError, Name: "no-deriving-state-in-effects",
		Description: "Validates against deriving values from state in an effect",
		Preset:      LintRulePresetOff},
	ErrorCategoryEffectSetState: {Severity: ErrorSeverityError, Name: "set-state-in-effect",
		Description: "Validates against calling setState synchronously in an effect. " +
			"This can indicate non-local derived data, a derived event pattern, or " +
			"improper external data synchronization.",
		Preset: LintRulePresetRecommended},
	ErrorCategoryErrorBoundaries: {Severity: ErrorSeverityError, Name: "error-boundaries",
		Description: "Validates usage of error boundaries instead of try/catch for errors in child components",
		Preset:      LintRulePresetRecommended},
	ErrorCategoryFBT: {Severity: ErrorSeverityError, Name: "fbt",
		Description: "Validates usage of fbt",
		Preset:      LintRulePresetOff},
	ErrorCategoryGating: {Severity: ErrorSeverityError, Name: "gating",
		Description: "Validates configuration of [gating mode](https://react.dev/reference/react-compiler/gating)",
		Preset:      LintRulePresetRecommended},
	ErrorCategoryGlobals: {Severity: ErrorSeverityError, Name: "globals",
		Description: "Validates against assignment/mutation of globals during render, part of ensuring that " +
			"[side effects must render outside of render](https://react.dev/reference/rules/components-and-hooks-must-be-pure#side-effects-must-run-outside-of-render)",
		Preset: LintRulePresetRecommended},
	ErrorCategoryHooks: {Severity: ErrorSeverityError, Name: "hooks",
		Description: "Validates the rules of hooks",
		Preset:      LintRulePresetOff},
	ErrorCategoryImmutability: {Severity: ErrorSeverityError, Name: "immutability",
		Description: "Validates against mutating props, state, and other values that [are immutable](https://react.dev/reference/rules/components-and-hooks-must-be-pure#props-and-state-are-immutable)",
		Preset:      LintRulePresetRecommended},
	ErrorCategoryInvariant: {Severity: ErrorSeverityError, Name: "invariant",
		Description: "Internal invariants",
		Preset:      LintRulePresetOff},
	ErrorCategoryPreserveManualMemo: {Severity: ErrorSeverityError, Name: "preserve-manual-memoization",
		Description: "Validates that existing manual memoized is preserved by the compiler. " +
			"React Compiler will only compile components and hooks if its inference " +
			"[matches or exceeds the existing manual memoization](https://react.dev/learn/react-compiler/introduction#what-should-i-do-about-usememo-usecallback-and-reactmemo)",
		Preset: LintRulePresetRecommended},
	ErrorCategoryPurity: {Severity: ErrorSeverityError, Name: "purity",
		Description: "Validates that [components/hooks are pure](https://react.dev/reference/rules/components-and-hooks-must-be-pure) by checking that they do not call known-impure functions",
		Preset:      LintRulePresetRecommended},
	ErrorCategoryRefs: {Severity: ErrorSeverityError, Name: "refs",
		Description: "Validates correct usage of refs, not reading/writing during render. See the \"pitfalls\" section in [`useRef()` usage](https://react.dev/reference/react/useRef#usage)",
		Preset:      LintRulePresetRecommended},
	ErrorCategoryRenderSetState: {Severity: ErrorSeverityError, Name: "set-state-in-render",
		Description: "Validates against setting state during render, which can trigger additional renders and potential infinite render loops",
		Preset:      LintRulePresetRecommended},
	ErrorCategoryStaticComponents: {Severity: ErrorSeverityError, Name: "static-components",
		Description: "Validates that components are static, not recreated every render. Components that are recreated dynamically can reset state and trigger excessive re-rendering",
		Preset:      LintRulePresetRecommended},
	ErrorCategorySuppression: {Severity: ErrorSeverityError, Name: "rule-suppression",
		Description: "Validates against suppression of other rules",
		Preset:      LintRulePresetOff},
	ErrorCategorySyntax: {Severity: ErrorSeverityError, Name: "syntax",
		Description: "Validates against invalid syntax",
		Preset:      LintRulePresetOff},
	ErrorCategoryTodo: {Severity: ErrorSeverityHint, Name: "todo",
		Description: "Unimplemented features",
		Preset:      LintRulePresetOff},
	ErrorCategoryUnsupportedSyntax: {Severity: ErrorSeverityWarning, Name: "unsupported-syntax",
		Description: "Validates against syntax that we do not plan to support in React Compiler",
		Preset:      LintRulePresetRecommended},
	ErrorCategoryUseMemo: {Severity: ErrorSeverityError, Name: "use-memo",
		Description: "Validates usage of the useMemo() hook against common mistakes. See [`useMemo()` docs](https://react.dev/reference/react/useMemo) for more information.",
		Preset:      LintRulePresetRecommended},
	ErrorCategoryVoidUseMemo: {Severity: ErrorSeverityError, Name: "void-use-memo",
		Description: "Validates that useMemos always return a value and that the result of the useMemo is used by the component/hook. See [`useMemo()` docs](https://react.dev/reference/react/useMemo) for more information.",
		Preset:      LintRulePresetRecommendedLatest},
	ErrorCategoryMemoDependencies: {Severity: ErrorSeverityError, Name: "memo-dependencies",
		Description: "Validates that useMemo() and useCallback() specify comprehensive dependencies without extraneous values. See [`useMemo()` docs](https://react.dev/reference/react/useMemo) for more information.",
		Preset:      LintRulePresetOff},
	ErrorCategoryIncompatibleLibrary: {Severity: ErrorSeverityWarning, Name: "incompatible-library",
		Description: "Validates against usage of libraries which are incompatible with memoization (manual or automatic)",
		Preset:      LintRulePresetRecommended},
}

var ruleNamePattern = regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)

// GetRuleForCategory returns the lint rule that reports a category's
// errors. It panics for a value that is not a category, as upstream's
// assertExhaustive throws.
func GetRuleForCategory(category ErrorCategory) LintRule {
	rule, ok := lintRules[category]
	if !ok {
		panic(fmt.Errorf("Unsupported category %s", category))
	}
	rule.Category = category
	if !ruleNamePattern.MatchString(rule.Name) {
		panic(fmt.Errorf("Invalid rule name, got '%s' but rules must match /^[a-z]+(-[a-z]+)*$/", rule.Name))
	}
	return rule
}

// LintRules lists the rules of all categories in category order.
var LintRules = func() []LintRule {
	rules := make([]LintRule, len(ErrorCategories))
	for i, c := range ErrorCategories {
		rules[i] = GetRuleForCategory(c)
	}
	return rules
}()

// printErrorSummary is CompilerError.ts's printErrorSummary: the heading
// of a category followed by the message.
func printErrorSummary(category ErrorCategory, message string) string {
	var heading string
	switch category {
	case ErrorCategoryCapitalizedCalls, ErrorCategoryConfig, ErrorCategoryEffectDerivationsOfState,
		ErrorCategoryEffectSetState, ErrorCategoryErrorBoundaries, ErrorCategoryFBT, ErrorCategoryGating,
		ErrorCategoryGlobals, ErrorCategoryHooks, ErrorCategoryImmutability, ErrorCategoryPurity,
		ErrorCategoryRefs, ErrorCategoryRenderSetState, ErrorCategoryStaticComponents,
		ErrorCategorySuppression, ErrorCategorySyntax, ErrorCategoryUseMemo, ErrorCategoryVoidUseMemo,
		ErrorCategoryMemoDependencies, ErrorCategoryEffectExhaustiveDependencies:
		heading = "Error"
	case ErrorCategoryEffectDependencies, ErrorCategoryIncompatibleLibrary, ErrorCategoryPreserveManualMemo,
		ErrorCategoryUnsupportedSyntax:
		heading = "Compilation Skipped"
	case ErrorCategoryInvariant:
		heading = "Invariant"
	case ErrorCategoryTodo:
		heading = "Todo"
	default:
		panic(fmt.Errorf("Unhandled category '%s'", category))
	}
	return heading + ": " + message
}

// CompilerSuggestionOperation is the operation of a suggestion.
type CompilerSuggestionOperation int

const (
	CompilerSuggestionInsertBefore CompilerSuggestionOperation = iota
	CompilerSuggestionInsertAfter
	CompilerSuggestionRemove
	CompilerSuggestionReplace
)

// CompilerSuggestion is a fix that the lint rules offer as an ESLint
// suggestion. Range holds offsets into the source; Text is unused for
// CompilerSuggestionRemove.
type CompilerSuggestion struct {
	Op          CompilerSuggestionOperation
	Range       [2]int
	Description string
	Text        string
}

// PrintErrorMessageOptions are the options of printErrorMessage. ESLint
// uses 1-based columns and prints one error at a time.
type PrintErrorMessageOptions struct {
	ESLint bool
}

// CompilerDiagnosticDetailKind is the kind of a CompilerDiagnosticDetail.
type CompilerDiagnosticDetailKind string

const (
	DiagnosticDetailError CompilerDiagnosticDetailKind = "error"
	DiagnosticDetailHint  CompilerDiagnosticDetailKind = "hint"
)

// CompilerDiagnosticDetail is a source of the error (Kind "error", with a
// location and a message that may be null) or a hint (Kind "hint", with a
// message and no location).
type CompilerDiagnosticDetail struct {
	Kind    CompilerDiagnosticDetailKind
	Loc     *SourceLocation
	Message *string
}

// Str returns a pointer to s, for the string fields that allow null.
func Str(s string) *string {
	return &s
}

// CompilerDiagnosticOptions are the fields of a CompilerDiagnostic.
// Description is nil for null; Suggestions is nil for null or undefined.
type CompilerDiagnosticOptions struct {
	Category    ErrorCategory
	Reason      string
	Description *string
	Details     []CompilerDiagnosticDetail
	Suggestions []CompilerSuggestion
}

// CompilerErrorDetailOptions are the fields of a CompilerErrorDetail.
// Description is nil for null or undefined; Loc is nil for null.
type CompilerErrorDetailOptions struct {
	Category    ErrorCategory
	Reason      string
	Description *string
	Loc         *SourceLocation
	Suggestions []CompilerSuggestion
}

// ErrorDetail is a CompilerDiagnostic or a CompilerErrorDetail: an entry of
// CompilerError.Details and the detail of a CompileError event.
type ErrorDetail interface {
	Category() ErrorCategory
	Reason() string
	Description() *string
	Severity() ErrorSeverity
	Suggestions() []CompilerSuggestion
	PrimaryLocation() *SourceLocation
	PrintErrorMessage(source string, options PrintErrorMessageOptions) string
	String() string
}

// CompilerDiagnostic is an error with several details.
type CompilerDiagnostic struct {
	Options CompilerDiagnosticOptions
}

// NewCompilerDiagnostic is CompilerDiagnostic.create: a diagnostic without
// details. Details in options are ignored.
func NewCompilerDiagnostic(options CompilerDiagnosticOptions) *CompilerDiagnostic {
	options.Details = nil
	return &CompilerDiagnostic{Options: options}
}

func (d *CompilerDiagnostic) Category() ErrorCategory           { return d.Options.Category }
func (d *CompilerDiagnostic) Reason() string                    { return d.Options.Reason }
func (d *CompilerDiagnostic) Description() *string              { return d.Options.Description }
func (d *CompilerDiagnostic) Suggestions() []CompilerSuggestion { return d.Options.Suggestions }
func (d *CompilerDiagnostic) Severity() ErrorSeverity {
	return GetRuleForCategory(d.Options.Category).Severity
}

// WithDetails appends details and returns the diagnostic.
func (d *CompilerDiagnostic) WithDetails(details ...CompilerDiagnosticDetail) *CompilerDiagnostic {
	d.Options.Details = append(d.Options.Details, details...)
	return d
}

// PrimaryLocation is the location of the first detail of kind "error", or
// nil.
func (d *CompilerDiagnostic) PrimaryLocation() *SourceLocation {
	for _, detail := range d.Options.Details {
		if detail.Kind == DiagnosticDetailError {
			return detail.Loc
		}
	}
	return nil
}

// PrintErrorMessage is the message of the diagnostic with a code frame for
// each located detail.
func (d *CompilerDiagnostic) PrintErrorMessage(source string, options PrintErrorMessageOptions) string {
	var b strings.Builder
	b.WriteString(printErrorSummary(d.Options.Category, d.Options.Reason))
	if d.Options.Description != nil {
		b.WriteString("\n\n")
		b.WriteString(*d.Options.Description)
		b.WriteString(".")
	}
	for _, detail := range d.Options.Details {
		switch detail.Kind {
		case DiagnosticDetailError:
			loc := detail.Loc
			if loc == nil || loc.IsGenerated() {
				continue
			}
			message := ""
			if detail.Message != nil {
				message = *detail.Message
			}
			codeFrame, ok := printCodeFrame(source, loc, message)
			if !ok {
				codeFrame = message
			}
			b.WriteString("\n\n")
			if loc.Filename != "" {
				b.WriteString(printFilenameLocation(loc, options))
			}
			b.WriteString(codeFrame)
		case DiagnosticDetailHint:
			b.WriteString("\n\n")
			if detail.Message != nil {
				b.WriteString(*detail.Message)
			}
		default:
			panic(fmt.Errorf("Unexpected detail kind %s", detail.Kind))
		}
	}
	return b.String()
}

func printFilenameLocation(loc *SourceLocation, options PrintErrorMessageOptions) string {
	column := loc.Start.Column
	if options.ESLint {
		column++
	}
	return loc.Filename + ":" + strconv.Itoa(loc.Start.Line) + ":" + strconv.Itoa(column) + "\n"
}

// String is the diagnostic's toString().
func (d *CompilerDiagnostic) String() string {
	s := printErrorSummary(d.Options.Category, d.Options.Reason)
	if d.Options.Description != nil {
		s += ". " + *d.Options.Description + "."
	}
	if loc := d.PrimaryLocation(); loc != nil && !loc.IsGenerated() {
		s += " (" + strconv.Itoa(loc.Start.Line) + ":" + strconv.Itoa(loc.Start.Column) + ")"
	}
	return s
}

// CompilerErrorDetail is an error with one location; upstream deprecates
// it in favour of CompilerDiagnostic.
type CompilerErrorDetail struct {
	Options CompilerErrorDetailOptions
}

// NewCompilerErrorDetail returns a detail with the given fields.
func NewCompilerErrorDetail(options CompilerErrorDetailOptions) *CompilerErrorDetail {
	return &CompilerErrorDetail{Options: options}
}

func (d *CompilerErrorDetail) Category() ErrorCategory           { return d.Options.Category }
func (d *CompilerErrorDetail) Reason() string                    { return d.Options.Reason }
func (d *CompilerErrorDetail) Description() *string              { return d.Options.Description }
func (d *CompilerErrorDetail) Suggestions() []CompilerSuggestion { return d.Options.Suggestions }
func (d *CompilerErrorDetail) Loc() *SourceLocation              { return d.Options.Loc }
func (d *CompilerErrorDetail) PrimaryLocation() *SourceLocation  { return d.Options.Loc }
func (d *CompilerErrorDetail) Severity() ErrorSeverity {
	return GetRuleForCategory(d.Options.Category).Severity
}

// PrintErrorMessage is the message of the detail with a code frame of its
// location.
func (d *CompilerErrorDetail) PrintErrorMessage(source string, options PrintErrorMessageOptions) string {
	var b strings.Builder
	b.WriteString(printErrorSummary(d.Options.Category, d.Options.Reason))
	if d.Options.Description != nil {
		b.WriteString("\n\n")
		b.WriteString(*d.Options.Description)
		b.WriteString(".")
	}
	loc := d.Options.Loc
	if loc != nil && !loc.IsGenerated() {
		codeFrame, ok := printCodeFrame(source, loc, d.Options.Reason)
		if !ok {
			codeFrame = ""
		}
		b.WriteString("\n\n")
		if loc.Filename != "" {
			b.WriteString(printFilenameLocation(loc, options))
		}
		b.WriteString(codeFrame)
		b.WriteString("\n\n")
	}
	return b.String()
}

// String is the detail's toString().
func (d *CompilerErrorDetail) String() string {
	s := printErrorSummary(d.Options.Category, d.Options.Reason)
	if d.Options.Description != nil {
		s += ". " + *d.Options.Description + "."
	}
	if loc := d.Options.Loc; loc != nil && !loc.IsGenerated() {
		s += " (" + strconv.Itoa(loc.Start.Line) + ":" + strconv.Itoa(loc.Start.Column) + ")"
	}
	return s
}

// CompilerError aggregates the errors that the compiler finds in a
// function. Upstream throws it; the port panics with it (see the Throw
// functions) and returns it as an error.
type CompilerError struct {
	Details         []ErrorDetail
	DisabledDetails []ErrorDetail
	PrintedMessage  *string
}

// NewCompilerError returns an empty CompilerError.
func NewCompilerError() *CompilerError {
	return &CompilerError{}
}

// Error is the error's message: the printed message if one was set,
// otherwise String().
func (e *CompilerError) Error() string {
	if e.PrintedMessage != nil {
		return *e.PrintedMessage
	}
	return e.String()
}

// MessageIgnoresAssignment makes a CompilerError a
// linter.FixedMessageError: CompilerError's message setter ignores
// assignments, so ESLint's additions to the message of an error thrown by
// a rule leave it unchanged.
func (e *CompilerError) MessageIgnoresAssignment() {}

// ErrorName is the error's name property, which the first line of its
// stack trace starts with.
func (e *CompilerError) ErrorName() string { return "ReactCompilerError" }

// EventKind makes a CompilerError a LoggerEvent without a kind, as
// runReactCompilerImpl logs the error of validateEnvironmentConfig.
func (e *CompilerError) EventKind() string { return "" }

// String is toString(): the printed message if one was set and is not
// empty, otherwise the details' toString() joined by blank lines.
func (e *CompilerError) String() string {
	if e.PrintedMessage != nil && *e.PrintedMessage != "" {
		return *e.PrintedMessage
	}
	parts := make([]string, len(e.Details))
	for i, d := range e.Details {
		parts[i] = d.String()
	}
	return strings.Join(parts, "\n\n")
}

// WithPrintedMessage sets the printed message and returns the error.
func (e *CompilerError) WithPrintedMessage(source string, options PrintErrorMessageOptions) *CompilerError {
	m := e.PrintErrorMessage(source, options)
	e.PrintedMessage = &m
	return e
}

// PrintErrorMessage prints the details. With ESLint and a single detail it
// is that detail's message; otherwise a count followed by each detail's
// message without surrounding white space.
func (e *CompilerError) PrintErrorMessage(source string, options PrintErrorMessageOptions) string {
	if options.ESLint && len(e.Details) == 1 {
		return e.Details[0].PrintErrorMessage(source, options)
	}
	s := "s"
	if len(e.Details) == 1 {
		s = ""
	}
	parts := make([]string, len(e.Details))
	for i, d := range e.Details {
		parts[i] = jsvalue.Trim(d.PrintErrorMessage(source, options))
	}
	return "Found " + strconv.Itoa(len(e.Details)) + " error" + s + ":\n\n" + strings.Join(parts, "\n\n")
}

// Merge appends the details of other.
func (e *CompilerError) Merge(other *CompilerError) {
	e.Details = append(e.Details, other.Details...)
	e.DisabledDetails = append(e.DisabledDetails, other.DisabledDetails...)
}

// PushDiagnostic adds a diagnostic; one whose category's severity is Off
// goes to DisabledDetails.
func (e *CompilerError) PushDiagnostic(d *CompilerDiagnostic) {
	if d.Severity() == ErrorSeverityOff {
		e.DisabledDetails = append(e.DisabledDetails, d)
	} else {
		e.Details = append(e.Details, d)
	}
}

// Push adds a CompilerErrorDetail with the given fields; a generated
// location becomes null.
func (e *CompilerError) Push(options CompilerErrorDetailOptions) *CompilerErrorDetail {
	loc := options.Loc
	if loc.IsGenerated() {
		loc = nil
	}
	return e.PushErrorDetail(NewCompilerErrorDetail(CompilerErrorDetailOptions{
		Category:    options.Category,
		Reason:      options.Reason,
		Description: options.Description,
		Suggestions: options.Suggestions,
		Loc:         loc,
	}))
}

// PushErrorDetail adds a detail; one whose category's severity is Off goes
// to DisabledDetails.
func (e *CompilerError) PushErrorDetail(d *CompilerErrorDetail) *CompilerErrorDetail {
	if d.Severity() == ErrorSeverityOff {
		e.DisabledDetails = append(e.DisabledDetails, d)
	} else {
		e.Details = append(e.Details, d)
	}
	return d
}

// PushDetail adds a CompilerDiagnostic or a CompilerErrorDetail.
func (e *CompilerError) PushDetail(d ErrorDetail) {
	switch d := d.(type) {
	case *CompilerDiagnostic:
		e.PushDiagnostic(d)
	case *CompilerErrorDetail:
		e.PushErrorDetail(d)
	default:
		panic(fmt.Errorf("reactcompiler: unexpected error detail %T", d))
	}
}

// HasAnyErrors reports whether there is a detail.
func (e *CompilerError) HasAnyErrors() bool {
	return len(e.Details) > 0
}

// HasErrors reports whether a detail has severity Error.
func (e *CompilerError) HasErrors() bool {
	for _, d := range e.Details {
		if d.Severity() == ErrorSeverityError {
			return true
		}
	}
	return false
}

// HasWarning reports whether no detail is an Error and at least one is a
// Warning.
func (e *CompilerError) HasWarning() bool {
	res := false
	for _, d := range e.Details {
		switch d.Severity() {
		case ErrorSeverityError:
			return false
		case ErrorSeverityWarning:
			res = true
		}
	}
	return res
}

// HasHints reports whether no detail is an Error or a Warning and at least
// one is a Hint.
func (e *CompilerError) HasHints() bool {
	res := false
	for _, d := range e.Details {
		switch d.Severity() {
		case ErrorSeverityError, ErrorSeverityWarning:
			return false
		case ErrorSeverityHint:
			res = true
		}
	}
	return res
}

// InvariantOptions are the options of Invariant. Message nil means the
// reason.
type InvariantOptions struct {
	Reason      string
	Description *string
	Message     *string
	Loc         *SourceLocation
}

// Invariant is CompilerError.invariant: it panics with a CompilerError of
// category Invariant when cond is false.
func Invariant(cond bool, options InvariantOptions) {
	if cond {
		return
	}
	message := options.Message
	if message == nil {
		message = Str(options.Reason)
	}
	err := NewCompilerError()
	err.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
		Reason:      options.Reason,
		Description: options.Description,
		Category:    ErrorCategoryInvariant,
	}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: options.Loc, Message: message}))
	panic(err)
}

// ThrowDiagnostic panics with a CompilerError holding a diagnostic with the
// given fields.
func ThrowDiagnostic(options CompilerDiagnosticOptions) {
	err := NewCompilerError()
	err.PushDiagnostic(&CompilerDiagnostic{Options: options})
	panic(err)
}

func throwDetail(options CompilerErrorDetailOptions, category ErrorCategory) {
	options.Category = category
	err := NewCompilerError()
	err.PushErrorDetail(NewCompilerErrorDetail(options))
	panic(err)
}

// ThrowTodo panics with a CompilerError holding a Todo detail.
func ThrowTodo(options CompilerErrorDetailOptions) {
	throwDetail(options, ErrorCategoryTodo)
}

// ThrowInvalidJS panics with a CompilerError holding a Syntax detail.
func ThrowInvalidJS(options CompilerErrorDetailOptions) {
	throwDetail(options, ErrorCategorySyntax)
}

// ThrowInvalidConfig panics with a CompilerError holding a Config detail.
func ThrowInvalidConfig(options CompilerErrorDetailOptions) {
	throwDetail(options, ErrorCategoryConfig)
}

// ThrowInvalidReact panics with a CompilerError holding a detail of the
// given category.
func ThrowInvalidReact(options CompilerErrorDetailOptions) {
	throwDetail(options, options.Category)
}

// Throw panics with a CompilerError holding a detail of the given
// category.
func Throw(options CompilerErrorDetailOptions) {
	throwDetail(options, options.Category)
}

// RecoverCompilerError runs fn and returns the CompilerError it panics
// with, as a try/catch of a CompilerError. Other panics continue.
func RecoverCompilerError(fn func()) (err *CompilerError) {
	defer func() {
		if r := recover(); r != nil {
			if ce, ok := r.(*CompilerError); ok {
				err = ce
				return
			}
			panic(r)
		}
	}()
	fn()
	return nil
}

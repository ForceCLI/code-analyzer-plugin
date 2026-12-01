package reactcompiler

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// loweringReasonPatterns match the reasons of the errors that lowering
// raises: every reason in HIR/BuildHIR.ts, HIR/HIRBuilder.ts and
// HIR/HIR.ts, with each ${...} of a template literal matching any text.
var loweringReasonPatterns = []string{
	`there should be only one quasi as we don't support interpolations yet`,
	`\(BuildHIR::lowerAssignment\) Expected private name to appear as a non\-computed property`,
	`\(BuildHIR::lowerExpression\) Handle tagged template where cooked value is different from raw value`,
	`\(BuildHIR::lowerExpression\) Handle tagged template with interpolations`,
	`\(BuildHIR::lowerStatement\) Handle non\-variable initialization in ForStatement`,
	`\(BuildHIR::lowerStatement\) Support ThrowStatement inside of try/catch`,
	`Continue may only refer to a labeled loop`,
	`Could not find binding`,
	`Expected ForIn init to be a variable declaration or lval`,
	`Expected ForOf init to be a variable declaration or lval`,
	`Expected a loop or switch to be in scope`,
	`Expected a loop to be in scope`,
	`Expected a non\-reserved identifier name`,
	`Expected block id to be a non\-negative integer`,
	`Expected declaration id to be a non\-negative integer`,
	`Expected hoisted binding to be a local identifier, not a global`,
	`Expected identifier id to be a non\-negative integer`,
	`Expected instruction id to be a non\-negative integer`,
	`Expected reassignment of globals to enable forceTemporaries`,
	`Expected to find binding for hoisted identifier`,
	`Handle non\-const declarations for hoisting`,
	"Inline `class` declarations are not supported",
	"JavaScript `import` and `export` statements may only appear at the top level of a module",
	`MemberExpression may only appear in an assignment expression`,
	`Mismatched label`,
	`Mismatched loops`,
	`Refinement`,
	`Satisfy type checker`,
	`Support duplicate fbt tags`,
	"Support local variables named `fbt`",
	"TypeScript `namespace` statements may only appear at the top level of a module",
	`Unexpected unknown effect`,
	`Unsupported declaration type for hoisting`,
	`\[HIRBuilder\] Unexpected null block`,
	"`this` is not supported syntax",
	`function declarations must have a name`,
	`unexpected missing block`,
	`.*? already visited!`,
	`\(BuildHIR::lowerAssignment\) Could not find binding for declaration\.`,
	`\(BuildHIR::lowerAssignment\) Expected object property value to be an LVal, got: .*?`,
	`\(BuildHIR::lowerAssignment\) Handle .*? rest element in ObjectPattern`,
	`\(BuildHIR::lowerAssignment\) Handle .*? assignments`,
	`\(BuildHIR::lowerAssignment\) Handle .*? properties in MemberExpression`,
	`\(BuildHIR::lowerAssignment\) Handle .*? properties in ObjectPattern`,
	`\(BuildHIR::lowerAssignment\) Handle TSType in TemplateLiteral\.`,
	`\(BuildHIR::lowerAssignment\) Handle computed properties in ObjectPattern`,
	`\(BuildHIR::lowerExpression\) Expected Expression, got .*? lval in BinaryExpression`,
	`\(BuildHIR::lowerExpression\) Expected Identifier or MemberExpression, got .*? lval in AssignmentExpression`,
	`\(BuildHIR::lowerExpression\) Expected Identifier, got .*? key in ObjectExpression`,
	`\(BuildHIR::lowerExpression\) Found an invalid UpdateExpression without a previously reported error`,
	`\(BuildHIR::lowerExpression\) Handle .*? arguments in CallExpression`,
	`\(BuildHIR::lowerExpression\) Handle .*? attributes in JSXElement`,
	`\(BuildHIR::lowerExpression\) Handle .*? elements in ArrayExpression`,
	`\(BuildHIR::lowerExpression\) Handle .*? expressions`,
	`\(BuildHIR::lowerExpression\) Handle .*? expressions in JSXExpressionContainer within JSXElement`,
	`\(BuildHIR::lowerExpression\) Handle .*? operators in AssignmentExpression`,
	`\(BuildHIR::lowerExpression\) Handle .*? functions in ObjectExpression`,
	`\(BuildHIR::lowerExpression\) Handle .*? properties in ObjectExpression`,
	`\(BuildHIR::lowerExpression\) Handle .*? attribute values in JSXElement`,
	`\(BuildHIR::lowerExpression\) Handle .*? values in ObjectExpression`,
	`\(BuildHIR::lowerExpression\) Handle MetaProperty expressions other than import\.meta`,
	`\(BuildHIR::lowerExpression\) Handle UpdateExpression to variables captured within lambdas\.`,
	`\(BuildHIR::lowerExpression\) Handle UpdateExpression with .*? argument`,
	`\(BuildHIR::lowerExpression\) Pipe operator not supported`,
	`\(BuildHIR::lowerExpression\) Support UpdateExpression where argument is a global`,
	"\\(BuildHIR::lowerExpression\\) Unexpected colon in attribute name `.*?`",
	`\(BuildHIR::lowerExpression\) Unsupported syntax on the left side of an AssignmentExpression`,
	`\(BuildHIR::lowerJsxElement\) Expected Expression but found .*?!`,
	`\(BuildHIR::lowerJsxElement\) Unhandled JsxElement, got: .*?`,
	`\(BuildHIR::lowerJsxElementName\) Handle .*? tags`,
	`\(BuildHIR::lowerMemberExpression\) Expected Expression, got .*? property`,
	`\(BuildHIR::lowerMemberExpression\) Handle .*? property`,
	`\(BuildHIR::lowerStatement\) Handle .*? kinds in VariableDeclaration`,
	`\(BuildHIR::lowerStatement\) Handle TryStatement with a finalizer \('finally'\) clause`,
	`\(BuildHIR::lowerStatement\) Handle TryStatement without a catch clause`,
	`\(BuildHIR::lowerStatement\) Handle empty test in ForStatement`,
	`\(BuildHIR::lowerStatement\) Handle for\-await loops`,
	"\\(BuildHIR::node\\.lowerReorderableExpression\\) Expression type `.*?` cannot be safely reordered",
	`<.*?> tags should be module\-level imports`,
	"Cannot reassign a `const` variable",
	"Expect `const` declaration not to be reassigned",
	`Expected Expression, got .*? in CallExpression \(v8 intrinsics not supported\)\. This error is likely caused by a bug in React Compiler\. Please file an issue`,
	`Expected JSXNamespacedName to have no colons in the namespace or name`,
	"Expected `const` declaration not to be reassigned",
	`Expected a temporary \(unnamed\) identifier`,
	`Expected a valid identifier name`,
	"Expected an expression as the `new` expression receiver \\(v8 intrinsics are not supported\\)",
	"Expected at most one `default` branch in a switch statement, this code should have failed to parse",
	`Expected only one declaration in the init of a ForInStatement, got .*?`,
	`Expected only one declaration in the init of a ForOfStatement, got .*?`,
	`Expected sequence expression to have at least one expression`,
	`Expected variable declaration to be an identifier if no initializer was provided`,
	`Handle .*? parameters`,
	`JavaScript 'with' syntax is not supported`,
	`Only object properties can be deleted`,
	`Support functions with unreachable code that may contain hoisted declarations`,
	`The 'eval' function is not supported`,
	`Throw expressions are not supported`,
	"TypeScript refinement fail: expected 'JsxIdentifier', got `.*?`",
	`Unexpected context variable kind`,
	`Unexpected function body kind`,
	`Unexpected quasi and subexpression lengths in template literal`,
	`expected block .*? to exist`,
}

var loweringReasonRegexp = func() *regexp.Regexp {
	return regexp.MustCompile(`^(?:` + strings.Join(loweringReasonPatterns, "|") + `)$`)
}()

// loweringMessageRegexp matches an ESLint message of the compiler whose
// reason is a lowering reason: the heading of the category, the reason,
// and then the end of the message or a blank line.
var loweringMessageRegexp = func() *regexp.Regexp {
	return regexp.MustCompile(`^(?:Error|Todo|Invariant|Compilation Skipped): (?:` + strings.Join(loweringReasonPatterns, "|") + `)(?:\n|$)`)
}()

// isLoweringReason reports whether a reason is one that lowering raises.
func isLoweringReason(reason string) bool {
	return loweringReasonRegexp.MatchString(reason)
}

// testCompilation records what the pipeline logs for a file: the text of
// each pass of each function, and the events, grouped by the function
// being compiled when they were logged.
type testCompilation struct {
	functions    []*testFunction
	fileEvents   []LoggerEvent
	thrown       any
	optionsError error
	parseError   error
}

type testFunction struct {
	passes []testPass
	events []LoggerEvent
	// codegen is the function that codegen built, nil if it did not run.
	codegen *CodegenFunction
}

type testPass struct {
	kind, name, text string
}

func (c *testCompilation) LogEvent(_ *string, event LoggerEvent) {
	if n := len(c.functions); n > 0 {
		c.functions[n-1].events = append(c.functions[n-1].events, event)
		return
	}
	c.fileEvents = append(c.fileEvents, event)
}

func (c *testCompilation) DebugLogIRs(value CompilerPipelineValue) {
	if value.Kind == "debug" && value.Name == "EnvironmentConfig" || len(c.functions) == 0 {
		c.functions = append(c.functions, &testFunction{})
	}
	fn := c.functions[len(c.functions)-1]
	text := value.Debug
	switch value.Kind {
	case "hir":
		text = printForTest(value.HIR)
	case "reactive":
		text = printReactiveForTest(value.Reactive)
	case "ast":
		text = codegenFunctionJSON(value.Codegen)
		if value.Name == "Codegen" {
			fn.codegen = value.Codegen
		}
	}
	fn.passes = append(fn.passes, testPass{kind: value.Kind, name: value.Name, text: text})
}

func printForTest(fn *HIRFunction) (text string) {
	defer func() {
		if r := recover(); r != nil {
			text = fmt.Sprintf("<printing panicked: %v>", r)
		}
	}()
	return PrintFunctionWithOutlined(fn)
}

func printReactiveForTest(fn *ReactiveFunction) (text string) {
	defer func() {
		if r := recover(); r != nil {
			text = fmt.Sprintf("<printing panicked: %v>", r)
		}
	}()
	return PrintReactiveFunctionWithOutlined(fn)
}

// isComparedDumpKind reports whether the dumps of a kind are compared: the
// HIR, the reactive function and the function that codegen built.
func isComparedDumpKind(kind string) bool {
	return kind == "hir" || kind == "reactive" || kind == "ast"
}

// compileForTest compiles a file with the lint options as the recorder
// record-compiler-ir.js does: without the mayContainReactCode check.
func compileForTest(code, filename string, userOpts any) *testCompilation {
	c := &testCompilation{}
	options, err := ParsePluginOptions(MergeRuleOptions(userOpts))
	if err != nil {
		c.optionsError = err
		return c
	}
	ast, err := babel.Parse(code, filename)
	if err != nil {
		c.parseError = err
		return c
	}
	func() {
		defer func() { c.thrown = recover() }()
		runBabelPlugin(ast, code, filename, options, c)
	}()
	return c
}

// recordedRun is a file of the per-pass recordings of
// generate/record-compiler-ir.js.
type recordedRun struct {
	Name           string             `json:"name"`
	Filename       string             `json:"filename"`
	Options        json.RawMessage    `json:"options"`
	Counters       *recordedCounters  `json:"counters"`
	CompilerParser string             `json:"compilerParser"`
	ParseError     *string            `json:"parseError"`
	Thrown         *string            `json:"thrown"`
	OptionsError   *string            `json:"optionsError"`
	Functions      []recordedFunction `json:"functions"`
	Events         []recordedEvent    `json:"events"`
}

// recordedCounters are the values of the compiler's process-wide counters
// when the recorder started a run. The recorder runs every case in one
// process, so they depend on the runs recorded before.
type recordedCounters struct {
	TypeCounter int64 `json:"typeCounter"`
	NextAnonId  int64 `json:"nextAnonId"`
}

// withRecordedCounters runs fn with the port's process-wide counters set
// to the values the recorder had when it started the run, so that type ids
// and generated shape ids (<generated_N> in the dumps) are allocated from
// the same values. The lock of the rules' cache keeps other compilations
// from advancing the counters meanwhile.
func withRecordedCounters(t *testing.T, rec *recordedRun, fn func()) {
	t.Helper()
	if rec.Counters == nil {
		t.Fatalf("%s: the recording has no counters; record it again with generate/record-compiler-ir.js", rec.Name)
	}
	runCache.Lock()
	defer runCache.Unlock()
	typeCounter.Store(rec.Counters.TypeCounter)
	nextAnonId.Store(rec.Counters.NextAnonId)
	fn()
}

// requireRecordingWithoutUpstreamBugs fails the test unless the dumps in
// dir were recorded with every upstream bug that the port does not
// reproduce removed (record-compiler-ir.js --without-upstream-bugs), since
// the port's passes follow upstream's intended behavior.
func requireRecordingWithoutUpstreamBugs(t *testing.T, dir string) {
	t.Helper()
	var recording struct {
		WithoutUpstreamBugs []string `json:"withoutUpstreamBugs"`
		BabelTypes          string   `json:"babelTypes"`
	}
	data, err := os.ReadFile(filepath.Join(dir, "recording.json"))
	if err == nil {
		err = json.Unmarshal(data, &recording)
	}
	if err != nil {
		t.Fatalf("%s: %v; record the dumps with generate/record-compiler-ir.js --without-upstream-bugs", dir, err)
	}
	removed := map[string]bool{}
	for _, name := range recording.WithoutUpstreamBugs {
		removed[name] = true
	}
	for _, name := range []string{"getFunctionName", "validateIdentifierName", "edgeOrder", "refAccessChangeReset", "outlineJsxRewriteIndex", "objectMethodComputed", "validateSourceLocationsGenerated"} {
		if !removed[name] {
			t.Fatalf("%s was recorded with upstream bug %s; record it with generate/record-compiler-ir.js --without-upstream-bugs", dir, name)
		}
	}
	// The port's builders and predicates are those of the plugin's copy of
	// @babel/types.
	if recording.BabelTypes != "bundled" {
		t.Fatalf("%s was recorded with the installed @babel/types; record it again with generate/record-compiler-ir.js", dir)
	}
}

type recordedFunction struct {
	Loc    *recordedLoc   `json:"loc"`
	Passes []recordedPass `json:"passes"`
}

type recordedPass struct {
	Kind string  `json:"kind"`
	Name string  `json:"name"`
	Text *string `json:"text"`
}

type recordedEvent struct {
	Kind   *string              `json:"kind"`
	FnLoc  *recordedLoc         `json:"fnLoc"`
	Detail *recordedEventDetail `json:"detail"`
	// Data is the exception of a PipelineError event.
	Data *string `json:"data"`
	// The fields of a CompileSuccess event.
	FnName           *string `json:"fnName"`
	MemoSlots        int     `json:"memoSlots"`
	MemoBlocks       int     `json:"memoBlocks"`
	MemoValues       int     `json:"memoValues"`
	PrunedMemoBlocks int     `json:"prunedMemoBlocks"`
	PrunedMemoValues int     `json:"prunedMemoValues"`
}

type recordedEventDetail struct {
	Category        string          `json:"category"`
	Reason          string          `json:"reason"`
	Description     *string         `json:"description"`
	PrimaryLocation *recordedLoc    `json:"primaryLocation"`
	Message         json.RawMessage `json:"message"`
}

type recordedIndexEntry struct {
	Case int    `json:"case"`
	Run  int    `json:"run"`
	File string `json:"file"`
}

func readRecordedRun(t *testing.T, path string) *recordedRun {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var run recordedRun
	if err := json.NewDecoder(z).Decode(&run); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return &run
}

type recordedCases struct {
	Cases []struct {
		Name     string `json:"name"`
		Filename string `json:"filename"`
		Code     string `json:"code"`
		Parser   string `json:"parser"`
		Runs     []struct {
			Options  json.RawMessage       `json:"options"`
			Error    *string               `json:"error"`
			Messages []recordedLintMessage `json:"messages"`
		} `json:"runs"`
	} `json:"cases"`
}

func loadRecordedCases(t *testing.T, path string) *recordedCases {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases recordedCases
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return &cases
}

func isDefaultOptions(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s == "" || s == "[]" || s == "null"
}

func sameRecordedLoc(loc *SourceLocation, rec *recordedLoc) bool {
	if loc == nil || loc.IsGenerated() || rec == nil {
		return false
	}
	return loc.Start.Line == rec.Start.Line && loc.Start.Column == rec.Start.Column &&
		loc.End.Line == rec.End.Line && loc.End.Column == rec.End.Column
}

// sameLoc reports whether two locations have the same start and end.
func sameLoc(a, b *SourceLocation) bool {
	if a == nil || b == nil || a.IsGenerated() || b.IsGenerated() {
		return false
	}
	return a.Start.Line == b.Start.Line && a.Start.Column == b.Start.Column &&
		a.End.Line == b.End.Line && a.End.Column == b.End.Column
}

// hasRecordedPipelineError reports whether the recording has a
// PipelineError event of the same function whose exception has the same
// first line (the rest is the stack).
func hasRecordedPipelineError(recEvents []recordedEvent, event *PipelineErrorEvent) bool {
	for _, e := range recEvents {
		if e.Kind != nil && *e.Kind == "PipelineError" && e.Data != nil && sameRecordedLoc(event.FnLoc, e.FnLoc) &&
			strings.TrimPrefix(firstLine(*e.Data), "Error: ") == strings.TrimPrefix(firstLine(event.Data), "Error: ") {
			return true
		}
	}
	return false
}

func eventFnLoc(event LoggerEvent) *SourceLocation {
	switch e := event.(type) {
	case *CompileErrorEvent:
		return e.FnLoc
	case *CompileSuccessEvent:
		return e.FnLoc
	case *CompileSkipEvent:
		return e.FnLoc
	case *PipelineErrorEvent:
		return e.FnLoc
	case *CompileUnexpectedThrowEvent:
		return e.FnLoc
	}
	return nil
}

// firstDifferentLine describes where two texts first differ.
func firstDifferentLine(got, want string) string {
	g, w := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(g) || i < len(w); i++ {
		var gl, wl string
		if i < len(g) {
			gl = g[i]
		}
		if i < len(w) {
			wl = w[i]
		}
		if gl != wl || i >= len(g) || i >= len(w) {
			return fmt.Sprintf("line %d: got %q, want %q", i+1, gl, wl)
		}
	}
	return "equal"
}

// locationSpansThreeLines reports whether a location spans three or more
// lines, whose code frames differ from upstream's in the marker lines
// (decision 8 of CHECKLIST.md).
func locationSpansThreeLines(loc *SourceLocation) bool {
	return loc != nil && !loc.IsGenerated() && loc.End.Line-loc.Start.Line >= 2
}

var codeFrameMarkerLine = regexp.MustCompile(`(?m)^ *\|[ \t^]*\^[ \t^]*.*$`)

// withoutMarkerLines removes the marker lines of the code frames of a
// message.
func withoutMarkerLines(message string) string {
	return codeFrameMarkerLine.ReplaceAllString(message, "")
}

type passComparison struct {
	runs, functions, passesMatched, eventsMatched, eventsNotComparable, frameDifferences, successesMatched int
	skippedForESLintParseError                                                                             int
	mismatches                                                                                             []string
}

func (c *passComparison) fail(format string, args ...any) {
	c.mismatches = append(c.mismatches, fmt.Sprintf(format, args...))
}

// portedPasses are the names of the HIR, reactive-function and codegen
// dumps that the ported passes log (phase 10 of CHECKLIST.md): those of
// runWithEnvironment up to
// lastPortedPass, in its order, and those that AnalyseFunctions logs for
// each inner function. A function's recorded dumps are compared up to the
// first dump of a pass that is not ported.
var portedPasses = []string{
	"HIR", "PruneMaybeThrows", "DropManualMemoization", "InlineImmediatelyInvokedFunctionExpressions",
	"MergeConsecutiveBlocks", "SSA", "EliminateRedundantPhi", "ConstantPropagation", "InferTypes",
	"OptimizePropsMethodCalls", "AnalyseFunction (inner)", "InferReactiveScopeVariables (invalid scope)",
	"AnalyseFunctions", "InferMutationAliasingEffects", "OptimizeForSSR", "DeadCodeElimination", "InferMutationAliasingRanges",
	"InferReactivePlaces", "RewriteInstructionKindsBasedOnReassignment",
	"InferReactiveScopeVariables", "MemoizeFbtAndMacroOperandsInSameScope", "NameAnonymousFunctions",
	"OutlineFunctions", "AlignMethodCallScopes", "AlignObjectMethodScopes", "PruneUnusedLabelsHIR",
	"AlignReactiveScopesToBlockScopesHIR", "MergeOverlappingReactiveScopesHIR", "BuildReactiveScopeTerminalsHIR",
	"FlattenReactiveLoopsHIR", "FlattenScopesWithHooksOrUseHIR", "PropagateScopeDependenciesHIR",
	"BuildReactiveFunction", "PruneUnusedLabels", "PruneNonEscapingScopes", "PruneNonReactiveDependencies",
	"PruneUnusedScopes", "MergeReactiveScopesThatInvalidateTogether", "PruneAlwaysInvalidatingScopes",
	"PropagateEarlyReturns", "PruneUnusedLValues", "PromoteUsedTemporaries",
	"ExtractScopeDeclarationsFromDestructuring", "StabilizeBlockIds", "RenameVariables", "PruneHoistedContexts",
	"Codegen", "Codegen (outlined)",
}

// lastPortedPass is the last dump that runWithEnvironment logs before the
// passes that are not ported yet. A recorded function whose last dump is
// this one and that did not reach codegen was stopped by a later pass that
// threw. Codegen is the last pass, so every pass is ported.
var lastPortedPass = "Codegen"

// innerFunctionPasses are the dumps of portedPasses that are logged for
// inner functions or outlined functions, out of the order of
// runWithEnvironment.
var innerFunctionPasses = []string{"AnalyseFunction (inner)", "InferReactiveScopeVariables (invalid scope)", "Codegen (outlined)"}

// When REACT_COMPILER_IR_LAST_PASS names a dump of portedPasses, the
// per-pass test compares the dumps only up to that one, as if the passes
// after it were not ported. This is for porting a pass while the passes
// after it are stubs.
func init() {
	last := os.Getenv("REACT_COMPILER_IR_LAST_PASS")
	if last == "" {
		return
	}
	i := slices.Index(portedPasses, last)
	if i < 0 || slices.Contains(innerFunctionPasses, last) {
		panic("REACT_COMPILER_IR_LAST_PASS: " + last + " is not a pass of runWithEnvironment in portedPasses")
	}
	var passes []string
	for j, name := range portedPasses {
		if j <= i || slices.Contains(innerFunctionPasses, name) {
			passes = append(passes, name)
		}
	}
	portedPasses = passes
	lastPortedPass = last
	var reasons []*regexp.Regexp
	for _, r := range portedReasons {
		keep := true
		for _, group := range reactivePassReasons {
			if group.reasons == r {
				keep = group.lastPass != "" && slices.Index(portedPasses, group.lastPass) >= 0
			}
		}
		if keep {
			reasons = append(reasons, r)
		}
	}
	portedReasons = reasons
}

// reactivePassReasons are the reasons of the passes over the reactive
// function, each group with the last dump of its passes: with
// REACT_COMPILER_IR_LAST_PASS, the reasons of a group whose dump is not
// compared are not compared either. ValidatePreservedManualMemoization
// logs no dump, so its reasons are compared only without
// REACT_COMPILER_IR_LAST_PASS.
var reactivePassReasons = []struct {
	lastPass string
	reasons  *regexp.Regexp
}{
	{"PruneUnusedLabels", reactiveFunctionReasons},
	{"PruneUnusedScopes", reactivePruningReasons},
	{"PropagateEarlyReturns", reactiveScopeMergingReasons},
	{"PruneHoistedContexts", reactiveRenamingReasons},
	{"", preservedManualMemoizationReasons},
	{"Codegen", codegenReasons},
}

func isPortedPass(name string) bool {
	return slices.Contains(portedPasses, name)
}

// portedReasons match the reasons of the errors that the passes after
// lowering raise, up to the last ported pass.
var portedReasons = []*regexp.Regexp{memoValidationReasons, voidUseMemoLoggedReasons, inlineIIFEReasons, ssaAndConstantPropagationReasons, inferTypesReasons, hooksAndCapitalizedCallsReasons, inferenceReasons,
	localsAndFreezingReasons, refAccessReasons, setStateReasons, derivedComputationsInEffectsExpReasons,
	errorBoundariesAndStaticComponentsReasons, reactivePlacesAndExhaustiveDependenciesReasons,
	outliningReasons, reactiveScopeTerminalReasons, scopeDependencyReasons, reactiveFunctionReasons,
	reactivePruningReasons, reactiveScopeMergingReasons, reactiveRenamingReasons, preservedManualMemoizationReasons,
	codegenReasons, programReasons}

// isPortedReason reports whether a reason is one that the ported passes
// raise.
func isPortedReason(reason string) bool {
	if isLoweringReason(reason) {
		return true
	}
	for _, r := range portedReasons {
		if r.MatchString(reason) {
			return true
		}
	}
	return false
}

func compareRecordedRun(t *testing.T, c *passComparison, label, code string, rec *recordedRun) {
	var got *testCompilation
	// A run with options (a fixture's pragma) gives them as the rules'
	// options.
	var userOpts any
	if !isDefaultOptions(rec.Options) {
		if opts, ok := decodeOrdered(t, string(rec.Options)).([]any); ok && len(opts) > 0 {
			userOpts = opts[0]
		}
	}
	withRecordedCounters(t, rec, func() { got = compileForTest(code, rec.Filename, userOpts) })
	if rec.OptionsError != nil || got.optionsError != nil {
		have := ""
		if got.optionsError != nil {
			have = got.optionsError.Error()
		}
		if rec.OptionsError == nil || firstLine(have) != firstLine(*rec.OptionsError) {
			c.fail("%s: options error %q, recorded %v", label, have, rec.OptionsError)
		}
		return
	}
	if rec.ParseError != nil || got.parseError != nil {
		if (rec.ParseError != nil) != (got.parseError != nil) {
			c.fail("%s: parse error: recorded %v, port %v", label, rec.ParseError != nil, got.parseError)
		}
		return
	}
	c.runs++
	if len(got.functions) != len(rec.Functions) {
		c.fail("%s: %d functions compiled, recorded %d (port thrown: %v)", label, len(got.functions), len(rec.Functions), got.thrown)
	}
	for i := 0; i < len(got.functions) && i < len(rec.Functions); i++ {
		c.functions++
		fnLabel := fmt.Sprintf("%s fn %d", label, i)
		fn, recFn := got.functions[i], rec.Functions[i]
		compareFunctionPasses(c, fnLabel, fn, recFn)
		compareFunctionEvents(c, fnLabel, code, fn, recFn, rec.Events)
	}
	compareLoggedEvents(c, label, code, got, rec)
}

// compareLoggedEvents compares, in order, the CompileError events that
// belong to no compiled function: those without a function location (the
// errors that a pass passes to env.logErrors, such as ValidateUseMemo's
// VoidUseMemo errors, which are not dropped when a later pass throws, and
// the program's errors, such as a blocklisted import), and those of
// functions that the entry point did not compile (an invalid dynamic
// gating directive).
func compareLoggedEvents(c *passComparison, label, code string, got *testCompilation, rec *recordedRun) {
	// The location of each compiled function is that of its first event,
	// as compareFunctionEvents takes it.
	var functionLocs []*SourceLocation
	for _, fn := range got.functions {
		for _, e := range fn.events {
			if loc := eventFnLoc(e); loc != nil {
				functionLocs = append(functionLocs, loc)
				break
			}
		}
	}
	var want []*recordedEventDetail
	for _, e := range rec.Events {
		if e.Kind == nil || *e.Kind != "CompileError" || e.Detail == nil || !isPortedReason(e.Detail.Reason) {
			continue
		}
		if !slices.ContainsFunc(functionLocs, func(loc *SourceLocation) bool { return sameRecordedLoc(loc, e.FnLoc) }) {
			want = append(want, e.Detail)
		}
	}
	var have []ErrorDetail
	collect := func(events []LoggerEvent) {
		for _, e := range events {
			ce, ok := e.(*CompileErrorEvent)
			if !ok || !isPortedReason(ce.Detail.Reason()) {
				continue
			}
			if !slices.ContainsFunc(functionLocs, func(loc *SourceLocation) bool { return sameLoc(loc, ce.FnLoc) }) {
				have = append(have, ce.Detail)
			}
		}
	}
	collect(got.fileEvents)
	for _, fn := range got.functions {
		collect(fn.events)
	}
	compareErrorDetails(c, label, code, have, want)
}

// compareErrorDetails compares the port's error details with the recorded
// ones: category, reason and the message the rules report.
func compareErrorDetails(c *passComparison, label, code string, have []ErrorDetail, want []*recordedEventDetail) {
	if len(have) != len(want) {
		c.fail("%s: %d errors, recorded %d (%s)", label, len(have), len(want), describeDetails(have, want))
		return
	}
	for i := range have {
		h, w := have[i], want[i]
		if string(h.Category()) != w.Category || h.Reason() != w.Reason {
			c.fail("%s: error %d is %s %q, recorded %s %q", label, i, h.Category(), h.Reason(), w.Category, w.Reason)
			continue
		}
		var wantMessage string
		if json.Unmarshal(w.Message, &wantMessage) != nil {
			continue
		}
		gotMessage := h.PrintErrorMessage(code, PrintErrorMessageOptions{ESLint: true})
		switch {
		case gotMessage == wantMessage:
			c.eventsMatched++
		case locationSpansThreeLines(h.PrimaryLocation()) && withoutMarkerLines(gotMessage) == withoutMarkerLines(wantMessage):
			c.eventsMatched++
			c.frameDifferences++
		default:
			c.fail("%s: message of %q differs at %s", label, h.Reason(), firstDifferentLine(gotMessage, wantMessage))
		}
	}
}

// compareFunctionPasses compares the HIR and reactive-function dumps of a
// function in order: the
// port's dumps must be the recorded ones up to the last ported pass, or up
// to the pass after which upstream threw.
func compareFunctionPasses(c *passComparison, label string, fn *testFunction, recFn recordedFunction) {
	var have []testPass
	for _, p := range fn.passes {
		if !isComparedDumpKind(p.kind) {
			continue
		}
		if !isPortedPass(p.name) {
			break
		}
		have = append(have, p)
	}
	var want []recordedPass
	for _, p := range recFn.Passes {
		if !isComparedDumpKind(p.Kind) {
			continue
		}
		if !isPortedPass(p.Name) {
			break
		}
		want = append(want, p)
	}
	for k := 0; k < len(have) || k < len(want); k++ {
		switch {
		case k >= len(want):
			c.fail("%s: the port logs pass %s, which upstream did not reach", label, have[k].name)
			return
		case k >= len(have):
			c.fail("%s: the port stops before pass %s", label, want[k].Name)
			return
		case have[k].name != want[k].Name:
			c.fail("%s: pass %d is %s, recorded %s", label, k, have[k].name, want[k].Name)
			return
		case want[k].Text != nil && *want[k].Text == have[k].text:
			c.passesMatched++
		default:
			text := ""
			if want[k].Text != nil {
				text = *want[k].Text
			}
			c.fail("%s: pass %s differs at %s", label, have[k].name, firstDifferentLine(have[k].text, text))
		}
	}
}

func findRecordedPass(passes []recordedPass, name string) *string {
	for _, p := range passes {
		if p.Name == name && p.Text != nil {
			return p.Text
		}
	}
	return nil
}

func findTestPass(passes []testPass, name string) *string {
	for _, p := range passes {
		if p.name == name {
			return &p.text
		}
	}
	return nil
}

// compareFunctionEvents compares the CompileError events of a function
// that the ported passes raise:
//
//   - if the recorded function reached Codegen, the recorded events whose
//     reason is one of the ported passes';
//   - if the recorded function has no HIR dump (lowering threw) or its last
//     dump is that of a ported pass, a ported pass threw upstream, and all
//     its recorded events;
//   - otherwise a later pass threw, which dropped the errors that the
//     ported passes recorded, and the function is not compared.
func compareFunctionEvents(c *passComparison, label, code string, fn *testFunction, recFn recordedFunction, recEvents []recordedEvent) {
	var fnLoc *SourceLocation
	for _, e := range fn.events {
		if loc := eventFnLoc(e); loc != nil {
			fnLoc = loc
			break
		}
	}
	reachedCodegen, last := false, ""
	for _, p := range recFn.Passes {
		if isComparedDumpKind(p.Kind) {
			last = p.Name
		}
		if p.Name == "Codegen" {
			reachedCodegen = true
		}
	}
	all := false
	switch {
	case reachedCodegen:
		// With codegen ported every pass that raises errors is, unless
		// REACT_COMPILER_IR_LAST_PASS names an earlier one.
		all = isPortedPass("Codegen")
	case last == "" || (isPortedPass(last) && last != lastPortedPass):
		all = true
	default:
		c.eventsNotComparable++
		return
	}
	matches := func(reason string) bool { return all || isPortedReason(reason) }
	var want []*recordedEventDetail
	for _, e := range recEvents {
		if e.Kind == nil || *e.Kind != "CompileError" || e.Detail == nil || !sameRecordedLoc(fnLoc, e.FnLoc) {
			continue
		}
		if matches(e.Detail.Reason) {
			want = append(want, e.Detail)
		}
	}
	var have []ErrorDetail
	for _, e := range fn.events {
		if ce, ok := e.(*CompileErrorEvent); ok && ce.FnLoc != nil && sameLoc(ce.FnLoc, fnLoc) && matches(ce.Detail.Reason()) {
			have = append(have, ce.Detail)
		}
		if pe, ok := e.(*PipelineErrorEvent); ok && !hasRecordedPipelineError(recEvents, pe) {
			c.fail("%s: the port raised a PipelineError: %s", label, firstLine(pe.Data))
		}
	}
	compareErrorDetails(c, label, code, have, want)
	if reachedCodegen && isPortedPass("Codegen") {
		compareCompileSuccess(c, label, fn, fnLoc, recEvents)
	}
}

// compareCompileSuccess compares the CompileSuccess event of a function,
// whose numbers of memo slots, blocks and values codegen gives, with the
// recorded one.
func compareCompileSuccess(c *passComparison, label string, fn *testFunction, fnLoc *SourceLocation, recEvents []recordedEvent) {
	describe := func(name *string, slots, blocks, values, prunedBlocks, prunedValues int) string {
		n := "null"
		if name != nil {
			n = *name
		}
		return fmt.Sprintf("%s slots %d blocks %d values %d pruned blocks %d pruned values %d", n, slots, blocks, values, prunedBlocks, prunedValues)
	}
	var have []string
	var names []*string
	for _, e := range fn.events {
		if s, ok := e.(*CompileSuccessEvent); ok {
			have = append(have, describe(s.FnName, s.MemoSlots, s.MemoBlocks, s.MemoValues, s.PrunedMemoBlocks, s.PrunedMemoValues))
			names = append(names, s.FnName)
		}
	}
	// An outlined function that the client and ssr output modes compile
	// has the location of the function it was outlined from, so the
	// recorded events of that location are told apart by name.
	sameName := func(name *string) bool {
		if len(names) == 0 {
			return true
		}
		for _, n := range names {
			if (n == nil) == (name == nil) && (n == nil || *n == *name) {
				return true
			}
		}
		return false
	}
	var want []string
	for _, e := range recEvents {
		if e.Kind != nil && *e.Kind == "CompileSuccess" && sameRecordedLoc(fnLoc, e.FnLoc) && sameName(e.FnName) {
			want = append(want, describe(e.FnName, e.MemoSlots, e.MemoBlocks, e.MemoValues, e.PrunedMemoBlocks, e.PrunedMemoValues))
		}
	}
	if strings.Join(have, "\n") != strings.Join(want, "\n") {
		c.fail("%s: CompileSuccess %q, recorded %q", label, have, want)
		return
	}
	c.successesMatched += len(have)
}

func describeDetails(have []ErrorDetail, want []*recordedEventDetail) string {
	var h, w []string
	for _, d := range have {
		h = append(h, d.Reason())
	}
	for _, d := range want {
		w = append(w, d.Reason)
	}
	return fmt.Sprintf("port %q, recorded %q", h, w)
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// recordedCaseFiles are the files of recorded cases in testdata, without
// the .json extension: the compiler's fixtures, the plugin's tests, and
// the cases written for this port (testdata/cases).
var recordedCaseFiles = []string{"fixtures", "plugin-tests", "port-cases"}

func TestPipeline_matches_the_recorded_dumps_and_errors_of_the_ported_passes(t *testing.T) {
	dir := os.Getenv("REACT_COMPILER_IR_DUMPS")
	if dir == "" {
		t.Skip("REACT_COMPILER_IR_DUMPS does not name the folder of the dumps of generate/record-compiler-ir.js")
	}
	requireRecordingWithoutUpstreamBugs(t, dir)
	c := &passComparison{}
	for _, base := range recordedCaseFiles {
		comparePipelineCases(t, c, filepath.Join("testdata", base+".json"), filepath.Join(dir, base))
	}
	reportPassComparison(t, c)
}

// comparePipelineCases compares the port with the recorded dumps and
// errors of every run of a cases file; dumpsDir is the folder of its
// recording (<dumps>/<base>).
func comparePipelineCases(t *testing.T, c *passComparison, casesPath, dumpsDir string) {
	t.Helper()
	cases := loadRecordedCases(t, casesPath)
	indexData, err := os.ReadFile(filepath.Join(dumpsDir, "index.json"))
	if err != nil {
		t.Fatalf("%v; record the dumps of %s with generate/record-compiler-ir.js", err, casesPath)
	}
	var index []recordedIndexEntry
	if err := json.Unmarshal(indexData, &index); err != nil {
		t.Fatal(err)
	}
	base := strings.TrimSuffix(filepath.Base(casesPath), ".json")
	for _, entry := range index {
		rec := readRecordedRun(t, filepath.Join(dumpsDir, entry.File))
		// The rules never run on a file that ESLint's parser rejects,
		// such as the fixtures in Flow syntax that @babel/eslint-parser
		// cannot read, so the compiler's result on it does not matter.
		if eslintRejects(cases.Cases[entry.Case].Runs[entry.Run].Messages) {
			c.skippedForESLintParseError++
			continue
		}
		code := cases.Cases[entry.Case].Code
		compareRecordedRun(t, c, fmt.Sprintf("%s/%s (%s)", base, entry.File, rec.Name), code, rec)
	}
}

func reportPassComparison(t *testing.T, c *passComparison) {
	t.Helper()
	t.Logf("%d runs skipped because ESLint's parser rejects the file", c.skippedForESLintParseError)
	t.Logf("%d runs, %d functions, %d passes equal, %d errors equal (%d with a code-frame difference of decision 8), %d CompileSuccess events equal, %d functions whose recorded errors a later pass replaced",
		c.runs, c.functions, c.passesMatched, c.eventsMatched, c.frameDifferences, c.successesMatched, c.eventsNotComparable)
	if len(c.mismatches) > 0 {
		shown := c.mismatches
		if len(shown) > 40 && os.Getenv("REACT_COMPILER_IR_ALL_MISMATCHES") == "" {
			shown = shown[:40]
		}
		t.Errorf("%d mismatches; the first ones:\n%s", len(c.mismatches), strings.Join(shown, "\n"))
	}
}

func eslintRejects(messages []recordedLintMessage) bool {
	for _, m := range messages {
		if m.Fatal {
			return true
		}
	}
	return false
}

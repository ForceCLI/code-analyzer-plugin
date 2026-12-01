package reactcompiler

import (
	"fmt"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is Entrypoint/Program.ts and Entrypoint/Suppression.ts.
// applyCompiledFunctions, which replaces the compiled functions in the
// program (with the gating of Gating.ts) and adds their imports
// (addImportsToProgram of Imports.ts), is not ported: it runs only in the
// client and ssr output modes, after the last function is compiled, and
// logs no event, so its changes to the program reach no rule; an
// exception it throws leaves the events already logged.

// CompilerPass is what the Babel plugin gives compileProgram. Logger is
// the logger that RunReactCompiler.ts installs in the options
// (options.logger), which replaces the value that Opts.Logger holds.
type CompilerPass struct {
	Opts     *PluginOptions
	Logger   Logger
	Filename *string
	// Comments are the comments of the File node (file.ast.comments).
	Comments []*babel.Node
	Code     *string
}

var (
	optInDirectives          = map[string]bool{"use forget": true, "use memo": true}
	optOutDirectives         = map[string]bool{"use no forget": true, "use no memo": true}
	dynamicGatingDirectiveRe = regexp.MustCompile(`^use memo if\(([^\)]*)\)$`)
)

func directiveValue(directive *babel.Node) string {
	return directive.Child("value").Str("value")
}

// tryFindDirectiveEnablingMemoization returns the opt-in directive, or nil,
// or the CompilerError of an invalid dynamic gating directive.
func tryFindDirectiveEnablingMemoization(directives []*babel.Node, opts *PluginOptions) (*babel.Node, *CompilerError) {
	for _, directive := range directives {
		if optInDirectives[directiveValue(directive)] {
			return directive, nil
		}
	}
	gating, err := findDirectivesDynamicGating(directives, opts)
	if err != nil {
		return nil, err
	}
	if gating != nil {
		return gating.directive, nil
	}
	return nil, nil
}

// findDirectiveDisablingMemoization returns the opt-out directive, or nil.
func findDirectiveDisablingMemoization(directives []*babel.Node, opts *PluginOptions) *babel.Node {
	if opts.CustomOptOutDirectives != nil {
		for _, directive := range directives {
			for _, custom := range *opts.CustomOptOutDirectives {
				if custom == directiveValue(directive) {
					return directive
				}
			}
		}
		return nil
	}
	for _, directive := range directives {
		if optOutDirectives[directiveValue(directive)] {
			return directive
		}
	}
	return nil
}

type dynamicGatingDirective struct {
	gating    ExternalFunction
	directive *babel.Node
}

func findDirectivesDynamicGating(directives []*babel.Node, opts *PluginOptions) (*dynamicGatingDirective, *CompilerError) {
	if opts.DynamicGating == nil {
		return nil, nil
	}
	errors := NewCompilerError()
	type match struct {
		directive *babel.Node
		match     string
	}
	var result []match
	for _, directive := range directives {
		maybeMatch := dynamicGatingDirectiveRe.FindStringSubmatch(directiveValue(directive))
		if maybeMatch == nil {
			continue
		}
		if babel.IsValidIdentifier(maybeMatch[1]) {
			result = append(result, match{directive, maybeMatch[1]})
		} else {
			errors.Push(CompilerErrorDetailOptions{
				Reason:      "Dynamic gating directive is not a valid JavaScript identifier",
				Description: Str("Found '" + directiveValue(directive) + "'"),
				Category:    ErrorCategoryGating,
				Loc:         LocOf(directive),
			})
		}
	}
	if errors.HasAnyErrors() {
		return nil, errors
	}
	if len(result) > 1 {
		names := make([]string, len(result))
		for i, r := range result {
			names[i] = directiveValue(r.directive)
		}
		err := NewCompilerError()
		err.Push(CompilerErrorDetailOptions{
			Reason:      "Multiple dynamic gating directives found",
			Description: Str("Expected a single directive but found [" + strings.Join(names, ", ") + "]"),
			Category:    ErrorCategoryGating,
			Loc:         LocOf(result[0].directive),
		})
		return nil, err
	}
	if len(result) == 1 {
		return &dynamicGatingDirective{
			gating:    ExternalFunction{Source: opts.DynamicGating.Source, ImportSpecifierName: result[0].match},
			directive: result[0].directive,
		}, nil
	}
	return nil, nil
}

// compileFunctionError is the value that a compilation of a function
// throws or returns: a *CompilerError, or the value of a panic that is not
// one (a JavaScript exception upstream).
type compileFunctionError struct {
	compilerError *CompilerError
	other         any
	stack         []byte
}

func programIsError(err compileFunctionError) bool {
	return err.compilerError == nil || err.compilerError.HasErrors()
}

func isConfigError(err compileFunctionError) bool {
	if err.compilerError == nil {
		return false
	}
	for _, detail := range err.compilerError.Details {
		if detail.Category() == ErrorCategoryConfig {
			return true
		}
	}
	return false
}

// errorContext is what logError and handleError read of the program
// context or the compiler pass: the options, the logger and the filename.
type errorContext struct {
	opts     *PluginOptions
	logger   Logger
	filename *string
}

func (p *ProgramContext) errorContext() errorContext {
	return errorContext{opts: p.Opts, logger: p.Logger, filename: p.Filename}
}

func (pass *CompilerPass) errorContext() errorContext {
	return errorContext{opts: pass.Opts, logger: pass.Logger, filename: pass.Filename}
}

// logError logs a CompileError event for each detail of a CompilerError,
// or a PipelineError event for another exception.
func logError(err compileFunctionError, context errorContext, fnLoc *SourceLocation) {
	if context.logger == nil {
		return
	}
	if err.compilerError != nil {
		for _, detail := range err.compilerError.Details {
			context.logger.LogEvent(context.filename, &CompileErrorEvent{FnLoc: fnLoc, Detail: detail})
		}
		return
	}
	data := fmt.Sprint(err.other)
	if len(err.stack) > 0 {
		data += "\n" + string(err.stack)
	}
	context.logger.LogEvent(context.filename, &PipelineErrorEvent{FnLoc: fnLoc, Data: data})
}

// handleError logs the error and throws it again (panics) when the
// panicThreshold option asks for it or when it is a Config error.
func handleError(err compileFunctionError, context errorContext, fnLoc *SourceLocation) {
	logError(err, context, fnLoc)
	threshold := context.opts.PanicThreshold
	if threshold == "all_errors" || threshold == "critical_errors" && programIsError(err) || isConfigError(err) {
		if err.compilerError != nil {
			panic(err.compilerError)
		}
		panic(err.other)
	}
}

var defaultESLintSuppressions = []any{"react-hooks/exhaustive-deps", "react-hooks/rules-of-hooks"}

func isFilePartOfSources(sources any, filename string) bool {
	switch s := sources.(type) {
	case SourcesFunc:
		return s(filename)
	case func(string) bool:
		return s(filename)
	}
	for _, prefix := range programIterate(sources) {
		if strings.Contains(filename, jsvalue.ToString(prefix)) {
			return true
		}
	}
	return false
}

// programIterate is the values of for...of over an array or a string; it
// panics with the TypeError that for...of throws for other values.
func programIterate(v any) []any {
	switch v := v.(type) {
	case []any:
		return v
	case []string:
		out := make([]any, len(v))
		for i, s := range v {
			out[i] = s
		}
		return out
	case string:
		var out []any
		for _, r := range v {
			out = append(out, string(r))
		}
		return out
	}
	panic(fmt.Errorf("TypeError: %s is not iterable", jsvalue.ToString(v)))
}

// suppressionRuleNames is the eslintSuppressionRules option as
// findProgramSuppressions reads it (ruleNames.length, ruleNames.join).
// An empty string has length 0; another value that is not an array has
// no join method, and upstream throws a TypeError.
func suppressionRuleNames(v any) []any {
	switch v := v.(type) {
	case []any:
		return append([]any{}, v...)
	case []string:
		return programIterate(v)
	case string:
		if v == "" {
			return []any{}
		}
	}
	panic(fmt.Errorf("TypeError: ruleNames.join is not a function"))
}

// CompileProgram is compileProgram: it finds the components and hooks of
// the program and compiles each one, logging the events. A panic leaves
// it for the errors that upstream throws out of the Babel plugin.
func CompileProgram(program *babel.NodePath, pass *CompilerPass) {
	if shouldSkipCompilation(program, pass) {
		return
	}
	if restrictedImportsErr := validateRestrictedImports(program, pass.Opts.Environment); restrictedImportsErr != nil {
		handleError(compileFunctionError{compilerError: restrictedImportsErr}, pass.errorContext(), nil)
		return
	}
	// With the validation of hooks and of exhaustive memoization
	// dependencies on, the compiler does not look for ESLint suppressions.
	var ruleNames []any
	if !(pass.Opts.Environment.ValidateExhaustiveMemoizationDependencies && pass.Opts.Environment.ValidateHooksUsage) {
		if jsvalue.IsNullish(pass.Opts.EslintSuppressionRules) {
			ruleNames = defaultESLintSuppressions
		} else {
			ruleNames = suppressionRuleNames(pass.Opts.EslintSuppressionRules)
		}
	}
	suppressions := findProgramSuppressions(pass.Comments, ruleNames, programTruthy(pass.Opts.FlowSuppressions))
	programContext := NewProgramContext(ProgramContextOptions{
		Program:              program,
		Opts:                 pass.Opts,
		Logger:               pass.Logger,
		Filename:             pass.Filename,
		Code:                 pass.Code,
		Suppressions:         suppressions,
		HasModuleScopeOptOut: findDirectiveDisablingMemoization(program.Node.Children("directives"), pass.Opts) != nil,
	})

	queue := findFunctionsToCompile(program, pass, programContext)
	compiledFns := 0

	var outputMode CompilerOutputMode
	switch {
	case !jsvalue.IsNullish(pass.Opts.OutputMode):
		outputMode = CompilerOutputMode(jsvalue.ToString(pass.Opts.OutputMode))
	case programTruthy(pass.Opts.NoEmit):
		outputMode = OutputModeLint
	default:
		outputMode = OutputModeClient
	}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		compiled := processFn(current.fn, current.fnType, programContext, outputMode)
		if compiled == nil {
			continue
		}
		for _, outlined := range compiled.Outlined {
			Invariant(len(outlined.Fn.Outlined) == 0, InvariantOptions{Reason: "Unexpected nested outlined functions", Loc: outlined.Fn.Loc})
			fn := insertNewOutlinedFunctionNode(program, current.fn, outlined.Fn)
			fn.Skip()
			programContext.AlreadyCompiled.Add(fn.Node)
			if outlined.Type != "" {
				queue = append(queue, compileSource{fn: fn, fnType: outlined.Type})
			}
		}
		compiledFns++
	}

	if programContext.HasModuleScopeOptOut {
		if compiledFns > 0 {
			err := NewCompilerError()
			err.PushErrorDetail(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "Unexpected compiled functions when module scope opt-out is present",
				Category: ErrorCategoryInvariant,
				Loc:      nil,
			}))
			handleError(compileFunctionError{compilerError: err}, programContext.errorContext(), nil)
		}
		return
	}
	// applyCompiledFunctions is not ported; see the top of this file.
}

// newFunctionDeclaration is the FunctionDeclaration object that
// insertNewOutlinedFunctionNode builds: not a builder's node, so without
// validation, and with the original function's location.
func newFunctionDeclaration(originalFn *babel.NodePath, compiledFn *CodegenFunction) *babel.Node {
	var id any
	if compiledFn.Id != nil {
		id = compiledFn.Id
	}
	return &babel.Node{
		Type: "FunctionDeclaration",
		Loc:  originalFn.Node.Loc,
		Props: []babel.Prop{
			{Key: "id", Value: id},
			{Key: "async", Value: compiledFn.Async},
			{Key: "generator", Value: compiledFn.Generator},
			{Key: "params", Value: compiledFn.Params},
			{Key: "body", Value: compiledFn.Body},
		},
	}
}

// insertNewOutlinedFunctionNode puts an outlined function into the
// program: after the original function when that is a declaration
// (path.insertAfter), at the end of the program's body otherwise
// (program.pushContainer), and returns its path.
func insertNewOutlinedFunctionNode(program, originalFn *babel.NodePath, compiledFn *CodegenFunction) *babel.NodePath {
	switch originalFn.Type {
	case "FunctionDeclaration":
		return insertStatementAfter(originalFn, newFunctionDeclaration(originalFn, compiledFn))
	case "ArrowFunctionExpression", "FunctionExpression":
		// The node inserted is a FunctionDeclaration, so upstream's
		// invariant that it is one always holds.
		return insertIntoList(program, "body", len(program.Node.Children("body")), newFunctionDeclaration(originalFn, compiledFn))
	}
	panic(fmt.Errorf("Inserting unhandled function: [object Object]"))
}

// insertStatementAfter is path.insertAfter([node]) of @babel/traverse for
// the paths that a function declaration can have: in a list (a program,
// block or switch case body), or the declaration of an export or the body
// of a labeled statement, where the node goes after the parent.
func insertStatementAfter(path *babel.NodePath, node *babel.Node) *babel.NodePath {
	parentPath := path.ParentPath
	if parentPath.Is("ExpressionStatement") || parentPath.Is("LabeledStatement") || parentPath.Is("ExportNamedDeclaration") ||
		parentPath.Is("ExportDefaultDeclaration") && path.Is("Declaration") {
		return insertStatementAfter(parentPath, node)
	}
	if path.InList() {
		return insertIntoList(parentPath, path.ListKey, path.Index+1, node)
	}
	// A function declaration that is the body of an if statement or loop
	// (sloppy-mode scripts only): Babel puts it and the new node in a block.
	panic(fmt.Errorf("insertAfter of a function declaration outside a list is not ported"))
}

// insertIntoList puts node into the list listKey of the node at
// parentPath at index and returns its path, as _containerInsert does: the
// paths of the list's elements are set up again with their new indexes
// (updateSiblingKeys), and the new path gets its scope (setScope).
func insertIntoList(parentPath *babel.NodePath, listKey string, index int, node *babel.Node) *babel.NodePath {
	list := parentPath.Node.Children(listKey)
	updated := make([]*babel.Node, 0, len(list)+1)
	updated = append(updated, list[:index]...)
	updated = append(updated, node)
	updated = append(updated, list[index:]...)
	parentPath.Node.Set(listKey, updated)
	return parentPath.GetList(listKey)[index]
}

type compileSource struct {
	fn     *babel.NodePath
	fnType ReactFunctionType
}

// findFunctionsToCompile traverses the program, skipping classes, and
// queues each function that getReactFunctionType accepts; the functions
// inside a queued function are compiled with it.
func findFunctionsToCompile(program *babel.NodePath, pass *CompilerPass, programContext *ProgramContext) []compileSource {
	var queue []compileSource
	traverseFunction := func(fn *babel.NodePath, _ any) {
		if pass.Opts.CompilationMode == "all" && fn.Scope.GetProgramParent() != fn.Scope.Parent() {
			return
		}
		fnType := getReactFunctionType(fn, pass)
		if fnType == "" || programContext.AlreadyCompiled.Has(fn.Node) {
			return
		}
		programContext.AlreadyCompiled.Add(fn.Node)
		fn.Skip()
		queue = append(queue, compileSource{fn: fn, fnType: fnType})
	}
	skip := func(path *babel.NodePath, _ any) { path.Skip() }
	program.Traverse(babel.NewVisitor().
		Enter("ClassDeclaration", skip).
		Enter("ClassExpression", skip).
		Enter("FunctionDeclaration", traverseFunction).
		Enter("FunctionExpression", traverseFunction).
		Enter("ArrowFunctionExpression", traverseFunction), pass)
	return queue
}

// processFn compiles a function and logs the result. It returns the
// compiled function, or nil in lint mode, with a module-scope opt-out,
// in annotation mode without an opt-in directive, and when the function
// was skipped or not compiled.
func processFn(fn *babel.NodePath, fnType ReactFunctionType, programContext *ProgramContext, outputMode CompilerOutputMode) *CodegenFunction {
	var optIn, optOut *babel.Node
	body := fn.Node.Child("body")
	if body.Type == "BlockStatement" {
		directives := body.Children("directives")
		directive, err := tryFindDirectiveEnablingMemoization(directives, programContext.Opts)
		if err != nil {
			handleError(compileFunctionError{compilerError: err}, programContext.errorContext(), LocOf(fn.Node))
			return nil
		}
		optIn = directive
		optOut = findDirectiveDisablingMemoization(directives, programContext.Opts)
	}

	compiledFn, compileErr := tryCompileFunction(fn, fnType, programContext, outputMode)
	if compileErr != nil {
		if optOut != nil {
			logError(*compileErr, programContext.errorContext(), LocOf(fn.Node))
		} else {
			handleError(*compileErr, programContext.errorContext(), LocOf(fn.Node))
		}
		return nil
	}

	if programContext.Opts.IgnoreUseNoForget == false && optOut != nil {
		programContext.LogEvent(&CompileSkipEvent{
			FnLoc:  LocOf(body),
			Reason: "Skipped due to '" + directiveValue(optOut) + "' directive.",
			Loc:    LocOf(optOut),
		})
		return nil
	}
	programContext.LogEvent(&CompileSuccessEvent{
		FnLoc:            LocOf(fn.Node),
		FnName:           codegenFunctionName(compiledFn),
		MemoSlots:        compiledFn.MemoSlotsUsed,
		MemoBlocks:       compiledFn.MemoBlocks,
		MemoValues:       compiledFn.MemoValues,
		PrunedMemoBlocks: compiledFn.PrunedMemoBlocks,
		PrunedMemoValues: compiledFn.PrunedMemoValues,
	})

	switch {
	case programContext.HasModuleScopeOptOut:
		return nil
	case programContext.Opts.OutputMode == "lint":
		return nil
	case programContext.Opts.CompilationMode == "annotation" && optIn == nil:
		return nil
	}
	return compiledFn
}

// codegenFunctionName is compiledFn.id?.name ?? null.
func codegenFunctionName(compiledFn *CodegenFunction) *string {
	if compiledFn.Id == nil {
		return nil
	}
	return Str(compiledFn.Id.Name())
}

// tryCompileFunction compiles a function and returns the compiled
// function or the error it returned or threw.
func tryCompileFunction(fn *babel.NodePath, fnType ReactFunctionType, programContext *ProgramContext, outputMode CompilerOutputMode) (compiled *CodegenFunction, failure *compileFunctionError) {
	if suppressionsInFunction := filterSuppressionsThatAffectFunction(programContext.Suppressions, fn); len(suppressionsInFunction) > 0 {
		return nil, &compileFunctionError{compilerError: suppressionsToCompilerError(suppressionsInFunction)}
	}
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		if err, ok := r.(*CompilerError); ok {
			allNotInvariant := true
			for _, detail := range err.Details {
				if detail.Category() == ErrorCategoryInvariant {
					allNotInvariant = false
				}
			}
			if allNotInvariant {
				programContext.LogEvent(&CompileUnexpectedThrowEvent{FnLoc: LocOf(fn.Node), Data: err.String()})
			}
			compiled, failure = nil, &compileFunctionError{compilerError: err}
			return
		}
		var stack []byte
		if _, ok := r.(runtime.Error); ok {
			stack = debug.Stack()
		}
		compiled, failure = nil, &compileFunctionError{other: r, stack: stack}
	}()
	result, err := compileFn(fn, programContext.Opts.Environment, fnType, outputMode, programContext, programContext.Logger, programContext.Filename, programContext.Code)
	if err != nil {
		return nil, &compileFunctionError{compilerError: err}
	}
	return result, nil
}

func shouldSkipCompilation(program *babel.NodePath, pass *CompilerPass) bool {
	if programTruthy(pass.Opts.Sources) {
		if pass.Filename == nil {
			err := NewCompilerError()
			err.PushErrorDetail(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:      "Expected a filename but found none.",
				Description: Str("When the 'sources' config options is specified, the React compiler will only compile files with a name"),
				Category:    ErrorCategoryConfig,
				Loc:         nil,
			}))
			handleError(compileFunctionError{compilerError: err}, pass.errorContext(), nil)
			return true
		}
		if !isFilePartOfSources(pass.Opts.Sources, *pass.Filename) {
			return true
		}
	}
	return hasMemoCacheFunctionImport(program, getReactCompilerRuntimeModule(pass.Opts.Target))
}

func getReactCompilerRuntimeModule(target CompilerReactTarget) string {
	switch {
	case target.Version == "19":
		return "react/compiler-runtime"
	case target.Version == "17" || target.Version == "18":
		return "react-compiler-runtime"
	}
	Invariant(target.MetaInternal, InvariantOptions{Reason: "Expected target to already be validated", Loc: GeneratedSource})
	return target.RuntimeModule
}

func hasMemoCacheFunctionImport(program *babel.NodePath, moduleName string) bool {
	found := false
	program.Traverse(babel.NewVisitor().Enter("ImportSpecifier", func(path *babel.NodePath, _ any) {
		imported := path.Get("imported")
		importedName := ""
		hasName := false
		if imported.Is("Identifier") {
			importedName, hasName = imported.Node.Name(), true
		} else if imported.Is("StringLiteral") {
			importedName, hasName = imported.Node.Str("value"), true
		}
		if hasName && importedName == "c" && path.ParentPath.Is("ImportDeclaration") &&
			path.ParentPath.Get("source").Node.Str("value") == moduleName {
			found = true
		}
	}), nil)
	return found
}

// validateRestrictedImports is Imports.ts's validateRestrictedImports.
func validateRestrictedImports(program *babel.NodePath, config *EnvironmentConfig) *CompilerError {
	if config.ValidateBlocklistedImports == nil || len(*config.ValidateBlocklistedImports) == 0 {
		return nil
	}
	err := NewCompilerError()
	restricted := map[string]bool{}
	for _, name := range *config.ValidateBlocklistedImports {
		restricted[name] = true
	}
	program.Traverse(babel.NewVisitor().Enter("ImportDeclaration", func(path *babel.NodePath, _ any) {
		source := path.Node.Child("source").Str("value")
		if restricted[source] {
			err.Push(CompilerErrorDetailOptions{
				Category:    ErrorCategoryTodo,
				Reason:      "Bailing out due to blocklisted import",
				Description: Str("Import from module " + source),
				Loc:         LocOf(path.Node),
			})
		}
	}), nil)
	if err.HasAnyErrors() {
		return err
	}
	return nil
}

// getReactFunctionType is the kind of function to compile it as, or ""
// (null) when it is not compiled.
func getReactFunctionType(fn *babel.NodePath, pass *CompilerPass) ReactFunctionType {
	if body := fn.Node.Child("body"); body.Type == "BlockStatement" {
		optIn, err := tryFindDirectiveEnablingMemoization(body.Children("directives"), pass.Opts)
		if err == nil && optIn != nil {
			if t := getComponentOrHookLike(fn); t != "" {
				return t
			}
			return ReactFunctionOther
		}
	}
	var componentSyntaxType ReactFunctionType
	if fn.Is("FunctionDeclaration") {
		if fn.Node.Has("__componentDeclaration") {
			componentSyntaxType = ReactFunctionComponent
		} else if fn.Node.Has("__hookDeclaration") {
			componentSyntaxType = ReactFunctionHook
		}
	}
	switch pass.Opts.CompilationMode {
	case "annotation":
		return ""
	case "infer":
		if componentSyntaxType != "" {
			return componentSyntaxType
		}
		return getComponentOrHookLike(fn)
	case "syntax":
		return componentSyntaxType
	case "all":
		if t := getComponentOrHookLike(fn); t != "" {
			return t
		}
		return ReactFunctionOther
	}
	panic(fmt.Errorf("Unexpected compilationMode `%s`", jsvalue.ToString(pass.Opts.CompilationMode)))
}

var pascalCaseNameSpace = regexp.MustCompile(`^[A-Z].*`)

// programIsHook is isHook of Program.ts: a hook name, or a member
// expression Namespace.useHook whose object is a PascalCase identifier.
func programIsHook(path *babel.NodePath) bool {
	if path.Is("Identifier") {
		return IsHookName(path.Node.Name())
	}
	if path.Is("MemberExpression") && !path.Node.Bool("computed") && programIsHook(path.Get("property")) {
		obj := path.Get("object").Node
		return obj.Type == "Identifier" && pascalCaseNameSpace.MatchString(obj.Name())
	}
	return false
}

var componentNamePattern = regexp.MustCompile(`^[A-Z]`)

func isComponentName(path *babel.NodePath) bool {
	return path.Is("Identifier") && componentNamePattern.MatchString(path.Node.Name())
}

func isReactAPI(path *babel.NodePath, functionName string) bool {
	node := path.Node
	if node.Type == "Identifier" && node.Name() == functionName {
		return true
	}
	if node.Type != "MemberExpression" {
		return false
	}
	object, property := node.Child("object"), node.Child("property")
	return object.Type == "Identifier" && object.Name() == "React" &&
		property.Type == "Identifier" && property.Name() == functionName
}

func isForwardRefCallback(path *babel.NodePath) bool {
	return path.ParentPath.Is("CallExpression") && path.ParentPath.Get("callee").IsExpression() &&
		isReactAPI(path.ParentPath.Get("callee"), "forwardRef")
}

func isMemoCallback(path *babel.NodePath) bool {
	return path.ParentPath.Is("CallExpression") && path.ParentPath.Get("callee").IsExpression() &&
		isReactAPI(path.ParentPath.Get("callee"), "memo")
}

func isValidPropsAnnotation(annot *babel.Node) bool {
	if annot == nil {
		return true
	}
	switch annot.Type {
	case "TSTypeAnnotation":
		switch annot.Child("typeAnnotation").Type {
		case "TSArrayType", "TSBigIntKeyword", "TSBooleanKeyword", "TSConstructorType", "TSFunctionType",
			"TSLiteralType", "TSNeverKeyword", "TSNumberKeyword", "TSStringKeyword", "TSSymbolKeyword", "TSTupleType":
			return false
		}
		return true
	case "TypeAnnotation":
		switch annot.Child("typeAnnotation").Type {
		case "ArrayTypeAnnotation", "BooleanLiteralTypeAnnotation", "BooleanTypeAnnotation", "EmptyTypeAnnotation",
			"FunctionTypeAnnotation", "NumberLiteralTypeAnnotation", "NumberTypeAnnotation",
			"StringLiteralTypeAnnotation", "StringTypeAnnotation", "SymbolTypeAnnotation",
			"ThisTypeAnnotation", "TupleTypeAnnotation":
			return false
		}
		return true
	case "Noop":
		return true
	}
	panic(fmt.Errorf("Unexpected annotation node `[object Object]`"))
}

func isValidComponentParams(params []*babel.NodePath) bool {
	if len(params) == 0 {
		return true
	}
	if len(params) <= 2 {
		if !isValidPropsAnnotation(params[0].Node.Child("typeAnnotation")) {
			return false
		}
		if len(params) == 1 {
			return !params[0].Is("RestElement")
		}
		if params[1].Is("Identifier") {
			name := params[1].Node.Name()
			return strings.Contains(name, "ref") || strings.Contains(name, "Ref")
		}
		return false
	}
	return false
}

// getComponentOrHookLike is "Component" or "Hook" for a function whose
// name and body look like a component or hook, or "" (null).
func getComponentOrHookLike(node *babel.NodePath) ReactFunctionType {
	functionName := programGetFunctionName(node)
	if functionName != nil && isComponentName(functionName) {
		isComponent := callsHooksOrCreatesJsx(node) && isValidComponentParams(node.GetList("params")) && !returnsNonNode(node)
		if isComponent {
			return ReactFunctionComponent
		}
		return ""
	} else if functionName != nil && programIsHook(functionName) {
		if callsHooksOrCreatesJsx(node) {
			return ReactFunctionHook
		}
		return ""
	}
	if node.Is("FunctionExpression") || node.Is("ArrowFunctionExpression") {
		if isForwardRefCallback(node) || isMemoCallback(node) {
			if callsHooksOrCreatesJsx(node) {
				return ReactFunctionComponent
			}
			return ""
		}
	}
	return ""
}

func skipNestedFunctions(node *babel.NodePath) babel.VisitFunc {
	return func(fn *babel.NodePath, _ any) {
		if fn.Node != node.Node {
			fn.Skip()
		}
	}
}

func callsHooksOrCreatesJsx(node *babel.NodePath) bool {
	invokesHooks, createsJsx := false, false
	skip := skipNestedFunctions(node)
	node.Traverse(babel.NewVisitor().
		Enter("JSX", func(*babel.NodePath, any) { createsJsx = true }).
		Enter("CallExpression", func(call *babel.NodePath, _ any) {
			callee := call.Get("callee")
			if callee.IsExpression() && programIsHook(callee) {
				invokesHooks = true
			}
		}).
		Enter("ArrowFunctionExpression", skip).
		Enter("FunctionExpression", skip).
		Enter("FunctionDeclaration", skip), nil)
	return invokesHooks || createsJsx
}

func isNonNode(node *babel.Node) bool {
	if node == nil {
		return true
	}
	switch node.Type {
	case "ObjectExpression", "ArrowFunctionExpression", "FunctionExpression", "BigIntLiteral", "ClassExpression", "NewExpression":
		return true
	}
	return false
}

// returnsNonNode reports whether the last return statement that the
// traversal visits (or an expression body) returns a value that cannot be
// a React node.
func returnsNonNode(node *babel.NodePath) bool {
	result := false
	if node.Type == "ArrowFunctionExpression" && node.Node.Child("body").Type != "BlockStatement" {
		result = isNonNode(node.Node.Child("body"))
	}
	skip := skipNestedFunctions(node)
	node.Traverse(babel.NewVisitor().
		Enter("ReturnStatement", func(ret *babel.NodePath, _ any) {
			result = isNonNode(ret.Node.Child("argument"))
		}).
		Enter("ArrowFunctionExpression", skip).
		Enter("FunctionExpression", skip).
		Enter("FunctionDeclaration", skip).
		Enter("ObjectMethod", func(path *babel.NodePath, _ any) { path.Skip() }), nil)
	return result
}

// programGetFunctionName is getFunctionName of Program.ts: the identifier
// of a function declaration, or the identifier or member expression that
// a function expression is assigned to by a variable declarator, a plain
// assignment, a non-computed object property or a default value.
//
// Upstream compares parent.get('operator') (a NodePath) with '=' and
// negates parent.get('computed') (a NodePath, which is always truthy), so
// its assignment, property and default-value cases never apply. The port
// reads the node's operator and computed fields, as the code intends
// (testdata/differences.json, bug getFunctionName).
func programGetFunctionName(path *babel.NodePath) *babel.NodePath {
	if path.Is("FunctionDeclaration") {
		id := path.Get("id")
		if id.Is("Identifier") {
			return id
		}
		return nil
	}
	var id *babel.NodePath
	parent := path.ParentPath
	switch {
	case parent.Is("VariableDeclarator") && parent.Get("init").Node == path.Node:
		id = parent.Get("id")
	case parent.Is("AssignmentExpression") && parent.Get("right").Node == path.Node &&
		parent.Node.Str("operator") == "=":
		id = parent.Get("left")
	case parent.Is("Property") && parent.Get("value").Node == path.Node &&
		!parent.Node.Bool("computed") && parent.Get("key").Is("LVal"):
		id = parent.Get("key")
	case parent.Is("AssignmentPattern") && parent.Get("right").Node == path.Node &&
		!parent.Node.Bool("computed"):
		id = parent.Get("left")
	}
	if id != nil && (id.Is("Identifier") || id.Is("MemberExpression")) {
		return id
	}
	return nil
}

// programTruthy is JavaScript's truthiness of an option value.
func programTruthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case float64:
		return v != 0 && v == v
	case int:
		return v != 0
	case string:
		return v != ""
	}
	return !jsvalue.IsNullish(v)
}

// SuppressionRange is a range of the program in which a comment turns
// off React rules: from DisableComment to EnableComment (nil for the end
// of the file). Source is "Eslint" or "Flow".
type SuppressionRange struct {
	DisableComment *babel.Node
	EnableComment  *babel.Node
	Source         string
}

// filterSuppressionsThatAffectFunction is Suppression.ts's function of the
// same name.
func filterSuppressionsThatAffectFunction(suppressionRanges []SuppressionRange, fn *babel.NodePath) []SuppressionRange {
	var inScope []SuppressionRange
	fnNode := fn.Node
	for _, r := range suppressionRanges {
		if !r.DisableComment.HasOffsets || !fnNode.HasOffsets {
			continue
		}
		if r.DisableComment.Start > fnNode.Start &&
			(r.EnableComment == nil || r.EnableComment.HasOffsets && r.EnableComment.End < fnNode.End) {
			inScope = append(inScope, r)
		}
		if r.DisableComment.Start < fnNode.Start &&
			(r.EnableComment == nil || r.EnableComment.HasOffsets && r.EnableComment.End > fnNode.End) {
			inScope = append(inScope, r)
		}
	}
	return inScope
}

var flowSuppressionPattern = regexp.MustCompile(`\$(FlowFixMe\w*|FlowExpectedError|FlowIssue)\[react\-rule`)

// findProgramSuppressions is Suppression.ts's function of the same name.
// ruleNames nil is null. A rule name is put into a regular expression as
// it is, as upstream does; a name that Go's regexp syntax rejects panics,
// as an invalid JavaScript regular expression throws.
func findProgramSuppressions(programComments []*babel.Node, ruleNames []any, flowSuppressions bool) []SuppressionRange {
	var ranges []SuppressionRange
	var disableComment, enableComment *babel.Node
	source := ""
	var disableNextLinePattern, disablePattern, enablePattern *regexp.Regexp
	if len(ruleNames) != 0 {
		names := make([]string, len(ruleNames))
		for i, n := range ruleNames {
			names[i] = jsvalue.ToString(n)
		}
		rulePattern := "(" + strings.Join(names, "|") + ")"
		disableNextLinePattern = regexp.MustCompile("eslint-disable-next-line " + rulePattern)
		disablePattern = regexp.MustCompile("eslint-disable " + rulePattern)
		enablePattern = regexp.MustCompile("eslint-enable " + rulePattern)
	}
	for _, comment := range programComments {
		if !comment.HasOffsets {
			continue
		}
		value := comment.Str("value")
		if disableComment == nil && disableNextLinePattern != nil && disableNextLinePattern.MatchString(value) {
			disableComment, enableComment, source = comment, comment, "Eslint"
		}
		if flowSuppressions && disableComment == nil && flowSuppressionPattern.MatchString(value) {
			disableComment, enableComment, source = comment, comment, "Flow"
		}
		if disablePattern != nil && disablePattern.MatchString(value) {
			disableComment, source = comment, "Eslint"
		}
		if enablePattern != nil && enablePattern.MatchString(value) && source == "Eslint" {
			enableComment = comment
		}
		if disableComment != nil && source != "" {
			ranges = append(ranges, SuppressionRange{DisableComment: disableComment, EnableComment: enableComment, Source: source})
			disableComment, enableComment, source = nil, nil, ""
		}
	}
	return ranges
}

// suppressionsToCompilerError is Suppression.ts's function of the same
// name.
func suppressionsToCompilerError(suppressionRanges []SuppressionRange) *CompilerError {
	Invariant(len(suppressionRanges) != 0, InvariantOptions{Reason: "Expected at least suppression comment source range", Loc: GeneratedSource})
	err := NewCompilerError()
	for _, r := range suppressionRanges {
		if !r.DisableComment.HasOffsets {
			continue
		}
		var reason, suggestion string
		switch r.Source {
		case "Eslint":
			reason = "React Compiler has skipped optimizing this component because one or more React ESLint rules were disabled"
			suggestion = "Remove the ESLint suppression and address the React error"
		case "Flow":
			reason = "React Compiler has skipped optimizing this component because one or more React rule violations were reported by Flow"
			suggestion = "Remove the Flow suppression and address the React error"
		}
		err.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
			Reason:      reason,
			Description: Str("React Compiler only works when your components follow all the rules of React, disabling them may result in unexpected or incorrect behavior. Found suppression `" + jsvalue.Trim(r.DisableComment.Str("value")) + "`"),
			Category:    ErrorCategorySuppression,
			Suggestions: []CompilerSuggestion{{
				Description: suggestion,
				Range:       [2]int{r.DisableComment.Start, r.DisableComment.End},
				Op:          CompilerSuggestionRemove,
			}},
		}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: LocOf(r.DisableComment), Message: Str("Found React rule suppression")}))
	}
	return err
}

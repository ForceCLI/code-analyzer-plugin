package reactcompiler

// LoggerEvent is an event that the compiler logs (Entrypoint/Options.ts):
// one of the *...Event types below, or a *CompilerError, which
// runReactCompilerImpl logs without a kind when validateEnvironmentConfig
// throws.
type LoggerEvent interface {
	EventKind() string
}

// CompileErrorEvent is a detail of a CompilerError for a function; the
// lint rules report these.
type CompileErrorEvent struct {
	FnLoc  *SourceLocation
	Detail ErrorDetail
}

// CompileDiagnosticEvent is a diagnostic that does not stop compilation.
type CompileDiagnosticEvent struct {
	FnLoc  *SourceLocation
	Detail CompilerErrorDetailOptions
}

// CompileSuccessEvent reports a compiled function. FnName is nil for null.
type CompileSuccessEvent struct {
	FnLoc            *SourceLocation
	FnName           *string
	MemoSlots        int
	MemoBlocks       int
	MemoValues       int
	PrunedMemoBlocks int
	PrunedMemoValues int
}

// CompileSkipEvent reports a function that was not compiled.
type CompileSkipEvent struct {
	FnLoc  *SourceLocation
	Reason string
	Loc    *SourceLocation
}

// PipelineErrorEvent reports an exception that is not a CompilerError.
type PipelineErrorEvent struct {
	FnLoc *SourceLocation
	Data  string
}

// CompileUnexpectedThrowEvent reports an exception thrown where only
// returned errors were expected.
type CompileUnexpectedThrowEvent struct {
	FnLoc *SourceLocation
	Data  string
}

func (*CompileErrorEvent) EventKind() string           { return "CompileError" }
func (*CompileDiagnosticEvent) EventKind() string      { return "CompileDiagnostic" }
func (*CompileSuccessEvent) EventKind() string         { return "CompileSuccess" }
func (*CompileSkipEvent) EventKind() string            { return "CompileSkip" }
func (*PipelineErrorEvent) EventKind() string          { return "PipelineError" }
func (*CompileUnexpectedThrowEvent) EventKind() string { return "CompileUnexpectedThrow" }

// Logger receives the compiler's events. filename is nil for null.
type Logger interface {
	LogEvent(filename *string, event LoggerEvent)
}

// DebugLogger is a Logger with debugLogIRs, which receives the value of
// the pipeline after each pass.
type DebugLogger interface {
	Logger
	DebugLogIRs(value CompilerPipelineValue)
}

// CompilerPipelineValue is a value that the pipeline logs: Kind "hir" with
// HIR, "reactive" with Reactive, "debug" with Debug, and "ast" with
// Codegen.
type CompilerPipelineValue struct {
	Kind     string
	Name     string
	HIR      *HIRFunction
	Reactive *ReactiveFunction
	Debug    string
	Codegen  *CodegenFunction
}

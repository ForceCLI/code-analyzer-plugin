package engineapi

// CodeLocation is a range of code in a file.  Lines and columns start at 1.
// EndLine and EndColumn are nil when the engine does not report them.
type CodeLocation struct {
	File        string
	StartLine   int
	StartColumn int
	EndLine     *int
	EndColumn   *int
	// Comment gives context for this location; empty when absent.
	Comment string
}

// Violation is one finding of a rule.
type Violation struct {
	RuleName             string
	Message              string
	CodeLocations        []CodeLocation
	PrimaryLocationIndex int
	// ResourceURLs is nil when the violation gives no URLs of its own.
	ResourceURLs []string
	Fixes        []Fix
	Suggestions  []Suggestion
}

// Fix replaces the code at Location with FixedCode.
type Fix struct {
	Location  CodeLocation
	FixedCode string
}

// Suggestion is advice about the code at Location.
type Suggestion struct {
	Location CodeLocation
	Message  string
}

// EngineRunResults is what an engine returns from a run.
type EngineRunResults struct {
	Violations []Violation
	// Insights is optional data about the run; nil when absent.
	Insights *ConfigObject
}

// Int returns a pointer to n, for the optional fields of CodeLocation.
func Int(n int) *int {
	return &n
}

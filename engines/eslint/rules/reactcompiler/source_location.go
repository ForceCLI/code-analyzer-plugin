// Package reactcompiler is a port of the React Compiler
// (babel-plugin-react-compiler at facebook/react
// 1ddff43c41147b880c22eb363e07aade5a71c5d9) as eslint-plugin-react-hooks
// 7.1.1 bundles it, for the plugin's compiler rules. See CHECKLIST.md for
// the plan of the port.
package reactcompiler

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"

// Position is a position in the source text as Babel gives it: a 1-based
// line, a 0-based column in UTF-16 code units and, when the parser sets it
// (HasIndex; hermes-parser does not), the 0-based offset in UTF-16 code
// units. It has the fields of babel.Position.
type Position struct {
	Line     int
	Column   int
	Index    int
	HasIndex bool
}

// SourceLocation is Babel's t.SourceLocation. The compiler's SourceLocation
// type is t.SourceLocation | typeof GeneratedSource, and many fields allow
// null as well; a *SourceLocation is nil for null and GeneratedSource for
// the compiler's GeneratedSource symbol.
type SourceLocation struct {
	Start Position
	End   Position
	// Filename is loc.filename: the sourceFilename that @babel/parser
	// records in every location, or "" when there is none (hermes-parser
	// sets none). The compiler is never given an empty filename, so "" is
	// unambiguous.
	Filename string
	// IdentifierName is loc.identifierName, which @babel/parser sets on the
	// locations of identifiers; "" when it is not set.
	IdentifierName string

	generated bool
	// babelLoc is the Babel location this one was converted from, nil for
	// a location built by the compiler. Upstream keeps Babel's location
	// objects, and a few passes key maps by them, so places lowered from
	// the same node share a key; ConvertLoc makes a new value for each
	// call, so those passes key by babelLoc (see Identity).
	babelLoc *babel.SourceLocation
}

// Identity returns a comparable value that stands for the identity of the
// location object upstream: the Babel location it was converted from, or
// loc itself for a location the compiler built (and nil for nil).
func (loc *SourceLocation) Identity() any {
	if loc != nil && loc.babelLoc != nil {
		return loc.babelLoc
	}
	return loc
}

// GeneratedSource is the compiler's GeneratedSource: the location of
// values that the compiler creates and that have no place in the source.
var GeneratedSource = &SourceLocation{generated: true}

// IsGenerated reports whether loc is GeneratedSource (typeof loc ===
// 'symbol' in the compiler).
func (loc *SourceLocation) IsGenerated() bool {
	return loc != nil && loc.generated
}

// LocOf is node.loc ?? null: the node's location converted, or nil.
func LocOf(node *babel.Node) *SourceLocation {
	if node == nil || node.Loc == nil {
		return nil
	}
	return ConvertLoc(node.Loc)
}

// LocOrGenerated is node.loc ?? GeneratedSource.
func LocOrGenerated(node *babel.Node) *SourceLocation {
	if loc := LocOf(node); loc != nil {
		return loc
	}
	return GeneratedSource
}

// ConvertLoc converts a Babel location; nil stays nil, and the location
// that codegen gives a node for GeneratedSource (codegenGeneratedLoc, read
// back when the client and ssr output modes compile an outlined function)
// is GeneratedSource again.
func ConvertLoc(loc *babel.SourceLocation) *SourceLocation {
	if loc == nil {
		return nil
	}
	if loc == codegenGeneratedLoc {
		return GeneratedSource
	}
	return &SourceLocation{
		Start:          Position(loc.Start),
		End:            Position(loc.End),
		Filename:       loc.Filename,
		IdentifierName: loc.IdentifierName,
		babelLoc:       loc,
	}
}

// Package codepath is a port of ESLint 9.39.5's code path analysis
// (lib/linter/code-path-analysis) to Go.
//
// Steps walks an ESTree Program from skyfire's estree package and returns
// the same ordered list of steps that ESLint's SourceCode.traverse()
// returns: an enter step and an exit step for every node, in visitor key
// order, interleaved with call steps for the code path events
//
//	onCodePathStart(codePath, node)
//	onCodePathEnd(codePath, node)
//	onCodePathSegmentStart(segment, node)
//	onCodePathSegmentEnd(segment, node)
//	onUnreachableCodePathSegmentStart(segment, node)
//	onUnreachableCodePathSegmentEnd(segment, node)
//	onCodePathSegmentLoop(fromSegment, toSegment, node)
//
// A linter runs the steps in order: for an enter or exit step it calls the
// node listeners (selectors, and selectors with ":exit"), and for a call
// step it calls the listeners registered under the method name with
// Step.Args.
//
// CodePath and CodePathSegment have the properties and methods that ESLint
// gives rules. Code path IDs are "s1", "s2", ... in the order the paths
// start, and segment IDs are the code path ID, an underscore and a counter
// ("s1_1", "s1_2", ...), as in ESLint. The segment graph is complete only
// after onCodePathEnd for its code path; rules that look at
// NextSegments or FinalSegments do so in that event, as with ESLint.
//
// When the root node is not a Program, Steps returns only enter and exit
// steps, as ESLint does for ASTs that are not ESTree.
package codepath

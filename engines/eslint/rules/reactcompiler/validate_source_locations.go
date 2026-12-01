package reactcompiler

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is Validation/ValidateSourceLocations.ts, which runs after
// codegen when the validateSourceLocations option (meant for the
// compiler's tests) is set.

// importantInstrumentedTypes are the node types whose locations must
// appear in the generated code: those that istanbul instruments for
// coverage, and VariableDeclaration and Identifier.
var importantInstrumentedTypes = map[string]bool{
	"ArrowFunctionExpression": true, "AssignmentPattern": true, "ObjectMethod": true, "ExpressionStatement": true,
	"BreakStatement": true, "ContinueStatement": true, "ReturnStatement": true, "ThrowStatement": true,
	"TryStatement": true, "VariableDeclarator": true, "IfStatement": true, "ForStatement": true,
	"ForInStatement": true, "ForOfStatement": true, "WhileStatement": true, "DoWhileStatement": true,
	"SwitchStatement": true, "SwitchCase": true, "WithStatement": true, "FunctionDeclaration": true,
	"FunctionExpression": true, "LabeledStatement": true, "ConditionalExpression": true, "LogicalExpression": true,
	"VariableDeclaration": true, "Identifier": true,
}

// strictLocationNodeTypes are the important types whose generated node
// must have the same type as well as the location.
var strictLocationNodeTypes = map[string]bool{"VariableDeclaration": true, "VariableDeclarator": true, "Identifier": true}

// isManualMemoization reports whether a node is a call of useMemo or
// useCallback, which DropManualMemoization removes.
func isManualMemoization(node *babel.Node) bool {
	if node.Type != "CallExpression" {
		return false
	}
	callee := node.Child("callee")
	if callee.Type == "Identifier" {
		return callee.Name() == "useMemo" || callee.Name() == "useCallback"
	}
	if callee.Type == "MemberExpression" && callee.Child("property").Type == "Identifier" && callee.Child("object").Type == "Identifier" {
		property := callee.Child("property").Name()
		return callee.Child("object").Name() == "React" && (property == "useMemo" || property == "useCallback")
	}
	return false
}

// locationKey identifies a location by its lines and columns.
func locationKey(loc *babel.SourceLocation) string {
	return strconv.Itoa(loc.Start.Line) + ":" + strconv.Itoa(loc.Start.Column) + "-" + strconv.Itoa(loc.End.Line) + ":" + strconv.Itoa(loc.End.Column)
}

// reproduceValidateSourceLocationsGenerated makes the validation throw on
// a generated node whose location is GeneratedSource, as upstream does.
// Only a test sets it, to show that the documented difference comes from
// it.
var reproduceValidateSourceLocationsGenerated = false

type importantLocation struct {
	loc       *babel.SourceLocation
	nodeTypes *JSSet[string]
}

// ValidateSourceLocations records a Todo error for each location of an
// important node of the source function that no node of the generated
// code has, or that only generated nodes of other types have (for the
// strict types).
func ValidateSourceLocations(fn *babel.NodePath, generatedAst *CodegenFunction, env *Environment) {
	importantOriginalLocations := NewJSMap[string, *importantLocation]()
	fn.Traverse(babel.NewVisitor().EnterAll(func(path *babel.NodePath, _ any) {
		node := path.Node
		if !importantInstrumentedTypes[node.Type] || isManualMemoization(node) {
			return
		}
		// Codegen turns () => { return expr } into () => expr.
		if node.Type == "ReturnStatement" && node.Child("argument") != nil {
			parentBody := path.ParentPath
			if parentBody != nil && parentBody.Node.Type == "BlockStatement" {
				parentFunc := parentBody.ParentPath
				if parentFunc != nil && parentFunc.Node.Type == "ArrowFunctionExpression" &&
					len(parentBody.Node.Children("body")) == 1 && len(parentBody.Node.Children("directives")) == 0 {
					return
				}
			}
		}
		if node.Loc != nil {
			key := locationKey(node.Loc)
			if existing, ok := importantOriginalLocations.Get(key); ok {
				existing.nodeTypes.Add(node.Type)
			} else {
				importantOriginalLocations.Set(key, &importantLocation{loc: node.Loc, nodeTypes: NewJSSet(node.Type)})
			}
		}
	}), nil)

	generatedLocations := NewJSMap[string, *JSSet[string]]()
	var collectGeneratedLocations func(node *babel.Node)
	collectGeneratedLocations = func(node *babel.Node) {
		// A node whose location is GeneratedSource has none to compare.
		// Upstream reads loc.start.line of the GeneratedSource symbol and
		// throws (testdata/differences.json, bug
		// validateSourceLocationsGenerated).
		if node.Loc == codegenGeneratedLoc && reproduceValidateSourceLocationsGenerated {
			panic(fmt.Errorf("TypeError: Cannot read properties of undefined (reading 'line')"))
		}
		if node.Loc != nil && node.Loc != codegenGeneratedLoc {
			key := locationKey(node.Loc)
			if nodeTypes, ok := generatedLocations.Get(key); ok {
				nodeTypes.Add(node.Type)
			} else {
				generatedLocations.Set(key, NewJSSet(node.Type))
			}
		}
		for _, key := range babel.Bundled.VisitorKeys(node.Type) {
			value, _ := node.Get(key)
			switch value := value.(type) {
			case []*babel.Node:
				for _, item := range value {
					if babel.IsNode(item) {
						collectGeneratedLocations(item)
					}
				}
			case *babel.Node:
				if babel.IsNode(value) {
					collectGeneratedLocations(value)
				}
			}
		}
	}
	collectGeneratedLocations(generatedAst.Body)
	for _, outlined := range generatedAst.Outlined {
		collectGeneratedLocations(outlined.Fn.Body)
	}

	report := func(loc *babel.SourceLocation, reason, description string) {
		env.RecordError(NewCompilerDiagnostic(CompilerDiagnosticOptions{
			Category:    ErrorCategoryTodo,
			Reason:      reason,
			Description: Str(description),
		}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: ConvertLoc(loc)}))
	}
	reportMissingLocation := func(loc *babel.SourceLocation, nodeType string) {
		report(loc, "Important source location missing in generated code",
			"Source location for "+nodeType+" is missing in the generated output. This can cause coverage instrumentation "+
				"to fail to track this code properly, resulting in inaccurate coverage reports.")
	}
	reportWrongNodeType := func(loc *babel.SourceLocation, expectedType string, actualTypes *JSSet[string]) {
		report(loc, "Important source location has wrong node type in generated code",
			"Source location for "+expectedType+" exists in the generated output but with wrong node type(s): "+strings.Join(actualTypes.Values(), ", ")+". "+
				"This can cause coverage instrumentation to fail to track this code properly, resulting in inaccurate coverage reports.")
	}

	for key, important := range importantOriginalLocations.All() {
		generatedNodeTypes, ok := generatedLocations.Get(key)
		if !ok {
			reportMissingLocation(important.loc, strings.Join(important.nodeTypes.Values(), ", "))
			continue
		}
		for nodeType := range important.nodeTypes.All() {
			if !strictLocationNodeTypes[nodeType] || generatedNodeTypes.Has(nodeType) {
				continue
			}
			// The location is there with another type: missing if one of
			// the generated types is also a type of the source location,
			// the wrong type otherwise.
			hasValidNodeType := false
			for genType := range generatedNodeTypes.All() {
				if important.nodeTypes.Has(genType) {
					hasValidNodeType = true
				}
			}
			if hasValidNodeType {
				reportMissingLocation(important.loc, nodeType)
			} else {
				reportWrongNodeType(important.loc, nodeType, generatedNodeTypes)
			}
		}
	}
}

package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// maxStatementsPerLineSingleChildAllowed matches the types of the
// statements whose single child statement does not count as another
// statement on the line.
var maxStatementsPerLineSingleChildAllowed = regexp.MustCompile(`^(?:(?:DoWhile|For|ForIn|ForOf|If|Labeled|While)Statement|Export(?:Default|Named)Declaration)$`)

// maxStatementsPerLineTypes are the statement types the rule counts.
var maxStatementsPerLineTypes = []string{
	"BreakStatement", "ClassDeclaration", "ContinueStatement", "DebuggerStatement",
	"DoWhileStatement", "ExpressionStatement", "ForInStatement", "ForOfStatement",
	"ForStatement", "FunctionDeclaration", "IfStatement", "ImportDeclaration",
	"LabeledStatement", "ReturnStatement", "SwitchStatement", "ThrowStatement",
	"TryStatement", "VariableDeclaration", "WhileStatement", "WithStatement",
	"ExportNamedDeclaration", "ExportDefaultDeclaration", "ExportAllDeclaration",
}

// maxStatementsPerLine ports max-statements-per-line.
func maxStatementsPerLine(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	maxPerLine := any(1)
	maxValue := 1.0
	if m, ok := ctx.ObjectOption(0)["max"]; ok && m != nil {
		maxPerLine = m
		if f, ok := m.(float64); ok {
			maxValue = f
		}
	}

	lastStatementLine := 0
	numberOfStatementsOnThisLine := 0
	var firstExtraStatement ast.Node

	reportFirstExtraStatementAndClear := func() {
		if firstExtraStatement != nil {
			statements := "statements"
			if numberOfStatementsOnThisLine == 1 {
				statements = "statement"
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      firstExtraStatement,
				MessageID: "exceed",
				Data: map[string]any{
					"numberOfStatementsOnThisLine": numberOfStatementsOnThisLine,
					"maxStatementsPerLine":         maxPerLine,
					"statements":                   statements,
				},
			})
		}
		firstExtraStatement = nil
	}

	enterStatement := func(node ast.Node) {
		line := node.GetLoc().Start.Line
		// The body of if, for, while, labeled statements and of exports
		// does not count, except for the else branch of an if statement.
		parent := node.GetParent()
		if maxStatementsPerLineSingleChildAllowed.MatchString(parent.Type()) {
			if ifStatement, ok := parent.(*ast.IfStatement); !ok || ifStatement.Alternate != node {
				return
			}
		}
		if line == lastStatementLine {
			numberOfStatementsOnThisLine++
		} else {
			reportFirstExtraStatementAndClear()
			numberOfStatementsOnThisLine = 1
			lastStatementLine = line
		}
		if float64(numberOfStatementsOnThisLine) == maxValue+1 && firstExtraStatement == nil {
			firstExtraStatement = node
		}
	}
	leaveStatement := func(node ast.Node) {
		line := sc.GetLastToken(node, linter.Filter(astutils.Not(astutils.IsSemicolonToken))).Loc.End.Line
		if line != lastStatementLine {
			reportFirstExtraStatementAndClear()
			numberOfStatementsOnThisLine = 1
			lastStatementLine = line
		}
	}

	listeners := linter.Listeners{
		"Program:exit": func(ast.Node) { reportFirstExtraStatementAndClear() },
	}
	for _, t := range maxStatementsPerLineTypes {
		listeners[t] = enterStatement
		listeners[t+":exit"] = leaveStatement
	}
	return listeners
}

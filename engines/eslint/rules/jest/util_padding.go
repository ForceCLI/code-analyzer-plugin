package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// paddingConfig ports a Config of utils/padding.js: the statement types
// (the names of the first tokens of expression statements, or "*" for any
// statement) between which a padding type applies. always is
// PaddingType.Always; otherwise the padding is PaddingType.Any.
type paddingConfig struct {
	always bool
	prev   []string
	next   []string
}

var (
	paddingAfterAllConfigs   = paddingAround("afterAll")
	paddingAfterEachConfigs  = paddingAround("afterEach")
	paddingBeforeAllConfigs  = paddingAround("beforeAll")
	paddingBeforeEachConfigs = paddingAround("beforeEach")
	paddingDescribeConfigs   = paddingAround("describe", "fdescribe", "xdescribe")
	paddingExpectConfigs     = append(paddingAround("expect"), paddingConfig{prev: []string{"expect"}, next: []string{"expect"}})
	paddingTestConfigs       = paddingAround("test", "it", "fit", "xit", "xtest")
)

// paddingAround returns the configurations that require a blank line
// before and after statements of the given types.
func paddingAround(types ...string) []paddingConfig {
	return []paddingConfig{
		{always: true, prev: []string{"*"}, next: types},
		{always: true, prev: types, next: []string{"*"}},
	}
}

// paddingStatementStartsWith ports createTokenTester: whether an expression
// statement (or the argument of its await expression) starts with the
// identifier token name.
func paddingStatementStartsWith(sc *linter.SourceCode, node ast.Node, name string) bool {
	if name == "*" {
		return true
	}
	statement, ok := node.(*ast.ExpressionStatement)
	if !ok {
		return false
	}
	active := statement.Expression
	if await, ok := active.(*ast.AwaitExpression); ok {
		active = await.Argument
	}
	token := sc.GetFirstToken(active)
	return token != nil && token.Type == "Identifier" && token.Value == name
}

// paddingNodeMatchesType ports nodeMatchesType.
func paddingNodeMatchesType(sc *linter.SourceCode, node ast.Node, types []string) bool {
	for {
		labeled, ok := node.(*ast.LabeledStatement)
		if !ok {
			break
		}
		node = labeled.Body
	}
	for _, t := range types {
		if paddingStatementStartsWith(sc, node, t) {
			return true
		}
	}
	return false
}

func paddingTokensOnSameLine(left, right linter.Locatable) bool {
	return left.GetLoc().End.Line == right.GetLoc().Start.Line
}

// paddingActualLastToken ports getActualLastToken of utils/ast-utils.js:
// the last token of a node, or the token before it when the last token is
// the semicolon of semicolon-less style.
func paddingActualLastToken(sc *linter.SourceCode, node ast.Node) *linter.Token {
	semiToken := sc.GetLastToken(node)
	prevToken := sc.GetTokenBefore(semiToken)
	nextToken := sc.GetTokenAfter(semiToken)
	if prevToken != nil && nextToken != nil &&
		prevToken.Range[0] >= node.GetRange()[0] &&
		semiToken.Value == ";" && semiToken.Type == "Punctuator" &&
		semiToken.Loc.Start.Line != prevToken.Loc.End.Line &&
		semiToken.Loc.End.Line == nextToken.Loc.Start.Line {
		return prevToken
	}
	return semiToken
}

// paddingLineSequences ports getPaddingLineSequences: the pairs of tokens
// and comments between two statements that have a blank line between
// them.
func paddingLineSequences(sc *linter.SourceCode, prevNode, nextNode ast.Node) [][2]*linter.Token {
	var pairs [][2]*linter.Token
	prevToken := paddingActualLastToken(sc, prevNode)
	if nextNode.GetLoc().Start.Line-prevToken.Loc.End.Line >= 2 {
		for {
			token := sc.GetTokenAfter(prevToken, linter.IncludeComments())
			if token.Loc.Start.Line-prevToken.Loc.End.Line >= 2 {
				pairs = append(pairs, [2]*linter.Token{prevToken, token})
			}
			prevToken = token
			if prevToken.Range[0] >= nextNode.GetRange()[0] {
				break
			}
		}
	}
	return pairs
}

// paddingStatementListParents are the parents of the statements that the
// rules check (isValidParent).
var paddingStatementListParents = map[string]bool{
	"Program":         true,
	"BlockStatement":  true,
	"SwitchCase":      true,
	"SwitchStatement": true,
}

// createPaddingRule ports createPaddingRule: a rule that reports a missing
// blank line between two statements of a statement list for the last of
// configs whose types the statements match.
func createPaddingRule(configs ...[]paddingConfig) func(*linter.RuleContext) linter.Listeners {
	var all []paddingConfig
	for _, c := range configs {
		all = append(all, c...)
	}
	return func(ctx *linter.RuleContext) linter.Listeners {
		sc := ctx.SourceCode
		// scopes holds the previous statement of each statement list
		// being visited, innermost last.
		var scopes []ast.Node
		enter := func(ast.Node) { scopes = append(scopes, nil) }
		exit := func(ast.Node) { scopes = scopes[:len(scopes)-1] }
		testPadding := func(prevNode, nextNode ast.Node) {
			for i := len(all) - 1; i >= 0; i-- {
				c := all[i]
				if !paddingNodeMatchesType(sc, prevNode, c.prev) || !paddingNodeMatchesType(sc, nextNode, c.next) {
					continue
				}
				if !c.always || len(paddingLineSequences(sc, prevNode, nextNode)) > 0 {
					return
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      nextNode,
					MessageID: "missingPadding",
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						prevToken := paddingActualLastToken(sc, prevNode)
						var nextToken linter.Locatable = nextNode
						// The blank line goes after the comments on the line
						// of the previous statement.
						if token := sc.GetFirstTokenBetween(prevToken, nextNode, linter.IncludeComments(), linter.Filter(func(token *linter.Token) bool {
							if paddingTokensOnSameLine(prevToken, token) {
								prevToken = token
								return false
							}
							return true
						})); token != nil {
							nextToken = token
						}
						insertText := "\n"
						if paddingTokensOnSameLine(prevToken, nextToken) {
							insertText = "\n\n"
						}
						return linter.Fixes(fixer.InsertTextAfter(prevToken, insertText))
					},
				})
				return
			}
		}
		verifyNode := func(node ast.Node) {
			if !paddingStatementListParents[node.GetParent().Type()] {
				return
			}
			if prev := scopes[len(scopes)-1]; prev != nil {
				testPadding(prev, node)
			}
			scopes[len(scopes)-1] = node
		}
		return linter.Listeners{
			"Program": enter,
			// Upstream enters a new scope on Program:exit as well; nothing
			// follows it.
			"Program:exit":         enter,
			"BlockStatement":       enter,
			"BlockStatement:exit":  exit,
			"SwitchStatement":      enter,
			"SwitchStatement:exit": exit,
			":statement":           verifyNode,
			"SwitchCase":           func(n ast.Node) { verifyNode(n); enter(n) },
			"SwitchCase:exit":      exit,
		}
	}
}

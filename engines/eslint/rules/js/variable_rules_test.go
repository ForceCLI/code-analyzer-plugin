package js_test

func init() {
	ecma3Directive := "with ecmaVersion 3 espree does not set ExpressionStatement.directive; skyfire sets it"
	addParserDifferences("no-unused-expressions", map[int]string{78: ecma3Directive, 79: ecma3Directive, 80: ecma3Directive, 81: ecma3Directive})
}

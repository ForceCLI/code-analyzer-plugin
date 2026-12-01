package js_test

func init() {
	addParserDifferences("no-extra-parens", map[int]string{
		721: "skyfire parses `yield` followed by a line break and `(b)` as a call of the yield expression; espree ends the yield expression at the line break and parses `(b);` as an expression statement, whose parentheses the rule reports",
	})
}

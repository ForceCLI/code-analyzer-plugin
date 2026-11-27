package js_test

// Some recorded cases hold messages that are not the rule's: ESLint
// recorded them with its default reportUnusedDisableDirectives ("warn")
// and with its other core rules available to directive comments, while
// ruletest.Verify turns unused directive reports off and knows only the
// rule under test. The rule reports nothing in these cases, in ESLint and
// here.
const harnessDirectives = "test harness difference: ESLint's unused directive report or a directive naming another core rule, not a message of this rule"

func init() {
	addParserDifferences("capitalized-comments", map[int]string{
		31: harnessDirectives, 32: harnessDirectives, 33: harnessDirectives, 34: harnessDirectives,
		72: harnessDirectives, 73: harnessDirectives, 74: harnessDirectives, 75: harnessDirectives,
	})
	addParserDifferences("no-inline-comments", map[int]string{3: harnessDirectives, 4: harnessDirectives})
	strictES2015 := "skyfire rejects a \"use strict\" directive in a function with a non-simple parameter list for every ecmaVersion; espree accepts it with ecmaVersion 2015, where the case runs"
	strictCases := map[int]string{}
	for i := 106; i <= 114; i++ {
		strictCases[i] = strictES2015
	}
	addParserDifferences("strict", strictCases)
}

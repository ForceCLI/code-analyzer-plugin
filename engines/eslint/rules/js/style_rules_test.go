package js_test

func init() {
	strictES2015 := "skyfire rejects a \"use strict\" directive in a function with a non-simple parameter list for every ecmaVersion; espree accepts it with ecmaVersion 2015, where the case runs"
	strictCases := map[int]string{}
	for i := 106; i <= 114; i++ {
		strictCases[i] = strictES2015
	}
	addParserDifferences("strict", strictCases)
}

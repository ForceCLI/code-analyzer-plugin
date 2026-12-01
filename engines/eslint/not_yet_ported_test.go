package eslint

// notYetPorted are the rules of the catalog that have no Go implementation
// yet. Every rule of the catalog is ported, so it is empty; the catalog
// test fails when a catalog rule has no implementation and is not listed
// here. A rule listed here is reported as not ported (RulesNotPorted) and
// not run.
var notYetPorted = map[string]bool{}

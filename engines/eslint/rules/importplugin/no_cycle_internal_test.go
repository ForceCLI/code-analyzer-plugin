package importplugin

import (
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// TestNoCycle_and_no_self_import_skip_code_without_a_file checks the
// physical filename "<text>", which ESLint gives code linted without a
// file: no-cycle has no listeners, and no-self-import reports nothing,
// as upstream. The recorded cases leave this filename out.
func TestNoCycle_and_no_self_import_skip_code_without_a_file(t *testing.T) {
	ctx := &linter.RuleContext{PhysicalFilename: "<text>", Filename: "<text>"}
	if listeners := importNoCycle(ctx); len(listeners) != 0 {
		t.Errorf("no-cycle has %d listeners for <text>, want none", len(listeners))
	}
	program, err := linter.Parse(`var bar = require("<text>"); import x from "<text>";`, estree.Options{SourceType: "module", Flavor: estree.FlavorBabel})
	if err != nil {
		t.Fatal(err)
	}
	reported := false
	ctx = ctx.WithReport(func(linter.ReportDescriptor) { reported = true })
	listeners := importNoSelfImport(ctx)
	for _, statement := range program.Body {
		if listener, ok := listeners[statement.Type()].(func(ast.Node)); ok {
			listener(statement)
		}
	}
	if reported {
		t.Error("no-self-import reports code without a file")
	}
}

// TestSccTarjan_groups_modules_that_reach_each_other checks the strongly
// connected components that no-cycle compares.
func TestSccTarjan_groups_modules_that_reach_each_other(t *testing.T) {
	adjacency := map[string][]string{
		"a": {"b"},
		"b": {"c", "d"},
		"c": {"a"},
		"d": {"e"},
		"e": {"d"},
	}
	components := sccTarjan([]string{"a", "b", "c", "d", "e"}, adjacency)
	if !components.sccSame("a", "c") || !components.sccSame("b", "c") {
		t.Errorf("a, b and c are not one component: %v", components)
	}
	if !components.sccSame("d", "e") || components.sccSame("a", "d") {
		t.Errorf("d and e are not one component apart from a: %v", components)
	}
	if !components.sccSame("x", "y") || components.sccSame("a", "x") {
		t.Errorf("modules outside the graph compare as undefined: %v", components)
	}
}

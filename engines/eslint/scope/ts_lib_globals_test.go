package scope

import (
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
)

func TestAnalyzeTS_merges_type_and_value_flags_of_globals_declared_in_several_libs(t *testing.T) {
	program, err := estree.Parse("const x = new Map();", estree.Options{TypeScript: true, SourceType: "module"})
	if err != nil {
		t.Fatal(err)
	}
	sm, err := AnalyzeTS(program, TSOptions{SourceType: "module", Lib: []string{"esnext"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Array", "Date", "Map", "Set"} {
		variable := sm.GlobalScope.Set[name]
		if variable == nil {
			t.Fatalf("no global %s", name)
		}
		if !variable.IsTypeVariable() || !variable.IsValueVariable() {
			t.Errorf("%s: isTypeVariable %v, isValueVariable %v; want both true", name, variable.IsTypeVariable(), variable.IsValueVariable())
		}
	}
}

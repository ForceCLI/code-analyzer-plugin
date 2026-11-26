package sfge

import (
	"testing"
)

// TestAer_upstream_workspaces_match_goldfiles runs aer on the upstream sample
// workspaces and compares the violations with upstream's expected results.
// It is skipped when no aer with the occurrence facts is available; see
// requireAer.
func TestAer_upstream_workspaces_match_goldfiles(t *testing.T) {
	command := requireAer(t)
	for _, c := range upstreamCases() {
		t.Run(c.name, func(t *testing.T) {
			results, _ := runEngine(t, ExecRunner{}, command, c.files, c.targets, c.rules)
			got, want := toGold(results), readGoldfile(t, c.goldfile, c.runDir)
			if asJSON(got) != asJSON(want) {
				t.Errorf("violations differ\ngot:  %s\nwant: %s", asJSON(got), asJSON(want))
			}
		})
	}
}

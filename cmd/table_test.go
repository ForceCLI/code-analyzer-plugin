package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// cliTableCase is a case of testdata/tablegold/cases.json.  The expected
// output of each case is testdata/tablegold/<name>.txt, which gen.mjs writes
// with the real @oclif/table and the defaults sf-plugins-core adds.
type cliTableCase struct {
	Name    string            `json:"name"`
	Env     map[string]string `json:"env"`
	Columns []TableColumn     `json:"columns"`
	Data    []map[string]any  `json:"data"`
}

func cliTableCases(t *testing.T) []cliTableCase {
	t.Helper()
	content, err := os.ReadFile(filepath.Join("testdata", "tablegold", "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []cliTableCase
	if err := json.Unmarshal(content, &cases); err != nil {
		t.Fatal(err)
	}
	return cases
}

// cliTableRows converts the rows of a case to the objects renderTable
// takes.  A JSON null stays a nil value, which the table shows as an empty
// cell, as it does for a missing key.
func cliTableRows(data []map[string]any) []*engineapi.ConfigObject {
	rows := make([]*engineapi.ConfigObject, len(data))
	for i, row := range data {
		rows[i] = engineapi.NewConfigObject()
		for key, value := range row {
			rows[i].Set(key, value)
		}
	}
	return rows
}

// cliTableUseTheme sets the package theme for an environment and restores
// the previous theme when the test ends.
func cliTableUseTheme(t *testing.T, env environment) {
	t.Helper()
	saved := theme
	t.Cleanup(func() { theme = saved })
	theme = detectColors(env)
}

func TestRenderTableMatchesOclifTable(t *testing.T) {
	for _, c := range cliTableCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			want, err := os.ReadFile(filepath.Join("testdata", "tablegold", c.Name+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			vars := map[string]string{}
			for name, value := range c.Env {
				vars[name] = value
			}
			// The generator runs node with stdout a pipe, so stdout is not a
			// terminal here either.
			env := environment{vars: vars}
			cliTableUseTheme(t, env)
			got := renderTable(TableOptions{Columns: c.Columns, Data: cliTableRows(c.Data)}, env)
			if got != string(want) {
				t.Errorf("table differs from @oclif/table\ngot:\n%q\nwant:\n%q", got, string(want))
			}
		})
	}
}

func TestTableGoldenCasesCoverEachEnvironment(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range cliTableCases(t) {
		for name := range c.Env {
			seen[name] = true
		}
	}
	for _, name := range []string{"FORCE_COLOR", "SF_NO_TABLE_STYLE", "CI", "SF_TABLE_LIMIT", "OCLIF_TABLE_SKIP_CI_CHECK"} {
		if !seen[name] {
			t.Errorf("no table case sets %s", name)
		}
	}
}

func TestTableLimit(t *testing.T) {
	cases := []struct {
		vars map[string]string
		want int
	}{
		{map[string]string{}, 10000},
		{map[string]string{"SF_TABLE_LIMIT": "5"}, 5},
		{map[string]string{"OCLIF_TABLE_LIMIT": "3", "SF_TABLE_LIMIT": "5"}, 3},
		{map[string]string{"OCLIF_TABLE_LIMIT": "x"}, 10000},
	}
	for _, c := range cases {
		if got := tableLimit(environment{vars: c.vars}); got != c.want {
			t.Errorf("tableLimit(%v) = %d, want %d", c.vars, got, c.want)
		}
	}
}

func TestShouldUsePlainTable(t *testing.T) {
	cases := []struct {
		vars map[string]string
		want bool
	}{
		{map[string]string{}, false},
		{map[string]string{"CI": "true"}, true},
		{map[string]string{"CI": "1"}, true},
		{map[string]string{"CI": "false"}, false},
		{map[string]string{"CI": "0"}, false},
		{map[string]string{"CONTINUOUS_INTEGRATION": "yes"}, true},
		{map[string]string{"CI_JOB_ID": "7"}, true},
		{map[string]string{"CI": "true", "OCLIF_TABLE_SKIP_CI_CHECK": "true"}, false},
		{map[string]string{"CI": "true", "OCLIF_TABLE_SKIP_CI_CHECK": "false"}, true},
	}
	for _, c := range cases {
		if got := shouldUsePlainTable(environment{vars: c.vars}); got != c.want {
			t.Errorf("shouldUsePlainTable(%v) = %v, want %v", c.vars, got, c.want)
		}
	}
}

func TestRenderTableEndsWithBlankLine(t *testing.T) {
	env := environment{vars: map[string]string{}}
	cliTableUseTheme(t, env)
	got := renderTable(TableOptions{
		Columns: []TableColumn{{Key: "a", Name: "A"}},
		Data:    []*engineapi.ConfigObject{engineapi.ObjectOf("a", "x")},
	}, env)
	if !strings.HasSuffix(got, "x\n\n") {
		t.Errorf("table does not end with the last row and a blank line: %q", got)
	}
}

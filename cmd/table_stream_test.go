package cmd

import (
	"strconv"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// A plain table is written in parts as its rows are rendered, and its rows
// are read one at a time, so that the table of millions of violations
// (93 GB of text for salesforcedx-vscode with -r eslint, whose widest
// message has 16,201 characters) is not held in memory.
func TestWriteTable_writes_a_plain_table_in_parts(t *testing.T) {
	env := environment{vars: map[string]string{"OCLIF_TABLE_LIMIT": "10"}}
	cliTableUseTheme(t, env)
	const rowCount = 5000
	row := func(i int) *engineapi.ConfigObject {
		return engineapi.ObjectOf("num", i+1, "message", "message "+strconv.Itoa(i)+strings.Repeat("x", i%50))
	}
	data := make([]*engineapi.ConfigObject, rowCount)
	for i := range data {
		data[i] = row(i)
	}
	columns := []TableColumn{{Key: "num", Name: "#"}, {Key: "message", Name: "Message"}}
	want := renderTable(TableOptions{Columns: columns, Data: data}, env)

	var parts []string
	writeTable(func(text string) { parts = append(parts, text) },
		TableOptions{Columns: columns, RowCount: rowCount, Row: row}, env)
	if got := strings.Join(parts, ""); got != want {
		t.Fatalf("the parts differ from renderTable's text")
	}
	if len(parts) < 2 {
		t.Errorf("written in %d part, want several", len(parts))
	}
	for i, part := range parts {
		if len(part) > tableChunkSize+200 {
			t.Errorf("part %d has %d bytes", i, len(part))
		}
	}
}

type tableOptionsDisplay struct {
	spyDisplay
	options []TableOptions
}

func (d *tableOptionsDisplay) DisplayTable(options TableOptions) {
	d.options = append(d.options, options)
}

// The table view gives the display the rows of the violations one at a
// time rather than the objects of all of them.
func TestResultsTableDisplayer_gives_the_rows_one_at_a_time(t *testing.T) {
	f := libNewResultsViewerFixture(t)
	someFile := libSampleCode(t, "someFile.cls")
	f.engine1.setResultsToReturn(engineapi.EngineRunResults{Violations: libRepeatViolation(
		libCreateViolation(f.rule1.Name, someFile, 1, 1), 3)})
	results := f.run(t, []string{someFile}, false)
	display := &tableOptionsDisplay{}
	resultsTableDisplayer{display: display}.View(results)
	if len(display.options) != 1 {
		t.Fatalf("%d tables", len(display.options))
	}
	options := display.options[0]
	if options.Data != nil || options.Row == nil || options.RowCount != results.ViolationCount() {
		t.Fatalf("Data %v, Row set %v, RowCount %d, want %d rows from Row", options.Data, options.Row != nil, options.RowCount, results.ViolationCount())
	}
	if num, _ := options.Row(0).Get("num"); num != 1 {
		t.Errorf("row 0 num = %v", num)
	}
}

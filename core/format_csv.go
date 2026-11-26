package core

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// csvField is one value of a CSV row: a string, a number, a string array or
// undefined (nil).
type csvField = any

// writeCSV writes rows as csv-stringify does with the header, quoted_string
// and array-joining cast options code analyzer uses: strings are quoted,
// arrays are joined with commas and quoted unless empty, numbers are not
// quoted, undefined values are empty, and each record ends with a newline.
func writeCSV(columns []string, rows [][]csvField) string {
	var b strings.Builder
	header := make([]csvField, len(columns))
	for i, c := range columns {
		header[i] = c
	}
	writeCSVRecord(&b, header)
	for _, row := range rows {
		writeCSVRecord(&b, row)
	}
	return b.String()
}

func writeCSVRecord(b *strings.Builder, fields []csvField) {
	for i, field := range fields {
		switch v := field.(type) {
		case nil:
		case string:
			writeCSVQuoted(b, v, true)
		case []string:
			writeCSVQuoted(b, strings.Join(v, ","), false)
		case float64:
			writeCSVUnquotedUnlessNeeded(b, engineapi.JSONNumber(v))
		case int:
			writeCSVUnquotedUnlessNeeded(b, engineapi.JSONNumber(float64(v)))
		case *int:
			if v != nil {
				writeCSVUnquotedUnlessNeeded(b, engineapi.JSONNumber(float64(*v)))
			}
		}
		if i != len(fields)-1 {
			b.WriteByte(',')
		}
	}
	b.WriteByte('\n')
}

// writeCSVQuoted writes a quoted value.  An empty string field is written as
// "" but an empty joined array is written as nothing, as csv-stringify does.
func writeCSVQuoted(b *strings.Builder, value string, isStringField bool) {
	if value == "" {
		if isStringField {
			b.WriteString(`""`)
		}
		return
	}
	b.WriteByte('"')
	b.WriteString(strings.ReplaceAll(value, `"`, `""`))
	b.WriteByte('"')
}

func writeCSVUnquotedUnlessNeeded(b *strings.Builder, value string) {
	if strings.ContainsAny(value, ",\"\n") {
		writeCSVQuoted(b, value, true)
		return
	}
	b.WriteString(value)
}

func formatResultsCSV(results *RunResults) string {
	columns := []string{"rule", "engine", "severity", "tags", "file", "startLine", "startColumn",
		"endLine", "endColumn", "message", "resources"}
	runDir := results.RunDirectory()
	rows := [][]csvField{}
	for _, v := range results.Violations() {
		rule := v.Rule()
		primary := v.CodeLocations()[v.PrimaryLocationIndex()]
		var file csvField
		if f := makeRelativeIfPossible(primary.File(), runDir); f != "" {
			file = f
		}
		rows = append(rows, []csvField{
			rule.Name(),
			rule.EngineName(),
			float64(rule.SeverityLevel()),
			rule.Tags(),
			file,
			primary.StartLine(),
			primary.StartColumn(),
			primary.EndLine(),
			primary.EndColumn(),
			v.Message(),
			v.ResourceURLs(),
		})
	}
	return writeCSV(columns, rows)
}

func formatRulesCSV(selection *RuleSelection) string {
	columns := []string{"name", "severity", "engine", "tags", "resources", "description"}
	rows := [][]csvField{}
	for _, engineName := range selection.EngineNames() {
		for _, rule := range selection.RulesFor(engineName) {
			rows = append(rows, []csvField{
				rule.Name(),
				float64(rule.SeverityLevel()),
				rule.EngineName(),
				rule.Tags(),
				rule.ResourceURLs(),
				rule.Description(),
			})
		}
	}
	return writeCSV(columns, rows)
}

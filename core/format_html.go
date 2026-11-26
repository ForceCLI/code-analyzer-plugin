package core

import (
	_ "embed"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// htmlTemplateVersion is the version of the bundled HTML template.
const htmlTemplateVersion = "0.0.14"

//go:embed output-templates/html-template-0.0.14.txt
var htmlTemplate string

const (
	htmlTimestampHole  = "{{###TIMESTAMP###}}"
	htmlRunDirHole     = "{{###RUNDIR###}}"
	htmlViolationsHole = "{{###VIOLATIONS###}}"
)

// formatHTMLTimestamp formats the time in local time as JavaScript's
// toLocaleString('en-us') does with the options code analyzer uses, such
// as "Jul 3, 2024, 9:14 AM".
func formatHTMLTimestamp(clock engineapi.Clock) string {
	return clock.Now().Local().Format("Jan 2, 2006, 3:04 PM")
}

func formatResultsHTML(results *RunResults, clock engineapi.Clock) string {
	output := toJSONResultsOutput(results, escapeHTML)
	html := strings.Replace(htmlTemplate, htmlTimestampHole, formatHTMLTimestamp(clock), 1)
	html = strings.Replace(html, htmlRunDirHole, results.RunDirectory(), 1)
	return strings.Replace(html, htmlViolationsHole, jsonStringify(output, ""), 1)
}

var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")

func escapeHTML(text string) string {
	return htmlEscaper.Replace(text)
}

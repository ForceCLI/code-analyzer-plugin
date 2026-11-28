package cmd

import (
	"embed"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// The message files are those of the code-analyzer sf plugin 5.16.0.
//
//go:embed messages/*.md
var messageFiles embed.FS

// Bundle names, the file names of messages/*.md.
const (
	bundleActionSummaryViewer   = "action-summary-viewer"
	bundleAstDumpCommand        = "ast-dump-command"
	bundleConfigCommand         = "config-command"
	bundleConfigModel           = "config-model"
	bundleConfigWriter          = "config-writer"
	bundleProgressEventListener = "progress-event-listener"
	bundleResultsViewer         = "results-viewer"
	bundleRuleViewer            = "rule-viewer"
	bundleRulesCommand          = "rules-command"
	bundleRulesWriter           = "rules-writer"
	bundleResultsWriter         = "results-writer"
	bundleRunAction             = "run-action"
	bundleRunCommand            = "run-command"
	bundleShared                = "shared"
	bundleWorkspaceUtil         = "workspace-util"
)

var (
	sectionSplit = regexp.MustCompile(`(?m)^#\s*`)
	listRow      = regexp.MustCompile(`^[*-]\s+|^ {2}`)
	listItem     = regexp.MustCompile(`(?m)^[*-]\s+`)
	specifier    = regexp.MustCompile(`%[sdifjoO]`)
)

// messageBundle holds the messages of one file.  A message written as a
// markdown list has one value for each item; any other message has one
// value.
type messageBundle map[string][]string

var loadedBundles = map[string]messageBundle{}

// loadBundle parses a message file the way the markdown loader of
// @salesforce/core does: the file is split at each line that starts with
// "#", the first line of a section is the key and the rest, trimmed, is the
// value.
func loadBundle(name string) messageBundle {
	if bundle, ok := loadedBundles[name]; ok {
		return bundle
	}
	content, err := messageFiles.ReadFile("messages/" + name + ".md")
	if err != nil {
		panic("missing message bundle " + name)
	}
	bundle := messageBundle{}
	for _, section := range sectionSplit.Split(string(content), -1) {
		if strings.TrimSpace(section) == "" {
			continue
		}
		lines := strings.Split(section, "\n")
		firstLine := lines[0]
		lines = lines[1:]
		rest := strings.TrimSpace(strings.Join(lines, "\n"))
		if firstLine == "" || rest == "" {
			continue
		}
		key := strings.TrimSpace(firstLine)
		isList := true
		for _, line := range lines {
			if strings.TrimSpace(line) != "" && !listRow.MatchString(line) {
				isList = false
				break
			}
		}
		if !isList {
			bundle[key] = []string{rest}
			continue
		}
		var values []string
		for _, item := range listItem.Split(rest, -1) {
			if strings.TrimSpace(item) == "" {
				continue
			}
			var itemLines []string
			for _, line := range strings.Split(item, "\n") {
				if strings.TrimSpace(line) != "" {
					itemLines = append(itemLines, strings.TrimSpace(line))
				}
			}
			values = append(values, strings.Join(itemLines, "\n"))
		}
		bundle[key] = values
	}
	loadedBundles[name] = bundle
	return bundle
}

// getMessages returns the values of a message with the tokens applied: the
// tokens are used in order by the values that contain a format specifier.
func getMessages(bundle, key string, tokens ...any) []string {
	values, ok := loadBundle(bundle)[key]
	if !ok {
		panic(fmt.Sprintf("Missing message %s:%s for locale en_US.", bundle, key))
	}
	var result []string
	next := 0
	for _, value := range values {
		count := len(specifier.FindAllString(value, -1))
		if count == 0 {
			result = append(result, value)
			continue
		}
		end := next + count
		if end > len(tokens) {
			end = len(tokens)
		}
		var relevant []any
		if next < end {
			relevant = tokens[next:end]
		}
		next += count
		result = append(result, utilFormat(value, relevant...))
	}
	return result
}

// getMessage returns a message with the tokens applied; the values of a list
// message are joined with newlines.
func getMessage(bundle, key string, tokens ...any) string {
	return strings.Join(getMessages(bundle, key, tokens...), "\n")
}

// utilFormat is Node's util.format for the specifiers the messages use.
func utilFormat(format string, args ...any) string {
	if len(args) == 0 {
		return format
	}
	var out strings.Builder
	a := 0
	last := 0
	for i := 0; i < len(format)-1; i++ {
		if format[i] != '%' {
			continue
		}
		next := format[i+1]
		if next == '%' {
			out.WriteString(format[last:i])
			last = i + 1
			i++
			continue
		}
		if a == len(args) {
			// With the tokens used up, only "%%" is still replaced.
			i++
			continue
		}
		var replacement string
		switch next {
		case 's':
			replacement = jsString(args[a])
		case 'd':
			replacement = jsNumberString(toJSNumber(args[a]))
		case 'i':
			replacement = jsNumberString(jsParseInt(jsString(args[a])))
		case 'f':
			replacement = jsNumberString(jsParseFloat(jsString(args[a])))
		case 'j':
			encoded, err := engineapi.MarshalJSONNoEscape(args[a])
			if err != nil {
				replacement = "[Circular]"
			} else {
				replacement = string(encoded)
			}
		case 'o', 'O':
			replacement = jsString(args[a])
		case 'c':
			replacement = ""
		default:
			continue
		}
		out.WriteString(format[last:i])
		out.WriteString(replacement)
		last = i + 2
		i++
		a++
	}
	out.WriteString(format[last:])
	for ; a < len(args); a++ {
		out.WriteString(" ")
		out.WriteString(jsString(args[a]))
	}
	return out.String()
}

// jsString converts a value to a string the way String() does in
// JavaScript for the values the plugin formats.
func jsString(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case string:
		return v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case int:
		return strconv.Itoa(v)
	case int64:
		return strconv.FormatInt(v, 10)
	case float64:
		return jsNumberString(v)
	case engineapi.SeverityLevel:
		return strconv.Itoa(int(v))
	case engineapi.LogLevel:
		return strconv.Itoa(int(v))
	case []string:
		return strings.Join(v, ",")
	case fmt.Stringer:
		return v.String()
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Sprint(value)
	}
	return string(encoded)
}

func toJSNumber(value any) float64 {
	switch v := value.(type) {
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case float64:
		return v
	case engineapi.SeverityLevel:
		return float64(v)
	case engineapi.LogLevel:
		return float64(v)
	case bool:
		if v {
			return 1
		}
		return 0
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return 0
		}
		f, err := strconv.ParseFloat(trimmed, 64)
		if err != nil {
			return math.NaN()
		}
		return f
	}
	return math.NaN()
}

var (
	jsIntPrefix   = regexp.MustCompile(`^[+-]?[0-9]+`)
	jsHexPrefix   = regexp.MustCompile(`^([+-]?)0[xX]([0-9a-fA-F]+)`)
	jsFloatPrefix = regexp.MustCompile(`^[+-]?(Infinity|([0-9]+\.?[0-9]*|\.[0-9]+)([eE][+-]?[0-9]+)?)`)
)

// jsParseInt is parseInt(s) of JavaScript: the integer at the start of s
// after leading whitespace, decimal or with a 0x prefix hexadecimal, or NaN.
func jsParseInt(s string) float64 {
	s = strings.TrimLeft(s, jsWhitespace)
	if m := jsHexPrefix.FindStringSubmatch(s); m != nil {
		n, _ := strconv.ParseUint(m[2], 16, 64)
		if m[1] == "-" {
			return -float64(n)
		}
		return float64(n)
	}
	digits := jsIntPrefix.FindString(s)
	if digits == "" {
		return math.NaN()
	}
	f, _ := strconv.ParseFloat(digits, 64)
	return f
}

// jsParseFloat is parseFloat(s) of JavaScript: the number at the start of
// s after leading whitespace, or NaN.
func jsParseFloat(s string) float64 {
	number := jsFloatPrefix.FindString(strings.TrimLeft(s, jsWhitespace))
	switch strings.TrimLeft(number, "+") {
	case "":
		return math.NaN()
	case "Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	f, _ := strconv.ParseFloat(number, 64)
	return f
}

// jsNumberString formats a number as Number.prototype.toString does.
func jsNumberString(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	return engineapi.JSONNumber(f)
}

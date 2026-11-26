package retirejs

import (
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

var messageCatalog = engineapi.MessageCatalog{
	"ConfigOverview": "RETIRE-JS ENGINE CONFIGURATION\n" +
		"To learn more about this configuration, visit:\n" +
		"  https://developer.salesforce.com/docs/platform/salesforce-code-analyzer/guide/engine-retire-js.html#retirejs-configuration-reference",

	"UnsupportedEngineName": "The RetireJsEnginePlugin does not support an engine with name '%s'.",

	"RetireJsRuleDescription": "Identifies JavaScript libraries with known vulnerabilities of %s severity.",

	"LibraryContainsKnownVulnerability": "'%s' contains a known vulnerability.",

	"VulnerableLibraryFoundInZipArchive": "'%s' was found inside of the zipped archive in '%s' which contains a known vulnerability.",

	"UpgradeToLatestVersion": "Please upgrade to latest version.",

	"VulnerabilityDetails": "Vulnerability details: %s",

	"UnexpectedErrorWhenExecutingCommand": "An unexpected error was thrown when executing the command '%s'.\nOutput from command:\n%s",

	"UnexpectedErrorWhenProcessingOutputFile": "An unexpected error was thrown when processing the output file '%s': %s",

	"FunctionThrewAnError": "The function '%s' threw an error: %s",

	"AllAttemptsToCopyFileHaveFailed": "All attempts to copy file '%s' to '%s' have failed.",

	"CouldNotGetZipEntries": "Failed to get entries from ZIP file %s. Reason: %s.",

	"CouldNotReadZipEntry": "Failed to read entry %s in ZIP file %s. Reason: %s.",

	"CouldNotExtractZip": "Failed to extract ZIP file %s. Reason: %s.",
}

func getMessage(msgID string, args ...any) string {
	return engineapi.MessageFromCatalog(messageCatalog, msgID, args...)
}

// jsonStringify formats a value as JSON.stringify(value, null, 2) does.
func jsonStringify(value any) string {
	var b strings.Builder
	writeJSON(&b, value, "")
	return b.String()
}

func writeJSON(b *strings.Builder, value any, indent string) {
	inner := indent + "  "
	switch v := value.(type) {
	case *engineapi.ConfigObject:
		keys := v.Keys()
		if len(keys) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteString("{")
		for i, k := range keys {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("\n" + inner)
			writeJSONString(b, k)
			b.WriteString(": ")
			element, _ := v.Get(k)
			writeJSON(b, element, inner)
		}
		b.WriteString("\n" + indent + "}")
	case []any:
		if len(v) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("[")
		for i, element := range v {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString("\n" + inner)
			writeJSON(b, element, inner)
		}
		b.WriteString("\n" + indent + "]")
	case string:
		writeJSONString(b, v)
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(v))
	default:
		if f, ok := engineapi.ToFloat(v); ok {
			b.WriteString(engineapi.JSONNumber(f))
			return
		}
		b.WriteString("null")
	}
}

func writeJSONString(b *strings.Builder, s string) {
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				hex := strconv.FormatInt(int64(r), 16)
				b.WriteString(`\u` + strings.Repeat("0", 4-len(hex)) + hex)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
}

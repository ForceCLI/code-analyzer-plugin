package engineapi

import (
	"fmt"
	"regexp"
)

// MessageCatalog maps message ids to templates.  A template marks each
// argument with %s or %d.
type MessageCatalog map[string]string

var messageMarker = regexp.MustCompile(`%[sd]`)

// MessageFromCatalog fills the template msgID of catalog with args.  It
// panics when the id is missing or the number of arguments differs from
// the number of markers, as the upstream function throws.
func MessageFromCatalog(catalog MessageCatalog, msgID string, args ...any) string {
	template, ok := catalog[msgID]
	if !ok {
		panic(fmt.Sprintf("Message with id %q does not exist in the message catalog.", msgID))
	}
	return FormatMessage(msgID, template, args...)
}

// FormatMessage replaces each %s or %d in template with the next argument,
// converted with JSString.
func FormatMessage(msgID, template string, args ...any) string {
	count := 0
	message := messageMarker.ReplaceAllStringFunc(template, func(match string) string {
		count++
		if count > len(args) || args[count-1] == nil {
			return match
		}
		return JSString(args[count-1])
	})
	if count != len(args) {
		panic(fmt.Sprintf("Incorrect number of variables supplied to the message '%s' in the message catalog.\nExpected amount: %d. Actual amount: %d.", msgID, count, len(args)))
	}
	return message
}

// SharedMessageCatalog holds the messages of the engine API.
var SharedMessageCatalog = MessageCatalog{
	"ConfigObjectContainsInvalidKey": `The '%s' configuration object contains an invalid key '%s'. Valid keys are: %s`,

	"ConfigValueMustBeOfType": `The '%s' configuration value must be of type '%s' instead of type '%s'.`,

	"ConfigValueMustMatchRegExp": `The '%s' configuration value is invalid. The string did not match the regular expression pattern: %s`,

	"ConfigValueMustBeCommandNameOrAbsolutePath": `The '%s' configuration value is invalid. The value must either be the name of a command that exists on ` +
		`the path (containing no file path separators) or an absolute file path; relative file paths are not allowed.`,

	"ConfigValueNotAValidSeverityLevel": `The '%s' configuration value must be one of the following: %s. Instead received: %s`,

	"ConfigPathValueDoesNotExist": `The '%s' configuration value is invalid. The path '%s' does not exist.`,

	"ConfigFileValueMustNotBeFolder": `The '%s' configuration value is invalid. The value '%s' must be a file instead of a folder`,

	"ConfigFolderValueMustNotBeFile": `The '%s' configuration value is invalid. The value '%s' must be a folder instead of a file.`,

	"ErrorParsingOutputFile": "An internal error was thrown when trying to read the internal output file '%s':\n%s'",

	"JavaCommandError": "The following call to 'java' exited with non-zero exit code.\n" +
		"  Command: %s\n" +
		"  Exit code: %d\n" +
		"  StdErr:\n%s",
}

func sharedMessage(msgID string, args ...any) string {
	return MessageFromCatalog(SharedMessageCatalog, msgID, args...)
}

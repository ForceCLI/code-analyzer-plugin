package sfge

import "github.com/ForceCLI/code-analyzer-plugin/engineapi"

var messageCatalog = engineapi.MessageCatalog{
	"ConfigOverview": "SFGE ENGINE CONFIGURATION\n" +
		"This engine is in Developer Preview and is subject to change.\n" +
		"It evaluates a subset of the Salesforce Graph Engine rules as Mangle (Datalog) programs with the\n" +
		"'aer deduce' command of aer (https://aertest.com), which must be installed.",

	"ConfigFieldDescription_aer_command": "Indicates the specific 'aer' command to use for the 'sfge' engine.\n" +
		"May be provided as the name of a command that exists on the path, or an absolute file path location.",

	"DeveloperPreviewRuleNotification": `This rule is in "Developer Preview" and is subject to change. %s`,

	"UnsupportedEngineName": `The SfgeEnginePlugin does not support an engine with the name '%s'.`,

	"InvalidConfigValue": `The '%s' configuration value is invalid. %s`,

	"CouldNotRunAer": "Could not run the command '%s' for the 'sfge' engine: %s\n" +
		"If you have aer installed, specify the command in your Code Analyzer configuration as the value of property '%s'.\n" +
		"If you choose not to install aer, you may disable the corresponding engine in your Code Analyzer configuration by setting '%s' to true.",

	"AerCommandError": "The following call to 'aer' exited with non-zero exit code.\n" +
		"  Command: %s\n" +
		"  Exit code: %d\n" +
		"  StdErr:\n%s",

	"AerLacksFacts": "The command '%s' for the 'sfge' engine runs an 'aer deduce' that does not give these facts, which the engine's rules read: %s.\n" +
		"Install a version of aer whose 'aer deduce --predicates' lists them, and specify its command in your Code Analyzer configuration as the value of property '%s' if it is not the 'aer' on the path.",

	"UnparsableAerOutput": "Could not read the output of 'aer deduce': %s",

	"WorkspaceAppearsIncomplete": `Specified workspace is missing %d possibly-relevant file(s) from the folder %s. Salesforce Graph Engine may be unable to create a complete graph of your project without all apex files included in your workspace. This may result in incomplete or incorrect results.`,

	"LoggingAerCommand": "Running aer: %s",

	"AerStdErr": "aer deduce wrote to standard error:\n%s",

	"MissingLocation": "aer deduce gave no source location for %s; leaving out its violation.",

	"FoundAer": "Found aer deduce at %s",
}

func getMessage(msgID string, args ...any) string {
	return engineapi.MessageFromCatalog(messageCatalog, msgID, args...)
}

package pmd

import "github.com/ForceCLI/code-analyzer-plugin/engineapi"

// messageCatalog holds the messages of messages.ts of
// code-analyzer-pmd-engine 0.48.0 that the pmd engine uses, followed by
// the messages of this port.
var messageCatalog = engineapi.MessageCatalog{
	"PmdConfigOverview": "PMD ENGINE CONFIGURATION\n" +
		"To learn more about this configuration, visit:\n" +
		"  https://developer.salesforce.com/docs/platform/salesforce-code-analyzer/guide/engine-pmd.html#pmd-configuration-reference",

	"SharedConfigFieldDescription_file_extensions": "Specifies the list of file extensions to associate to each rule language.\n" +
		"The rule(s) associated with a given language will run against all the files in your workspace containing one of\n" +
		"the specified file extensions. Each file extension can only be associated to one language. If a specific language\n" +
		"is not specified, then a set of default file extensions for that language will be used.",

	"PmdConfigFieldDescription_custom_rulesets": "List of xml ruleset files containing custom PMD rules to be made available for rule selection.\n" +
		"Each ruleset must be an xml file that is either:\n" +
		"  - on disk (provided as an absolute path or a relative path to 'config_root')\n" +
		"  - or a relative resource found on the Java classpath (or, for a ruleset that references another ruleset file by a path relative to the folder you run Code Analyzer from, that referenced file).\n" +
		"Not all custom rules can be fully defined within an xml ruleset file. For example, Java based rules may be defined in jar files.\n" +
		"In these cases, you will need to also add your additional files to the Java classpath using the 'java_classpath_entries' field.\n" +
		"See https://pmd.github.io/pmd/pmd_userdocs_making_rulesets.html to learn more about PMD rulesets.",

	"UnsupportedEngineName": "The PmdCpdEnginesPlugin does not support an engine with name '%s'.",

	"InvalidUserSpecifiedJavaCommand": "The '%s' configuration value is invalid. %s",

	"InvalidRuleLanguage": "The '%s' configuration value is invalid. The specified language '%s' is not one of the supported languages: %s",

	"InvalidJavaClasspathEntry": "The '%s' configuration value is invalid. The path must either be a '.jar' file or a folder.",

	"ProcessingErrorForFile": "%s issued a processing error for file '%s':\n%s",

	// The message of PmdErrorListener (PmdRuleDescriber.java) for a ruleset
	// that does not load.
	"CustomRulesetLoadError": "PMD errored when attempting to load a custom ruleset \"%s\". " +
		"Make sure the resource is a valid ruleset file on disk or on the Java classpath.\n\n" +
		"PMD Exception: \n%s",

	"InvalidFileExtensionDueToItBeingListedTwice": "The '%s' configuration object is invalid. The file extension '%s' is currently listed under more than one language: %s",

	// Messages of this port.

	"ConfigFieldDescription_java_command_unused": "Accepted for compatibility with configurations written for the Java-based PMD engine. " +
		"This engine does not run Java, so the value is not used.",

	"PmdConfigFieldDescription_java_classpath_entries_port": "List of jar files and/or folders that the Java-based PMD engine adds to the Java classpath.\n" +
		"Each entry may be given as an absolute path or a relative path to 'config_root'.\n" +
		"This engine does not run Java: it reads the rulesets of 'custom_rulesets' from these jar files (and from the jar files in these folders),\n" +
		"and lists the rules of the Java classes in them without running them.",

	"RulesNotPorted": "%d of the %d selected pmd rules are not ported to this version of the pmd engine and were not run, so their violations are not reported.",

	"RulesNotPortedList": "The selected pmd rules that were not run: %s",

	"NoRulesInRuleset": "PMD threw an unexpected exception:\nNo rules found in ruleset %s",

	"JavaRuleNotRun": "The pmd rule '%s' was not run: its class %s comes from the jar files of 'engines.pmd.java_classpath_entries', and this version of the pmd engine does not run Java. Its violations are not reported.",

	"RuleNotRunMissingXPath": "The pmd rule '%s' was not run: it has no XPath expression.",

	"RuleNotRunInvalidXPath": "The pmd rule '%s' was not run: its XPath expression is invalid: %s",
}

func getMessage(msgID string, args ...any) string {
	return engineapi.MessageFromCatalog(messageCatalog, msgID, args...)
}

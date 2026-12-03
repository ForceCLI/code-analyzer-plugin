package cpd

import "github.com/ForceCLI/code-analyzer-plugin/engineapi"

// messageCatalog holds the messages of messages.ts of
// code-analyzer-pmd-engine 0.48.0 that the cpd engine uses, followed by
// the messages of this port.
var messageCatalog = engineapi.MessageCatalog{
	"CpdConfigOverview": "CPD ENGINE CONFIGURATION\n" +
		"To learn more about this configuration, visit:\n" +
		"  https://developer.salesforce.com/docs/platform/salesforce-code-analyzer/guide/engine-cpd.html#cpd-configuration-reference",

	"SharedConfigFieldDescription_file_extensions": "Specifies the list of file extensions to associate to each rule language.\n" +
		"The rule(s) associated with a given language will run against all the files in your workspace containing one of\n" +
		"the specified file extensions. Each file extension can only be associated to one language. If a specific language\n" +
		"is not specified, then a set of default file extensions for that language will be used.",

	"CpdConfigFieldDescription_minimum_tokens": "Specifies the minimum tokens threshold for each rule language.\n" +
		"The minimum tokens threshold is the number of tokens required to be in a duplicate block of code in order to be\n" +
		"reported as a violation. The concept of a token may be defined differently per language, but in general it is a\n" +
		"distinct basic element of source code. For example, this could be language specific keywords, identifiers,\n" +
		"operators, literals, and more. See https://docs.pmd-code.org/latest/pmd_userdocs_cpd.html to learn more.\n" +
		"If a value for a language is unspecified, then the default value of 100 will be used for that language.",

	"CpdConfigFieldDescription_skip_duplicate_files": "Indicates whether to ignore multiple copies of files of the same name and length.",

	"UnsupportedEngineName": "The PmdCpdEnginesPlugin does not support an engine with name '%s'.",

	"InvalidRuleLanguage": "The '%s' configuration value is invalid. The specified language '%s' is not one of the supported languages: %s",

	"ProcessingErrorForFile": "%s issued a processing error for file '%s':\n%s",

	"DetectCopyPasteForLanguageRuleDescription": "Identify duplicate code blocks within your workspace files associated with the '%s' language.",

	"DetectCopyPasteForLanguageViolationMessage": "Duplicate code detected for language '%s'. Found %d code locations containing the same block of code consisting of %d tokens across %d lines.",

	"InvalidPositiveInteger": "The '%s' configuration value is invalid. The value must be a positive integer.",

	// Messages of this port.

	"ConfigFieldDescription_java_command_unused": "Accepted for compatibility with configurations written for the Java-based CPD engine. " +
		"This engine does not run Java, so the value is not used.",

	"RunningCpdForLanguage": "Running CPD for language '%s' with %d file(s) to scan using minimumTokens=%d and skipDuplicateFiles=%s.",
}

func getMessage(msgID string, args ...any) string {
	return engineapi.MessageFromCatalog(messageCatalog, msgID, args...)
}

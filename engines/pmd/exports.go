package pmd

import "github.com/ForceCLI/code-analyzer-plugin/engineapi"

// The functions of this file give the cpd engine, which shares its
// configuration fields and file handling with the pmd engine as upstream's
// code-analyzer-pmd-engine package does, access to the pmd engine's
// implementation.

// AllLanguages returns the languages that have file extensions in the
// configuration (the values of upstream's Language enum), in upstream's
// order.
func AllLanguages() []string {
	return append([]string{}, allLanguages...)
}

// DecodeUTF8 decodes a file as Java's UTF-8 decoder does when it replaces
// malformed input.
func DecodeUTF8(data []byte) string {
	return decodeUTF8(data)
}

// ExtractJavaCommand validates java_command as upstream validates it
// before running it, and returns it ("" when none is given).
func ExtractJavaCommand(extractor *engineapi.ConfigValueExtractor) (string, error) {
	return extractJavaCommand(extractor)
}

// ExtractFileExtensions validates file_extensions and returns the
// extensions of each language, with upstream's defaults and messages.
func ExtractFileExtensions(extractor *engineapi.ConfigValueExtractor) (map[string][]string, error) {
	return extractFileExtensions(extractor)
}

// FileExtensionsObject returns the file extensions as a configuration
// object with the languages in upstream's order.
func FileExtensionsObject(extensions map[string][]string) *engineapi.ConfigObject {
	return fileExtensionsObject(extensions)
}

// ExtensionToLanguage maps each lower case file extension to its
// language.
func ExtensionToLanguage(fileExtensions map[string][]string) map[string]string {
	return extensionToLanguage(fileExtensions)
}

// NodeExtname returns the extension of a path as Node's path.extname
// does.
func NodeExtname(path string) string {
	return nodeExtname(path)
}

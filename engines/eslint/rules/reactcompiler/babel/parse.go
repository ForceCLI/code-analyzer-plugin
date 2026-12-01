package babel

import "strings"

// ParseError is the error of a file that the compiler's parser rejects.
// The React Compiler rules ignore it: the file gets no diagnostics.
type ParseError struct {
	Message string
}

func (e *ParseError) Error() string { return e.Message }

// IsTypeScriptFile reports whether the rules parse a file with
// @babel/parser (a filename ending in .ts or .tsx) rather than with
// hermes-parser.
func IsTypeScriptFile(filename string) bool {
	return strings.HasSuffix(filename, ".ts") || strings.HasSuffix(filename, ".tsx")
}

// Parse returns the File node that the React Compiler rules of
// eslint-plugin-react-hooks 7.1.1 get for a source file
// (RunReactCompiler.ts): for a .ts or .tsx file the AST of @babel/parser
// with {sourceFilename: filename, sourceType: 'unambiguous', plugins:
// ['typescript', 'jsx']}, for any other file the AST of hermes-parser with
// {babel: true, enableExperimentalComponentSyntax: true, sourceFilename:
// filename, sourceType: 'module'}. It returns a *ParseError when that
// parser rejects the file.
func Parse(source, filename string) (*Node, error) {
	if IsTypeScriptFile(filename) {
		return parseTypeScript(source, filename)
	}
	return parseHermes(source, filename)
}

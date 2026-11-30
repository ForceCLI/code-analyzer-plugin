package typeutil

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/typeinfo"
)

// GetParserServicesIfAvailable is getParserServices(context, true)
// (allowWithoutFullTypeInformation) for a rule that reads the program
// only when it is there: the file's parser services, or nil when the file
// was parsed without a program.
func GetParserServicesIfAvailable(ctx *linter.RuleContext) *typeinfo.Services {
	if s, ok := ctx.SourceCode.ParserServices[typeinfo.ServicesKey].(*typeinfo.Services); ok && s != nil {
		return s
	}
	return nil
}

package pmd

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/msgfmt"

// makeMessage is RuleContext.makeMessage (see msgfmt.MakeMessage).
func makeMessage(message string, args []string, property func(name string) (string, bool)) (string, error) {
	return msgfmt.MakeMessage(message, args, property)
}

// formatMessage formats a MessageFormat pattern (see msgfmt.Format).
func formatMessage(pattern string, args []string) (string, error) {
	return msgfmt.Format(pattern, args)
}

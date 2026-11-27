package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils/regexpp"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

const regExpValidFlags = "dgimsuvy"

// noInvalidRegExp ports no-invalid-regexp.
func noInvalidRegExp(ctx *linter.RuleContext) linter.Listeners {
	var options struct {
		AllowConstructorFlags []string `json:"allowConstructorFlags"`
	}
	_ = ctx.DecodeOption(0, &options)
	var allowedFlags []string
	if options.AllowConstructorFlags != nil {
		temp := strings.Join(options.AllowConstructorFlags, "")
		temp = strings.Map(func(r rune) rune {
			if strings.ContainsRune(regExpValidFlags, r) {
				return -1
			}
			return r
		}, temp)
		seen := map[rune]bool{}
		for _, r := range temp {
			if !seen[r] {
				seen[r] = true
				allowedFlags = append(allowedFlags, string(r))
			}
		}
	}
	allFlags := strings.Split(regExpValidFlags, "")
	allFlags = append(allFlags, allowedFlags...)
	includes := func(list []string, s string) bool {
		for _, x := range list {
			if x == s {
				return true
			}
		}
		return false
	}

	validatePattern := func(pattern string, flags regexpp.PatternFlags) string {
		if err := regexpp.NewValidator(regexpp.Options{}, nil).ValidatePattern(pattern, &flags); err != nil {
			return err.Error()
		}
		return ""
	}
	// validateFlags returns the problem with the flags, or "".
	validateFlags := func(flags *string, flagsToCheck *string) string {
		var duplicateFlags []string
		if flagsToCheck != nil {
			for _, r := range *flagsToCheck {
				if includes(allFlags, string(r)) {
					duplicateFlags = append(duplicateFlags, string(r))
				}
			}
		}
		if flags != nil && strings.Contains(*flags, "u") && strings.Contains(*flags, "v") {
			return "Regex 'u' and 'v' flags cannot be used together"
		}
		if len(duplicateFlags) > 0 {
			return "Duplicate flags ('" + strings.Join(duplicateFlags, "") + "') supplied to RegExp constructor"
		}
		if flagsToCheck == nil || *flagsToCheck == "" {
			return ""
		}
		return "Invalid flags supplied to RegExp constructor '" + *flagsToCheck + "'"
	}
	stringValue := func(node ast.Node) (string, bool) {
		lit, ok := node.(*ast.Literal)
		if !ok {
			return "", false
		}
		s, ok := lit.Value.(string)
		return s, ok
	}

	check := func(node ast.Node, callee ast.Node, args []ast.Node) {
		if id, ok := callee.(*ast.Identifier); !ok || id.Name != "RegExp" {
			return
		}
		var flags *string
		if len(args) < 2 {
			empty := ""
			flags = &empty
		} else if s, ok := stringValue(args[1]); ok {
			flags = &s
		}
		flagsToCheck := flags
		if flags != nil && *flags != "" {
			remaining := *flags
			for _, f := range allFlags {
				remaining = strings.Replace(remaining, f, "", 1)
			}
			flagsToCheck = &remaining
		}
		report := func(message string) {
			ctx.Report(linter.ReportDescriptor{Node: node.(linter.Locatable), MessageID: "regexMessage", Data: map[string]any{"message": message}})
		}
		if message := validateFlags(flags, flagsToCheck); message != "" {
			report(message)
			return
		}
		if len(args) == 0 {
			return
		}
		pattern, ok := stringValue(args[0])
		if !ok {
			return
		}
		var message string
		if flags == nil {
			// With unknown flags, the pattern is reported only when it is
			// invalid with each of the u flag, the v flag and neither.
			message = validatePattern(pattern, regexpp.PatternFlags{Unicode: true})
			if message != "" {
				message = validatePattern(pattern, regexpp.PatternFlags{UnicodeSets: true})
			}
			if message != "" {
				message = validatePattern(pattern, regexpp.PatternFlags{})
			}
		} else {
			message = validatePattern(pattern, regexpp.PatternFlags{Unicode: strings.Contains(*flags, "u"), UnicodeSets: strings.Contains(*flags, "v")})
		}
		if message != "" {
			report(message)
		}
	}
	return linter.Listeners{
		"CallExpression, NewExpression": func(n ast.Node) {
			switch node := n.(type) {
			case *ast.CallExpression:
				check(node, node.Callee, node.Arguments)
			case *ast.NewExpression:
				check(node, node.Callee, node.Arguments)
			}
		},
	}
}

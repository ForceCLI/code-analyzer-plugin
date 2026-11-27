package lwcplatform

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/minimatch"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// jsSpace is the set of characters of JavaScript's \s, for character
// classes of Go regular expressions.
const jsSpace = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

func isJSSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

// jsTrim ports String.prototype.trim.
func jsTrim(s string) string {
	return strings.TrimFunc(s, isJSSpace)
}

var inlineDisablePattern = regexp.MustCompile(`^[` + jsSpace + `]*(eslint-disable(?:-next)?-line)[` + jsSpace + `]*(.*)$`)

// noInlineDisable ports no-inline-disable.
func noInlineDisable(ctx *linter.RuleContext) linter.Listeners {
	var whitelist map[string]any
	hasWhitelist := false
	if option, ok := ctx.Option(0).(map[string]any); ok {
		whitelist, hasWhitelist = option["whitelist"].(map[string]any)
	}
	isWhitelisted := func(rule string) bool {
		if !hasWhitelist {
			return false
		}
		paths, _ := whitelist[rule].([]any)
		for _, p := range paths {
			pattern, _ := p.(string)
			if minimatch.Match(ctx.Filename, pattern, minimatch.Options{Dot: true}) {
				return true
			}
		}
		return false
	}
	return linter.Listeners{
		"Program": func(ast.Node) {
			for _, comment := range ctx.SourceCode.GetAllComments() {
				if comment.Type != "Line" {
					continue
				}
				match := inlineDisablePattern.FindStringSubmatch(comment.Value)
				if match == nil || match[2] == "" {
					continue
				}
				rules := jsTrim(match[2])
				if rules == "" {
					continue
				}
				for _, rule := range strings.Split(rules, ",") {
					rule = jsTrim(rule)
					if isWhitelisted(rule) {
						continue
					}
					end := comment.Loc.End
					ctx.Report(linter.ReportDescriptor{
						Loc:     &linter.ReportLoc{Start: ast.Position{Line: comment.Loc.Start.Line, Column: -1}, End: &end},
						Message: "Inline rule disablement not allowed: " + rule,
					})
				}
			}
		},
	}
}

func processDeclaredInScope(s *scope.Scope) bool {
	for _, v := range s.Variables {
		if v.Name == "process" {
			return true
		}
	}
	return false
}

// nameOf returns node.name for nodes that have a name, and "undefined"
// and false for others.
func nameOf(n ast.Node) (string, bool) {
	switch v := n.(type) {
	case *ast.Identifier:
		return v.Name, true
	case *ast.PrivateIdentifier:
		return v.Name, true
	case *ast.JSXIdentifier:
		return v.Name, true
	}
	return "undefined", false
}

// propertyOf returns node.property: the property of a member expression
// or a meta property, and nil for other nodes.
func propertyOf(n ast.Node) ast.Node {
	switch v := n.(type) {
	case *ast.MemberExpression:
		return v.Property
	case *ast.MetaProperty:
		return v.Property
	}
	return nil
}

// noProcessEnv ports no-process-env.
func noProcessEnv(ctx *linter.RuleContext) linter.Listeners {
	validate := func(node ast.Node, envIdentifier, propertyIdentifier ast.Node) {
		if processDeclaredInScope(ctx.SourceCode.GetScope(node)) {
			return
		}
		switch {
		case envIdentifier == nil:
			ctx.Report(linter.ReportDescriptor{Node: node, Message: "Usage of `process` is not allowed"})
		case propertyIdentifier == nil:
			env, _ := nameOf(envIdentifier)
			ctx.Report(linter.ReportDescriptor{Node: node, Message: "Usage of `process." + env + "` is not allowed"})
		default:
			property, ok := nameOf(propertyIdentifier)
			if ok && property != "" {
				env, _ := nameOf(envIdentifier)
				ctx.Report(linter.ReportDescriptor{Node: node, Message: "Usage of `process." + env + "." + property + "` is not allowed"})
			}
		}
	}
	return linter.Listeners{
		"ExpressionStatement > Identifier": func(n ast.Node) {
			if n.(*ast.Identifier).Name != "process" {
				return
			}
			if !processDeclaredInScope(ctx.SourceCode.GetScope(n)) {
				ctx.Report(linter.ReportDescriptor{Node: n, Message: "Usage of `process` is not allowed"})
			}
		},
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			objectName, objectHasName := nameOf(node.Object)
			propertyName, propertyHasName := nameOf(node.Property)
			parent := node.GetParent()
			if objectHasName && objectName == "process" {
				validate(node, node.Property, propertyOf(parent))
			} else if objectHasName && objectName == "global" && propertyHasName && propertyName == "process" {
				validate(node, propertyOf(parent), propertyOf(parent.GetParent()))
			}
		},
	}
}

var validHintValues = map[string][]string{
	"@salesforce/client/formFactor": {"SMALL", "LARGE"},
}

var hintPattern = regexp.MustCompile(`^"([^` + jsSpace + `"]+)"[` + jsSpace + `]*:[` + jsSpace + `]*"([^"]*)"$`)

// validDynamicImportHint ports valid-dynamic-import-hint.
func validDynamicImportHint(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ImportExpression": func(n ast.Node) {
			node := n.(*ast.ImportExpression)
			comments := ctx.SourceCode.GetCommentsAfter(node.Source)
			if len(comments) == 0 {
				return
			}
			hint := hintPattern.FindStringSubmatch(jsTrim(comments[0].Value))
			if hint == nil {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unrecognizedHint"})
				return
			}
			if node.Source.Type() != "Literal" {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "nonStringLiteralModuleName"})
			}
			key, value := hint[1], hint[2]
			// Upstream looks the key up in a plain object, which finds the
			// properties of Object.prototype ("toString", "constructor") and
			// then throws for calling includes on them; the port treats
			// them as unknown keys.
			values := validHintValues[key]
			valid := false
			for _, v := range values {
				if v == value {
					valid = true
					break
				}
			}
			if !valid {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalidKeyOrValue", Data: map[string]any{"key": key, "value": value}})
			}
		},
	}
}

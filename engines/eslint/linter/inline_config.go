package linter

import (
	"regexp"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Directive is an eslint-disable, eslint-enable, eslint-disable-line or
// eslint-disable-next-line comment.
type Directive struct {
	// Type is "disable", "enable", "disable-line" or "disable-next-line".
	Type          string
	Node          *Token
	Value         string
	Justification string
}

// DirectiveProblem is a problem of a directive comment; RuleID is empty
// for null.
type DirectiveProblem struct {
	RuleID  string
	Message string
	Loc     ast.SourceLocation
}

type disableDirectivesResult struct {
	problems   []DirectiveProblem
	directives []Directive
}

type inlineGlobal struct {
	value    string
	comments []*Token
}

// InlineRuleConfig is the rule configuration of an /* eslint */ comment.
type InlineRuleConfig struct {
	Rules OrderedObject
	Loc   ast.SourceLocation
}

var lineCommentDirective = regexp.MustCompile(`^eslint-disable-(?:next-)?line$`)

func isDirectiveLabel(label string) bool {
	switch label {
	case "eslint", "eslint-env", "eslint-enable", "eslint-disable", "eslint-disable-line", "eslint-disable-next-line",
		"exported", "global", "globals":
		return true
	}
	return false
}

// GetInlineConfigNodes returns the comments that are directives: block
// comments with any directive and line comments with eslint-disable-line
// or eslint-disable-next-line.
func (sc *SourceCode) GetInlineConfigNodes() []*Token {
	if sc.configNodesDone {
		return sc.configNodes
	}
	nodes := []*Token{}
	for _, comment := range sc.comments {
		if comment.Type == "Shebang" {
			continue
		}
		directive, ok := ParseDirective(comment.Value)
		if !ok || !isDirectiveLabel(directive.Label) {
			continue
		}
		if sc.Language == LanguageCSS && !cssDirectiveLabel(directive.Label) {
			continue
		}
		if comment.Type != "Line" || lineCommentDirective.MatchString(directive.Label) {
			nodes = append(nodes, comment)
		}
	}
	sc.configNodes, sc.configNodesDone = nodes, true
	return nodes
}

// GetDisableDirectives returns the disable and enable directives and the
// problems of directive comments.
func (sc *SourceCode) GetDisableDirectives() ([]Directive, []DirectiveProblem) {
	if sc.disable != nil {
		return sc.disable.directives, sc.disable.problems
	}
	result := &disableDirectivesResult{}
	for _, comment := range sc.GetInlineConfigNodes() {
		directive, _ := ParseDirective(comment.Value)
		lineCommentSupported := lineCommentDirective.MatchString(directive.Label)
		if comment.Type == "Line" && !lineCommentSupported {
			continue
		}
		if directive.Label == "eslint-disable-line" && comment.Loc.Start.Line != comment.Loc.End.Line {
			result.problems = append(result.problems, DirectiveProblem{
				Message: directive.Label + " comment should not span multiple lines.",
				Loc:     comment.Loc,
			})
			continue
		}
		switch directive.Label {
		case "eslint-disable", "eslint-enable", "eslint-disable-next-line", "eslint-disable-line":
			result.directives = append(result.directives, Directive{
				Type:          directive.Label[len("eslint-"):],
				Node:          comment,
				Value:         directive.Value,
				Justification: directive.Justification,
			})
		}
	}
	sc.disable = result
	return result.directives, result.problems
}

// ApplyInlineConfig reads the /* exported */, /* global */ and /* eslint */
// comments. It records the globals and exported names for Finalize, and
// returns the rule configurations of /* eslint */ comments and the
// problems of the comments.
func (sc *SourceCode) ApplyInlineConfig() ([]InlineRuleConfig, []DirectiveProblem) {
	var problems []DirectiveProblem
	var configs []InlineRuleConfig
	sc.inlineGlobals = map[string]*inlineGlobal{}
	sc.inlineGlobalIDs = nil
	sc.exported = nil
	exportedSeen := map[string]bool{}
	for _, comment := range sc.GetInlineConfigNodes() {
		directive, _ := ParseDirective(comment.Value)
		switch directive.Label {
		case "exported":
			for _, name := range ParseListConfig(directive.Value) {
				if !exportedSeen[name] {
					exportedSeen[name] = true
					sc.exported = append(sc.exported, name)
				}
			}
		case "globals", "global":
			for _, entry := range ParseStringConfig(directive.Value) {
				var setting any
				if entry.Set {
					setting = entry.Value
				}
				normalized, err := normalizeConfigGlobal(setting)
				if err != nil {
					problems = append(problems, DirectiveProblem{Loc: comment.Loc, Message: err.Error()})
					continue
				}
				if g := sc.inlineGlobals[entry.Name]; g != nil {
					g.comments = append(g.comments, comment)
					g.value = normalized
				} else {
					sc.inlineGlobals[entry.Name] = &inlineGlobal{value: normalized, comments: []*Token{comment}}
					sc.inlineGlobalIDs = append(sc.inlineGlobalIDs, entry.Name)
				}
			}
		case "eslint":
			rules, err := ParseJSONLikeConfig(directive.Value)
			if err != nil {
				problems = append(problems, DirectiveProblem{Loc: comment.Loc, Message: err.Error()})
				continue
			}
			configs = append(configs, InlineRuleConfig{Rules: rules, Loc: comment.Loc})
		}
	}
	return configs, problems
}

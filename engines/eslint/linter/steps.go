package linter

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// CodePathSteps returns the traversal steps of a tree with the code path
// events of the code path analysis port, children in the order of
// visitorKeys.
func CodePathSteps(program ast.Node, visitorKeys map[string][]string) ([]Step, error) {
	var opts []codepath.Option
	if visitorKeys != nil {
		opts = append(opts, codepath.WithVisitorKeys(visitorKeys))
	}
	cpSteps, err := codepath.Steps(program, opts...)
	if err != nil {
		return nil, err
	}
	steps := make([]Step, len(cpSteps))
	for i, s := range cpSteps {
		switch s.Kind {
		case codepath.EnterNode:
			steps[i] = Step{Kind: StepVisit, Target: s.Node, Phase: PhaseEnter}
		case codepath.ExitNode:
			steps[i] = Step{Kind: StepVisit, Target: s.Node, Phase: PhaseExit}
		default:
			steps[i] = Step{Kind: StepCall, Method: s.Method, Args: s.Args()}
		}
	}
	return steps, nil
}

// babelVisitorKeys are the visitor keys of @babel/eslint-parser, which
// differ from typescript-eslint's in the place of decorators and type
// annotations.
var babelVisitorKeys = func() map[string][]string {
	keys := make(map[string][]string, len(ast.TSESTreeVisitorKeys))
	for k, v := range ast.TSESTreeVisitorKeys {
		keys[k] = v
	}
	keys["Property"] = []string{"decorators", "key", "value"}
	keys["PropertyDefinition"] = []string{"decorators", "typeAnnotation", "key", "value"}
	keys["MethodDefinition"] = []string{"decorators", "key", "value"}
	keys["Identifier"] = []string{"typeAnnotation", "decorators"}
	keys["AssignmentPattern"] = []string{"left", "right", "decorators"}
	return keys
}()

// VisitorKeysFor returns the visitor keys of the parser a flavor follows:
// Babel's for FlavorBabel, typescript-eslint's otherwise (espree trees
// have no TypeScript children, so its keys give the same order).
func VisitorKeysFor(flavor ast.Flavor) map[string][]string {
	if flavor == ast.FlavorBabel {
		return babelVisitorKeys
	}
	return ast.TSESTreeVisitorKeys
}

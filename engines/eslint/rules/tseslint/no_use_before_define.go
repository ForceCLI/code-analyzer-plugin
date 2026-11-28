package tseslint

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-use-before-define", noUseBeforeDefine) }

var noUseBeforeDefineSentinelType = regexp.MustCompile(`^(?:(?:Function|Class)(?:Declaration|Expression)|ArrowFunctionExpression|CatchClause|ImportDeclaration|ExportNamedDeclaration)$`)

type noUseBeforeDefineOptions struct {
	allowNamedExports, classes, enums, functions, ignoreTypeReferences, typedefs, variables bool
}

func parseNoUseBeforeDefineOptions(option any) noUseBeforeDefineOptions {
	o := noUseBeforeDefineOptions{classes: true, enums: true, functions: true, ignoreTypeReferences: true, typedefs: true, variables: true}
	switch v := option.(type) {
	case string:
		o.functions = v != "nofunc"
	case map[string]any:
		notFalse := func(key string) bool { return v[key] != false }
		o.functions = notFalse("functions")
		o.classes = notFalse("classes")
		o.enums = notFalse("enums")
		o.variables = notFalse("variables")
		o.typedefs = notFalse("typedefs")
		o.ignoreTypeReferences = notFalse("ignoreTypeReferences")
		o.allowNamedExports = notFalse("allowNamedExports")
	}
	return o
}

func isInRange(node ast.Node, location int) bool {
	if node == nil {
		return false
	}
	r := node.GetRange()
	return r[0] <= location && location <= r[1]
}

// noUseBeforeDefineIsInInitializer is isInInitializer of
// no-use-before-define.
func noUseBeforeDefineIsInInitializer(variable *scope.Variable, reference *scope.Reference) bool {
	if variable.Scope != reference.From {
		return false
	}
	node := variable.Identifiers[0].GetParent()
	location := reference.Identifier.GetRange()[1]
	for node != nil {
		if d, ok := node.(*ast.VariableDeclarator); ok {
			if isInRange(d.Init, location) {
				return true
			}
			switch loop := d.GetParent().GetParent().(type) {
			case *ast.ForInStatement:
				if isInRange(loop.Right, location) {
					return true
				}
			case *ast.ForOfStatement:
				if isInRange(loop.Right, location) {
					return true
				}
			}
			break
		} else if p, ok := node.(*ast.AssignmentPattern); ok {
			if isInRange(p.Right, location) {
				return true
			}
		} else if noUseBeforeDefineSentinelType.MatchString(node.Type()) {
			break
		}
		node = node.GetParent()
	}
	return false
}

// noUseBeforeDefine ports no-use-before-define.
func noUseBeforeDefine(ctx *linter.RuleContext) linter.Listeners {
	options := parseNoUseBeforeDefineOptions(ctx.Option(0))
	isForbidden := func(variable *scope.Variable, reference *scope.Reference) bool {
		if options.ignoreTypeReferences && (reference.IsTypeReference || referenceContainsTypeQuery(reference.Identifier)) {
			return false
		}
		def := variable.Defs[0]
		outer := variable.Scope.VariableScope != reference.From.VariableScope
		switch {
		case def.Type == scope.DefFunctionName:
			return options.functions
		case def.Type == scope.DefClassName && outer:
			return options.classes
		case def.Type == scope.DefVariable && outer:
			return options.variables
		case def.Type == scope.DefTSEnumName && outer:
			return options.enums
		case def.Type == scope.DefType:
			return options.typedefs
		}
		return true
	}
	isDefinedBeforeUse := func(variable *scope.Variable, reference *scope.Reference) bool {
		return variable.Identifiers[0].GetRange()[1] <= reference.Identifier.GetRange()[1] &&
			!(reference.IsValueReference && noUseBeforeDefineIsInInitializer(variable, reference))
	}
	isClassRefInClassDecorator := func(variable *scope.Variable, reference *scope.Reference) bool {
		def := variable.Defs[0]
		if def.Type != scope.DefClassName {
			return false
		}
		r := reference.Identifier.GetRange()
		for _, deco := range tsutil.Decorators(def.Node) {
			dr := deco.GetRange()
			if r[0] >= dr[0] && r[1] <= dr[1] {
				return true
			}
		}
		return false
	}
	isNamedExports := func(reference *scope.Reference) bool {
		s, ok := reference.Identifier.GetParent().(*ast.ExportSpecifier)
		return ok && s.Local == reference.Identifier
	}
	var findVariablesInScope func(s *scope.Scope)
	findVariablesInScope = func(s *scope.Scope) {
		for _, reference := range s.References {
			variable := reference.Resolved
			report := func() {
				ctx.Report(linter.ReportDescriptor{
					Node:      reference.Identifier,
					MessageID: "noUseBeforeDefine",
					Data:      map[string]any{"name": identifierName(reference.Identifier)},
				})
			}
			if reference.Init {
				continue
			}
			if !options.allowNamedExports && isNamedExports(reference) {
				if variable == nil || !isDefinedBeforeUse(variable, reference) {
					report()
				}
				continue
			}
			if variable == nil {
				continue
			}
			if len(variable.Identifiers) == 0 ||
				isDefinedBeforeUse(variable, reference) ||
				!isForbidden(variable, reference) ||
				isClassRefInClassDecorator(variable, reference) ||
				reference.From.Type == scope.TypeFunctionType {
				continue
			}
			report()
		}
		for _, child := range s.ChildScopes {
			findVariablesInScope(child)
		}
	}
	return linter.Listeners{
		"Program": func(node ast.Node) {
			findVariablesInScope(ctx.SourceCode.GetScope(node))
		},
	}
}

func identifierName(node ast.Node) string {
	switch n := node.(type) {
	case *ast.Identifier:
		return n.Name
	case *ast.JSXIdentifier:
		return n.Name
	}
	return ""
}

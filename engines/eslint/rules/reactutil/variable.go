package reactutil

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// FindVariable reports whether a variable called name is in variables.
func FindVariable(variables []*scope.Variable, name string) bool {
	return GetVariable(variables, name) != nil
}

// GetVariable returns the variable called name in variables, or nil.
func GetVariable(variables []*scope.Variable, name string) *scope.Variable {
	for _, v := range variables {
		if v.Name == name {
			return v
		}
	}
	return nil
}

// GetVariableFromContext looks for the variable called name in the scope
// of node and its upper scopes; in each scope it also looks in the first
// child scope and that scope's first child scope.
func GetVariableFromContext(ctx *linter.RuleContext, node ast.Node, name string) *scope.Variable {
	for s := ctx.SourceCode.GetScope(node); s != nil; s = s.Upper {
		variable := GetVariable(s.Variables, name)
		if variable == nil && len(s.ChildScopes) > 0 {
			variable = GetVariable(s.ChildScopes[0].Variables, name)
			if variable == nil && len(s.ChildScopes[0].ChildScopes) > 0 {
				variable = GetVariable(s.ChildScopes[0].ChildScopes[0].Variables, name)
			}
		}
		if variable != nil {
			return variable
		}
	}
	return nil
}

// FindVariableByName returns the node a variable's first definition gives
// it: the right side of a Flow type alias, the import specifier of an
// import, or the initializer of a declarator (nil when there is none).
func FindVariableByName(ctx *linter.RuleContext, node ast.Node, name string) ast.Node {
	variable := GetVariableFromContext(ctx, node, name)
	if variable == nil || len(variable.Defs) == 0 || variable.Defs[0].Node == nil {
		return nil
	}
	def := variable.Defs[0]
	if def.Node.Type() == "TypeAlias" {
		return Child(def.Node, "right")
	}
	if def.Type == scope.DefImportBinding {
		return def.Node
	}
	return Child(def.Node, "init")
}

// GetLatestVariableDefinition returns the last definition of a variable.
func GetLatestVariableDefinition(variable *scope.Variable) *scope.Definition {
	if len(variable.Defs) == 0 {
		return nil
	}
	return variable.Defs[len(variable.Defs)-1]
}

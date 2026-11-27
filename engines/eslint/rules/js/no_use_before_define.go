package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func isClassStaticInitializerScope(s *scope.Scope) bool {
	switch s.Type {
	case scope.TypeClassStaticBlock:
		return true
	case scope.TypeClassFieldInitializer:
		return boolProp(s.Block.GetParent(), "static")
	}
	return false
}

// isFromSeparateExecutionContext reports whether a reference is in a
// function other than the one of its variable, not counting static class
// initializers.
func isFromSeparateExecutionContext(reference *scope.Reference) bool {
	variable := reference.Resolved
	s := reference.From
	for variable.Scope.VariableScope != s.VariableScope {
		if !isClassStaticInitializerScope(s.VariableScope) {
			return true
		}
		s = s.VariableScope.Upper
	}
	return false
}

func isInClassStaticInitializerRange(body ast.Node, location int) bool {
	for _, member := range body.(*ast.ClassBody).Body {
		switch m := member.(type) {
		case *ast.StaticBlock:
			if isInRange(m, location) {
				return true
			}
		case *ast.PropertyDefinition:
			if m.Static && m.Value != nil && isInRange(m.Value, location) {
				return true
			}
		}
	}
	return false
}

func isEvaluatedDuringInitialization(reference *scope.Reference) bool {
	if isFromSeparateExecutionContext(reference) {
		return false
	}
	location := reference.Identifier.GetRange()[1]
	definition := reference.Resolved.Defs[0]
	if definition.Type == scope.DefClassName {
		classDefinition := definition.Node
		return isInRange(classDefinition, location) && !isInClassStaticInitializerRange(nodeProp(classDefinition, "body"), location)
	}
	for node := definition.Name.GetParent(); node != nil; node = node.GetParent() {
		switch n := node.(type) {
		case *ast.VariableDeclarator:
			if isInRange(n.Init, location) {
				return true
			}
			loop := n.GetParent().GetParent()
			return forInOfType.MatchString(loop.Type()) && isInRange(nodeProp(loop, "right"), location)
		case *ast.AssignmentPattern:
			if isInRange(n.Right, location) {
				return true
			}
		default:
			if sentinelType.MatchString(node.Type()) {
				return false
			}
		}
	}
	return false
}

func referenceContainsTypeQuery(node ast.Node) bool {
	switch node.Type() {
	case "TSTypeQuery":
		return true
	case "TSQualifiedName", "Identifier":
		return referenceContainsTypeQuery(node.GetParent())
	}
	return false
}

func isClassRefInClassDecorator(variable *scope.Variable, reference *scope.Reference) bool {
	if variable.Defs[0].Type != scope.DefClassName {
		return false
	}
	var decorators []ast.Node
	switch n := variable.Defs[0].Node.(type) {
	case *ast.ClassDeclaration:
		decorators = n.Decorators
	case *ast.ClassExpression:
		decorators = n.Decorators
	}
	r := reference.Identifier.GetRange()
	for _, d := range decorators {
		if r[0] >= d.GetRange()[0] && r[1] <= d.GetRange()[1] {
			return true
		}
	}
	return false
}

// noUseBeforeDefine ports no-use-before-define.
func noUseBeforeDefine(ctx *linter.RuleContext) linter.Listeners {
	options := map[string]bool{"functions": true, "classes": true, "variables": true, "allowNamedExports": false, "enums": true, "typedefs": true, "ignoreTypeReferences": true}
	switch o := ctx.Option(0).(type) {
	case map[string]any:
		for k := range options {
			options[k] = false
		}
		for k, v := range o {
			b, _ := v.(bool)
			options[k] = b
		}
	case string:
		options["functions"] = o != "nofunc"
	}
	sc := ctx.SourceCode
	shouldCheck := func(reference *scope.Reference) bool {
		if reference.Init {
			return false
		}
		identifier := reference.Identifier
		parent := identifier.GetParent()
		if spec, ok := parent.(*ast.ExportSpecifier); ok && options["allowNamedExports"] && spec.Local == identifier {
			return false
		}
		variable := reference.Resolved
		if variable == nil || len(variable.Defs) == 0 {
			return false
		}
		definitionType := variable.Defs[0].Type
		if !options["functions"] && definitionType == scope.DefFunctionName {
			return false
		}
		if ((!options["variables"] && definitionType == scope.DefVariable) || (!options["classes"] && definitionType == scope.DefClassName)) &&
			isFromSeparateExecutionContext(reference) {
			return false
		}
		if !options["enums"] && definitionType == scope.DefTSEnumName {
			return false
		}
		if !options["typedefs"] && definitionType == scope.DefType {
			return false
		}
		if options["ignoreTypeReferences"] && (referenceContainsTypeQuery(identifier) || parent.Type() == "TSTypeReference") {
			return false
		}
		if parent.Type() == "TSQualifiedName" {
			current := parent
			for current.Type() == "TSQualifiedName" {
				current = nodeProp(current, "left")
			}
			return current == identifier
		}
		return !isClassRefInClassDecorator(variable, reference)
	}
	var checkReferencesInScope func(s *scope.Scope)
	checkReferencesInScope = func(s *scope.Scope) {
		for _, reference := range s.References {
			if !shouldCheck(reference) {
				continue
			}
			definitionIdentifier := reference.Resolved.Defs[0].Name
			if reference.Identifier.GetRange()[1] < definitionIdentifier.GetRange()[1] ||
				(isEvaluatedDuringInitialization(reference) && reference.Identifier.GetParent().Type() != "TSTypeReference") {
				ctx.Report(linter.ReportDescriptor{Node: reference.Identifier, MessageID: "usedBeforeDefined", Data: map[string]any{"name": identName(reference.Identifier)}})
			}
		}
		for _, child := range s.ChildScopes {
			checkReferencesInScope(child)
		}
	}
	return linter.Listeners{
		"Program": func(node ast.Node) { checkReferencesInScope(sc.GetScope(node)) },
	}
}

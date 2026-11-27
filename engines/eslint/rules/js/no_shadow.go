package js

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	forInOfType  = regexp.MustCompile(`^For(?:In|Of)Statement$`)
	sentinelType = regexp.MustCompile(`^(?:(?:Function|Class)(?:Declaration|Expression)|ArrowFunctionExpression|CatchClause|ImportDeclaration|ExportNamedDeclaration)$`)
)

var allowedFunctionVariableDefTypes = map[string]bool{
	"TSCallSignatureDeclaration": true, "TSFunctionType": true, "TSMethodSignature": true, "TSEmptyBodyFunctionExpression": true,
	"TSDeclareFunction": true, "TSConstructSignatureDeclaration": true, "TSConstructorType": true,
}

func isInRange(node ast.Node, location int) bool {
	return node != nil && node.GetRange()[0] <= location && location <= node.GetRange()[1]
}

func findSelfOrAncestor(node ast.Node, match func(ast.Node) bool) ast.Node {
	current := node
	for current != nil && !match(current) {
		current = current.GetParent()
	}
	return current
}

func boolProp(node ast.Node, name string) bool {
	if node == nil {
		return false
	}
	v, _ := node.Prop(name)
	b, _ := v.(bool)
	return b
}

func stringProp(node ast.Node, name string) string {
	if node == nil {
		return ""
	}
	v, _ := node.Prop(name)
	s, _ := v.(string)
	return s
}

// noShadow ports no-shadow.
func noShadow(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	builtinGlobals, _ := options["builtinGlobals"].(bool)
	hoist, _ := options["hoist"].(string)
	ignoreOnInitialization, _ := options["ignoreOnInitialization"].(bool)
	ignoreTypeValueShadow, _ := options["ignoreTypeValueShadow"].(bool)
	ignoreFunctionTypeParameterNameValueShadow, _ := options["ignoreFunctionTypeParameterNameValueShadow"].(bool)
	allow := map[string]bool{}
	if list, ok := options["allow"].([]any); ok {
		for _, a := range list {
			if s, ok := a.(string); ok {
				allow[s] = true
			}
		}
	}
	sc := ctx.SourceCode

	var isGlobalAugmentation func(s *scope.Scope) bool
	isGlobalAugmentation = func(s *scope.Scope) bool {
		return stringProp(s.Block, "kind") == "global" || (s.Upper != nil && isGlobalAugmentation(s.Upper))
	}
	// A variable of the TypeScript scope manager has isValueVariable; it
	// is a value or a type variable.
	hasValueVariableProperty := func(v *scope.Variable) bool { return v.IsValueVariable() || v.IsTypeVariable() }
	isTypeValueShadow := func(variable, shadowed *scope.Variable) bool {
		if !ignoreTypeValueShadow || !hasValueVariableProperty(variable) {
			return false
		}
		isShadowedValue := true
		if len(shadowed.Defs) > 0 {
			first := shadowed.Defs[0]
			isTypeImport := false
			if decl, ok := first.Parent.(*ast.ImportDeclaration); ok {
				isTypeImport = decl.ImportKind == "type"
				for _, s := range decl.Specifiers {
					if stringProp(s, "importKind") == "type" {
						isTypeImport = true
					}
				}
			}
			isShadowedValue = !isTypeImport && shadowed.IsValueVariable()
		}
		return variable.IsValueVariable() != isShadowedValue
	}
	isFunctionTypeParameterNameValueShadow := func(variable *scope.Variable) bool {
		if !ignoreFunctionTypeParameterNameValueShadow {
			return false
		}
		for _, def := range variable.Defs {
			if allowedFunctionVariableDefTypes[def.Node.Type()] {
				return true
			}
		}
		return false
	}
	isTypeParameterOfStaticMethod := func(variable *scope.Variable) bool {
		typeParameterDecl := variable.Identifiers[0].GetParent().GetParent()
		if typeParameterDecl == nil || typeParameterDecl.Type() != "TSTypeParameterDeclaration" {
			return false
		}
		functionExpr := typeParameterDecl.GetParent()
		return boolProp(functionExpr.GetParent(), "static")
	}
	getOuterScope := func(s *scope.Scope) *scope.Scope {
		upper := s.Upper
		if upper != nil && upper.Type == scope.TypeFunctionExpressionName {
			return upper.Upper
		}
		return upper
	}
	isInitPatternNode := func(variable, shadowed *scope.Variable) bool {
		if len(shadowed.Defs) == 0 {
			return false
		}
		outerDef := shadowed.Defs[0]
		variableScope := variable.Scope.VariableScope
		blockType := variableScope.Block.Type()
		if !((blockType == "ArrowFunctionExpression" || blockType == "FunctionExpression") && getOuterScope(variableScope) == shadowed.Scope) {
			return false
		}
		callExpression := findSelfOrAncestor(variableScope.Block.GetParent(), func(n ast.Node) bool { return n.Type() == "CallExpression" })
		if callExpression == nil {
			return false
		}
		location := callExpression.GetRange()[1]
		for node := outerDef.Name; node != nil; node = node.GetParent() {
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
	isDuplicatedName := func(variable *scope.Variable, blockType string) bool {
		block := variable.Scope.Block
		return block.Type() == blockType && len(variable.Identifiers) > 0 && nodeProp(block, "id") == variable.Identifiers[0]
	}
	isOnInitializer := func(variable, scopeVar *scope.Variable) bool {
		if len(scopeVar.Defs) == 0 || scopeVar.Defs[0].Parent == nil || len(variable.Defs) == 0 {
			return false
		}
		outer := scopeVar.Defs[0].Parent.GetRange()
		innerDef := variable.Defs[0]
		inner := innerDef.Name.GetRange()
		return outer[0] < inner[0] && inner[1] < outer[1] &&
			((innerDef.Type == scope.DefFunctionName && innerDef.Node.Type() == "FunctionExpression") || innerDef.Node.Type() == "ClassExpression") &&
			scopeVar.Scope == variable.Scope.Upper
	}
	isInTdz := func(variable, scopeVar *scope.Variable) bool {
		if len(scopeVar.Defs) == 0 || len(variable.Defs) == 0 {
			return false
		}
		outerDef := scopeVar.Defs[0]
		inner := variable.Defs[0].Name.GetRange()
		outer := outerDef.Name.GetRange()
		if inner[1] >= outer[0] {
			return false
		}
		outerType := outerDef.Node.Type()
		typesHoisted := outerType == "TSInterfaceDeclaration" || outerType == "TSTypeAliasDeclaration"
		switch hoist {
		case "types":
			return !typesHoisted
		case "functions-and-types":
			return outerType != "FunctionDeclaration" && !typesHoisted
		}
		return hoist != "functions" || outerType != "FunctionDeclaration"
	}
	isDeclareInDTSFile := func(variable *scope.Variable) bool {
		name := ctx.Filename
		if !strings.HasSuffix(name, ".d.ts") && !strings.HasSuffix(name, ".d.cts") && !strings.HasSuffix(name, ".d.mts") {
			return false
		}
		for _, def := range variable.Defs {
			switch def.Type {
			case scope.DefVariable:
				if boolProp(def.Parent, "declare") {
					return true
				}
			case scope.DefClassName, scope.DefTSEnumName, scope.DefTSModuleName:
				if boolProp(def.Node, "declare") {
					return true
				}
			}
		}
		return false
	}
	isExternalDeclarationMerging := func(variable, shadowed *scope.Variable) bool {
		if len(shadowed.Defs) == 0 {
			return false
		}
		decl, ok := shadowed.Defs[0].Parent.(*ast.ImportDeclaration)
		if !ok {
			return false
		}
		isTypeImport := decl.ImportKind == "type"
		for _, s := range decl.Specifiers {
			if spec, ok := s.(*ast.ImportSpecifier); ok && spec.ImportKind == "type" && identName(spec.Local) == shadowed.Name {
				isTypeImport = true
			}
		}
		if !isTypeImport || len(variable.Identifiers) == 0 {
			return false
		}
		moduleDecl := findSelfOrAncestor(variable.Identifiers[0].GetParent(), func(n ast.Node) bool { return n.Type() == "TSModuleDeclaration" })
		if moduleDecl == nil {
			return false
		}
		importSource, _ := decl.Source.(*ast.Literal).Value.(string)
		id := nodeProp(moduleDecl, "id")
		moduleName := identName(id)
		if lit, ok := id.(*ast.Literal); ok {
			moduleName, _ = lit.Value.(string)
		}
		return importSource == moduleName
	}

	checkForShadows := func(s *scope.Scope) {
		if isGlobalAugmentation(s) {
			return
		}
		for _, variable := range s.Variables {
			if len(variable.Identifiers) == 0 || isDuplicatedName(variable, "ClassDeclaration") || isDuplicatedName(variable, "TSEnumDeclaration") ||
				allow[variable.Name] || isDeclareInDTSFile(variable) || variable.Name == "this" {
				continue
			}
			shadowed := astutils.GetVariableByName(s.Upper, variable.Name)
			if shadowed == nil || !(len(shadowed.Identifiers) > 0 || (builtinGlobals && shadowed.Writeable != nil)) ||
				isOnInitializer(variable, shadowed) ||
				(ignoreOnInitialization && isInitPatternNode(variable, shadowed)) ||
				(hoist != "all" && isInTdz(variable, shadowed)) ||
				isTypeValueShadow(variable, shadowed) ||
				isFunctionTypeParameterNameValueShadow(variable) ||
				isTypeParameterOfStaticMethod(variable) ||
				isExternalDeclarationMerging(variable, shadowed) {
				continue
			}
			data := map[string]any{"name": variable.Name}
			messageID := "noShadowGlobal"
			if len(shadowed.Identifiers) > 0 {
				messageID = "noShadow"
				start := shadowed.Identifiers[0].GetLoc().Start
				data["shadowedLine"] = start.Line
				data["shadowedColumn"] = start.Column + 1
			}
			ctx.Report(linter.ReportDescriptor{Node: variable.Identifiers[0], MessageID: messageID, Data: data})
		}
	}
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			stack := append([]*scope.Scope(nil), sc.GetScope(node).ChildScopes...)
			for len(stack) > 0 {
				s := stack[len(stack)-1]
				stack = append(stack[:len(stack)-1], s.ChildScopes...)
				checkForShadows(s)
			}
		},
	}
}

package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-shadow", noShadow) }

var noShadowAllowedFunctionVariableDefTypes = map[string]bool{
	"TSCallSignatureDeclaration":      true,
	"TSFunctionType":                  true,
	"TSMethodSignature":               true,
	"TSEmptyBodyFunctionExpression":   true,
	"TSDeclareFunction":               true,
	"TSConstructSignatureDeclaration": true,
	"TSConstructorType":               true,
}

// hasTSVariableProperties reports whether a variable comes from the
// TypeScript scope manager, which gives it isValueVariable and
// isTypeVariable; the globals that ESLint adds to the scope have neither.
func hasTSVariableProperties(v *scope.Variable) bool {
	return v.IsValueVariable() || v.IsTypeVariable()
}

func boolProp(node ast.Node, name string) bool {
	if node == nil {
		return false
	}
	v, _ := node.Prop(name)
	b, _ := v.(bool)
	return b
}

// noShadow ports no-shadow.
func noShadow(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allow := map[string]bool{}
	if list, ok := options["allow"].([]any); ok {
		for _, a := range list {
			if s, ok := a.(string); ok {
				allow[s] = true
			}
		}
	}
	builtinGlobals, _ := options["builtinGlobals"].(bool)
	hoist, _ := options["hoist"].(string)
	ignoreFunctionTypeParameterNameValueShadow := options["ignoreFunctionTypeParameterNameValueShadow"] == true
	ignoreOnInitialization, _ := options["ignoreOnInitialization"].(bool)
	ignoreTypeValueShadow := options["ignoreTypeValueShadow"] == true

	var isGlobalAugmentation func(s *scope.Scope) bool
	isGlobalAugmentation = func(s *scope.Scope) bool {
		if s.Type == scope.TypeTSModule {
			if m, ok := s.Block.(*ast.TSModuleDeclaration); ok && m.Kind == "global" {
				return true
			}
		}
		return s.Upper != nil && isGlobalAugmentation(s.Upper)
	}
	isThisParam := func(v *scope.Variable) bool {
		return v.Defs[0].Type == scope.DefParameter && v.Name == "this"
	}
	isTypeValueShadow := func(v, shadowed *scope.Variable) bool {
		if !ignoreTypeValueShadow || !hasTSVariableProperties(v) {
			return false
		}
		isShadowedValue := !hasTSVariableProperties(shadowed) || len(shadowed.Defs) == 0 ||
			(!isTypeImport(shadowed.Defs[0]) && shadowed.IsValueVariable())
		return v.IsValueVariable() != isShadowedValue
	}
	isFunctionTypeParameterNameValueShadow := func(v, shadowed *scope.Variable) bool {
		if !ignoreFunctionTypeParameterNameValueShadow || !hasTSVariableProperties(v) {
			return false
		}
		if hasTSVariableProperties(shadowed) && !shadowed.IsValueVariable() {
			return false
		}
		for _, def := range v.Defs {
			if !noShadowAllowedFunctionVariableDefTypes[def.Node.Type()] {
				return false
			}
		}
		return true
	}
	typeParameterDeclOwner := func(v *scope.Variable) ast.Node {
		if !hasTSVariableProperties(v) || !v.IsTypeVariable() || len(v.Identifiers) == 0 {
			return nil
		}
		typeParameter := v.Identifiers[0].GetParent()
		if typeParameter.Type() != "TSTypeParameter" {
			return nil
		}
		decl := typeParameter.GetParent()
		if decl.Type() != "TSTypeParameterDeclaration" {
			return nil
		}
		return decl.GetParent()
	}
	isGenericOfStaticMethod := func(v *scope.Variable) bool {
		fn := typeParameterDeclOwner(v)
		if fn == nil || (fn.Type() != "FunctionExpression" && fn.Type() != "TSEmptyBodyFunctionExpression") {
			return false
		}
		m, ok := fn.GetParent().(*ast.MethodDefinition)
		return ok && m.Static
	}
	isGenericOfClass := func(v *scope.Variable) bool {
		owner := typeParameterDeclOwner(v)
		return owner != nil && (owner.Type() == "ClassDeclaration" || owner.Type() == "ClassExpression")
	}
	isExternalDeclarationMerging := func(s *scope.Scope, v, shadowed *scope.Variable) bool {
		if len(shadowed.Defs) == 0 || len(v.Defs) == 0 {
			return false
		}
		first, second := shadowed.Defs[0], v.Defs[0]
		if !isTypeImport(first) {
			return false
		}
		decl, ok := first.Parent.(*ast.ImportDeclaration)
		if !ok || s.Type != scope.TypeTSModule {
			return false
		}
		module, ok := s.Block.(*ast.TSModuleDeclaration)
		if !ok {
			return false
		}
		id, ok := module.ID.(*ast.Literal)
		source, _ := decl.Source.(*ast.Literal)
		if !ok || source == nil || id.Value != source.Value {
			return false
		}
		return second.Node.Type() == "TSInterfaceDeclaration" || second.Node.Type() == "TSTypeAliasDeclaration"
	}
	isDuplicatedNameVariable := func(v *scope.Variable, blockType string) bool {
		block := v.Scope.Block
		if block.Type() != blockType {
			return false
		}
		id, _ := block.Prop("id")
		return id == v.Identifiers[0]
	}
	getOuterScope := func(s *scope.Scope) *scope.Scope {
		upper := s.Upper
		if upper != nil && upper.Type == scope.TypeFunctionExpressionName {
			return upper.Upper
		}
		return upper
	}
	isInitPatternNode := func(v, shadowed *scope.Variable) bool {
		if len(shadowed.Defs) == 0 {
			return false
		}
		outerDef := shadowed.Defs[0]
		variableScope := v.Scope.VariableScope
		blockType := variableScope.Block.Type()
		if !((blockType == "ArrowFunctionExpression" || blockType == "FunctionExpression") && getOuterScope(variableScope) == shadowed.Scope) {
			return false
		}
		callExpression := variableScope.Block.GetParent()
		for callExpression != nil && callExpression.Type() != "CallExpression" {
			callExpression = callExpression.GetParent()
		}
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
				switch loop := n.GetParent().GetParent().(type) {
				case *ast.ForInStatement:
					if isInRange(loop.Right, location) {
						return true
					}
				case *ast.ForOfStatement:
					if isInRange(loop.Right, location) {
						return true
					}
				}
				return false
			case *ast.AssignmentPattern:
				if isInRange(n.Right, location) {
					return true
				}
			case *ast.ArrowFunctionExpression, *ast.CatchClause, *ast.ClassDeclaration, *ast.ClassExpression, *ast.ExportNamedDeclaration, *ast.FunctionDeclaration, *ast.FunctionExpression, *ast.ImportDeclaration:
				return false
			}
		}
		return false
	}
	var unwrapExpression func(node ast.Node) ast.Node
	unwrapExpression = func(node ast.Node) ast.Node {
		switch p := node.GetParent().(type) {
		case *ast.LogicalExpression:
			return unwrapExpression(p)
		case *ast.ConditionalExpression:
			if p.Test != node {
				return unwrapExpression(p)
			}
		}
		return node
	}
	isOnInitializer := func(v, scopeVar *scope.Variable) bool {
		if len(scopeVar.Defs) == 0 || len(v.Defs) == 0 {
			return false
		}
		outerDef, innerDef := scopeVar.Defs[0], v.Defs[0]
		if !((innerDef.Type == scope.DefFunctionName && innerDef.Node.Type() == "FunctionExpression") ||
			(innerDef.Type == scope.DefClassName && innerDef.Node.Type() == "ClassExpression")) {
			return false
		}
		var initializer ast.Node
		switch p := outerDef.Name.GetParent().(type) {
		case *ast.VariableDeclarator:
			initializer = p.Init
		case *ast.AssignmentPattern:
			initializer = p.Right
		}
		if initializer == nil {
			return false
		}
		ir, nr := initializer.GetRange(), innerDef.Node.GetRange()
		if !(ir[0] <= nr[0] && nr[1] <= ir[1]) {
			return false
		}
		return initializer == unwrapExpression(innerDef.Node)
	}
	isInTdz := func(v, scopeVar *scope.Variable) bool {
		if len(v.Defs) == 0 || len(scopeVar.Defs) == 0 {
			return false
		}
		inner, outer := v.Defs[0].Name.GetRange(), scopeVar.Defs[0].Name.GetRange()
		if inner[1] >= outer[0] {
			return false
		}
		outerType := scopeVar.Defs[0].Node.Type()
		functionHoisted := outerType == "FunctionDeclaration"
		typeHoisted := outerType == "TSInterfaceDeclaration" || outerType == "TSTypeAliasDeclaration"
		switch hoist {
		case "functions":
			return !functionHoisted
		case "types":
			return !typeHoisted
		case "functions-and-types":
			return !functionHoisted && !typeHoisted
		}
		return true
	}
	isDeclareInDTSFile := func(v *scope.Variable) bool {
		if !tsutil.IsDefinitionFile(ctx.Filename) {
			return false
		}
		for _, def := range v.Defs {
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
	checkForShadows := func(s *scope.Scope) {
		if isGlobalAugmentation(s) {
			return
		}
		for _, v := range s.Variables {
			if len(v.Identifiers) == 0 || isThisParam(v) ||
				isDuplicatedNameVariable(v, "ClassDeclaration") ||
				isDuplicatedNameVariable(v, "TSEnumDeclaration") ||
				allow[v.Name] || isDeclareInDTSFile(v) {
				continue
			}
			if s.Upper == nil {
				continue
			}
			shadowed := astutils.FindVariable(s.Upper, v.Name)
			if shadowed == nil ||
				isTypeValueShadow(v, shadowed) ||
				isFunctionTypeParameterNameValueShadow(v, shadowed) ||
				(isGenericOfStaticMethod(v) && isGenericOfClass(shadowed)) ||
				isExternalDeclarationMerging(s, v, shadowed) {
				continue
			}
			isESLintGlobal := shadowed.Writeable != nil
			if (len(shadowed.Identifiers) > 0 || (builtinGlobals && isESLintGlobal)) &&
				!isOnInitializer(v, shadowed) &&
				!(ignoreOnInitialization && isInitPatternNode(v, shadowed)) &&
				!(hoist != "all" && isInTdz(v, shadowed)) {
				if len(shadowed.Identifiers) == 0 {
					ctx.Report(linter.ReportDescriptor{Node: v.Identifiers[0], MessageID: "noShadowGlobal", Data: map[string]any{"name": v.Name}})
					continue
				}
				messageID := "noShadow"
				for _, def := range shadowed.Defs {
					if def.Type == scope.DefTSEnumName {
						messageID = "noEnumShadow"
					}
				}
				loc := shadowed.Identifiers[0].GetLoc().Start
				ctx.Report(linter.ReportDescriptor{
					Node:      v.Identifiers[0],
					MessageID: messageID,
					Data:      map[string]any{"name": v.Name, "shadowedColumn": loc.Column + 1, "shadowedLine": loc.Line},
				})
			}
		}
	}
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			globalScope := ctx.SourceCode.GetScope(node)
			stack := append([]*scope.Scope{}, globalScope.ChildScopes...)
			for len(stack) > 0 {
				s := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				stack = append(stack, s.ChildScopes...)
				checkForShadows(s)
			}
		},
	}
}

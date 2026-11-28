package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("explicit-module-boundary-types", explicitModuleBoundaryTypes) }

type explicitModuleBoundaryTypesOptions struct {
	explicitReturnTypeOptions
	AllowArgumentsExplicitlyTypedAsAny bool     `json:"allowArgumentsExplicitlyTypedAsAny"`
	AllowedNames                       []string `json:"allowedNames"`
	AllowOverloadFunctions             bool     `json:"allowOverloadFunctions"`
}

// explicitModuleBoundaryTypes ports explicit-module-boundary-types. It
// checks the functions that are exported directly or by name when the
// export is left, and after the traversal the functions that an exported
// higher-order function returns.
func explicitModuleBoundaryTypes(ctx *linter.RuleContext) linter.Listeners {
	var options explicitModuleBoundaryTypesOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	sc := ctx.SourceCode
	checkedFunctions := map[ast.Node]bool{}
	var functionStack []ast.Node
	// functionReturns maps each function to its return statements;
	// functionOrder keeps the functions in the order they were entered.
	functionReturns := map[ast.Node][]*ast.ReturnStatement{}
	var functionOrder []ast.Node
	alreadyVisited := map[ast.Node]bool{}

	enterFunction := func(node ast.Node) {
		functionStack = append(functionStack, node)
		if _, ok := functionReturns[node]; !ok {
			functionOrder = append(functionOrder, node)
		}
		functionReturns[node] = []*ast.ReturnStatement{}
	}
	exitFunction := func(ast.Node) {
		functionStack = functionStack[:len(functionStack)-1]
	}

	var checkParameter func(param ast.Node)
	checkParameter = func(param ast.Node) {
		report := func(namedMessageID, unnamedMessageID string) {
			switch p := param.(type) {
			case *ast.Identifier:
				ctx.Report(linter.ReportDescriptor{Node: param, MessageID: namedMessageID, Data: map[string]any{"name": p.Name}})
			case *ast.ArrayPattern:
				ctx.Report(linter.ReportDescriptor{Node: param, MessageID: unnamedMessageID, Data: map[string]any{"type": "Array pattern"}})
			case *ast.ObjectPattern:
				ctx.Report(linter.ReportDescriptor{Node: param, MessageID: unnamedMessageID, Data: map[string]any{"type": "Object pattern"}})
			case *ast.RestElement:
				if id, ok := p.Argument.(*ast.Identifier); ok {
					ctx.Report(linter.ReportDescriptor{Node: param, MessageID: namedMessageID, Data: map[string]any{"name": id.Name}})
				} else {
					ctx.Report(linter.ReportDescriptor{Node: param, MessageID: unnamedMessageID, Data: map[string]any{"type": "Rest"}})
				}
			}
		}
		switch p := param.(type) {
		case *ast.ArrayPattern, *ast.Identifier, *ast.ObjectPattern, *ast.RestElement:
			typeAnnotation := nodeProp(param, "typeAnnotation")
			if typeAnnotation == nil {
				report("missingArgType", "missingArgTypeUnnamed")
			} else if !options.AllowArgumentsExplicitlyTypedAsAny {
				if inner := nodeProp(typeAnnotation, "typeAnnotation"); inner != nil && inner.Type() == "TSAnyKeyword" {
					report("anyTypedArg", "anyTypedArgUnnamed")
				}
			}
		case *ast.TSParameterProperty:
			checkParameter(p.Parameter)
		}
	}
	checkParameters := func(node ast.Node) {
		v, _ := node.Prop("params")
		params, _ := v.([]ast.Node)
		for _, param := range params {
			checkParameter(param)
		}
	}

	isAllowedName := func(node ast.Node) bool {
		if node == nil || len(options.AllowedNames) == 0 {
			return false
		}
		switch n := node.(type) {
		case *ast.VariableDeclarator, *ast.FunctionDeclaration:
			if id, ok := nodeProp(n, "id").(*ast.Identifier); ok {
				for _, name := range options.AllowedNames {
					if name == id.Name {
						return true
					}
				}
			}
			return false
		case *ast.Property:
			if !n.Method {
				return false
			}
		case *ast.MethodDefinition, *ast.TSAbstractMethodDefinition, *ast.PropertyDefinition, *ast.AccessorProperty:
		default:
			return false
		}
		return tsutil.IsStaticMemberAccessOfValue(node, sc, options.AllowedNames...)
	}

	isExportedHigherOrderFunction := func(node ast.Node) bool {
		current := node.GetParent()
		for current != nil {
			if current.Type() == "ReturnStatement" {
				current = current.GetParent().GetParent()
				continue
			}
			if !tsutil.IsFunction(current) {
				return false
			}
			if !doesImmediatelyReturnFunctionExpression(functionInfo{node: current, returns: functionReturns[current]}) {
				return false
			}
			if checkedFunctions[current] {
				return true
			}
			current = current.GetParent()
		}
		return false
	}

	reportMissing := func(node ast.Node) func(ast.SourceLocation) {
		return func(loc ast.SourceLocation) {
			ctx.Report(linter.ReportDescriptor{Loc: linter.LocOf(loc), Node: node, MessageID: "missingReturnType"})
		}
	}

	checkFunctionExpression := func(node ast.Node) {
		if checkedFunctions[node] {
			return
		}
		checkedFunctions[node] = true
		if isAllowedName(node.GetParent()) || isTypedFunctionExpression(node, options.explicitReturnTypeOptions) || ancestorHasReturnType(node) {
			return
		}
		if options.AllowOverloadFunctions && node.GetParent().Type() == "MethodDefinition" && tsutil.HasOverloadSignatures(node.GetParent(), sc) {
			return
		}
		checkFunctionExpressionReturnType(functionInfo{node: node, returns: functionReturns[node]}, options.explicitReturnTypeOptions, sc, reportMissing(node))
		checkParameters(node)
	}
	checkFunction := func(node ast.Node) {
		if checkedFunctions[node] {
			return
		}
		checkedFunctions[node] = true
		if isAllowedName(node) || ancestorHasReturnType(node) {
			return
		}
		if options.AllowOverloadFunctions && tsutil.HasOverloadSignatures(node, sc) {
			return
		}
		checkFunctionReturnType(functionInfo{node: node, returns: functionReturns[node]}, options.explicitReturnTypeOptions, sc, reportMissing(node))
		checkParameters(node)
	}
	checkEmptyBodyFunctionExpression := func(node ast.Node) {
		parent := node.GetParent()
		kind := ""
		if v, ok := parent.Prop("kind"); ok {
			kind, _ = v.(string)
		}
		isConstructor := parent.Type() == "MethodDefinition" && kind == "constructor"
		isSetAccessor := (parent.Type() == "TSAbstractMethodDefinition" || parent.Type() == "MethodDefinition") && kind == "set"
		if !isConstructor && !isSetAccessor && returnTypeOf(node) == nil {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "missingReturnType"})
		}
		checkParameters(node)
	}

	var checkNode func(node ast.Node)
	followReference := func(node *ast.Identifier) {
		s := sc.GetScope(node)
		variable := s.Set[node.Name]
		if variable == nil {
			return
		}
		for _, definition := range variable.Defs {
			switch definition.Type {
			case scope.DefCatchClause, scope.DefImplicitGlobalVariable, scope.DefImportBinding, scope.DefParameter:
				continue
			}
			checkNode(definition.Node)
		}
		for _, reference := range variable.References {
			if !reference.Init && reference.WriteExpr != nil {
				checkNode(reference.WriteExpr)
			}
		}
	}
	checkNode = func(node ast.Node) {
		if node == nil || alreadyVisited[node] {
			return
		}
		alreadyVisited[node] = true
		switch n := node.(type) {
		case *ast.ArrowFunctionExpression, *ast.FunctionExpression:
			checkFunctionExpression(node)
		case *ast.ArrayExpression:
			for _, element := range n.Elements {
				checkNode(element)
			}
		case *ast.PropertyDefinition, *ast.AccessorProperty, *ast.MethodDefinition, *ast.TSAbstractMethodDefinition:
			accessibility, _ := node.Prop("accessibility")
			if accessibility == "private" || tsutil.MemberKey(node).Type() == "PrivateIdentifier" {
				return
			}
			checkNode(nodeProp(node, "value"))
		case *ast.ClassDeclaration:
			for _, element := range n.Body.(*ast.ClassBody).Body {
				checkNode(element)
			}
		case *ast.ClassExpression:
			for _, element := range n.Body.(*ast.ClassBody).Body {
				checkNode(element)
			}
		case *ast.FunctionDeclaration:
			checkFunction(node)
		case *ast.Identifier:
			followReference(n)
		case *ast.ObjectExpression:
			for _, property := range n.Properties {
				checkNode(property)
			}
		case *ast.Property:
			checkNode(n.Value)
		case *ast.TSEmptyBodyFunctionExpression:
			checkEmptyBodyFunctionExpression(node)
		case *ast.VariableDeclaration:
			for _, declaration := range n.Declarations {
				checkNode(declaration)
			}
		case *ast.VariableDeclarator:
			checkNode(n.Init)
		}
	}

	return linter.Listeners{
		"ArrowFunctionExpression, FunctionDeclaration, FunctionExpression": enterFunction,
		"ArrowFunctionExpression:exit":                                     exitFunction,
		"ExportDefaultDeclaration:exit": func(node ast.Node) {
			checkNode(node.(*ast.ExportDefaultDeclaration).Declaration)
		},
		"ExportNamedDeclaration:not([source]):exit": func(n ast.Node) {
			node := n.(*ast.ExportNamedDeclaration)
			if node.Declaration != nil {
				checkNode(node.Declaration)
				return
			}
			for _, s := range node.Specifiers {
				if specifier, ok := s.(*ast.ExportSpecifier); ok {
					if local, ok := specifier.Local.(*ast.Identifier); ok {
						followReference(local)
					}
				}
			}
		},
		"FunctionDeclaration:exit": exitFunction,
		"FunctionExpression:exit":  exitFunction,
		"Program:exit": func(ast.Node) {
			for _, node := range functionOrder {
				if isExportedHigherOrderFunction(node) {
					checkNode(node)
				}
			}
		},
		"ReturnStatement": func(node ast.Node) {
			if len(functionStack) == 0 {
				return
			}
			current := functionStack[len(functionStack)-1]
			if returns, ok := functionReturns[current]; ok {
				functionReturns[current] = append(returns, node.(*ast.ReturnStatement))
			}
		},
		"TSExportAssignment:exit": func(node ast.Node) {
			checkNode(node.(*ast.TSExportAssignment).Expression)
		},
	}
}

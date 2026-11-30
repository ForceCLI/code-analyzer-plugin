package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("naming-convention", namingConvention) }

// ncDefaultOptions is defaultCamelCaseAllTheThingsConfig, which the rule
// applies only when the configuration gives no options.
var ncDefaultOptions = []any{
	map[string]any{"format": []any{"camelCase"}, "leadingUnderscore": "allow", "selector": "default", "trailingUnderscore": "allow"},
	map[string]any{"format": []any{"camelCase", "PascalCase"}, "selector": "import"},
	map[string]any{"format": []any{"camelCase", "UPPER_CASE"}, "leadingUnderscore": "allow", "selector": "variable", "trailingUnderscore": "allow"},
	map[string]any{"format": []any{"PascalCase"}, "selector": "typeLike"},
}

// namingConvention ports naming-convention. The rule reads the options of
// the configuration (context.options), not the ones merged with its
// defaultOptions.
func namingConvention(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ConfiguredOptions
	if len(options) == 0 {
		options = ncDefaultOptions
	}
	validators := ncParseOptions(ctx, options)
	es5 := false
	if services := tu.GetParserServicesIfAvailable(ctx); services != nil {
		target := services.Program.CompilerOptions().Target
		// TypeScript 7's ScriptTarget ES5 is 1 and ES2015 2, as in
		// TypeScript 5.9, which also has ES3 (0); 0 is unset here.
		es5 = target != 0 && target < 2
	}
	sc := ctx.SourceCode

	requiresQuoting := func(node ast.Node) bool {
		return tsutil.RequiresQuotingForTarget(ncName(node), es5)
	}
	handleMember := func(validator ncValidator, node ast.Node, modifiers int) {
		key := nodeProp(node, "key")
		if requiresQuoting(key) {
			modifiers |= ncModRequiresQuotes
		}
		validator(key, modifiers)
	}
	getMemberModifiers := func(node ast.Node) int {
		modifiers := 0
		accessibility := stringProp(node, "accessibility")
		if key := nodeProp(node, "key"); key != nil && key.Type() == "PrivateIdentifier" {
			modifiers |= ncModHashPrivate
		} else if accessibility != "" {
			modifiers |= ncModifiers[accessibility]
		} else {
			modifiers |= ncModPublic
		}
		if ncBoolProp(node, "static") {
			modifiers |= ncModStatic
		}
		if ncBoolProp(node, "readonly") {
			modifiers |= ncModReadonly
		}
		if ncBoolProp(node, "override") {
			modifiers |= ncModOverride
		}
		switch node.Type() {
		case "TSAbstractPropertyDefinition", "TSAbstractMethodDefinition", "TSAbstractAccessorProperty":
			modifiers |= ncModAbstract
		}
		return modifiers
	}

	// collectVariables marks variables as used (EslintUsed), which other
	// rules see; upstream calls it when the rule is created.
	unused := map[*scope.Variable]bool{}
	for _, v := range collectVariables(sc).unused {
		unused[v] = true
	}
	isUnused := func(name string, initialScope *scope.Scope) bool {
		var variable *scope.Variable
		for s := initialScope; s != nil; s = s.Upper {
			if variable = s.Set[name]; variable != nil {
				break
			}
		}
		if variable == nil {
			return false
		}
		return unused[variable]
	}
	isDestructured := func(id ast.Node) bool {
		parent := id.GetParent()
		if p, ok := parent.(*ast.Property); ok && p.Shorthand {
			return true
		}
		if _, ok := parent.(*ast.AssignmentPattern); ok {
			if p, ok := parent.GetParent().(*ast.Property); ok && p.Shorthand {
				return true
			}
		}
		return false
	}
	isAsyncMemberOrProperty := func(node ast.Node) bool {
		value := nodeProp(node, "value")
		return value != nil && ncBoolProp(value, "async")
	}
	isAsyncVariableIdentifier := func(id ast.Node) bool {
		parent := id.GetParent()
		if ncBoolProp(parent, "async") {
			return true
		}
		init := nodeProp(parent, "init")
		return init != nil && ncBoolProp(init, "async")
	}
	upperScope := func(node ast.Node) *scope.Scope {
		if s := sc.GetScope(node); s != nil {
			return s.Upper
		}
		return nil
	}

	type entry struct {
		handler   func(node ast.Node, validator ncValidator)
		validator ncValidator
	}
	selectors := map[string]entry{
		"FunctionDeclaration, TSDeclareFunction, FunctionExpression": {
			handler: func(node ast.Node, validator ncValidator) {
				id := nodeProp(node, "id")
				if id == nil {
					return
				}
				name := ncName(id)
				modifiers := 0
				s := upperScope(node)
				if ncIsGlobal(s) {
					modifiers |= ncModGlobal
				}
				if ncIsExported(node, name, s) {
					modifiers |= ncModExported
				}
				if isUnused(name, s) {
					modifiers |= ncModUnused
				}
				if ncBoolProp(node, "async") {
					modifiers |= ncModAsync
				}
				validator(id, modifiers)
			},
			validator: validators["function"],
		},
		"ImportDefaultSpecifier, ImportNamespaceSpecifier, ImportSpecifier": {
			handler: func(node ast.Node, validator ncValidator) {
				modifiers := 0
				var local ast.Node
				switch n := node.(type) {
				case *ast.ImportDefaultSpecifier:
					modifiers |= ncModDefault
					local = n.Local
				case *ast.ImportNamespaceSpecifier:
					modifiers |= ncModNamespace
					local = n.Local
				case *ast.ImportSpecifier:
					if id, ok := n.Imported.(*ast.Identifier); ok && id.Name != "default" {
						return
					}
					modifiers |= ncModDefault
					local = n.Local
				}
				validator(local, modifiers)
			},
			validator: validators["import"],
		},
		"VariableDeclarator": {
			handler: func(n ast.Node, validator ncValidator) {
				node := n.(*ast.VariableDeclarator)
				var identifiers []*ast.Identifier
				visitPattern(node.ID, false, func(id *ast.Identifier) { identifiers = append(identifiers, id) })
				baseModifiers := 0
				parent, _ := node.GetParent().(*ast.VariableDeclaration)
				if parent != nil && parent.Kind == "const" {
					baseModifiers |= ncModConst
				}
				if ncIsGlobal(sc.GetScope(node)) {
					baseModifiers |= ncModGlobal
				}
				for _, id := range identifiers {
					modifiers := baseModifiers
					if isDestructured(id) {
						modifiers |= ncModDestructured
					}
					s := sc.GetScope(id)
					if ncIsExported(node.GetParent(), id.Name, s) {
						modifiers |= ncModExported
					}
					if isUnused(id.Name, s) {
						modifiers |= ncModUnused
					}
					if isAsyncVariableIdentifier(id) {
						modifiers |= ncModAsync
					}
					validator(id, modifiers)
				}
			},
			validator: validators["variable"],
		},
		`:matches(PropertyDefinition, TSAbstractPropertyDefinition)[computed = false][value.type != "ArrowFunctionExpression"][value.type != "FunctionExpression"][value.type != "TSEmptyBodyFunctionExpression"]`: {
			handler: func(node ast.Node, validator ncValidator) {
				handleMember(validator, node, getMemberModifiers(node))
			},
			validator: validators["classProperty"],
		},
		`:not(ObjectPattern) > Property[computed = false][kind = "init"][value.type != "ArrowFunctionExpression"][value.type != "FunctionExpression"][value.type != "TSEmptyBodyFunctionExpression"]`: {
			handler: func(node ast.Node, validator ncValidator) {
				handleMember(validator, node, ncModPublic)
			},
			validator: validators["objectLiteralProperty"],
		},
		`:matches(PropertyDefinition, TSAbstractPropertyDefinition)[computed = false][value.type = "ArrowFunctionExpression"], ` +
			`:matches(PropertyDefinition, TSAbstractPropertyDefinition)[computed = false][value.type = "FunctionExpression"], ` +
			`:matches(PropertyDefinition, TSAbstractPropertyDefinition)[computed = false][value.type = "TSEmptyBodyFunctionExpression"], ` +
			`:matches(MethodDefinition, TSAbstractMethodDefinition)[computed = false][kind = "method"]`: {
			handler: func(node ast.Node, validator ncValidator) {
				modifiers := getMemberModifiers(node)
				if isAsyncMemberOrProperty(node) {
					modifiers |= ncModAsync
				}
				handleMember(validator, node, modifiers)
			},
			validator: validators["classMethod"],
		},
		`MethodDefinition[computed = false]:matches([kind = "get"], [kind = "set"]), ` +
			`TSAbstractMethodDefinition[computed = false]:matches([kind="get"], [kind="set"])`: {
			handler: func(node ast.Node, validator ncValidator) {
				handleMember(validator, node, getMemberModifiers(node))
			},
			validator: validators["classicAccessor"],
		},
		`Property[computed = false][kind = "init"][value.type = "ArrowFunctionExpression"], ` +
			`Property[computed = false][kind = "init"][value.type = "FunctionExpression"], ` +
			`Property[computed = false][kind = "init"][value.type = "TSEmptyBodyFunctionExpression"]`: {
			handler: func(node ast.Node, validator ncValidator) {
				modifiers := ncModPublic
				if isAsyncMemberOrProperty(node) {
					modifiers |= ncModAsync
				}
				handleMember(validator, node, modifiers)
			},
			validator: validators["objectLiteralMethod"],
		},
		`TSMethodSignature[computed = false], ` +
			`TSPropertySignature[computed = false][typeAnnotation.typeAnnotation.type = "TSFunctionType"]`: {
			handler: func(node ast.Node, validator ncValidator) {
				handleMember(validator, node, ncModPublic)
			},
			validator: validators["typeMethod"],
		},
		"AccessorProperty, TSAbstractAccessorProperty": {
			handler: func(node ast.Node, validator ncValidator) {
				handleMember(validator, node, getMemberModifiers(node))
			},
			validator: validators["autoAccessor"],
		},
		"FunctionDeclaration, TSDeclareFunction, TSEmptyBodyFunctionExpression, FunctionExpression, ArrowFunctionExpression": {
			handler: func(node ast.Node, validator ncValidator) {
				params := nodesProp(node, "params")
				for _, param := range params {
					if _, ok := param.(*ast.TSParameterProperty); ok {
						continue
					}
					var identifiers []*ast.Identifier
					visitPattern(param, false, func(id *ast.Identifier) { identifiers = append(identifiers, id) })
					for _, i := range identifiers {
						modifiers := 0
						if isDestructured(i) {
							modifiers |= ncModDestructured
						}
						if isUnused(i.Name, sc.GetScope(i)) {
							modifiers |= ncModUnused
						}
						validator(i, modifiers)
					}
				}
			},
			validator: validators["parameter"],
		},
		`Property[computed = false]:matches([kind = "get"], [kind = "set"])`: {
			handler: func(node ast.Node, validator ncValidator) {
				handleMember(validator, node, ncModPublic)
			},
			validator: validators["classicAccessor"],
		},
		"TSParameterProperty": {
			handler: func(n ast.Node, validator ncValidator) {
				node := n.(*ast.TSParameterProperty)
				modifiers := getMemberModifiers(node)
				visitPattern(node.Parameter, false, func(id *ast.Identifier) { validator(id, modifiers) })
			},
			validator: validators["parameterProperty"],
		},
		`TSPropertySignature[computed = false][typeAnnotation.typeAnnotation.type != "TSFunctionType"]`: {
			handler: func(node ast.Node, validator ncValidator) {
				modifiers := ncModPublic
				if ncBoolProp(node, "readonly") {
					modifiers |= ncModReadonly
				}
				handleMember(validator, node, modifiers)
			},
			validator: validators["typeProperty"],
		},
		"ClassDeclaration, ClassExpression": {
			handler: func(node ast.Node, validator ncValidator) {
				id := nodeProp(node, "id")
				if id == nil {
					return
				}
				name := ncName(id)
				modifiers := 0
				s := upperScope(node)
				if ncBoolProp(node, "abstract") {
					modifiers |= ncModAbstract
				}
				if ncIsExported(node, name, s) {
					modifiers |= ncModExported
				}
				if isUnused(name, s) {
					modifiers |= ncModUnused
				}
				validator(id, modifiers)
			},
			validator: validators["class"],
		},
		"TSEnumDeclaration": {
			handler: func(n ast.Node, validator ncValidator) {
				node := n.(*ast.TSEnumDeclaration)
				name := ncName(node.ID)
				modifiers := 0
				s := upperScope(node)
				if ncIsExported(node, name, s) {
					modifiers |= ncModExported
				}
				if isUnused(name, s) {
					modifiers |= ncModUnused
				}
				validator(node.ID, modifiers)
			},
			validator: validators["enum"],
		},
		"TSEnumMember": {
			handler: func(n ast.Node, validator ncValidator) {
				node := n.(*ast.TSEnumMember)
				modifiers := 0
				if requiresQuoting(node.ID) {
					modifiers |= ncModRequiresQuotes
				}
				validator(node.ID, modifiers)
			},
			validator: validators["enumMember"],
		},
		"TSInterfaceDeclaration": {
			handler: func(n ast.Node, validator ncValidator) {
				node := n.(*ast.TSInterfaceDeclaration)
				name := ncName(node.ID)
				modifiers := 0
				s := sc.GetScope(node)
				if ncIsExported(node, name, s) {
					modifiers |= ncModExported
				}
				if isUnused(name, s) {
					modifiers |= ncModUnused
				}
				validator(node.ID, modifiers)
			},
			validator: validators["interface"],
		},
		"TSTypeAliasDeclaration": {
			handler: func(n ast.Node, validator ncValidator) {
				node := n.(*ast.TSTypeAliasDeclaration)
				name := ncName(node.ID)
				modifiers := 0
				s := sc.GetScope(node)
				if ncIsExported(node, name, s) {
					modifiers |= ncModExported
				}
				if isUnused(name, s) {
					modifiers |= ncModUnused
				}
				validator(node.ID, modifiers)
			},
			validator: validators["typeAlias"],
		},
		"TSTypeParameterDeclaration > TSTypeParameter": {
			handler: func(n ast.Node, validator ncValidator) {
				node := n.(*ast.TSTypeParameter)
				modifiers := 0
				if isUnused(ncName(node.Name), sc.GetScope(node)) {
					modifiers |= ncModUnused
				}
				validator(node.Name, modifiers)
			},
			validator: validators["typeParameter"],
		},
	}
	listeners := linter.Listeners{}
	for selector, e := range selectors {
		listeners[selector] = func(node ast.Node) { e.handler(node, e.validator) }
	}
	return listeners
}

// ncIsExported is the rule's isExported.
func ncIsExported(node ast.Node, name string, s *scope.Scope) bool {
	if node != nil {
		switch node.GetParent().(type) {
		case *ast.ExportDefaultDeclaration, *ast.ExportNamedDeclaration:
			return true
		}
	}
	if s == nil {
		return false
	}
	if variable := s.Set[name]; variable != nil {
		for _, ref := range variable.References {
			switch ref.Identifier.GetParent().(type) {
			case *ast.ExportDefaultDeclaration, *ast.ExportSpecifier:
				return true
			}
		}
	}
	return false
}

// ncIsGlobal is the rule's isGlobal.
func ncIsGlobal(s *scope.Scope) bool {
	return s != nil && (s.Type == scope.TypeGlobal || s.Type == scope.TypeModule)
}

// ncBoolProp is `'name' in node && node.name` of a boolean property.
func ncBoolProp(node ast.Node, name string) bool {
	b, _ := boolPropOK(node, name)
	return b
}

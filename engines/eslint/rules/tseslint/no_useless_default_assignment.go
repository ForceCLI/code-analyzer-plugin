package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-useless-default-assignment", noUselessDefaultAssignment) }

type noUselessDefaultAssignmentOptions struct {
	AllowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing bool `json:"allowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing"`
}

// noUselessDefaultAssignment ports no-useless-default-assignment.
func noUselessDefaultAssignment(ctx *linter.RuleContext) linter.Listeners {
	var options noUselessDefaultAssignmentOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	if !tu.IsStrictCompilerOptionEnabled(services.Program.CompilerOptions(), "strictNullChecks") && !options.AllowRuleToRunWithoutStrictNullChecksIKnowWhatIAmDoing {
		reportNoStrictNullChecks(ctx)
	}

	canBeUndefined := func(t *tsapi.Type) bool {
		if tu.IsTypeAnyType(t) || tu.IsTypeUnknownType(t) {
			return true
		}
		return slices.ContainsFunc(tu.UnionConstituents(t), func(part *tsapi.Type) bool { return tu.IsTypeFlagSet(part, tsapi.TypeFlagsUndefined) })
	}
	getArrayElementType := func(arrayType *tsapi.Type, elementIndex int) *tsapi.Type {
		checker := services.Checker()
		if tsapi.IsTupleType(arrayType) {
			if args := checker.GetTypeArguments(arrayType); elementIndex < len(args) {
				return args[elementIndex]
			}
		}
		return checker.GetNumberIndexType(arrayType)
	}
	getPropertyName := func(key ast.Node) (string, bool) {
		switch k := key.(type) {
		case *ast.Identifier:
			return k.Name, true
		case *ast.Literal:
			return jsvalue.ToString(k.Value), true
		case *ast.TemplateLiteral:
			if len(k.Expressions) != 0 {
				return "", false
			}
			cooked := k.Quasis[0].(*ast.TemplateElement).Value.Cooked
			if cooked == nil {
				return "", false
			}
			return *cooked, true
		}
		return "", false
	}
	var hasConditionalInitializer func(node ast.Node) bool
	hasConditionalInitializer = func(node ast.Node) bool {
		parent := node.GetParent()
		if parent == nil {
			return false
		}
		if declarator, ok := parent.(*ast.VariableDeclarator); ok && declarator.Init != nil {
			switch declarator.Init.(type) {
			case *ast.ConditionalExpression, *ast.LogicalExpression:
				return true
			}
			return false
		}
		return hasConditionalInitializer(parent)
	}
	var hasPropertyInAllBranches func(expression ast.Node, propertyName string) bool
	hasPropertyInAllBranches = func(expression ast.Node, propertyName string) bool {
		switch e := expression.(type) {
		case *ast.ObjectExpression:
			return slices.ContainsFunc(e.Properties, func(prop ast.Node) bool {
				p, ok := prop.(*ast.Property)
				if !ok {
					return false
				}
				name, ok := getPropertyName(p.Key)
				return ok && name == propertyName
			})
		case *ast.ConditionalExpression:
			return hasPropertyInAllBranches(e.Consequent, propertyName) && hasPropertyInAllBranches(e.Alternate, propertyName)
		}
		return false
	}
	var getSourceTypeForPattern func(pattern ast.Node) *tsapi.Type
	getTypeOfProperty := func(node *ast.Property) *tsapi.Type {
		objectPattern := node.Parent
		sourceType := getSourceTypeForPattern(objectPattern)
		if sourceType == nil {
			return nil
		}
		// An empty name counts as no name, as upstream tests the name's
		// truthiness.
		propertyName, ok := getPropertyName(node.Key)
		if !ok || propertyName == "" {
			return nil
		}
		checker := services.Checker()
		symbol := checker.GetPropertyOfType(sourceType, propertyName)
		if symbol == nil {
			return nil
		}
		if symbol.Flags&tsapi.SymbolFlagsOptional != 0 {
			if declarator, ok := objectPattern.GetParent().(*ast.VariableDeclarator); ok && declarator.Init != nil && hasConditionalInitializer(objectPattern) {
				if !hasPropertyInAllBranches(declarator.Init, propertyName) {
					return nil
				}
			}
		}
		return checker.GetTypeOfSymbol(symbol)
	}
	getSourceTypeForPattern = func(pattern ast.Node) *tsapi.Type {
		checker := services.Checker()
		parent := pattern.GetParent()
		if declarator, ok := parent.(*ast.VariableDeclarator); ok && declarator.Init != nil {
			return services.GetTypeAtLocation(declarator.Init)
		}
		if tsutil.IsFunction(parent) {
			paramIndex := slices.Index(nodesProp(parent, "params"), pattern)
			signature := checker.GetSignatureFromDeclaration(services.ESTreeNodeToTSNode(parent))
			if signature == nil {
				panic(linter.TypeError("Expected to find a signature for function."))
			}
			params := signature.Parameters()
			if signature.ThisParameter() != nil {
				paramIndex--
			}
			if paramIndex < 0 || paramIndex >= len(params) {
				return nil
			}
			return checker.GetTypeOfSymbol(params[paramIndex])
		}
		switch p := parent.(type) {
		case *ast.AssignmentPattern:
			return getSourceTypeForPattern(p)
		case *ast.Property:
			return getTypeOfProperty(p)
		case *ast.ArrayPattern:
			arrayType := getSourceTypeForPattern(p)
			if arrayType == nil {
				return nil
			}
			return getArrayElementType(arrayType, slices.Index(p.Elements, pattern))
		}
		return nil
	}
	removeDefault := func(f *linter.RuleFixer, node *ast.AssignmentPattern) linter.Fix {
		return f.RemoveRange(ast.Range{node.Left.GetRange()[1], node.Range[1]})
	}
	removeDefaultSuggestion := func(node *ast.AssignmentPattern) []linter.SuggestionDescriptor {
		return []linter.SuggestionDescriptor{{
			MessageID: "removeDefaultAssignment",
			Fix:       func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(removeDefault(f, node)) },
		}}
	}
	reportUselessDefaultAssignment := func(node *ast.AssignmentPattern, kind string) {
		ctx.Report(linter.ReportDescriptor{
			Node:      node.Right,
			MessageID: "uselessDefaultAssignment",
			Data:      map[string]any{"type": kind},
			Suggest:   removeDefaultSuggestion(node),
		})
	}

	return linter.Listeners{
		"AssignmentPattern": func(n ast.Node) {
			node := n.(*ast.AssignmentPattern)
			checker := services.Checker()
			if right, ok := node.Right.(*ast.Identifier); ok && right.Name == "undefined" {
				tsNode := services.ESTreeNodeToTSNode(node)
				if tsNode != nil && tsNode.Kind == tsapi.KindParameter {
					if typeNode := tsNode.Type(); typeNode != nil && canBeUndefined(checker.GetTypeFromTypeNode(typeNode)) {
						ctx.Report(linter.ReportDescriptor{
							Node:      node.Right,
							MessageID: "preferOptionalSyntax",
							Suggest: []linter.SuggestionDescriptor{{
								MessageID: "useOptionalSyntax",
								Fix: func(f *linter.RuleFixer) []linter.Fix {
									fixes := linter.Fixes(removeDefault(f, node))
									if left, ok := node.Left.(*ast.Identifier); ok {
										start := left.Range[0]
										fixes = append(fixes, f.InsertTextAfterRange(ast.Range{start, start + len(utf16Units(left.Name))}, "?"))
									}
									return fixes
								},
							}},
						})
						return
					}
				}
				kind := "parameter"
				switch node.Parent.(type) {
				case *ast.Property, *ast.ArrayPattern:
					kind = "property"
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      node.Right,
					MessageID: "uselessUndefined",
					Data:      map[string]any{"type": kind},
					Suggest:   removeDefaultSuggestion(node),
				})
				return
			}
			switch parent := node.Parent.(type) {
			case *ast.ArrowFunctionExpression, *ast.FunctionExpression:
				paramIndex := slices.Index(nodesProp(parent, "params"), ast.Node(node))
				if paramIndex == -1 {
					return
				}
				tsFunc := services.ESTreeNodeToTSNode(parent)
				contextualType := checker.GetContextualType(tsFunc, tsapi.ContextFlagsNone)
				if contextualType == nil {
					return
				}
				signatures := checker.GetCallSignatures(contextualType)
				if len(signatures) == 0 || signatures[0].Declaration() == tsFunc {
					return
				}
				defaultCanBeUsed := slices.ContainsFunc(signatures, func(signature *tsapi.Signature) bool {
					params := signature.Parameters()
					if paramIndex >= len(params) {
						return true
					}
					paramSymbol := params[paramIndex]
					if paramSymbol.ValueDeclaration != nil && tu.IsRestParameterDeclaration(paramSymbol.ValueDeclaration) {
						return true
					}
					if paramSymbol.Flags&tsapi.SymbolFlagsOptional != 0 {
						return true
					}
					paramType := checker.GetTypeOfSymbol(paramSymbol)
					return tu.IsTypeParameter(paramType) || canBeUndefined(paramType)
				})
				if !defaultCanBeUsed {
					reportUselessDefaultAssignment(node, "parameter")
				}
			case *ast.Property:
				propertyType := getTypeOfProperty(parent)
				if propertyType != nil && !canBeUndefined(propertyType) {
					reportUselessDefaultAssignment(node, "property")
				}
			case *ast.ArrayPattern:
				sourceType := getSourceTypeForPattern(parent)
				if sourceType == nil || !tsapi.IsTupleType(sourceType) {
					return
				}
				tupleArgs := checker.GetTypeArguments(sourceType)
				elementIndex := slices.Index(parent.Elements, ast.Node(node))
				if elementIndex < 0 || elementIndex >= len(tupleArgs) {
					return
				}
				// An optional element, or one of a rest element, may be
				// missing: const [a = 1]: [number?] = [];
				target := sourceType.Target().AsTupleType()
				minLength := 0
				for _, flags := range target.ElementFlags() {
					if flags&(tsapi.ElementFlagsRequired|tsapi.ElementFlagsVariadic) != 0 {
						minLength++
					}
				}
				if elementIndex >= minLength {
					return
				}
				elementTypes := tupleArgs[target.FixedLength():]
				if elementIndex < target.FixedLength() {
					elementTypes = tupleArgs[elementIndex : elementIndex+1]
				}
				if !slices.ContainsFunc(elementTypes, canBeUndefined) {
					reportUselessDefaultAssignment(node, "property")
				}
			}
		},
	}
}

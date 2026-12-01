package lwcplatform

import (
	"math/big"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/minimatch"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

const gqlTag = "gql"

// offlineAdapter is an entry of the adapters or ignoredadapters option of
// valid-offline-wire.
type offlineAdapter struct {
	module, identifier *minimatch.Pattern
}

func offlineAdapters(list []struct {
	Module     string `json:"module"`
	Identifier string `json:"identifier"`
}) []offlineAdapter {
	var adapters []offlineAdapter
	for _, a := range list {
		adapters = append(adapters, offlineAdapter{
			module:     minimatch.New(a.Module, minimatch.Options{}),
			identifier: minimatch.New(a.Identifier, minimatch.Options{}),
		})
	}
	return adapters
}

// matchesOfflineAdapter reports whether an adapter of the list matches the
// module and the identifier. An undefined module or identifier (ok false)
// matches no pattern: upstream passes undefined to minimatch's match,
// which throws for a pattern that is neither empty nor a comment.
func matchesOfflineAdapter(adapters []offlineAdapter, module string, moduleOK bool, identifier string, identifierOK bool) bool {
	for _, a := range adapters {
		if moduleOK && a.module.Match(module) && identifierOK && a.identifier.Match(identifier) {
			return true
		}
	}
	return false
}

// validOfflineWire ports valid-offline-wire.
//
// Upstream throws without options, which its schema allows, since it calls
// some on the null lists of adapters; the port uses empty lists then. It
// throws for a hole in an array of the wire configuration; the port treats
// a hole as a value it can analyze. It keeps the message and the value of
// the last failed configuration parameter across the @wire decorators of a
// file, so a decorator can be reported with the message of an earlier one;
// the port starts each decorator with the initial message and value.
func validOfflineWire(ctx *linter.RuleContext) linter.Listeners {
	var options struct {
		Adapters []struct {
			Module     string `json:"module"`
			Identifier string `json:"identifier"`
		} `json:"adapters"`
		IgnoredAdapters []struct {
			Module     string `json:"module"`
			Identifier string `json:"identifier"`
		} `json:"ignoredadapters"`
	}
	ctx.DecodeOption(0, &options)
	supportedAdapters := offlineAdapters(options.Adapters)
	ignoredAdapters := offlineAdapters(options.IgnoredAdapters)

	importSources := map[string]string{}
	importAliases := map[string]string{}
	propertyErrorMessageID := "notAPublicProperty"
	var propertyValue any = ""

	firstName := func(property string, names []string) bool {
		first, _, _ := strings.Cut(property, ".")
		for _, name := range names {
			if first == name {
				return true
			}
		}
		return false
	}
	isGetterReturningLiteral := func(name string, validGetters, invalidGetters []string) bool {
		for _, getter := range validGetters {
			if name == getter {
				return true
			}
		}
		for _, getter := range invalidGetters {
			if name == getter {
				propertyErrorMessageID = "notAValidGetterFunction"
				return false
			}
		}
		return false
	}
	// tagName is importalias.get(tag.name) || tag.name, with ok false for
	// undefined.
	tagName := func(node *ast.TaggedTemplateExpression) (string, bool) {
		name, ok := nameProp(node.Tag)
		if !ok {
			return "", false
		}
		if alias, ok := importAliases[name]; ok && alias != "" {
			return alias, true
		}
		return name, true
	}
	isGraphQLTaggedTemplateLiteral := func(n ast.Node) bool {
		node, ok := n.(*ast.TaggedTemplateExpression)
		if !ok {
			return false
		}
		name, ok := nameProp(node.Tag)
		return ok && (importAliases[name] == gqlTag || name == gqlTag)
	}

	var canPropertyBeAnalyzed func(n ast.Node, publicProperties, wireProperties, validGetters, invalidGetters []string) bool
	canPropertyBeAnalyzed = func(n ast.Node, publicProperties, wireProperties, validGetters, invalidGetters []string) bool {
		switch node := n.(type) {
		case nil:
			return true
		case *ast.Literal:
			propertyValue = offlineLiteralValue(node)
			if s, ok := propertyValue.(string); ok && strings.HasPrefix(s, "$") {
				name := s[1:]
				return firstName(name, publicProperties) ||
					firstName(name, wireProperties) ||
					isGetterReturningLiteral(name, validGetters, invalidGetters)
			}
			return true
		case *ast.Identifier:
			if source := importSources[node.Name]; source != "" {
				if strings.HasPrefix(source, "@salesforce") {
					return true
				}
				propertyValue = source
				propertyErrorMessageID = "nonSalesforceImportedParameter"
				return false
			}
			propertyValue = node.Name
			propertyErrorMessageID = "notALiteralProperty"
			return false
		case *ast.ArrayExpression:
			for _, element := range node.Elements {
				if !canPropertyBeAnalyzed(element, publicProperties, wireProperties, validGetters, invalidGetters) {
					return false
				}
			}
			return true
		case *ast.ObjectExpression:
			for _, p := range node.Properties {
				property, ok := p.(*ast.Property)
				if !ok || property.Key == nil || property.Method || property.Computed || property.Shorthand {
					return true
				}
				if !canPropertyBeAnalyzed(property.Value, publicProperties, wireProperties, validGetters, invalidGetters) {
					return false
				}
			}
			return true
		case *ast.TaggedTemplateExpression:
			name, ok := tagName(node)
			if !ok {
				propertyValue = jsvalue.Undefined
				return false
			}
			propertyValue = name
			if name == gqlTag {
				source := importSources[name]
				if source != "" && matchesOfflineAdapter(supportedAdapters, source, true, name, true) {
					return true
				}
			}
		}
		return false
	}

	// isServerCall reports whether a reference to an undeclared variable is
	// the given global or window.<global>.
	isServerCall := func(id ast.Node, global string) bool {
		name, _ := nameProp(id)
		if name == global {
			return true
		}
		if name != "window" {
			return false
		}
		member, ok := id.GetParent().(*ast.MemberExpression)
		if !ok {
			return false
		}
		property, _ := nameProp(member.Property)
		return property == global
	}

	return linter.Listeners{
		"ClassBody": func(n ast.Node) {
			body := n.(*ast.ClassBody).Body
			var publicProperties, wireProperties, validGetters, invalidGetters []string
			for _, property := range body {
				decorators := decoratorsOf(property)
				if len(decorators) == 1 {
					expression := decorators[0].(*ast.Decorator).Expression
					if callee, _ := expression.Prop("callee"); callee != nil {
						if name, _ := nameProp(callee.(ast.Node)); name == "wire" {
							if key, ok := nameProp(memberKey(property)); ok {
								wireProperties = append(wireProperties, key)
							}
							continue
						}
					}
					if name, _ := nameProp(expression); name == "api" {
						if key, ok := nameProp(memberKey(property)); ok {
							publicProperties = append(publicProperties, key)
						}
					}
					continue
				}
				method, ok := property.(*ast.MethodDefinition)
				if !ok || method.Kind != "get" {
					continue
				}
				function, ok := method.Value.(*ast.FunctionExpression)
				if !ok {
					continue
				}
				block, ok := function.Body.(*ast.BlockStatement)
				if !ok {
					continue
				}
				for _, statement := range block.Body {
					ret, ok := statement.(*ast.ReturnStatement)
					if !ok {
						continue
					}
					key, ok := nameProp(method.Key)
					if !ok || key == "" {
						continue
					}
					if ret.Argument != nil && (ret.Argument.Type() == "Literal" || isGraphQLTaggedTemplateLiteral(ret.Argument)) {
						validGetters = append(validGetters, key)
					} else {
						invalidGetters = append(invalidGetters, key)
					}
				}
			}

			for _, classProperty := range body {
				decorators := decoratorsOf(classProperty)
				if len(decorators) != 1 {
					continue
				}
				decorator := decorators[0]
				call, ok := decorator.(*ast.Decorator).Expression.(*ast.CallExpression)
				if !ok {
					continue
				}
				if callee, ok := call.Callee.(*ast.Identifier); !ok || callee.Name != "wire" {
					continue
				}
				var wireAdapter, wireConfig ast.Node
				if len(call.Arguments) > 0 {
					wireAdapter = call.Arguments[0]
				}
				if len(call.Arguments) > 1 {
					wireConfig = call.Arguments[1]
				}
				if wireAdapter != nil {
					adapterName, adapterNameOK := nameProp(wireAdapter)
					adapterIdentifier, adapterIdentifierOK := adapterName, adapterNameOK
					if adapterNameOK {
						if alias := importAliases[adapterName]; alias != "" {
							adapterIdentifier = alias
						}
					}
					module, moduleOK := "", false
					if adapterIdentifierOK {
						module, moduleOK = importSources[adapterIdentifier]
					}
					if matchesOfflineAdapter(ignoredAdapters, module, moduleOK, adapterIdentifier, adapterIdentifierOK) {
						continue
					}
					if !matchesOfflineAdapter(supportedAdapters, module, moduleOK, adapterIdentifier, adapterIdentifierOK) {
						var tokenValue any = jsvalue.Undefined
						if adapterNameOK {
							tokenValue = adapterName
						}
						ctx.Report(linter.ReportDescriptor{
							Loc:       linter.LocOf(decorator.GetLoc()),
							MessageID: "notSupportedAdapters",
							Data:      map[string]any{"tokenValue": tokenValue},
						})
						continue
					}
				}
				config, ok := wireConfig.(*ast.ObjectExpression)
				if !ok {
					continue
				}
				propertyErrorMessageID = "notAPublicProperty"
				propertyValue = ""
				for _, p := range config.Properties {
					property, ok := p.(*ast.Property)
					if !ok || property.Key == nil || property.Method || property.Computed || property.Shorthand || property.Value == nil {
						break
					}
					if !canPropertyBeAnalyzed(property.Value, publicProperties, wireProperties, validGetters, invalidGetters) {
						ctx.Report(linter.ReportDescriptor{
							Loc:       linter.LocOf(decorator.GetLoc()),
							MessageID: propertyErrorMessageID,
							Data:      map[string]any{"tokenValue": propertyValue},
						})
						break
					}
				}
			}
		},
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			source, _ := importSource(node)
			for _, s := range node.Specifiers {
				if specifier, ok := s.(*ast.ImportSpecifier); ok {
					if imported, ok := specifier.Imported.(*ast.Identifier); ok && imported.Name != "" {
						importSources[imported.Name] = source
						local, _ := nameProp(specifier.Local)
						importAliases[local] = imported.Name
						continue
					}
				}
				if local, ok := nameProp(nodeProp(s, "local")); ok {
					importSources[local] = source
				}
			}
		},
		"Program:exit": func(n ast.Node) {
			for _, reference := range ctx.SourceCode.GetScope(n).Through {
				identifier := reference.Identifier
				if identifier == nil {
					continue
				}
				if isServerCall(identifier, "fetch") {
					ctx.Report(linter.ReportDescriptor{Node: identifier, MessageID: "notSupportedServerCall", Data: map[string]any{"tokenValue": "fetch"}})
				}
				if isServerCall(identifier, "XMLHttpRequest") {
					ctx.Report(linter.ReportDescriptor{Node: identifier, MessageID: "notSupportedServerCall", Data: map[string]any{"tokenValue": "XMLHttpRequest"}})
				}
			}
		},
	}
}

// offlineLiteralValue is the value property of a Literal: a
// *jsvalue.RegExp for a regular expression and a *big.Int for a BigInt.
func offlineLiteralValue(lit *ast.Literal) any {
	switch {
	case lit.Regex != nil:
		return &jsvalue.RegExp{Pattern: lit.Regex.Pattern, Flags: lit.Regex.Flags}
	case lit.Bigint != "":
		b, _ := new(big.Int).SetString(lit.Bigint, 10)
		return b
	}
	return lit.Value
}

// decoratorsOf returns the decorators of a class member, or nil.
func decoratorsOf(n ast.Node) []ast.Node {
	v, _ := n.Prop("decorators")
	d, _ := v.([]ast.Node)
	return d
}

// memberKey returns the key of a class member, or nil.
func memberKey(n ast.Node) ast.Node {
	return nodeProp(n, "key")
}

// nodeProp returns the child node in an ESTree property of n, or nil.
func nodeProp(n ast.Node, name string) ast.Node {
	if n == nil {
		return nil
	}
	v, _ := n.Prop(name)
	child, _ := v.(ast.Node)
	return child
}

// nameProp returns node.name for nodes that have a name (Identifier,
// PrivateIdentifier, JSXIdentifier), and false for others, for which
// upstream reads undefined.
func nameProp(n ast.Node) (string, bool) {
	switch v := n.(type) {
	case *ast.Identifier:
		return v.Name, true
	case *ast.PrivateIdentifier:
		return v.Name, true
	case *ast.JSXIdentifier:
		return v.Name, true
	}
	return "", false
}

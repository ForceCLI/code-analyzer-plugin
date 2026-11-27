package lwc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/minimatch"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var lwcSupportedAPIs = []string{
	"LightningElement", "api", "track", "wire",
	"getComponentDef", "getComponentConstructor", "isComponentConstructor", "createContextProvider",
	"readonly", "register", "setFeatureFlagForTest", "unwrap",
	"hydrateComponent", "buildCustomElementConstructor", "createElement", "LightningHTMLElement",
	"renderComponent",
	"Mosaic",
}

// noDisallowedLWCImports ports no-disallowed-lwc-imports.
func noDisallowedLWCImports(ctx *linter.RuleContext) linter.Listeners {
	var options struct {
		Allowlist        []string `json:"allowlist"`
		AllowBareImports bool     `json:"allowBareImports"`
		AllowExports     bool     `json:"allowExports"`
	}
	ctx.DecodeOption(0, &options)
	allowed := map[string]bool{}
	names := lwcSupportedAPIs
	if options.Allowlist != nil {
		names = options.Allowlist
	}
	for _, name := range names {
		allowed[name] = true
	}
	// isAllowed reports whether the name of an identifier is in the set;
	// a string literal's name is undefined, which is never in it.
	isAllowed := func(n ast.Node) (string, bool) {
		name, ok := identifierName(n)
		if !ok {
			return "undefined", false
		}
		return name, allowed[name]
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			if !isStringLiteral(node.Source, "lwc") {
				return
			}
			if len(node.Specifiers) == 0 && !options.AllowBareImports {
				ctx.Report(linter.ReportDescriptor{Message: `Invalid import. Bare imports are not allowed on "lwc". Instead, use named imports: "import { LightningElement } from 'lwc'".`, Node: node})
			}
			for _, specifier := range node.Specifiers {
				switch s := specifier.(type) {
				case *ast.ImportNamespaceSpecifier:
					ctx.Report(linter.ReportDescriptor{Message: `Invalid import. Namespace imports are not allowed on "lwc". Instead, use named imports: "import { LightningElement } from 'lwc'".`, Node: s})
				case *ast.ImportDefaultSpecifier:
					ctx.Report(linter.ReportDescriptor{Message: `Invalid import. "lwc" does not have a default export. Instead, use named imports: "import { LightningElement } from 'lwc'".`, Node: s})
				case *ast.ImportSpecifier:
					if name, ok := isAllowed(s.Imported); !ok {
						ctx.Report(linter.ReportDescriptor{Message: `Invalid import. "` + name + `" can't be imported from "lwc".`, Node: s})
					}
				}
			}
		},
		"ExportNamedDeclaration": func(n ast.Node) {
			node := n.(*ast.ExportNamedDeclaration)
			if options.AllowExports || !isStringLiteral(node.Source, "lwc") {
				return
			}
			if len(node.Specifiers) == 0 {
				ctx.Report(linter.ReportDescriptor{Message: `Invalid export. Bare exports are not allowed on "lwc". Instead, use named exports: "export { LightningElement } from 'lwc'".`, Node: node})
			}
			for _, specifier := range node.Specifiers {
				s, ok := specifier.(*ast.ExportSpecifier)
				if !ok {
					continue
				}
				if name, ok := isAllowed(s.Local); !ok {
					ctx.Report(linter.ReportDescriptor{Message: `Invalid export. "` + name + `" can't be imported from "lwc".`, Node: s})
				}
			}
		},
		"ExportAllDeclaration": func(n ast.Node) {
			node := n.(*ast.ExportAllDeclaration)
			if !options.AllowExports && isStringLiteral(node.Source, "lwc") {
				ctx.Report(linter.ReportDescriptor{Message: `Invalid export. Exporting from "lwc" is not allowed.`, Node: node})
			}
		},
	}
}

// moduleWithNewerVersion is an entry of newer-version-available's
// modulesWithNewerVersions.
type moduleWithNewerVersion struct {
	Replacement    *string  `json:"replacement"`
	Message        *string  `json:"message"`
	RemovedExports []string `json:"removedExports"`
}

func stringPtr(s string) *string { return &s }

// newerVersionAvailable ports newer-version-available.
func newerVersionAvailable(ctx *linter.RuleContext) linter.Listeners {
	modules := map[string]moduleWithNewerVersion{
		"lightning/uiGraphQLApi": {
			Replacement:    stringPtr("lightning/graphql"),
			Message:        stringPtr(`A newer version is available: use "lightning/graphql" instead of "lightning/uiGraphQLApi" for non Mobile-Offline use cases.`),
			RemovedExports: []string{"refreshGraphQL"},
		},
	}
	var options struct {
		ModulesWithNewerVersions map[string]moduleWithNewerVersion `json:"modulesWithNewerVersions"`
	}
	ctx.DecodeOption(0, &options)
	for name, m := range options.ModulesWithNewerVersions {
		modules[name] = m
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			source, ok := node.Source.(*ast.Literal)
			if !ok {
				return
			}
			importPath, ok := source.Value.(string)
			if !ok {
				return
			}
			// Upstream looks the path up in a plain object, which finds the
			// properties of Object.prototype ("toString", "constructor") and
			// then throws for a report without a message; the port looks up
			// the configured modules only.
			module, ok := modules[importPath]
			if !ok {
				return
			}
			isRemoved := func(specifier ast.Node) (string, bool) {
				s, ok := specifier.(*ast.ImportSpecifier)
				if !ok || module.RemovedExports == nil {
					return "", false
				}
				name, isName := identifierName(s.Imported)
				if !isName {
					name = "undefined"
				}
				for _, removed := range module.RemovedExports {
					if removed == name && isName {
						return name, true
					}
				}
				return name, false
			}
			hasRemovedExports := false
			for _, specifier := range node.Specifiers {
				if _, removed := isRemoved(specifier); removed {
					hasRemovedExports = true
					break
				}
			}
			message := ""
			if module.Message != nil {
				message = *module.Message
			}
			ctx.Report(linter.ReportDescriptor{
				Node:    node,
				Message: message,
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					if hasRemovedExports || module.Replacement == nil || *module.Replacement == "" {
						return nil
					}
					return linter.Fixes(fixer.ReplaceText(node.Source, "'"+*module.Replacement+"'"))
				},
			})
			if module.RemovedExports == nil {
				return
			}
			replacement := "undefined"
			if module.Replacement != nil {
				replacement = *module.Replacement
			}
			for _, specifier := range node.Specifiers {
				name, removed := isRemoved(specifier)
				if !removed {
					continue
				}
				advice := "This API has been removed."
				if name == "refreshGraphQL" {
					advice = "Use refresh from the wire adapter result instead."
				}
				ctx.Report(linter.ReportDescriptor{Node: specifier, Message: `"` + name + `" is not available in ` + replacement + `. ` + advice})
			}
		},
	}
}

// wireAdapterPattern is an entry of the "adapters" option of the wire
// adapter rules.
type wireAdapterPattern struct {
	module, identifier *minimatch.Pattern
}

func wireAdapterPatterns(ctx *linter.RuleContext) []wireAdapterPattern {
	var options struct {
		Adapters []struct {
			Module     string `json:"module"`
			Identifier string `json:"identifier"`
		} `json:"adapters"`
	}
	// Upstream reads context.options[0].adapters and throws when the rule
	// has no options, which its schema allows; the port uses an empty
	// list of adapters then. An options object without "adapters", which
	// the schema rejects, throws as upstream does.
	if option, ok := ctx.Option(0).(map[string]any); ok {
		if _, ok := option["adapters"]; !ok {
			panic(undefinedRead("map"))
		}
	}
	ctx.DecodeOption(0, &options)
	var patterns []wireAdapterPattern
	for _, a := range options.Adapters {
		patterns = append(patterns, wireAdapterPattern{
			module:     minimatch.New(a.Module, minimatch.Options{}),
			identifier: minimatch.New(a.Identifier, minimatch.Options{}),
		})
	}
	return patterns
}

func isKnownAdapter(patterns []wireAdapterPattern, module, identifier string) bool {
	for _, p := range patterns {
		if p.module.Match(module) && p.identifier.Match(identifier) {
			return true
		}
	}
	return false
}

// noUnknownWireAdapters ports no-unknown-wire-adapters.
func noUnknownWireAdapters(ctx *linter.RuleContext) linter.Listeners {
	knownAdapters := wireAdapterPatterns(ctx)
	return linter.Listeners{
		"Decorator": func(n ast.Node) {
			node := n.(*ast.Decorator)
			call, ok := node.Expression.(*ast.CallExpression)
			if !ok {
				return
			}
			if name, ok := identifierName(call.Callee); !ok || name != "wire" {
				return
			}
			if len(call.Arguments) == 0 {
				return
			}
			adapterNode, ok := call.Arguments[0].(*ast.Identifier)
			if !ok {
				return
			}
			adapterName := adapterNode.Name
			// Upstream looks for the reference in the scope of the
			// decorator only and throws when it is not there, as for a
			// decorator of a class, whose argument is a reference of the
			// scope that holds the class; the port looks in the enclosing
			// scopes too.
			var ref *scope.Reference
			for s := ctx.SourceCode.GetScope(node); s != nil && ref == nil; s = s.Upper {
				ref = findReference(s, adapterNode)
			}
			unknown := func() {
				ctx.Report(linter.ReportDescriptor{Node: adapterNode, Message: `"` + adapterName + `" is not a known adapter.`})
			}
			// A configured global has no declaring identifier, for which
			// upstream throws; like any adapter that is not imported, it is
			// not a known adapter.
			if ref == nil || ref.Resolved == nil || len(ref.Resolved.Identifiers) == 0 {
				unknown()
				return
			}
			declaration := ref.Resolved.Identifiers[0].GetParent()
			var importedIdentifier string
			switch s := declaration.(type) {
			case *ast.ImportSpecifier:
				name, ok := identifierName(s.Imported)
				if !ok {
					name = "undefined"
				}
				importedIdentifier = name
			case *ast.ImportDefaultSpecifier:
				importedIdentifier = "default"
			default:
				unknown()
				return
			}
			moduleNode := declaration.GetParent().(*ast.ImportDeclaration).Source
			adapterModule, ok := literalString(moduleNode)
			if !ok {
				adapterModule = "undefined"
			}
			if !isKnownAdapter(knownAdapters, adapterModule, importedIdentifier) {
				local, _ := identifierName(nodeProp(declaration, "local"))
				ctx.Report(linter.ReportDescriptor{Node: adapterNode, Message: `"` + local + `" from "` + adapterModule + `" is not a known adapter.`})
			}
		},
	}
}

// noUnexpectedWireAdapterUsages ports no-unexpected-wire-adapter-usages.
func noUnexpectedWireAdapterUsages(ctx *linter.RuleContext) linter.Listeners {
	knownAdapters := wireAdapterPatterns(ctx)
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			s := ctx.SourceCode.GetScope(node)
			moduleIdentifier, ok := literalString(node.Source)
			if !ok {
				moduleIdentifier = "undefined"
			}
			for _, specifier := range node.Specifiers {
				localIdentifier, _ := identifierName(nodeProp(specifier, "local"))
				var importedIdentifier string
				switch sp := specifier.(type) {
				case *ast.ImportSpecifier:
					name, ok := identifierName(sp.Imported)
					if !ok {
						// A string literal has no name: undefined is skipped.
						continue
					}
					importedIdentifier = name
				case *ast.ImportDefaultSpecifier:
					importedIdentifier = "default"
				default:
					continue
				}
				if !isKnownAdapter(knownAdapters, moduleIdentifier, importedIdentifier) {
					continue
				}
				var references []ast.Node
				found := false
				for _, v := range s.Variables {
					if v.Name == localIdentifier {
						found = true
						for _, r := range v.References {
							references = append(references, r.Identifier)
						}
						break
					}
				}
				if !found {
					continue
				}
				for _, adapterNode := range references {
					call, ok := adapterNode.GetParent().(*ast.CallExpression)
					if !ok || len(call.Arguments) == 0 || call.Arguments[0] != adapterNode || !isWireDecorator(call.GetParent()) {
						ctx.Report(linter.ReportDescriptor{Node: adapterNode, Message: `"` + localIdentifier + `" is a wire adapter and can only be used via the @wire decorator.`})
					}
				}
			}
		},
	}
}

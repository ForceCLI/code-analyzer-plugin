package lwcplatform

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

const auraInteropModule = "aura"

// importSource returns node.source.value of an import declaration.
func importSource(node *ast.ImportDeclaration) (string, bool) {
	lit, ok := node.Source.(*ast.Literal)
	if !ok {
		return "", false
	}
	s, ok := lit.Value.(string)
	return s, ok
}

// noAuraModule ports noAuraModuleRule of util/no-interop-util.js.
func noAuraModule(moduleName string) func(*linter.RuleContext) linter.Listeners {
	return func(ctx *linter.RuleContext) linter.Listeners {
		return linter.Listeners{
			"ImportDeclaration": func(n ast.Node) {
				node := n.(*ast.ImportDeclaration)
				source, ok := importSource(node)
				if !ok || source != moduleName {
					return
				}
				if len(node.Specifiers) == 0 {
					ctx.Report(linter.ReportDescriptor{Node: node, Message: "Do not import the entire '" + source + "' module"})
					return
				}
				for _, specifier := range node.Specifiers {
					switch specifier.(type) {
					case *ast.ImportDefaultSpecifier:
						ctx.Report(linter.ReportDescriptor{Node: specifier, Message: "Do not import the default export from '" + source + "'"})
					case *ast.ImportNamespaceSpecifier:
						ctx.Report(linter.ReportDescriptor{Node: specifier, Message: "Do not import the entire '" + source + "' module"})
					}
				}
			},
		}
	}
}

// noMethodFromModule ports noMethodFromModuleRule of
// util/no-method-from-module-util.js.
func noMethodFromModule(methodName, moduleName string) func(*linter.RuleContext) linter.Listeners {
	return func(ctx *linter.RuleContext) linter.Listeners {
		return linter.Listeners{
			"ImportDeclaration": func(n ast.Node) {
				node := n.(*ast.ImportDeclaration)
				source, ok := importSource(node)
				if !ok || source != moduleName {
					return
				}
				for _, specifier := range node.Specifiers {
					s, ok := specifier.(*ast.ImportSpecifier)
					if !ok {
						continue
					}
					if imported, ok := s.Imported.(*ast.Identifier); ok && imported.Name == methodName {
						ctx.Report(linter.ReportDescriptor{Node: imported, Message: "Do not use '" + imported.Name + "' from '" + source + "'"})
					}
				}
			},
		}
	}
}

// sourcePrefixRule ports no-community-import and no-site-import, which
// report imports whose source starts with a prefix.
func sourcePrefixRule(prefix string) func(*linter.RuleContext) linter.Listeners {
	return func(ctx *linter.RuleContext) linter.Listeners {
		return linter.Listeners{
			"ImportDeclaration": func(n ast.Node) {
				node := n.(*ast.ImportDeclaration)
				source, ok := importSource(node)
				if ok && source != "" && strings.HasPrefix(source, prefix) {
					ctx.Report(linter.ReportDescriptor{Node: node, Message: `"` + source + `" is supported only in Experience Builder sites (formerly known as Lightning communities). Using this makes the component unusable in other experiences.`})
				}
			},
		}
	}
}

// noWireService ports no-wire-service.
func noWireService(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			if source, ok := importSource(node); ok && source == "wire-service" {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: "Do not import the '" + source + "' module"})
			}
		},
	}
}

var auraLibPattern = regexp.MustCompile(`^[\w\d]+:[\w\d]+$`)

// noAuraLibs ports no-aura-libs.
func noAuraLibs(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			if source, ok := importSource(node); ok && auraLibPattern.MatchString(source) {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: "Do not use an aura library from LWC: " + source})
			}
		},
	}
}

// noAura ports no-aura.
func noAura(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Identifier": func(n ast.Node) {
			if n.(*ast.Identifier).Name == "$A" {
				ctx.Report(linter.ReportDescriptor{Node: n, Message: "Do not use $A in LWC code"})
			}
		},
	}
}

// moduleSource returns node.source of an import or export declaration or
// an import expression, or nil.
func moduleSource(n ast.Node) ast.Node {
	switch node := n.(type) {
	case *ast.ImportDeclaration:
		return node.Source
	case *ast.ExportAllDeclaration:
		return node.Source
	case *ast.ExportNamedDeclaration:
		return node.Source
	case *ast.ImportExpression:
		return node.Source
	}
	return nil
}

// noDeprecatedModuleImport ports no-deprecated-module-import.
func noDeprecatedModuleImport(ctx *linter.RuleContext) linter.Listeners {
	// Upstream reads options[0].deprecated and throws when the options
	// object has no "deprecated" property, which its schema allows (it
	// spells "required" as "require"); the port uses an empty list then.
	var deprecated []string
	if option, ok := ctx.Option(0).(map[string]any); ok {
		if list, ok := option["deprecated"].([]any); ok {
			for _, v := range list {
				if s, ok := v.(string); ok {
					deprecated = append(deprecated, s)
				}
			}
		}
	}
	validate := func(node ast.Node) {
		lit, ok := moduleSource(node).(*ast.Literal)
		if !ok {
			return
		}
		value, ok := lit.Value.(string)
		if !ok {
			return
		}
		for _, module := range deprecated {
			if module == value {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: `"` + value + `" module is deprecated. Its usage is disallowed.`})
				return
			}
		}
	}
	return linter.Listeners{
		"ImportDeclaration":      validate,
		"ExportAllDeclaration":   validate,
		"ExportNamedDeclaration": validate,
	}
}

func isTemplateLiteralWithoutExpression(n ast.Node) bool {
	t, ok := n.(*ast.TemplateLiteral)
	return ok && len(t.Expressions) == 0
}

// noDynamicImportIdentifier ports no-dynamic-import-identifier.
func noDynamicImportIdentifier(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ImportExpression": func(n ast.Node) {
			source := n.(*ast.ImportExpression).Source
			if source.Type() != "Literal" && !isTemplateLiteralWithoutExpression(source) {
				ctx.Report(linter.ReportDescriptor{Node: n, Message: "Dynamic import cannot be invoked with a dynamic value"})
			}
		},
	}
}

// noDynamicImport ports no-dynamic-import.
func noDynamicImport(ctx *linter.RuleContext) linter.Listeners {
	var options struct {
		AllowStringLiteral bool `json:"allowStringLiteral"`
	}
	ctx.DecodeOption(0, &options)
	return linter.Listeners{
		"ImportExpression": func(n ast.Node) {
			if lit, ok := n.(*ast.ImportExpression).Source.(*ast.Literal); ok && options.AllowStringLiteral {
				if _, ok := lit.Value.(string); ok {
					return
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: n, Message: "Dynamic imports are not allowed."})
		},
	}
}

// noDynamicImportRelativePathString ports
// no-dynamic-import-relative-path-string. Upstream calls startsWith on the
// value of any Literal source and throws for a number, null, a boolean, a
// regular expression or a BigInt; the port checks only string values.
func noDynamicImportRelativePathString(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ImportExpression": func(n ast.Node) {
			lit, ok := n.(*ast.ImportExpression).Source.(*ast.Literal)
			if !ok {
				return
			}
			if value, ok := lit.Value.(string); ok && (strings.HasPrefix(value, "./") || strings.HasPrefix(value, "../")) {
				ctx.Report(linter.ReportDescriptor{Node: n, Message: "Dynamic import cannot be invoked with a relative path string"})
			}
		},
	}
}

// noRestrictedNamespaces ports no-restricted-namespaces.
func noRestrictedNamespaces(ctx *linter.RuleContext) linter.Listeners {
	var namespaces []string
	if option, ok := ctx.Option(0).(map[string]any); ok {
		if list, ok := option["namespaces"].([]any); ok {
			for _, v := range list {
				if s, ok := v.(string); ok {
					namespaces = append(namespaces, s)
				}
			}
		}
	}
	validate := func(node ast.Node) {
		source := moduleSource(node)
		if source == nil {
			return
		}
		var specifier string
		switch s := source.(type) {
		case *ast.Literal:
			v, ok := s.Value.(string)
			if !ok {
				return
			}
			specifier = v
		case *ast.TemplateLiteral:
			if len(s.Expressions) != 0 || len(s.Quasis) == 0 {
				return
			}
			value := s.Quasis[0].(*ast.TemplateElement).Value
			if value.Cooked == nil {
				return
			}
			specifier = *value.Cooked
		default:
			return
		}
		if strings.HasPrefix(specifier, "./") || strings.HasPrefix(specifier, "../") {
			return
		}
		namespace := ""
		if i := strings.Index(specifier, "/"); i > 0 {
			namespace = specifier[:i]
		}
		for _, ns := range namespaces {
			if ns == namespace {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: "Cannot import or export from the '" + namespace + "' namespace."})
				return
			}
		}
	}
	return linter.Listeners{
		"ImportDeclaration":      validate,
		"ExportAllDeclaration":   validate,
		"ExportNamedDeclaration": validate,
		"ImportExpression":       validate,
	}
}

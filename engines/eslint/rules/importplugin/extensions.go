package importplugin

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var extensionsQueryString = regexp.MustCompile(`\?(.*)$`)

// extensionsProperties is the result of buildProperties of
// rules/extensions.js.
type extensionsProperties struct {
	defaultConfig      string
	pattern            map[string]any
	ignorePackages     bool
	checkTypeImports   bool
	pathGroupOverrides []any
}

func extensionsBuildProperties(options []any) extensionsProperties {
	props := extensionsProperties{defaultConfig: "never", pattern: map[string]any{}}
	for _, o := range options {
		if s, ok := o.(string); ok {
			props.defaultConfig = s
			continue
		}
		obj, _ := o.(map[string]any)
		_, hasPattern := obj["pattern"]
		_, hasIgnorePackages := obj["ignorePackages"]
		_, hasCheckTypeImports := obj["checkTypeImports"]
		if !hasPattern && !hasIgnorePackages && !hasCheckTypeImports {
			for k, v := range obj {
				props.pattern[k] = v
			}
			continue
		}
		if p, ok := obj["pattern"].(map[string]any); ok {
			for k, v := range p {
				props.pattern[k] = v
			}
		}
		if hasIgnorePackages {
			props.ignorePackages = jsTruthy(obj["ignorePackages"])
		}
		if hasCheckTypeImports {
			props.checkTypeImports = jsTruthy(obj["checkTypeImports"])
		}
		if overrides, ok := obj["pathGroupOverrides"].([]any); ok {
			props.pathGroupOverrides = overrides
		}
	}
	if props.defaultConfig == "ignorePackages" {
		props.defaultConfig = "always"
		props.ignorePackages = true
	}
	return props
}

// importExtensions ports rules/extensions.js.
func importExtensions(ctx *linter.RuleContext) linter.Listeners {
	props := extensionsBuildProperties(ctx.Options)
	modifier := func(extension string) string {
		if v, ok := props.pattern[extension]; ok && jsTruthy(v) {
			return jsString(v)
		}
		return props.defaultConfig
	}
	isUseOfExtensionRequired := func(extension string, isPackage bool) bool {
		return modifier(extension) == "always" && (!props.ignorePackages || !isPackage)
	}
	isUseOfExtensionForbidden := func(extension string) bool {
		return modifier(extension) == "never"
	}
	isResolvableWithoutExtension := func(file string) bool {
		extension := jsExtname(file)
		withoutExtension := ""
		if extension != "" {
			withoutExtension = file[:len(file)-len(extension)]
		}
		return resolveValue(withoutExtension, ctx) == resolveValue(file, ctx)
	}
	isExternalRootModule := func(file string) bool {
		if file == "." || file == ".." {
			return false
		}
		slashCount := strings.Count(file, "/")
		return slashCount == 0 || (isScoped(file) && slashCount <= 1)
	}
	computeOverrideAction := func(path string) string {
		for _, o := range props.pathGroupOverrides {
			override, _ := o.(map[string]any)
			options, ok := override["patternOptions"].(map[string]any)
			if !ok || !jsTruthy(override["patternOptions"]) {
				options = map[string]any{"nocomment": true}
			}
			if importMinimatch(path, jsString(override["pattern"]), options) {
				return jsString(override["action"])
			}
		}
		return ""
	}
	checkFileExtension := func(source ast.Node, value string, node ast.Node) {
		if value == "" {
			return
		}
		overrideAction := computeOverrideAction(value)
		if overrideAction == "ignore" {
			return
		}
		if overrideAction == "" && isBuiltIn(value, settingsOf(ctx), "") {
			return
		}
		importPath := extensionsQueryString.ReplaceAllString(value, "")
		if overrideAction == "" && isExternalRootModule(importPath) {
			return
		}
		resolvedPath := resolveValue(importPath, ctx)
		extensionOf := importPath
		if resolvedPath.state == lookupFound {
			extensionOf = resolvedPath.path
		}
		extension := strings.TrimPrefix(jsExtname(extensionOf), ".")
		isPackage := isExternalModule(importPath, resolveValue(importPath, ctx).path, ctx) || isScoped(importPath)
		if extension == "" || !strings.HasSuffix(importPath, "."+extension) {
			if !props.checkTypeImports {
				if kind, _ := node.Prop("importKind"); kind == "type" {
					return
				}
				if kind, _ := node.Prop("exportKind"); kind == "type" {
					return
				}
			}
			if isUseOfExtensionRequired(extension, overrideAction == "" && isPackage) && !isUseOfExtensionForbidden(extension) {
				quoted := ""
				if extension != "" {
					quoted = `"` + extension + `" `
				}
				ctx.Report(linter.ReportDescriptor{Node: source, Message: "Missing file extension " + quoted + `for "` + value + `"`})
			}
		} else if isUseOfExtensionForbidden(extension) && isResolvableWithoutExtension(importPath) {
			ctx.Report(linter.ReportDescriptor{Node: source, Message: `Unexpected use of file extension "` + extension + `" for "` + value + `"`})
		}
	}
	return moduleVisitor(checkFileExtension, map[string]any{"commonjs": true})
}

package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// restrictedPath is an entry of no-restricted-imports' paths.
type restrictedPath struct {
	message                       string
	importNames, allowImportNames []string
	hasImportNames, hasAllowNames bool
	allowTypeImports              bool
}

// restrictedPatternGroup is an entry of no-restricted-imports' patterns.
type restrictedPatternGroup struct {
	matcher                                   *ignoreMatcher
	regexMatcher                              *jsregex.RegExp
	message                                   string
	importNames, allowImportNames             []string
	hasImportNames, hasAllowNames             bool
	importNamePattern, allowImportNamePattern string
	allowTypeImports                          bool
}

func stringList(v any) ([]string, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	result := []string{}
	for _, x := range list {
		s, _ := x.(string)
		result = append(result, s)
	}
	return result, true
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

type importSpecifierData struct {
	loc       ast.SourceLocation
	specifier ast.Node
}

func isTypeOnlySpecifier(specifier ast.Node) bool {
	if specifier == nil {
		return false
	}
	importKind, _ := specifier.Prop("importKind")
	exportKind, _ := specifier.Prop("exportKind")
	return importKind == "type" || exportKind == "type"
}

func isTypeOnlyImportOrExport(node ast.Node, kindProp string) bool {
	if kind, _ := node.Prop(kindProp); kind == "type" {
		return true
	}
	v, _ := node.Prop("specifiers")
	specifiers, _ := v.([]ast.Node)
	if len(specifiers) == 0 {
		return false
	}
	for _, s := range specifiers {
		if kind, _ := s.Prop(kindProp); kind != "type" {
			return false
		}
	}
	return true
}

// noRestrictedImports ports no-restricted-imports.
func noRestrictedImports(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	first, isObject := ctx.Option(0).(map[string]any)
	_, hasPaths := first["paths"]
	_, hasPatterns := first["patterns"]
	isPathAndPatternsObject := isObject && (hasPaths || hasPatterns)
	var rawPaths []any
	if isPathAndPatternsObject {
		rawPaths, _ = first["paths"].([]any)
	} else {
		rawPaths = ctx.Options
	}
	grouped := map[string][]restrictedPath{}
	for _, p := range rawPaths {
		switch v := p.(type) {
		case string:
			grouped[v] = append(grouped[v], restrictedPath{})
		case map[string]any:
			name, _ := v["name"].(string)
			entry := restrictedPath{}
			entry.message, _ = v["message"].(string)
			entry.importNames, entry.hasImportNames = stringList(v["importNames"])
			entry.allowImportNames, entry.hasAllowNames = stringList(v["allowImportNames"])
			entry.allowTypeImports, _ = v["allowTypeImports"].(bool)
			grouped[name] = append(grouped[name], entry)
		}
	}
	var rawPatterns []any
	if isPathAndPatternsObject {
		rawPatterns, _ = first["patterns"].([]any)
	}
	if len(rawPatterns) > 0 {
		if _, ok := rawPatterns[0].(string); ok {
			rawPatterns = []any{map[string]any{"group": rawPatterns}}
		}
	}
	var groups []restrictedPatternGroup
	for _, p := range rawPatterns {
		v, _ := p.(map[string]any)
		caseSensitive, _ := v["caseSensitive"].(bool)
		g := restrictedPatternGroup{}
		if group, ok := stringList(v["group"]); ok {
			g.matcher = newIgnoreMatcher(!caseSensitive)
			g.matcher.add(group)
		}
		if regex, ok := v["regex"].(string); ok {
			flags := "iu"
			if caseSensitive {
				flags = "u"
			}
			g.regexMatcher = optionRegExp(regex, flags)
		}
		g.message, _ = v["message"].(string)
		g.importNames, g.hasImportNames = stringList(v["importNames"])
		g.allowImportNames, g.hasAllowNames = stringList(v["allowImportNames"])
		g.importNamePattern, _ = v["importNamePattern"].(string)
		g.allowImportNamePattern, _ = v["allowImportNamePattern"].(string)
		g.allowTypeImports, _ = v["allowTypeImports"].(bool)
		groups = append(groups, g)
	}
	if len(rawPaths) == 0 && len(groups) == 0 {
		return linter.Listeners{}
	}

	report := func(node ast.Node, loc *ast.SourceLocation, messageID, customMessage string, data map[string]any) {
		if customMessage != "" {
			messageID += "WithCustomMessage"
			data["customMessage"] = customMessage
		}
		d := linter.ReportDescriptor{Node: node, MessageID: messageID, Data: data}
		if loc != nil {
			d.Loc = linter.LocOf(*loc)
		}
		ctx.Report(d)
	}
	isTypeOnly := func(node ast.Node) bool {
		switch node.Type() {
		case "ImportDeclaration", "TSImportEqualsDeclaration":
			return isTypeOnlyImportOrExport(node, "importKind")
		case "ExportNamedDeclaration", "ExportAllDeclaration":
			return isTypeOnlyImportOrExport(node, "exportKind")
		}
		return false
	}
	type importName struct {
		name       string
		specifiers []importSpecifierData
	}

	checkRestrictedPath := func(importSource string, names []importName, node ast.Node) {
		for _, entry := range grouped[importSource] {
			if entry.allowTypeImports && isTypeOnly(node) {
				continue
			}
			if !entry.hasImportNames && !entry.hasAllowNames {
				messageID := "path"
				if entry.message != "" {
					messageID = "pathWithCustomMessage"
				}
				data := map[string]any{"importSource": importSource}
				if entry.message != "" {
					data["customMessage"] = entry.message
				}
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: data})
				continue
			}
			for _, n := range names {
				if n.name == "*" {
					loc := n.specifiers[0].loc
					if entry.hasImportNames {
						id := "everything"
						if entry.message != "" {
							id = "everythingWithCustomMessage"
						}
						data := map[string]any{"importSource": importSource, "importNames": strings.Join(entry.importNames, ",")}
						if entry.message != "" {
							data["customMessage"] = entry.message
						}
						ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocOf(loc), MessageID: id, Data: data})
					} else if entry.hasAllowNames {
						id := "everythingWithAllowImportNames"
						if entry.message != "" {
							id = "everythingWithAllowImportNamesAndCustomMessage"
						}
						data := map[string]any{"importSource": importSource, "allowedImportNames": strings.Join(entry.allowImportNames, ",")}
						if entry.message != "" {
							data["customMessage"] = entry.message
						}
						ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocOf(loc), MessageID: id, Data: data})
					}
					continue
				}
				if entry.hasImportNames && containsString(entry.importNames, n.name) {
					for _, s := range n.specifiers {
						if entry.allowTypeImports && isTypeOnlySpecifier(s.specifier) {
							continue
						}
						loc := s.loc
						report(node, &loc, "importName", entry.message, map[string]any{"importSource": importSource, "importName": n.name})
					}
				}
				if entry.hasAllowNames && !containsString(entry.allowImportNames, n.name) {
					for _, s := range n.specifiers {
						if entry.allowTypeImports && isTypeOnlySpecifier(s.specifier) {
							continue
						}
						loc := s.loc
						report(node, &loc, "allowedImportName", entry.message, map[string]any{"importSource": importSource, "importName": n.name, "allowedImportNames": strings.Join(entry.allowImportNames, ",")})
					}
				}
			}
		}
	}

	reportPathForPatterns := func(node ast.Node, g restrictedPatternGroup, names []importName, importSource string) {
		if g.allowTypeImports && isTypeOnly(node) {
			return
		}
		var restrictedPattern, allowedPattern *jsregex.RegExp
		if g.importNamePattern != "" {
			restrictedPattern = optionRegExp(g.importNamePattern, "u")
		}
		if g.allowImportNamePattern != "" {
			allowedPattern = optionRegExp(g.allowImportNamePattern, "u")
		}
		if !g.hasImportNames && !g.hasAllowNames && restrictedPattern == nil && allowedPattern == nil {
			data := map[string]any{"importSource": importSource}
			messageID := "patterns"
			if g.message != "" {
				messageID = "patternWithCustomMessage"
				data["customMessage"] = g.message
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: data})
			return
		}
		for _, n := range names {
			if n.name == "*" {
				loc := n.specifiers[0].loc
				var id string
				data := map[string]any{"importSource": importSource}
				switch {
				case g.hasImportNames:
					id = "patternAndEverything"
					data["importNames"] = strings.Join(g.importNames, ",")
				case g.hasAllowNames:
					id = "everythingWithAllowImportNames"
					data["allowedImportNames"] = strings.Join(g.allowImportNames, ",")
				case allowedPattern != nil:
					id = "everythingWithAllowedImportNamePattern"
					data["allowedImportNamePattern"] = allowedPattern.String()
				default:
					id = "patternAndEverythingWithRegexImportName"
					data["importNames"] = restrictedPattern.String()
				}
				if g.message != "" {
					data["customMessage"] = g.message
					switch id {
					case "everythingWithAllowImportNames":
						id = "everythingWithAllowImportNamesAndCustomMessage"
					case "patternAndEverythingWithRegexImportName":
						id = "patternAndEverythingWithRegexImportNameAndCustomMessage"
					default:
						id += "WithCustomMessage"
					}
				}
				ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocOf(loc), MessageID: id, Data: data})
				continue
			}
			if (g.hasImportNames && containsString(g.importNames, n.name)) || (restrictedPattern != nil && jsTest(restrictedPattern, n.name)) {
				for _, s := range n.specifiers {
					if g.allowTypeImports && isTypeOnlySpecifier(s.specifier) {
						continue
					}
					loc := s.loc
					report(node, &loc, "patternAndImportName", g.message, map[string]any{"importSource": importSource, "importName": n.name})
				}
			}
			if g.hasAllowNames && !containsString(g.allowImportNames, n.name) {
				for _, s := range n.specifiers {
					if g.allowTypeImports && isTypeOnlySpecifier(s.specifier) {
						continue
					}
					loc := s.loc
					report(node, &loc, "allowedImportName", g.message, map[string]any{"importSource": importSource, "importName": n.name, "allowedImportNames": strings.Join(g.allowImportNames, ",")})
				}
			} else if allowedPattern != nil && !jsTest(allowedPattern, n.name) {
				for _, s := range n.specifiers {
					if g.allowTypeImports && isTypeOnlySpecifier(s.specifier) {
						continue
					}
					loc := s.loc
					report(node, &loc, "allowedImportNamePattern", g.message, map[string]any{"importSource": importSource, "importName": n.name, "allowedImportNamePattern": allowedPattern.String()})
				}
			}
		}
	}
	isRestrictedPattern := func(importSource string, g restrictedPatternGroup) bool {
		if g.regexMatcher != nil {
			return jsTest(g.regexMatcher, importSource)
		}
		return g.matcher != nil && g.matcher.ignores(importSource)
	}
	checkSource := func(node ast.Node, importSource string, names []importName) {
		checkRestrictedPath(importSource, names, node)
		for _, g := range groups {
			if isRestrictedPattern(importSource, g) {
				reportPathForPatterns(node, g, names, importSource)
			}
		}
	}
	checkNode := func(node ast.Node) {
		source, _ := propNodeOf(node, "source").(*ast.Literal)
		value, _ := source.Value.(string)
		importSource := jsvalue.Trim(value)
		var names []importName
		addName := func(name string, data importSpecifierData) {
			for i := range names {
				if names[i].name == name {
					names[i].specifiers = append(names[i].specifiers, data)
					return
				}
			}
			names = append(names, importName{name: name, specifiers: []importSpecifierData{data}})
		}
		if node.Type() == "ExportAllDeclaration" {
			star := sc.GetFirstToken(node, linter.Skip(1))
			addName("*", importSpecifierData{loc: star.Loc})
		} else {
			v, _ := node.Prop("specifiers")
			specifiers, _ := v.([]ast.Node)
			for _, s := range specifiers {
				data := importSpecifierData{loc: s.GetLoc(), specifier: s}
				switch s.Type() {
				case "ImportDefaultSpecifier":
					addName("default", data)
				case "ImportNamespaceSpecifier":
					addName("*", data)
				default:
					if imported := propNodeOf(s, "imported"); imported != nil {
						addName(astutils.GetModuleExportName(imported), data)
					} else if local := propNodeOf(s, "local"); local != nil {
						addName(astutils.GetModuleExportName(local), data)
					}
				}
			}
		}
		checkSource(node, importSource, names)
	}
	return linter.Listeners{
		"ImportDeclaration": checkNode,
		"ExportNamedDeclaration": func(node ast.Node) {
			if propNodeOf(node, "source") != nil {
				checkNode(node)
			}
		},
		"ExportAllDeclaration": checkNode,
		"TSImportEqualsDeclaration": func(node ast.Node) {
			ref := propNodeOf(node, "moduleReference")
			if ref == nil || ref.Type() != "TSExternalModuleReference" {
				return
			}
			lit, _ := propNodeOf(ref, "expression").(*ast.Literal)
			value, _ := lit.Value.(string)
			checkSource(node, value, nil)
		},
	}
}

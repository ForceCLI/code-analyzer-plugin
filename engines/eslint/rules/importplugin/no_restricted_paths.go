package importplugin

import (
	"os"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var isExtglobPattern = regexp.MustCompile(`\\.|([@?!+*]\(.*\))`)

// isExtglob ports is-extglob 2.1.1.
func isExtglob(s string) bool {
	if s == "" {
		return false
	}
	for {
		m := isExtglobPattern.FindStringSubmatchIndex(s)
		if m == nil {
			return false
		}
		if m[2] >= 0 {
			return true
		}
		s = s[m[1]:]
	}
}

// isGlob ports is-glob 4.0.3 with its default (strict) check.
func isGlob(str string) bool {
	if str == "" {
		return false
	}
	if isExtglob(str) {
		return true
	}
	if str[0] == '!' {
		return true
	}
	at := func(i int) byte {
		if i < len(str) {
			return str[i]
		}
		return 0
	}
	indexOf := func(c byte, from int) int {
		if from >= len(str) {
			return -1
		}
		i := strings.IndexByte(str[from:], c)
		if i < 0 {
			return -1
		}
		return i + from
	}
	closers := map[byte]byte{'{': '}', '(': ')', '[': ']'}
	index := 0
	pipeIndex, closeSquareIndex, closeCurlyIndex, closeParenIndex, backSlashIndex := -2, -2, -2, -2, -2
	for index < len(str) {
		c := str[index]
		if c == '*' {
			return true
		}
		if at(index+1) == '?' && strings.IndexByte("].+)", c) >= 0 {
			return true
		}
		if closeSquareIndex != -1 && c == '[' && at(index+1) != ']' {
			if closeSquareIndex < index {
				closeSquareIndex = indexOf(']', index)
			}
			if closeSquareIndex > index {
				if backSlashIndex == -1 || backSlashIndex > closeSquareIndex {
					return true
				}
				backSlashIndex = indexOf('\\', index)
				if backSlashIndex == -1 || backSlashIndex > closeSquareIndex {
					return true
				}
			}
		}
		if closeCurlyIndex != -1 && c == '{' && at(index+1) != '}' {
			closeCurlyIndex = indexOf('}', index)
			if closeCurlyIndex > index {
				backSlashIndex = indexOf('\\', index)
				if backSlashIndex == -1 || backSlashIndex > closeCurlyIndex {
					return true
				}
			}
		}
		if closeParenIndex != -1 && c == '(' && at(index+1) == '?' && strings.IndexByte(":!=", at(index+2)) >= 0 && at(index+2) != 0 && at(index+3) != ')' {
			closeParenIndex = indexOf(')', index)
			if closeParenIndex > index {
				backSlashIndex = indexOf('\\', index)
				if backSlashIndex == -1 || backSlashIndex > closeParenIndex {
					return true
				}
			}
		}
		if pipeIndex != -1 && c == '(' && at(index+1) != '|' {
			if pipeIndex < index {
				pipeIndex = indexOf('|', index)
			}
			if pipeIndex != -1 && at(pipeIndex+1) != ')' {
				closeParenIndex = indexOf(')', pipeIndex)
				if closeParenIndex > pipeIndex {
					backSlashIndex = indexOf('\\', pipeIndex)
					if backSlashIndex == -1 || backSlashIndex > closeParenIndex {
						return true
					}
				}
			}
		}
		if c == '\\' {
			open := at(index + 1)
			index += 2
			if close, ok := closers[open]; ok {
				if n := indexOf(close, index); n != -1 {
					index = n + 1
				}
			}
			if at(index) == '!' {
				return true
			}
		} else {
			index++
		}
	}
	return false
}

// restrictedContainsPath ports containsPath: whether filepath is target
// or inside it.
func restrictedContainsPath(filePath, target string) bool {
	relative := relativePath(target, filePath)
	return relative == "" || !strings.HasPrefix(relative, "..")
}

type restrictedValidator struct {
	isPathRestricted       func(string) bool
	hasValidExceptions     bool
	isPathException        func(string) bool
	reportInvalidException func(ast.Node)
}

// importNoRestrictedPaths ports rules/no-restricted-paths.js.
func importNoRestrictedPaths(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	zones, _ := options["zones"].([]any)
	basePath, _ := options["basePath"].(string)
	if basePath == "" {
		basePath, _ = os.Getwd()
	}
	currentFilename := physicalFilename(ctx)
	toList := func(v any) []string {
		if list, ok := v.([]any); ok {
			return stringOptions(list)
		}
		return []string{jsString(v)}
	}
	isMatchingTargetPath := func(filename, targetPath string) bool {
		if isGlob(targetPath) {
			return importMinimatch(filename, targetPath, nil)
		}
		return restrictedContainsPath(filename, targetPath)
	}
	var matchingZones []map[string]any
	for _, z := range zones {
		zone, _ := z.(map[string]any)
		for _, target := range toList(zone["target"]) {
			if isMatchingTargetPath(currentFilename, jsResolve(basePath, target)) {
				matchingZones = append(matchingZones, zone)
				break
			}
		}
	}
	report := func(node ast.Node, message string) {
		ctx.Report(linter.ReportDescriptor{Node: node, Message: message})
	}
	makePathValidators := func(zoneFrom any, zoneExcept []string) []restrictedValidator {
		allZoneFrom := toList(zoneFrom)
		anyGlob, anyNotGlob := false, false
		for _, from := range allZoneFrom {
			if isGlob(from) {
				anyGlob = true
			} else {
				anyNotGlob = true
			}
		}
		if anyGlob && anyNotGlob {
			return []restrictedValidator{{
				isPathRestricted: func(string) bool { return true },
				reportInvalidException: func(n ast.Node) {
					report(n, "Restricted path `from` must contain either only glob patterns or none")
				},
			}}
		}
		var validators []restrictedValidator
		for _, singleFrom := range allZoneFrom {
			absoluteFrom := jsResolve(basePath, singleFrom)
			v := restrictedValidator{}
			if anyGlob {
				v.isPathRestricted = func(p string) bool { return importMinimatch(p, absoluteFrom, nil) }
				v.hasValidExceptions = true
				for _, except := range zoneExcept {
					if !isGlob(except) {
						v.hasValidExceptions = false
					}
				}
				if v.hasValidExceptions {
					v.isPathException = func(p string) bool {
						for _, except := range zoneExcept {
							if importMinimatch(p, except, nil) {
								return true
							}
						}
						return false
					}
				}
				v.reportInvalidException = func(n ast.Node) {
					report(n, "Restricted path exceptions must be glob patterns when `from` contains glob patterns")
				}
			} else {
				v.isPathRestricted = func(p string) bool { return restrictedContainsPath(p, absoluteFrom) }
				var exceptionPaths []string
				v.hasValidExceptions = true
				for _, except := range zoneExcept {
					exceptionPath := jsResolve(absoluteFrom, except)
					exceptionPaths = append(exceptionPaths, exceptionPath)
					if importType(relativePath(absoluteFrom, exceptionPath), ctx) == "parent" {
						v.hasValidExceptions = false
					}
				}
				if v.hasValidExceptions {
					v.isPathException = func(p string) bool {
						for _, exceptionPath := range exceptionPaths {
							if restrictedContainsPath(p, exceptionPath) {
								return true
							}
						}
						return false
					}
				}
				v.reportInvalidException = func(n ast.Node) {
					report(n, "Restricted path exceptions must be descendants of the configured `from` path for that zone.")
				}
			}
			validators = append(validators, v)
		}
		return validators
	}
	validators := make([][]restrictedValidator, len(matchingZones))
	return moduleVisitor(func(source ast.Node, importPath string, importer ast.Node) {
		absoluteImportPath := resolveValue(importPath, ctx)
		if absoluteImportPath.state != lookupFound {
			return
		}
		for i, zone := range matchingZones {
			if validators[i] == nil {
				validators[i] = makePathValidators(zone["from"], stringOptions(zone["except"]))
			}
			var applicable []restrictedValidator
			for _, v := range validators[i] {
				if v.isPathRestricted(absoluteImportPath.path) {
					applicable = append(applicable, v)
				}
			}
			for _, v := range applicable {
				if !v.hasValidExceptions {
					v.reportInvalidException(source)
				}
			}
			suffix := ""
			if message, ok := zone["message"].(string); ok && message != "" {
				suffix = " " + message
			}
			for _, v := range applicable {
				if v.hasValidExceptions && !v.isPathException(absoluteImportPath.path) {
					ctx.Report(linter.ReportDescriptor{
						Node:    source,
						Message: `Unexpected path "{{importPath}}" imported in restricted zone.` + suffix,
						Data:    map[string]any{"importPath": importPath},
					})
				}
			}
		}
	}, map[string]any{"commonjs": true})
}

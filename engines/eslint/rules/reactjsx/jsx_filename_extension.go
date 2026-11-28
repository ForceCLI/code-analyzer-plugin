package reactjsx

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-filename-extension"] = jsxFilenameExtension
}

// nodeExtname is Node.js's path.extname: the part of the last path
// segment from its last dot, or "" when the segment has no dot, starts
// with its last dot or is "..".
func nodeExtname(p string) string {
	base := p[strings.LastIndex(p, "/")+1:]
	dot := strings.LastIndex(base, ".")
	if dot <= 0 || base == ".." {
		return ""
	}
	return base[dot:]
}

// jsxFilenameExtension ports jsx-filename-extension: JSX in files whose
// extension is not one of the allowed ones, and with allow "as-needed"
// files with an allowed extension and no JSX.
func jsxFilenameExtension(ctx *linter.RuleContext) linter.Listeners {
	filename := ctx.Filename
	if filename == "<text>" {
		return linter.Listeners{}
	}
	options := ctx.ObjectOption(0)
	allow := "always"
	if s, ok := options["allow"].(string); ok && s != "" {
		allow = s
	}
	extensions := []string{".jsx"}
	if list, ok := options["extensions"].([]any); ok {
		extensions = nil
		for _, x := range list {
			extensions = append(extensions, jsvalue.ToString(x))
		}
	}
	ignoreFilesWithoutCode, _ := options["ignoreFilesWithoutCode"].(bool)
	isAllowedExtension := false
	for _, ext := range extensions {
		if (ext == "" && filename == "") || (ext != "" && strings.HasSuffix(filename, ext)) {
			isAllowedExtension = true
			break
		}
	}
	var jsxNode ast.Node
	handleJSX := func(node ast.Node) {
		if jsxNode == nil {
			jsxNode = node
		}
	}
	return linter.Listeners{
		"JSXElement":  handleJSX,
		"JSXFragment": handleJSX,
		"Program:exit": func(node ast.Node) {
			data := map[string]any{"ext": nodeExtname(filename)}
			if jsxNode != nil {
				if !isAllowedExtension {
					ctx.Report(linter.ReportDescriptor{Node: jsxNode, MessageID: "noJSXWithExtension", Data: data})
				}
				return
			}
			if isAllowedExtension && allow == "as-needed" {
				if ignoreFilesWithoutCode && len(node.(*ast.Program).Body) == 0 {
					return
				}
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "extensionOnlyForJSX", Data: data})
			}
		},
	}
}

package css

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/dlclark/regexp2"
	"github.com/octoberswimmer/skyfire/csstree"
)

func useLayers(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allowUnnamedLayers := options["allowUnnamedLayers"] == true
	requireImportLayers := options["requireImportLayers"] == true
	pattern := jsvalue.ToString(options["layerNamePattern"])
	if options["layerNamePattern"] == nil {
		pattern = ""
	}
	var layerNameRegex *regexp2.Regexp
	if pattern != "" {
		re, err := regexp2.Compile(pattern, regexp2.ECMAScript|regexp2.Unicode)
		if err != nil {
			panic(linter.SyntaxError("Invalid regular expression: /" + pattern + "/u"))
		}
		layerNameRegex = re
	}
	layerDepth := 0
	return linter.Listeners{
		"Atrule[name=import]": func(n csstree.Node) {
			atrule := n.(*csstree.Atrule)
			var layerNode csstree.Node
			if second := importPreludeChild(atrule, 1); second != nil {
				switch second := second.(type) {
				case *csstree.Identifier:
					if second.Name == "layer" {
						layerNode = second
					}
				case *csstree.Function:
					if second.Name == "layer" {
						layerNode = second
					}
				}
			}
			if requireImportLayers && layerNode == nil {
				if loc, ok := nodeLoc(atrule); ok {
					report(ctx, loc, "missingImportLayer", nil)
				}
			}
			if layerNode != nil {
				if _, isFunction := layerNode.(*csstree.Function); !isFunction && !allowUnnamedLayers {
					if loc, ok := nodeLoc(layerNode); ok {
						report(ctx, loc, "missingLayerName", nil)
					}
				}
			}
		},
		"Layer": func(n csstree.Node) {
			layer := n.(*csstree.Layer)
			loc, ok := nodeLoc(layer)
			if layerNameRegex == nil || !ok {
				return
			}
			currentPos := 0
			parts := strings.Split(layer.Name, ".")
			for index, part := range parts {
				if ok, _ := layerNameRegex.MatchString(part); !ok {
					start := csstree.Position{Line: loc.Start.Line, Column: loc.Start.Column + currentPos}
					end := csstree.Position{Line: loc.Start.Line, Column: start.Column + u16len(part)}
					report(ctx, csstree.Loc{Start: start, End: end}, "layerNameMismatch", map[string]any{"name": part, "pattern": pattern})
				}
				currentPos += u16len(part)
				if index < len(parts)-1 {
					currentPos++
				}
			}
		},
		"Atrule[name=layer]": func(n csstree.Node) {
			atrule := n.(*csstree.Atrule)
			layerDepth++
			if !allowUnnamedLayers && atrule.Prelude == nil {
				if loc, ok := nodeLoc(atrule); ok {
					report(ctx, loc, "missingLayerName", nil)
				}
			}
		},
		"Atrule[name=layer]:exit": func(csstree.Node) {
			layerDepth--
		},
		"Rule": func(n csstree.Node) {
			if layerDepth > 0 {
				return
			}
			if loc, ok := nodeLoc(n); ok {
				report(ctx, loc, "missingLayer", nil)
			}
		},
	}
}

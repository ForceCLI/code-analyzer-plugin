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
	checkLayer := func(name string, loc csstree.Loc) {
		if layerNameRegex == nil {
			return
		}
		currentPos := 0
		parts := strings.Split(name, ".")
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
	}
	return linter.Listeners{
		"Atrule[name=import]": func(n csstree.Node) {
			atrule := n.(*csstree.Atrule)
			prelude := importPreludeOf(atrule.Prelude)
			var layerNode csstree.Node
			if prelude.second != nil {
				switch second := prelude.second.(type) {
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
			if prelude.layer != nil {
				checkLayer(prelude.layer.name, prelude.layer.loc)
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
			if loc, ok := nodeLoc(layer); ok {
				checkLayer(layer.Name, loc)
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
			// skyfire leaves the prelude of @layer Raw; its Layer nodes are
			// found in the Raw text.
			if raw, ok := atrule.Prelude.(*csstree.Raw); ok {
				for _, layer := range rawLayerList(raw) {
					checkLayer(layer.name, layer.loc)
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

package css

import (
	_ "embed"
	"encoding/json"
	"math"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/csstree"
)

//go:embed baseline_data.json
var baselineDataJSON []byte

// baselineData is the Baseline status of the features use-baseline
// checks, from the plugin's generated data (generate/extract-css-data.js):
// "<status>:<year>", with status 10 for widely available, 5 for newly
// available and 0 otherwise.
type baselineData struct {
	Properties      map[string]string            `json:"properties"`
	AtRules         map[string]string            `json:"atRules"`
	MediaConditions map[string]string            `json:"mediaConditions"`
	Types           map[string]string            `json:"types"`
	Selectors       map[string]string            `json:"selectors"`
	PropertyValues  map[string]map[string]string `json:"propertyValues"`
	NamedColors     []string                     `json:"namedColors"`
	namedColors     map[string]bool
}

var loadBaselineData = sync.OnceValue(func() *baselineData {
	var d baselineData
	if err := json.Unmarshal(baselineDataJSON, &d); err != nil {
		panic(err)
	}
	d.namedColors = map[string]bool{}
	for _, c := range d.NamedColors {
		d.namedColors[c] = true
	}
	return &d
})

const (
	baselineHigh = 10
	baselineLow  = 5
)

type baselineAvailability struct {
	availability any
	year         float64
	status       float64
}

func newBaselineAvailability(availability any) baselineAvailability {
	b := baselineAvailability{availability: availability}
	if year, ok := availability.(float64); ok {
		b.year = year
	} else if availability == "widely" {
		b.status = baselineHigh
	} else {
		b.status = baselineLow
	}
	return b
}

func (b baselineAvailability) isSupported(encoded string, known bool) bool {
	if !known || encoded == "" {
		return true
	}
	parts := strings.Split(encoded, ":")
	status := jsvalue.StringToNumber(parts[0])
	year := math.NaN()
	if len(parts) > 1 && parts[1] != "" {
		year = jsvalue.StringToNumber(parts[1])
	}
	if b.year != 0 {
		return year <= b.year
	}
	return status >= b.status
}

func (b baselineAvailability) String() string { return jsvalue.ToString(b.availability) }

// supportsRule is what an @supports rule tests: properties with the
// identifiers and functions of their values.
type supportsRule struct {
	properties map[string]*supportedProperty
	selectors  map[string]bool
}

type supportedProperty struct {
	identifiers map[string]bool
	functions   map[string]bool
}

func (r *supportsRule) addProperty(name string) *supportedProperty {
	if p, ok := r.properties[name]; ok {
		return p
	}
	p := &supportedProperty{identifiers: map[string]bool{}, functions: map[string]bool{}}
	r.properties[name] = p
	return p
}

type supportsRules []*supportsRule

func (rs supportsRules) hasProperty(name string) bool {
	for _, r := range rs {
		if _, ok := r.properties[name]; ok {
			return true
		}
	}
	return false
}

func (rs supportsRules) hasSelector(name string) bool {
	for _, r := range rs {
		if r.selectors[name] {
			return true
		}
	}
	return false
}

func (rs supportsRules) hasPropertyIdentifier(name, identifier string) bool {
	for _, r := range rs {
		if p, ok := r.properties[name]; ok && p.identifiers[identifier] {
			return true
		}
	}
	return false
}

func (rs supportsRules) hasPropertyFunction(name, fn string) bool {
	for _, r := range rs {
		if p, ok := r.properties[name]; ok && p.functions[fn] {
			return true
		}
	}
	return false
}

func useBaseline(ctx *linter.RuleContext) linter.Listeners {
	data := loadBaselineData()
	availability := newBaselineAvailability(ctx.ObjectOption(0)["available"])
	var supports supportsRules

	checkPropertyValueIdentifier := func(property string, child *csstree.Identifier) {
		if data.namedColors[child.Name] {
			return
		}
		values, ok := data.PropertyValues[property]
		if !ok {
			return
		}
		status, ok := values[child.Name]
		if !ok {
			return
		}
		if !availability.isSupported(status, true) {
			if loc, ok := nodeLoc(child); ok {
				report(ctx, loc, "notBaselinePropertyValue", map[string]any{"property": property, "value": child.Name, "availability": availability.String()})
			}
		}
	}
	checkPropertyValueFunction := func(child *csstree.Function) {
		status, ok := data.Types[child.Name]
		if !ok {
			return
		}
		if !availability.isSupported(status, true) {
			if loc, ok := nodeLoc(child); ok {
				report(ctx, loc, "notBaselineType", map[string]any{"type": child.Name, "availability": availability.String()})
			}
		}
	}

	return linter.Listeners{
		"Atrule[name=supports]": func(csstree.Node) {
			supports = append(supports, &supportsRule{properties: map[string]*supportedProperty{}, selectors: map[string]bool{}})
		},
		"Atrule[name=supports] > AtrulePrelude > Condition": func(n csstree.Node) {
			condition := n.(*csstree.Condition)
			rule := supports[len(supports)-1]
			for i := 0; i < len(condition.Children); i++ {
				child := condition.Children[i]
				if ident, ok := child.(*csstree.Identifier); ok && ident.Name == "not" {
					i++
					continue
				}
				if sd, ok := child.(*csstree.SupportsDeclaration); ok {
					decl, ok := sd.Declaration.(*csstree.Declaration)
					if !ok {
						continue
					}
					property := rule.addProperty(decl.Property)
					// Upstream throws for a declaration whose value is Raw.
					value, ok := decl.Value.(*csstree.Value)
					if !ok {
						continue
					}
					for _, c := range value.Children {
						switch c := c.(type) {
						case *csstree.Identifier:
							property.identifiers[c.Name] = true
						case *csstree.Function:
							property.functions[c.Name] = true
						}
					}
				}
				if ff, ok := child.(*csstree.FeatureFunction); ok && ff.Feature == "selector" && ff.Value != nil {
					ff.Value.EachChild(func(c csstree.Node) {
						if name, ok := c.Prop("name"); ok {
							if name, ok := name.(string); ok {
								rule.selectors[name] = true
							}
						}
					})
				}
			}
		},
		"Rule > Block > Declaration": func(n csstree.Node) {
			decl := n.(*csstree.Declaration)
			property := decl.Property
			status, known := data.Properties[property]
			if !known {
				return
			}
			if !supports.hasProperty(property) && !availability.isSupported(status, true) {
				report(ctx, nameLoc(decl, u16len(property)), "notBaselineProperty", map[string]any{"property": property, "availability": availability.String()})
				return
			}
			value, ok := decl.Value.(*csstree.Value)
			if !ok {
				return
			}
			for _, child := range value.Children {
				switch child := child.(type) {
				case *csstree.Identifier:
					if !supports.hasPropertyIdentifier(property, child.Name) {
						checkPropertyValueIdentifier(property, child)
					}
				case *csstree.Function:
					if !supports.hasPropertyFunction(property, child.Name) {
						checkPropertyValueFunction(child)
					}
				}
			}
		},
		"Atrule[name=supports]:exit": func(csstree.Node) {
			supports = supports[:len(supports)-1]
		},
		"Atrule[name=media] > AtrulePrelude > MediaQueryList > MediaQuery > Condition": func(n csstree.Node) {
			condition := n.(*csstree.Condition)
			for _, child := range condition.Children {
				feature, ok := child.(*csstree.Feature)
				if !ok {
					continue
				}
				status, known := data.MediaConditions[feature.Name]
				if !known || availability.isSupported(status, true) {
					continue
				}
				loc, ok := nodeLoc(feature)
				if !ok {
					continue
				}
				start := csstree.Position{Line: loc.Start.Line, Column: loc.Start.Column + 1}
				end := csstree.Position{Line: loc.Start.Line, Column: loc.Start.Column + u16len(feature.Name) + 1}
				report(ctx, csstree.Loc{Start: start, End: end}, "notBaselineMediaCondition", map[string]any{"condition": feature.Name, "availability": availability.String()})
			}
		},
		"Atrule": func(n csstree.Node) {
			atrule := n.(*csstree.Atrule)
			status, known := data.AtRules[atrule.Name]
			if !known || availability.isSupported(status, true) {
				return
			}
			report(ctx, nameLoc(atrule, u16len(atrule.Name)+1), "notBaselineAtRule", map[string]any{"atRule": atrule.Name, "availability": availability.String()})
		},
		"PseudoClassSelector,PseudoElementSelector": func(n csstree.Node) {
			var name string
			prefix := 0
			switch s := n.(type) {
			case *csstree.PseudoClassSelector:
				name, prefix = s.Name, 1
			case *csstree.PseudoElementSelector:
				name, prefix = s.Name, 2
			}
			status, known := data.Selectors[name]
			if !known || supports.hasSelector(name) {
				return
			}
			if availability.isSupported(status, true) {
				return
			}
			report(ctx, nameLoc(n, u16len(name)+prefix), "notBaselineSelector", map[string]any{"selector": name, "availability": availability.String()})
		},
		"NestingSelector": func(n csstree.Node) {
			status, known := data.Selectors["nesting"]
			if availability.isSupported(status, known) {
				return
			}
			if loc, ok := nodeLoc(n); ok {
				report(ctx, loc, "notBaselineSelector", map[string]any{"selector": "nesting", "availability": availability.String()})
			}
		},
	}
}

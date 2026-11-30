package tseslint

import (
	"math/big"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-redundant-type-constituents", noRedundantTypeConstituents) }

var literalToPrimitiveTypeFlags = map[tsapi.TypeFlags]tsapi.TypeFlags{
	tsapi.TypeFlagsBigIntLiteral:   tsapi.TypeFlagsBigInt,
	tsapi.TypeFlagsBooleanLiteral:  tsapi.TypeFlagsBoolean,
	tsapi.TypeFlagsNumberLiteral:   tsapi.TypeFlagsNumber,
	tsapi.TypeFlagsStringLiteral:   tsapi.TypeFlagsString,
	tsapi.TypeFlagsTemplateLiteral: tsapi.TypeFlagsString,
}

var redundantLiteralTypeFlags = []tsapi.TypeFlags{
	tsapi.TypeFlagsBigIntLiteral,
	tsapi.TypeFlagsBooleanLiteral,
	tsapi.TypeFlagsNumberLiteral,
	tsapi.TypeFlagsStringLiteral,
	tsapi.TypeFlagsTemplateLiteral,
}

var redundantPrimitiveTypeFlags = []tsapi.TypeFlags{
	tsapi.TypeFlagsBigInt,
	tsapi.TypeFlagsBoolean,
	tsapi.TypeFlagsNumber,
	tsapi.TypeFlagsString,
}

var primitiveTypeFlagNames = map[tsapi.TypeFlags]string{
	tsapi.TypeFlagsBigInt:  "bigint",
	tsapi.TypeFlagsBoolean: "boolean",
	tsapi.TypeFlagsNumber:  "number",
	tsapi.TypeFlagsString:  "string",
}

var keywordNodeTypesToTSTypes = map[string]tsapi.TypeFlags{
	"TSAnyKeyword":     tsapi.TypeFlagsAny,
	"TSBigIntKeyword":  tsapi.TypeFlagsBigInt,
	"TSBooleanKeyword": tsapi.TypeFlagsBoolean,
	"TSNeverKeyword":   tsapi.TypeFlagsNever,
	"TSNumberKeyword":  tsapi.TypeFlagsNumber,
	"TSStringKeyword":  tsapi.TypeFlagsString,
	"TSUnknownKeyword": tsapi.TypeFlagsUnknown,
}

// typePartFlags is a type of a constituent: its type flags (0 where
// upstream's are undefined) and the name the messages give it.
type typePartFlags struct {
	typeFlags tsapi.TypeFlags
	typeName  string
}

// bigIntLiteralText is `${negative ? '-' : ”}${base10Value}n` of a
// bigint literal type. TypeScript 7 gives zero an empty Base10Value.
func bigIntLiteralText(t *tsapi.Type) string {
	n, _ := tu.LiteralValue(t).(*big.Int)
	if n == nil {
		return "0n"
	}
	return n.String() + "n"
}

func describeLiteralType(t *tsapi.Type) string {
	switch {
	case t.Flags()&tsapi.TypeFlagsStringLiteral != 0:
		s, _ := tu.LiteralValue(t).(string)
		return tsutil.JSONStringify(s)
	case t.Flags()&tsapi.TypeFlagsBigIntLiteral != 0:
		return bigIntLiteralText(t)
	case tu.IsLiteral(t):
		if f, ok := tu.LiteralValue(t).(float64); ok {
			return jsvalue.NumberToString(f)
		}
		return jsvalue.ToString(tu.LiteralValue(t))
	case tu.IsIntrinsicErrorType(t) && tu.AliasSymbol(t) != nil:
		return tu.AliasSymbol(t).Name
	case tu.IsTypeAnyType(t):
		return "any"
	case tu.IsTypeNeverType(t):
		return "never"
	case tu.IsTypeUnknownType(t):
		return "unknown"
	case t.Flags()&tsapi.TypeFlagsTemplateLiteral != 0:
		return "template literal type"
	case tu.IsTrueLiteralType(t):
		return "true"
	case tu.IsFalseLiteralType(t):
		return "false"
	}
	return "literal type"
}

func describeLiteralTypeNode(typeNode ast.Node) string {
	switch n := typeNode.(type) {
	case *ast.TSAnyKeyword:
		return "any"
	case *ast.TSBooleanKeyword:
		return "boolean"
	case *ast.TSNeverKeyword:
		return "never"
	case *ast.TSNumberKeyword:
		return "number"
	case *ast.TSStringKeyword:
		return "string"
	case *ast.TSUnknownKeyword:
		return "unknown"
	case *ast.TSLiteralType:
		switch lit := n.Literal.(type) {
		case *ast.Literal:
			if lit.Bigint != "" {
				return bigIntLiteralNodeText(lit) + "n"
			}
			if s, ok := lit.Value.(string); ok {
				return tsutil.JSONStringify(s)
			}
			return jsvalue.ToString(lit.Value)
		case *ast.TemplateLiteral:
			return "template literal type"
		}
	}
	return "literal type"
}

// bigIntLiteralNodeText is the decimal text of a bigint Literal's value.
func bigIntLiteralNodeText(lit *ast.Literal) string {
	n, ok := new(big.Int).SetString(strings.ReplaceAll(lit.Bigint, "_", ""), 0)
	if !ok {
		return lit.Bigint
	}
	return n.String()
}

// literalNodeTypeFlags is primitiveTypeFlagTypes[typeof value] of a
// Literal of a literal type node.
func literalNodeTypeFlags(lit *ast.Literal) tsapi.TypeFlags {
	if lit.Bigint != "" {
		return tsapi.TypeFlagsBigIntLiteral
	}
	switch lit.Value.(type) {
	case bool:
		return tsapi.TypeFlagsBooleanLiteral
	case float64:
		return tsapi.TypeFlagsNumberLiteral
	case string:
		return tsapi.TypeFlagsStringLiteral
	}
	return 0
}

func isNodeInsideReturnType(node ast.Node) bool {
	parent := node.GetParent()
	return parent.Type() == "TSTypeAnnotation" && tsutil.IsFunctionOrFunctionType(parent.GetParent())
}

// unionTypePartsUnlessBoolean gives the constituents of a union, except
// for boolean, which TypeScript stores as the union false | true.
func unionTypePartsUnlessBoolean(t *tsapi.Type) []*tsapi.Type {
	if t.Flags()&tsapi.TypeFlagsUnion != 0 {
		types := t.Types()
		if len(types) == 2 && tu.IsFalseLiteralType(types[0]) && tu.IsTrueLiteralType(types[1]) {
			return []*tsapi.Type{t}
		}
	}
	return tu.UnionConstituents(t)
}

// orderedGroups is a JavaScript Map from keys to arrays, which keeps the
// order in which keys are first added.
type orderedGroups[K comparable, V any] struct {
	keys   []K
	groups map[K][]V
}

func (m *orderedGroups[K, V]) add(key K, value V) {
	if m.groups == nil {
		m.groups = map[K][]V{}
	}
	if _, ok := m.groups[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.groups[key] = append(m.groups[key], value)
}

func (m *orderedGroups[K, V]) has(key K) bool {
	_, ok := m.groups[key]
	return ok
}

// noRedundantTypeConstituents ports no-redundant-type-constituents.
func noRedundantTypeConstituents(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	typesCache := map[ast.Node][]typePartFlags{}

	var getTypeNodeTypePartFlags func(typeNode ast.Node) []typePartFlags
	getTypeNodeTypePartFlags = func(typeNode ast.Node) []typePartFlags {
		if flags, ok := keywordNodeTypesToTSTypes[typeNode.Type()]; ok {
			return []typePartFlags{{flags, describeLiteralTypeNode(typeNode)}}
		}
		if n, ok := typeNode.(*ast.TSLiteralType); ok {
			if lit, ok := n.Literal.(*ast.Literal); ok {
				return []typePartFlags{{literalNodeTypeFlags(lit), describeLiteralTypeNode(typeNode)}}
			}
		}
		if n, ok := typeNode.(*ast.TSUnionType); ok {
			var parts []typePartFlags
			for _, t := range n.Types {
				parts = append(parts, getTypeNodeTypePartFlags(t)...)
			}
			return parts
		}
		nodeType := services.GetTypeAtLocation(typeNode)
		var parts []typePartFlags
		for _, part := range unionTypePartsUnlessBoolean(nodeType) {
			parts = append(parts, typePartFlags{part.Flags(), describeLiteralType(part)})
		}
		return parts
	}
	getCached := func(typeNode ast.Node) []typePartFlags {
		if existing, ok := typesCache[typeNode]; ok {
			return existing
		}
		created := getTypeNodeTypePartFlags(typeNode)
		typesCache[typeNode] = created
		return created
	}

	report := func(node ast.Node, messageID string, data map[string]any) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: data})
	}

	return linter.Listeners{
		"TSIntersectionType:exit": func(n ast.Node) {
			node := n.(*ast.TSIntersectionType)
			var seenLiteralTypes orderedGroups[tsapi.TypeFlags, string]
			var seenPrimitiveTypes orderedGroups[tsapi.TypeFlags, ast.Node]
			var seenUnionTypes orderedGroups[ast.Node, typePartFlags]

			checkBottomAndTop := func(part typePartFlags, typeNode ast.Node) bool {
				for _, check := range []struct {
					messageID string
					flag      tsapi.TypeFlags
				}{{"overrides", tsapi.TypeFlagsAny}, {"overrides", tsapi.TypeFlagsNever}, {"overridden", tsapi.TypeFlagsUnknown}} {
					if part.typeFlags == check.flag {
						messageID := check.messageID
						if part.typeFlags == tsapi.TypeFlagsAny && part.typeName != "any" {
							messageID = "errorTypeOverrides"
						}
						report(typeNode, messageID, map[string]any{"container": "intersection", "typeName": part.typeName})
						return true
					}
				}
				return false
			}
			for _, typeNode := range node.Types {
				parts := getCached(typeNode)
				for _, part := range parts {
					if checkBottomAndTop(part, typeNode) {
						continue
					}
					for _, literalTypeFlag := range redundantLiteralTypeFlags {
						if part.typeFlags == literalTypeFlag {
							seenLiteralTypes.add(literalToPrimitiveTypeFlags[literalTypeFlag], part.typeName)
							break
						}
					}
					for _, primitiveTypeFlag := range redundantPrimitiveTypeFlags {
						if part.typeFlags == primitiveTypeFlag {
							seenPrimitiveTypes.add(primitiveTypeFlag, typeNode)
						}
					}
				}
				if len(parts) >= 2 {
					// Map.set keeps the position of an existing key.
					if !seenUnionTypes.has(typeNode) {
						seenUnionTypes.keys = append(seenUnionTypes.keys, typeNode)
					}
					if seenUnionTypes.groups == nil {
						seenUnionTypes.groups = map[ast.Node][]typePartFlags{}
					}
					seenUnionTypes.groups[typeNode] = parts
				}
			}
			if len(seenUnionTypes.keys) > 0 {
				for _, typeRef := range seenUnionTypes.keys {
					typeValues := seenUnionTypes.groups[typeRef]
					var primitive tsapi.TypeFlags
					for _, v := range typeValues {
						p, ok := literalToPrimitiveTypeFlags[v.typeFlags]
						if ok && seenPrimitiveTypes.has(p) {
							primitive = p
						} else {
							primitive = 0
							break
						}
					}
					if primitive != 0 {
						names := make([]string, len(typeValues))
						for i, v := range typeValues {
							names[i] = v.typeName
						}
						report(typeRef, "primitiveOverridden", map[string]any{"literal": strings.Join(names, " | "), "primitive": primitiveTypeFlagNames[primitive]})
					}
				}
				return
			}
			for _, primitiveTypeFlag := range seenPrimitiveTypes.keys {
				matched, ok := seenLiteralTypes.groups[primitiveTypeFlag]
				if !ok {
					continue
				}
				for _, typeNode := range seenPrimitiveTypes.groups[primitiveTypeFlag] {
					report(typeNode, "primitiveOverridden", map[string]any{"literal": strings.Join(matched, " | "), "primitive": primitiveTypeFlagNames[primitiveTypeFlag]})
				}
			}
		},
		"TSUnionType:exit": func(n ast.Node) {
			node := n.(*ast.TSUnionType)
			type literalWithNode struct {
				literalValue string
				typeNode     ast.Node
			}
			var seenLiteralTypes orderedGroups[tsapi.TypeFlags, literalWithNode]
			seenPrimitiveTypes := map[tsapi.TypeFlags]bool{}

			checkBottomAndTop := func(part typePartFlags, typeNode ast.Node) bool {
				for _, checkFlag := range []tsapi.TypeFlags{tsapi.TypeFlagsAny, tsapi.TypeFlagsUnknown} {
					if part.typeFlags == checkFlag {
						messageID := "overrides"
						if part.typeFlags == tsapi.TypeFlagsAny && part.typeName != "any" {
							messageID = "errorTypeOverrides"
						}
						report(typeNode, messageID, map[string]any{"container": "union", "typeName": part.typeName})
						return true
					}
				}
				if part.typeFlags == tsapi.TypeFlagsNever && !isNodeInsideReturnType(node) {
					report(typeNode, "overridden", map[string]any{"container": "union", "typeName": "never"})
					return true
				}
				return false
			}
			for _, typeNode := range node.Types {
				for _, part := range getCached(typeNode) {
					if checkBottomAndTop(part, typeNode) {
						continue
					}
					for _, literalTypeFlag := range redundantLiteralTypeFlags {
						if part.typeFlags == literalTypeFlag {
							seenLiteralTypes.add(literalToPrimitiveTypeFlags[literalTypeFlag], literalWithNode{part.typeName, typeNode})
							break
						}
					}
					for _, primitiveTypeFlag := range redundantPrimitiveTypeFlags {
						if part.typeFlags&primitiveTypeFlag != 0 {
							seenPrimitiveTypes[primitiveTypeFlag] = true
						}
					}
				}
			}
			type literalWithFlag struct {
				literalValue      string
				primitiveTypeFlag tsapi.TypeFlags
			}
			var overriddenTypeNodes orderedGroups[ast.Node, literalWithFlag]
			for _, primitiveTypeFlag := range seenLiteralTypes.keys {
				if !seenPrimitiveTypes[primitiveTypeFlag] {
					continue
				}
				for _, l := range seenLiteralTypes.groups[primitiveTypeFlag] {
					overriddenTypeNodes.add(l.typeNode, literalWithFlag{l.literalValue, primitiveTypeFlag})
				}
			}
			for _, typeNode := range overriddenTypeNodes.keys {
				var grouped orderedGroups[tsapi.TypeFlags, string]
				for _, pair := range overriddenTypeNodes.groups[typeNode] {
					grouped.add(pair.primitiveTypeFlag, pair.literalValue)
				}
				for _, primitiveTypeFlag := range grouped.keys {
					report(typeNode, "literalOverridden", map[string]any{"literal": strings.Join(grouped.groups[primitiveTypeFlag], " | "), "primitive": primitiveTypeFlagNames[primitiveTypeFlag]})
				}
			}
		},
	}
}

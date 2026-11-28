package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/dlclark/regexp2"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/boolean-prop-naming"] = detect(booleanPropNaming)
}

// booleanPropNaming ports boolean-prop-naming. The rule's Flow checks
// are left out: no parser of code analyzer produces Flow types.
func booleanPropNaming(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	config := ctx.ObjectOption(0)
	var rule *regexp2.Regexp
	pattern := config["rule"]
	if truthy(pattern) {
		source := jsvalue.ToString(pattern)
		re, err := regexp2.Compile(source, regexp2.ECMAScript)
		if err != nil {
			// An invalid pattern in the rule option is an invalid
			// configuration, for which upstream throws too.
			panic(linter.SyntaxError("Invalid regular expression: /" + source + "/"))
		}
		rule = re
	}
	propTypeNames := []string{"bool"}
	if list, ok := config["propTypeNames"].([]any); ok {
		propTypeNames = nil
		for _, v := range list {
			propTypeNames = append(propTypeNames, jsvalue.ToString(v))
		}
	}
	validateNested := truthy(config["validateNested"])
	objectTypeAnnotations := map[string][]ast.Node{}

	test := func(s string) bool {
		ok, err := rule.MatchString(s)
		return err == nil && ok
	}
	getPropName := func(node ast.Node) string {
		if name, ok := reactutil.Name(reactutil.Child(node, "key")); ok {
			return name
		}
		return "undefined"
	}
	getPropKey := func(node ast.Node) (string, bool) {
		if node.Type() == "ExperimentalSpreadProperty" || node.Type() == "SpreadElement" {
			return "", false
		}
		value := reactutil.Child(node, "value")
		if property := reactutil.Child(value, "property"); property != nil {
			name, ok := reactutil.Name(property)
			if ok && name == "isRequired" {
				if inner := reactutil.Child(reactutil.Child(value, "object"), "property"); inner != nil {
					return reactutil.Name(inner)
				}
				return "", false
			}
			return name, ok
		}
		if id, ok := value.(*ast.Identifier); ok {
			return id.Name, true
		}
		return "", false
	}
	regularCheck := func(prop ast.Node) bool {
		key, ok := getPropKey(prop)
		return ok && key != "" && contains(propTypeNames, key) && !test(getPropName(prop))
	}
	tsCheck := func(prop ast.Node) bool {
		sig, ok := prop.(*ast.TSPropertySignature)
		if !ok {
			return false
		}
		typeAnnotation := reactutil.Child(sig.TypeAnnotation, "typeAnnotation")
		return typeAnnotation != nil && typeAnnotation.Type() == "TSBooleanKeyword" && !test(getPropName(prop))
	}
	var runCheck func(proptypes []ast.Node, add func(ast.Node))
	runCheck = func(proptypes []ast.Node, add func(ast.Node)) {
		for _, prop := range proptypes {
			if validateNested && prop.Type() == "Property" && reactutil.IsCallExpression(reactutil.Child(prop, "value")) {
				args := reactutil.Children(reactutil.Child(prop, "value"), "arguments")
				if len(args) > 0 {
					runCheck(reactutil.Children(args[0], "properties"), add)
				}
				continue
			}
			if regularCheck(prop) || tsCheck(prop) {
				add(prop)
			}
		}
	}
	// validatePropNaming adds the invalid props of proptypes to the
	// component of node. A node that is not a component starts an empty
	// list, which replaces the list of the component that encloses it,
	// as upstream reads invalidProps of the node itself.
	validatePropNaming := func(node ast.Node, proptypes []ast.Node) {
		list := &nodeList{}
		if c := comps.get(node); c != nil {
			if existing, ok := c.extra["invalidProps"].(*nodeList); ok {
				list = existing
			}
		}
		runCheck(proptypes, func(prop ast.Node) { list.nodes = append(list.nodes, prop) })
		comps.set(node, nil, func(c *component) { c.setExtra("invalidProps", list) })
	}
	checkPropWrapperArguments := func(node ast.Node, args []ast.Node) {
		if node == nil {
			return
		}
		for _, arg := range args {
			if obj, ok := arg.(*ast.ObjectExpression); ok {
				validatePropNaming(node, obj.Properties)
			}
		}
	}
	getComponentTypeAnnotation := func(c *component) ast.Node {
		if c.node.Type() == "FunctionDeclaration" || c.node.Type() == "ArrowFunctionExpression" {
			if params := reactutil.Children(c.node, "params"); len(params) > 0 {
				if ta := reactutil.Child(params[0], "typeAnnotation"); ta != nil {
					return reactutil.Child(ta, "typeAnnotation")
				}
			}
		}
		decl, ok := c.node.GetParent().(*ast.VariableDeclarator)
		if !ok {
			return nil
		}
		id, ok := decl.ID.(*ast.Identifier)
		if !ok || id.TypeAnnotation == nil {
			return nil
		}
		annotation := reactutil.Child(id.TypeAnnotation, "typeAnnotation")
		if annotation == nil {
			return nil
		}
		args := reactutil.GetTypeArguments(annotation)
		if args == nil || (args.Type() != "TSTypeParameterInstantiation" && args.Type() != "TypeParameterInstantiation") {
			return nil
		}
		for _, p := range reactutil.Children(args, "params") {
			if p.Type() == "TSTypeReference" || p.Type() == "GenericTypeAnnotation" {
				return p
			}
		}
		return nil
	}
	var findAllTypeAnnotations func(identifier, node ast.Node)
	findAllTypeAnnotations = func(identifier, node ast.Node) {
		if node == nil {
			return
		}
		switch node.Type() {
		case "TSTypeLiteral", "ObjectTypeAnnotation", "TSInterfaceBody":
			name := nameOf(identifier)
			objectTypeAnnotations[name] = append(objectTypeAnnotations[name], node)
		case "TSParenthesizedType":
			inner := reactutil.Child(node, "typeAnnotation")
			if inner != nil && (inner.Type() == "TSIntersectionType" || inner.Type() == "TSUnionType") {
				for _, t := range reactutil.Children(inner, "types") {
					findAllTypeAnnotations(identifier, t)
				}
			}
		case "TSIntersectionType", "TSUnionType", "IntersectionTypeAnnotation", "UnionTypeAnnotation":
			for _, t := range reactutil.Children(node, "types") {
				findAllTypeAnnotations(identifier, t)
			}
		}
	}
	isPropWrapperCall := func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpression)
		return ok && reactutil.IsPropWrapperFunction(ctx, ctx.SourceCode.GetText(call.Callee))
	}
	message, hasMessage := config["message"]
	hasMessage = hasMessage && truthy(message)
	return linter.Listeners{
		"ClassProperty, PropertyDefinition": func(n ast.Node) {
			if rule == nil || !reactutil.IsPropTypesDeclaration(n) {
				return
			}
			value := reactutil.Child(n, "value")
			if isPropWrapperCall(value) {
				checkPropWrapperArguments(n, reactutil.Children(value, "arguments"))
			}
			if props, ok := propertiesOf(value); ok {
				validatePropNaming(n, props)
			}
			if ta := reactutil.Child(reactutil.Child(n, "typeAnnotation"), "typeAnnotation"); ta != nil {
				props, _ := propertiesOf(ta)
				validatePropNaming(n, props)
			}
		},
		"MemberExpression": func(n ast.Node) {
			if rule == nil || !reactutil.IsPropTypesDeclaration(n) {
				return
			}
			c := d.getRelatedComponent(n)
			right := reactutil.Child(n.GetParent(), "right")
			if c == nil || right == nil {
				return
			}
			if isPropWrapperCall(right) {
				checkPropWrapperArguments(c.node, reactutil.Children(right, "arguments"))
				return
			}
			validatePropNaming(c.node, reactutil.Children(right, "properties"))
		},
		"ObjectExpression": func(n ast.Node) {
			if rule == nil {
				return
			}
			for _, property := range n.(*ast.ObjectExpression).Properties {
				if reactutil.IsPropTypesDeclaration(property) {
					validatePropNaming(n, reactutil.Children(reactutil.Child(property, "value"), "properties"))
				}
			}
		},
		"TSTypeAliasDeclaration": func(n ast.Node) {
			a := n.(*ast.TSTypeAliasDeclaration)
			findAllTypeAnnotations(a.ID, a.TypeAnnotation)
		},
		"TSInterfaceDeclaration": func(n ast.Node) {
			i := n.(*ast.TSInterfaceDeclaration)
			findAllTypeAnnotations(i.ID, i.Body)
		},
		"Program:exit": func(ast.Node) {
			if rule == nil {
				return
			}
			for _, c := range comps.list() {
				if annotation := getComponentTypeAnnotation(c); annotation != nil {
					var propType []ast.Node
					switch a := annotation.(type) {
					case *ast.TSTypeLiteral:
						propType = []ast.Node{a}
					case *ast.TSTypeReference:
						propType = objectTypeAnnotations[nameOf(a.TypeName)]
					case *ast.TSIntersectionType:
						for _, t := range a.Types {
							if ref, ok := t.(*ast.TSTypeReference); ok {
								propType = append(propType, objectTypeAnnotations[nameOf(ref.TypeName)]...)
							} else {
								propType = append(propType, t)
							}
						}
					}
					for _, prop := range propType {
						if prop == nil {
							continue
						}
						list, ok := propertiesOf(prop)
						if !ok {
							list, ok = listProp(prop, "members")
						}
						if !ok {
							list, _ = listProp(prop, "body")
						}
						validatePropNaming(c.node, list)
					}
				}
				invalid, _ := c.extra["invalidProps"].(*nodeList)
				if invalid == nil {
					continue
				}
				for _, propNode := range invalid.nodes {
					propName := getPropName(propNode)
					data := map[string]any{"component": propName, "propName": propName, "pattern": pattern}
					if hasMessage {
						ctx.Report(linter.ReportDescriptor{Node: propNode, Message: jsvalue.ToString(message), Data: data})
					} else {
						ctx.Report(linter.ReportDescriptor{Node: propNode, MessageID: "patternMismatch", Data: data})
					}
				}
			}
		},
	}
}

// listProp returns the list property name of a node and whether it is a
// non-empty list (JavaScript's truthiness of an array is true even when
// empty; ok reports that the node has the property as an array).
func listProp(node ast.Node, name string) ([]ast.Node, bool) {
	v, ok := node.Prop(name)
	if !ok {
		return nil, false
	}
	list, isList := v.([]ast.Node)
	return list, isList
}

// propertiesOf returns the properties of an object expression or
// pattern.
func propertiesOf(node ast.Node) ([]ast.Node, bool) {
	if node == nil {
		return nil, false
	}
	return listProp(node, "properties")
}

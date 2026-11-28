package reactjsx

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-no-literals"] = jsxNoLiterals
}

var (
	reOverridableElement = regexp.MustCompile(`^[A-Z][A-Za-z0-9_.]*$`)
	reIsWhiteSpace       = regexp.MustCompile(`^[` + jsWhitespace + `]+$`)
)

// literalsConfig is a normalized configuration of jsx-no-literals: the
// rule's options, or an element override.
type literalsConfig struct {
	override              bool
	name                  string
	noStrings             bool
	allowedStrings        map[string]bool
	ignoreProps           bool
	noAttributeStrings    bool
	allowElement          bool
	applyToNestedElements bool
	elementOverrides      map[string]*literalsConfig
}

func normalizeLiteralsElementConfig(config map[string]any) *literalsConfig {
	c := &literalsConfig{
		noStrings:          reactutilTruthy(config["noStrings"]),
		allowedStrings:     map[string]bool{},
		ignoreProps:        reactutilTruthy(config["ignoreProps"]),
		noAttributeStrings: reactutilTruthy(config["noAttributeStrings"]),
	}
	if list, ok := config["allowedStrings"].([]any); ok {
		for _, x := range list {
			if s, ok := x.(string); ok {
				c.allowedStrings[jsvalue.Trim(s)] = true
			}
		}
	}
	return c
}

// jsxNoLiterals ports jsx-no-literals: string literals in JSX that are not
// in an expression container, and with noStrings any string in JSX, with
// overrides of the options for elements by name.
func jsxNoLiterals(ctx *linter.RuleContext) linter.Listeners {
	rawConfig := ctx.ObjectOption(0)
	config := normalizeLiteralsElementConfig(rawConfig)
	config.elementOverrides = map[string]*literalsConfig{}
	if overrides, ok := rawConfig["elementOverrides"].(map[string]any); ok {
		for name, raw := range overrides {
			if !reOverridableElement.MatchString(name) {
				continue
			}
			rawElement, _ := raw.(map[string]any)
			c := normalizeLiteralsElementConfig(rawElement)
			c.override = true
			c.name = name
			c.allowElement = reactutilTruthy(rawElement["allowElement"])
			v, ok := rawElement["applyToNestedElements"]
			c.applyToNestedElements = !ok || reactutilTruthy(v)
			config.elementOverrides[name] = c
		}
	}
	hasElementOverrides := len(config.elementOverrides) > 0
	renamedImportMap := map[string]string{}
	sc := ctx.SourceCode

	var isRequireStatement func(n ast.Node) bool
	isRequireStatement = func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpression:
			if id, ok := x.Callee.(*ast.Identifier); ok {
				return id.Name == "require"
			}
		case *ast.MemberExpression:
			return isRequireStatement(x.Object)
		}
		return false
	}

	// getJSXElementName returns the name of an element (its last part)
	// and the compound name of a member expression name.
	getJSXElementName := func(node *ast.JSXElement) (name, compoundName string, ok bool) {
		switch n := node.OpeningElement.(*ast.JSXOpeningElement).Name.(type) {
		case *ast.JSXIdentifier:
			if renamed := renamedImportMap[n.Name]; renamed != "" {
				return renamed, "", true
			}
			return n.Name, "", true
		case *ast.JSXMemberExpression:
			var fragments []string
			var current ast.Node = n
			for {
				m, ok := current.(*ast.JSXMemberExpression)
				if !ok {
					break
				}
				if id, ok := m.Property.(*ast.JSXIdentifier); ok {
					fragments = append([]string{id.Name}, fragments...)
				}
				current = m.Object
			}
			id, ok := current.(*ast.JSXIdentifier)
			if !ok {
				return "", "", false
			}
			fragments = append([]string{id.Name}, fragments...)
			if fragments[0] != "" {
				if renamed := renamedImportMap[fragments[0]]; renamed != "" {
					fragments[0] = renamed
				}
			}
			if last := fragments[len(fragments)-1]; last != "" {
				return last, strings.Join(fragments, "."), true
			}
		}
		return "", "", false
	}

	// getOverrideConfig returns the override of the closest element
	// ancestor, or of a further one that applies to nested elements. Only
	// the overrides' own names count: upstream looks names up in a plain
	// object, where a name such as "constructor" finds an Object.prototype
	// property and the rule then throws a TypeError.
	getOverrideConfig := func(node ast.Node) *literalsConfig {
		if !hasElementOverrides {
			return nil
		}
		var ancestors []*ast.JSXElement
		for current := node; current != nil; current = current.GetParent() {
			if e, ok := current.(*ast.JSXElement); ok {
				ancestors = append(ancestors, e)
			}
		}
		for i, ancestor := range ancestors {
			name, compoundName, ok := getJSXElementName(ancestor)
			if !ok || name == "" {
				continue
			}
			ancestorConfig := config.elementOverrides[name]
			if compoundName != "" {
				if c := config.elementOverrides[compoundName]; c != nil {
					ancestorConfig = c
				}
			}
			if ancestorConfig != nil && (i == 0 || ancestorConfig.applyToNestedElements) {
				return ancestorConfig
			}
		}
		return nil
	}
	resolve := func(node ast.Node) *literalsConfig {
		if c := getOverrideConfig(node); c != nil {
			return c
		}
		return config
	}

	getParentIgnoringBinaryExpressions := func(node ast.Node) ast.Node {
		current := node
		for reactutil.Is(current.GetParent(), "BinaryExpression") {
			current = current.GetParent()
		}
		return current.GetParent()
	}
	hasJSXElementParentOrGrandParent := func(node ast.Node) bool {
		parent := getParentIgnoringBinaryExpressions(node)
		return reactutil.IsJSX(parent) || (parent != nil && reactutil.IsJSX(parent.GetParent()))
	}

	isViableTextNode := func(node ast.Node, raw string, value any, resolved *literalsConfig) bool {
		if resolved.allowedStrings[jsvalue.Trim(raw)] {
			return false
		}
		if s, ok := value.(string); ok && resolved.allowedStrings[jsvalue.Trim(s)] {
			return false
		}
		parent := getParentIgnoringBinaryExpressions(node)
		parentType := ""
		if parent != nil {
			parentType = parent.Type()
		}
		isStandardJSXNode := false
		if s, ok := value.(string); ok && !reIsWhiteSpace.MatchString(s) {
			switch parentType {
			case "JSXAttribute", "JSXElement", "JSXExpressionContainer", "JSXFragment":
				if resolved.noAttributeStrings {
					isStandardJSXNode = parentType == "JSXAttribute" || parentType == "JSXElement"
				} else {
					isStandardJSXNode = parentType != "JSXAttribute"
				}
			}
		}
		if resolved.noStrings {
			return isStandardJSXNode
		}
		return isStandardJSXNode && parentType != "JSXExpressionContainer"
	}

	defaultMessageID := func(ancestorIsJSXElement bool, resolved *literalsConfig) string {
		if resolved.noAttributeStrings && !ancestorIsJSXElement {
			if resolved.override {
				return "noStringsInAttributesInElement"
			}
			return "noStringsInAttributes"
		}
		if resolved.noStrings {
			if resolved.override {
				return "noStringsInJSXInElement"
			}
			return "noStringsInJSX"
		}
		if resolved.override {
			return "literalNotInJSXExpressionInElement"
		}
		return "literalNotInJSXExpression"
	}

	reportLiteralNode := func(node ast.Node, messageID string, resolved *literalsConfig) {
		var element any = jsvalue.Undefined
		if resolved.override {
			element = resolved.name
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{
			"text":    jsvalue.Trim(sc.GetText(node)),
			"element": element,
		}})
	}

	listeners := linter.Listeners{
		"Literal": func(n ast.Node) {
			node := n.(*ast.Literal)
			resolved := resolve(node)
			hasJSXParentOrGrandParent := hasJSXElementParentOrGrandParent(node)
			if hasJSXParentOrGrandParent && resolved.override && resolved.allowElement {
				return
			}
			if isViableTextNode(node, node.Raw, node.Value, resolved) {
				if hasJSXParentOrGrandParent || !config.ignoreProps {
					reportLiteralNode(node, defaultMessageID(hasJSXParentOrGrandParent, resolved), resolved)
				}
			}
		},
		"JSXAttribute": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			lit, ok := node.Value.(*ast.Literal)
			if !ok {
				return
			}
			s, ok := lit.Value.(string)
			if !ok {
				return
			}
			resolved := resolve(node)
			if resolved.noStrings && !resolved.ignoreProps && !resolved.allowedStrings[s] {
				messageID := "invalidPropValue"
				if resolved.override {
					messageID = "invalidPropValueInElement"
				}
				reportLiteralNode(node, messageID, resolved)
			}
		},
		"JSXText": func(n ast.Node) {
			node := n.(*ast.JSXText)
			resolved := resolve(node)
			if resolved.override && resolved.allowElement {
				return
			}
			if isViableTextNode(node, node.Raw, node.Value, resolved) {
				reportLiteralNode(node, defaultMessageID(hasJSXElementParentOrGrandParent(node), resolved), resolved)
			}
		},
		"TemplateLiteral": func(n ast.Node) {
			parent := getParentIgnoringBinaryExpressions(n)
			if !reactutil.Is(parent, "JSXExpressionContainer") {
				return
			}
			isParentJSXElement := reactutil.Is(parent.GetParent(), "JSXElement")
			resolved := resolve(n)
			if resolved.noStrings && (isParentJSXElement || !resolved.ignoreProps) {
				reportLiteralNode(n, defaultMessageID(isParentJSXElement, resolved), resolved)
			}
		},
	}
	if hasElementOverrides {
		listeners["ImportDeclaration"] = func(n ast.Node) {
			for _, spec := range n.(*ast.ImportDeclaration).Specifiers {
				s, ok := spec.(*ast.ImportSpecifier)
				if !ok {
					continue
				}
				local := s.Local
				if local == nil {
					local = s.Imported
				}
				localName, _ := reactutil.Name(local)
				importedName, _ := reactutil.Name(s.Imported)
				renamedImportMap[localName] = importedName
			}
		}
		// Upstream reads the type of each declarator's initializer and
		// throws a TypeError for a declarator without one (let x;); such
		// a declarator is not a require.
		listeners["VariableDeclaration"] = func(n ast.Node) {
			for _, d := range n.(*ast.VariableDeclaration).Declarations {
				declarator, ok := d.(*ast.VariableDeclarator)
				if !ok || declarator.Init == nil || !isRequireStatement(declarator.Init) {
					continue
				}
				pattern, ok := declarator.ID.(*ast.ObjectPattern)
				if !ok {
					continue
				}
				for _, p := range pattern.Properties {
					property, ok := p.(*ast.Property)
					if !ok {
						continue
					}
					key, keyOK := property.Key.(*ast.Identifier)
					value, valueOK := property.Value.(*ast.Identifier)
					if keyOK && valueOK {
						renamedImportMap[value.Name] = key.Name
					}
				}
			}
		}
	}
	return listeners
}

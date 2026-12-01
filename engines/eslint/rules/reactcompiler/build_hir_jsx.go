package reactcompiler

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file holds the lowering of JSX of HIR/BuildHIR.ts: the JSXElement
// and JSXFragment cases of lowerExpression, lowerJsxElementName,
// lowerJsxMemberExpression, lowerJsxElement and trimJsxText.

// lowerJsxElementExpression is the JSXElement case of lowerExpression.
func lowerJsxElementExpression(builder *HIRBuilder, exprPath *babel.NodePath) InstructionValue {
	exprLoc := LocOrGenerated(exprPath.Node)
	expr := exprPath
	opening := expr.Get("openingElement")
	openingLoc := LocOrGenerated(opening.Node)
	tag := lowerJsxElementName(builder, opening.Get("name"))
	props := []*JsxAttribute{}
	for _, attribute := range opening.GetList("attributes") {
		if attribute.Is("JSXSpreadAttribute") {
			argument := lowerExpressionToTemporary(builder, attribute.Get("argument"))
			props = append(props, &JsxAttribute{Kind: "JsxSpreadAttribute", Argument: argument})
			continue
		}
		if !attribute.Is("JSXAttribute") {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:   "(BuildHIR::lowerExpression) Handle " + attribute.Type + " attributes in JSXElement",
				Category: ErrorCategoryTodo,
				Loc:      LocOf(attribute.Node),
			}))
			continue
		}
		namePath := attribute.Get("name")
		var propName string
		if namePath.Is("JSXIdentifier") {
			propName = namePath.Node.Name()
			if strings.Contains(propName, ":") {
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Reason:   "(BuildHIR::lowerExpression) Unexpected colon in attribute name `" + propName + "`",
					Category: ErrorCategoryTodo,
					Loc:      LocOf(namePath.Node),
				}))
			}
		} else {
			Invariant(namePath.Is("JSXNamespacedName"), InvariantOptions{
				Reason: "Refinement",
				Loc:    LocOrGenerated(namePath.Node),
			})
			namespace := namePath.Node.Child("namespace").Name()
			name := namePath.Node.Child("name").Name()
			propName = namespace + ":" + name
		}
		valueExpr := attribute.Get("value")
		var value *Place
		if valueExpr.Is("JSXElement") || valueExpr.Is("StringLiteral") {
			value = lowerExpressionToTemporary(builder, valueExpr)
		} else if valueExpr.Node == nil {
			value = LowerValueToTemporary(builder, &Primitive{Value: true, Loc: LocOrGenerated(attribute.Node)})
		} else {
			if !valueExpr.Is("JSXExpressionContainer") {
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Reason:   "(BuildHIR::lowerExpression) Handle " + valueExpr.Type + " attribute values in JSXElement",
					Category: ErrorCategoryTodo,
					Loc:      LocOf(valueExpr.Node),
				}))
				continue
			}
			expression := valueExpr.Get("expression")
			if !expression.IsExpression() {
				builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
					Reason:   "(BuildHIR::lowerExpression) Handle " + expression.Type + " expressions in JSXExpressionContainer within JSXElement",
					Category: ErrorCategoryTodo,
					Loc:      LocOf(valueExpr.Node),
				}))
				continue
			}
			value = lowerExpressionToTemporary(builder, expression)
		}
		props = append(props, &JsxAttribute{Kind: "JsxAttribute", Name: propName, Place: value})
	}

	builtin, isBuiltin := tag.(*BuiltinTag)
	isFbt := isBuiltin && (builtin.Name == "fbt" || builtin.Name == "fbs")
	if isFbt {
		tagName := builtin.Name
		openingIdentifier := opening.Get("name")
		if openingIdentifier.Is("JSXIdentifier") {
			tagIdentifier := builder.ResolveIdentifier(openingIdentifier)
			Invariant(tagIdentifier.Kind != "Identifier", InvariantOptions{
				Reason: "<" + tagName + "> tags should be module-level imports",
				Loc:    LocOrGenerated(openingIdentifier.Node),
			})
		}
		// names is the order of the keys of upstream's fbtLocations object,
		// which Object.entries follows.
		names := []string{"enum", "plural", "pronoun"}
		fbtLocations := map[string][]*SourceLocation{}
		visitor := babel.NewVisitor().
			Enter("JSXClosingElement", func(path *babel.NodePath, _ any) {
				path.Skip()
			}).
			Enter("JSXNamespacedName", func(path *babel.NodePath, _ any) {
				if path.Node.Child("namespace").Name() == tagName {
					switch n := path.Node.Child("name").Name(); n {
					case "enum", "plural", "pronoun":
						fbtLocations[n] = append(fbtLocations[n], LocOrGenerated(path.Node))
					}
				}
			})
		expr.Traverse(visitor, nil)
		for _, name := range names {
			locations := fbtLocations[name]
			if len(locations) > 1 {
				details := make([]CompilerDiagnosticDetail, len(locations))
				for i, loc := range locations {
					details[i] = CompilerDiagnosticDetail{
						Kind:    DiagnosticDetailError,
						Message: Str("Multiple `<" + tagName + ":" + name + ">` tags found"),
						Loc:     loc,
					}
				}
				builder.RecordError(&CompilerDiagnostic{Options: CompilerDiagnosticOptions{
					Category:    ErrorCategoryTodo,
					Reason:      "Support duplicate fbt tags",
					Description: Str("Support `<" + tagName + ">` tags with multiple `<" + tagName + ":" + name + ">` values"),
					Details:     details,
				}})
			}
		}
	}

	// The fbt depth counts while the children are lowered, because JSX
	// text keeps its whitespace inside fbt.
	if isFbt {
		builder.FbtDepth++
	}
	children := jsxLowerChildren(builder, expr)
	if isFbt {
		builder.FbtDepth--
	}
	if len(children) == 0 {
		children = nil
	}
	return &JsxExpression{
		Tag:        tag,
		Props:      props,
		Children:   children,
		Loc:        exprLoc,
		OpeningLoc: openingLoc,
		ClosingLoc: LocOrGenerated(expr.Get("closingElement").Node),
	}
}

// lowerJsxFragmentExpression is the JSXFragment case of lowerExpression.
func lowerJsxFragmentExpression(builder *HIRBuilder, exprPath *babel.NodePath) InstructionValue {
	exprLoc := LocOrGenerated(exprPath.Node)
	children := jsxLowerChildren(builder, exprPath)
	return &JsxFragment{Children: children, Loc: exprLoc}
}

// jsxLowerChildren lowers the children of a JSX element or fragment,
// dropping those that lower to null. The result is never nil.
func jsxLowerChildren(builder *HIRBuilder, expr *babel.NodePath) []*Place {
	children := []*Place{}
	for _, child := range expr.GetList("children") {
		if place := lowerJsxElement(builder, child); place != nil {
			children = append(children, place)
		}
	}
	return children
}

// lowerJsxElementName lowers the name of a JSX element: a component (a
// name starting with an upper-case letter) is loaded as a variable, other
// names are built-in tags, and a namespaced name is a string.
func lowerJsxElementName(builder *HIRBuilder, exprPath *babel.NodePath) JsxTag {
	exprNode := exprPath.Node
	exprLoc := LocOrGenerated(exprNode)
	switch {
	case exprPath.Is("JSXIdentifier"):
		tag := exprNode.Name()
		if tag != "" && tag[0] >= 'A' && tag[0] <= 'Z' {
			return LowerValueToTemporary(builder, jsxLoadValue(builder, exprPath, exprLoc))
		}
		return &BuiltinTag{Name: tag, Loc: exprLoc}
	case exprPath.Is("JSXMemberExpression"):
		return lowerJsxMemberExpression(builder, exprPath)
	case exprPath.Is("JSXNamespacedName"):
		namespace := exprNode.Child("namespace").Name()
		name := exprNode.Child("name").Name()
		tag := namespace + ":" + name
		if strings.Contains(namespace, ":") || strings.Contains(name, ":") {
			builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
				Reason:      "Expected JSXNamespacedName to have no colons in the namespace or name",
				Description: Str("Got `" + namespace + "` : `" + name + "`"),
				Category:    ErrorCategorySyntax,
				Loc:         LocOf(exprNode),
			}))
		}
		return LowerValueToTemporary(builder, &Primitive{Value: tag, Loc: exprLoc})
	}
	builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
		Reason:   "(BuildHIR::lowerJsxElementName) Handle " + exprPath.Type + " tags",
		Category: ErrorCategoryTodo,
		Loc:      LocOf(exprNode),
	}))
	return LowerValueToTemporary(builder, &UnsupportedNode{Node: exprNode, Loc: exprLoc})
}

// jsxLoadValue is {kind: getLoadKind(builder, path), place:
// lowerIdentifier(builder, path), loc}, evaluated in that order.
func jsxLoadValue(builder *HIRBuilder, path *babel.NodePath, loc *SourceLocation) InstructionValue {
	kind := getLoadKind(builder, path)
	place := lowerIdentifier(builder, path)
	if kind == "LoadContext" {
		return &LoadContext{Place: place, Loc: loc}
	}
	return &LoadLocal{Place: place, Loc: loc}
}

// lowerJsxMemberExpression lowers a JSX member expression such as
// <a.b.C /> to property loads.
func lowerJsxMemberExpression(builder *HIRBuilder, exprPath *babel.NodePath) *Place {
	loc := LocOrGenerated(exprPath.Node)
	object := exprPath.Get("object")
	var objectPlace *Place
	if object.Is("JSXMemberExpression") {
		objectPlace = lowerJsxMemberExpression(builder, object)
	} else {
		Invariant(object.Is("JSXIdentifier"), InvariantOptions{
			Reason: "TypeScript refinement fail: expected 'JsxIdentifier', got `" + object.Node.Type + "`",
			Loc:    LocOrGenerated(object.Node),
		})
		objectPlace = LowerValueToTemporary(builder, jsxLoadValue(builder, object, LocOrGenerated(exprPath.Node)))
	}
	property := exprPath.Get("property").Node.Name()
	return LowerValueToTemporary(builder, &PropertyLoad{
		Object:   objectPlace,
		Property: MakeStringPropertyLiteral(property),
		Loc:      loc,
	})
}

// lowerJsxElement lowers a child of a JSX element or fragment. It returns
// nil for an empty expression container and for text that trims to
// nothing.
func lowerJsxElement(builder *HIRBuilder, exprPath *babel.NodePath) *Place {
	exprNode := exprPath.Node
	exprLoc := LocOrGenerated(exprNode)
	switch {
	case exprPath.Is("JSXElement") || exprPath.Is("JSXFragment"):
		return lowerExpressionToTemporary(builder, exprPath)
	case exprPath.Is("JSXExpressionContainer"):
		expression := exprPath.Get("expression")
		if expression.Is("JSXEmptyExpression") {
			return nil
		}
		Invariant(expression.IsExpression(), InvariantOptions{
			Reason: "(BuildHIR::lowerJsxElement) Expected Expression but found " + expression.Type + "!",
			Loc:    LocOrGenerated(expression.Node),
		})
		return lowerExpressionToTemporary(builder, expression)
	case exprPath.Is("JSXText"):
		var text *string
		if builder.FbtDepth > 0 {
			// fbt normalizes whitespace itself, after the compiler, so
			// the text of an fbt subtree is kept as it is.
			text = Str(exprNode.Str("value"))
		} else {
			text = trimJsxText(exprNode.Str("value"))
		}
		if text == nil {
			return nil
		}
		return LowerValueToTemporary(builder, &JSXText{Value: *text, Loc: exprLoc})
	}
	builder.RecordError(NewCompilerErrorDetail(CompilerErrorDetailOptions{
		Reason:   "(BuildHIR::lowerJsxElement) Unhandled JsxElement, got: " + exprPath.Type,
		Category: ErrorCategoryTodo,
		Loc:      LocOf(exprNode),
	}))
	return LowerValueToTemporary(builder, &UnsupportedNode{Node: exprNode, Loc: exprLoc})
}

// trimJsxText trims JSX text as the JSX specification describes (Babel's
// cleanJSXElementLiteralChild): tabs become spaces, spaces next to a line
// break are removed, blank lines are dropped and the remaining lines are
// joined with a space. It returns nil when nothing remains. Only spaces and
// tabs count as whitespace here, as in upstream's regular expressions.
func trimJsxText(original string) *string {
	lines := jsxSplitLines(original)
	lastNonEmptyLine := 0
	for i, line := range lines {
		if strings.Trim(line, " \t") != "" {
			lastNonEmptyLine = i
		}
	}
	var str strings.Builder
	for i, line := range lines {
		isFirstLine := i == 0
		isLastLine := i == len(lines)-1
		isLastNonEmptyLine := i == lastNonEmptyLine
		trimmedLine := strings.ReplaceAll(line, "\t", " ")
		if !isFirstLine {
			trimmedLine = strings.TrimLeft(trimmedLine, " ")
		}
		if !isLastLine {
			trimmedLine = strings.TrimRight(trimmedLine, " ")
		}
		if trimmedLine != "" {
			if !isLastNonEmptyLine {
				trimmedLine += " "
			}
			str.WriteString(trimmedLine)
		}
	}
	if str.Len() != 0 {
		s := str.String()
		return &s
	}
	return nil
}

// jsxSplitLines is s.split(/\r\n|\n|\r/).
func jsxSplitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\r':
			lines = append(lines, s[start:i])
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			start = i + 1
		case '\n':
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	return append(lines, s[start:])
}

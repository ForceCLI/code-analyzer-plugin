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
	Rules["react/jsx-no-target-blank"] = jsxNoTargetBlank
}

// attrNamed reports whether node is a JSXAttribute whose name is the
// identifier name.
func attrNamed(node ast.Node, name string) bool {
	attr, ok := node.(*ast.JSXAttribute)
	return ok && reactutil.Is(attr.Name, "JSXIdentifier") && reactutil.NameIs(attr.Name, name)
}

// attrIdentifierName returns the name of a JSXAttribute with an identifier
// name.
func attrIdentifierName(node ast.Node) (string, bool) {
	attr, ok := node.(*ast.JSXAttribute)
	if !ok {
		return "", false
	}
	id, ok := attr.Name.(*ast.JSXIdentifier)
	if !ok {
		return "", false
	}
	return id.Name, true
}

func findLastIndex(nodes []ast.Node, condition func(ast.Node) bool) int {
	for i := len(nodes) - 1; i >= 0; i-- {
		if condition(nodes[i]) {
			return i
		}
	}
	return -1
}

func attributeAt(nodes []ast.Node, i int) ast.Node {
	if i < 0 || i >= len(nodes) {
		return nil
	}
	return nodes[i]
}

// literalValue returns the value of a Literal node, and false for other
// nodes.
func literalValue(n ast.Node) (any, bool) {
	lit, ok := n.(*ast.Literal)
	if !ok {
		return nil, false
	}
	return lit.Value, true
}

// isBlankLiteral reports whether a node is a Literal whose value is a
// string equal to "_blank" in any case. Upstream calls toLowerCase on
// the values of the branches of a conditional expression and throws a
// TypeError when one is a number or boolean; those are not "_blank".
func isBlankLiteral(n ast.Node) bool {
	v, ok := literalValue(n)
	if !ok {
		return false
	}
	s, ok := v.(string)
	return ok && strings.ToLower(s) == "_blank"
}

func attributeValuePossiblyBlank(attribute ast.Node) bool {
	attr, ok := attribute.(*ast.JSXAttribute)
	if !ok || attr.Value == nil {
		return false
	}
	switch value := attr.Value.(type) {
	case *ast.Literal:
		return isBlankLiteral(value)
	case *ast.JSXExpressionContainer:
		switch expr := value.Expression.(type) {
		case *ast.Literal:
			return isBlankLiteral(expr)
		case *ast.ConditionalExpression:
			return isBlankLiteral(expr.Alternate) || isBlankLiteral(expr.Consequent)
		}
	}
	return false
}

var externalLinkPattern = regexp.MustCompile(`^(?:[A-Za-z0-9_]+:|//)`)

func hasExternalLink(node *ast.JSXOpeningElement, linkAttributes []string, warnOnSpreadAttributes bool, spreadAttributeIndex int) bool {
	linkIndex := findLastIndex(node.Attributes, func(attr ast.Node) bool {
		name, ok := attrIdentifierName(attr)
		return ok && containsString(linkAttributes, name)
	})
	if linkIndex != -1 {
		attr := node.Attributes[linkIndex].(*ast.JSXAttribute)
		if v, ok := literalValue(attr.Value); ok && externalLinkPattern.MatchString(jsvalue.ToString(v)) {
			return true
		}
	}
	return warnOnSpreadAttributes && linkIndex < spreadAttributeIndex
}

func hasDynamicLink(node *ast.JSXOpeningElement, linkAttributes []string) bool {
	return findLastIndex(node.Attributes, func(attr ast.Node) bool {
		name, ok := attrIdentifierName(attr)
		return ok && containsString(linkAttributes, name) && reactutil.Is(attr.(*ast.JSXAttribute).Value, "JSXExpressionContainer")
	}) != -1
}

func containsString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// valueProperty returns the value property of a node: a Literal's value,
// or undefined.
func valueProperty(n ast.Node) any {
	if v, ok := literalValue(n); ok {
		return v
	}
	return jsvalue.Undefined
}

// getStringFromValue returns the rel values of an attribute value: one
// value, or the values of both branches of a conditional expression.
// Upstream reads the type of the target attribute's value when rel is a
// conditional expression and throws a TypeError when there is no target
// attribute or it has no value; then the values of both branches count.
func getStringFromValue(value ast.Node, targetValue ast.Node) []any {
	switch v := value.(type) {
	case *ast.Literal:
		return []any{v.Value}
	case *ast.JSXExpressionContainer:
		if t, ok := v.Expression.(*ast.TemplateLiteral); ok {
			cooked := t.Quasis[0].(*ast.TemplateElement).Value.Cooked
			if cooked == nil {
				return []any{nil}
			}
			return []any{*cooked}
		}
		if expr, ok := v.Expression.(*ast.ConditionalExpression); ok {
			relValues := []any{valueProperty(expr.Consequent), valueProperty(expr.Alternate)}
			if target, ok := targetValue.(*ast.JSXExpressionContainer); ok {
				if targetExpr, ok := target.Expression.(*ast.ConditionalExpression); ok {
					targetTest, targetHasName := reactutil.Name(targetExpr.Test)
					relTest, relHasName := reactutil.Name(expr.Test)
					if targetHasName == relHasName && targetTest == relTest {
						index := -1
						for i, x := range []any{valueProperty(targetExpr.Consequent), valueProperty(targetExpr.Alternate)} {
							if s, ok := x.(string); ok && s == "_blank" {
								index = i
								break
							}
						}
						if index < 0 {
							return []any{jsvalue.Undefined}
						}
						return []any{relValues[index]}
					}
				}
			}
			return relValues
		}
		return []any{valueProperty(v.Expression)}
	}
	return []any{nil}
}

func hasSecureRel(node *ast.JSXOpeningElement, allowReferrer, warnOnSpreadAttributes bool, spreadAttributeIndex int) bool {
	relIndex := findLastIndex(node.Attributes, func(attr ast.Node) bool { return attrNamed(attr, "rel") })
	targetIndex := findLastIndex(node.Attributes, func(attr ast.Node) bool { return attrNamed(attr, "target") })
	if relIndex == -1 || (warnOnSpreadAttributes && relIndex < spreadAttributeIndex) {
		return false
	}
	relAttribute := node.Attributes[relIndex].(*ast.JSXAttribute)
	var targetValue ast.Node
	if target := attributeAt(node.Attributes, targetIndex); target != nil {
		targetValue = target.(*ast.JSXAttribute).Value
	}
	for _, item := range getStringFromValue(relAttribute.Value, targetValue) {
		s, ok := item.(string)
		var tags []string
		if ok {
			tags = strings.Split(strings.ToLower(s), " ")
		}
		if ok && containsString(tags, "noreferrer") {
			continue
		}
		if !(allowReferrer && ok && containsString(tags, "noopener")) {
			return false
		}
	}
	return true
}

func lookupComponent(components []reactutil.LinkComponent, name string) ([]string, bool) {
	for _, c := range components {
		if c.Name == name {
			return c.Attributes, true
		}
	}
	return nil, false
}

// jsxNoTargetBlank ports jsx-no-target-blank: links (and, with forms,
// forms) with target="_blank" to external or dynamic URLs without
// rel="noreferrer" (or rel="noopener" with allowReferrer).
func jsxNoTargetBlank(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allowReferrer, _ := options["allowReferrer"].(bool)
	warnOnSpreadAttributes, _ := options["warnOnSpreadAttributes"].(bool)
	forms, _ := options["forms"].(bool)
	enforceDynamicLinks := "always"
	if s, ok := options["enforceDynamicLinks"].(string); ok && s != "" {
		enforceDynamicLinks = s
	}
	linkComponents := reactutil.GetLinkComponents(ctx)
	formComponents := reactutil.GetFormComponents(ctx)
	messageID := "noTargetBlankWithoutNoreferrer"
	relValue := "noreferrer"
	if allowReferrer {
		messageID = "noTargetBlankWithoutNoopener"
		relValue = "noopener"
	}

	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			targetIndex := findLastIndex(node.Attributes, func(attr ast.Node) bool { return attrNamed(attr, "target") })
			spreadAttributeIndex := findLastIndex(node.Attributes, func(attr ast.Node) bool { return reactutil.Is(attr, "JSXSpreadAttribute") })
			name, hasName := reactutil.Name(node.Name)
			// skipBlank reports whether the target attribute cannot be
			// "_blank" and no spread attribute after it can set it.
			skipBlank := func() bool {
				if attributeValuePossiblyBlank(attributeAt(node.Attributes, targetIndex)) {
					return false
				}
				hasSpread := spreadAttributeIndex >= 0
				return !(warnOnSpreadAttributes && hasSpread)
			}
			if linkAttributes, ok := lookupComponent(linkComponents, name); hasName && ok {
				if skipBlank() {
					return
				}
				hasDangerousLink := hasExternalLink(node, linkAttributes, warnOnSpreadAttributes, spreadAttributeIndex) ||
					(enforceDynamicLinks == "always" && hasDynamicLink(node, linkAttributes))
				if hasDangerousLink && !hasSecureRel(node, allowReferrer, warnOnSpreadAttributes, spreadAttributeIndex) {
					ctx.Report(linter.ReportDescriptor{
						Node:      node,
						MessageID: messageID,
						Fix: func(fixer *linter.RuleFixer) []linter.Fix {
							var relAttribute *ast.JSXAttribute
							for _, attr := range node.Attributes {
								if a, ok := attr.(*ast.JSXAttribute); ok && reactutil.NameIs(a.Name, "rel") {
									relAttribute = a
									break
								}
							}
							if targetIndex < spreadAttributeIndex || (spreadAttributeIndex >= 0 && relAttribute == nil) {
								return nil
							}
							if relAttribute == nil {
								return linter.Fixes(fixer.InsertTextAfter(node.Attributes[len(node.Attributes)-1], ` rel="`+relValue+`"`))
							}
							if relAttribute.Value == nil {
								return linter.Fixes(fixer.InsertTextAfter(relAttribute, `="`+relValue+`"`))
							}
							switch value := relAttribute.Value.(type) {
							case *ast.Literal:
								s, _ := value.Value.(string)
								return linter.Fixes(fixer.ReplaceText(value, `"`+relWithNoreferrer(s)+`"`))
							case *ast.JSXExpressionContainer:
								if lit, ok := value.Expression.(*ast.Literal); ok {
									if s, ok := lit.Value.(string); ok {
										return linter.Fixes(fixer.ReplaceText(lit, `"`+relWithNoreferrer(s)+`"`))
									}
									return linter.Fixes(fixer.ReplaceText(value, `"noreferrer"`))
								}
							}
							return nil
						},
					})
				}
			}
			if formAttributes, ok := lookupComponent(formComponents, name); hasName && ok {
				if skipBlank() {
					return
				}
				if !forms || hasSecureRel(node, false, false, spreadAttributeIndex) {
					return
				}
				if hasExternalLink(node, formAttributes, false, spreadAttributeIndex) ||
					(enforceDynamicLinks == "always" && hasDynamicLink(node, formAttributes)) {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID})
				}
			}
		},
	}
}

// relWithNoreferrer adds "noreferrer" to a rel value as the fix does:
// the parts around "noreferrer", then "noreferrer", joined by spaces.
func relWithNoreferrer(s string) string {
	var parts []string
	for _, p := range strings.Split(s, "noreferrer") {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(append(parts, "noreferrer"), " ")
}

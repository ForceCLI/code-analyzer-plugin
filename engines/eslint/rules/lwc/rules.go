// Package lwc ports rules of @lwc/eslint-plugin-lwc 3.3.0. The rules
// report literal messages, as upstream's do.
package lwc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{
	"@lwc/lwc/no-api-reassignments": noAPIReassignments,
	"@lwc/lwc/no-document-query":    noDocumentQuery,
	"@lwc/lwc/no-inner-html":        noInnerHTML,
}

func isInnerHTMLForm(id any) bool {
	return id == "innerHTML" || id == "outerHTML" || id == "insertAdjacentHTML"
}

const innerHTMLMessage = "Using 'innerHTML/outputHTML/insertAdjacentHTML' is not allowed"

// noInnerHTML ports no-inner-html.
func noInnerHTML(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"MemberExpression > Identifier": func(n ast.Node) {
			if isInnerHTMLForm(n.(*ast.Identifier).Name) {
				ctx.Report(linter.ReportDescriptor{Node: n, Message: innerHTMLMessage})
			}
		},
		"MemberExpression > Literal": func(n ast.Node) {
			if isInnerHTMLForm(n.(*ast.Literal).Value) {
				ctx.Report(linter.ReportDescriptor{Node: n, Message: innerHTMLMessage})
			}
		},
	}
}

var restrictedQueryOperations = map[string]bool{
	"querySelector":          true,
	"querySelectorAll":       true,
	"getElementsByClassName": true,
	"getElementsByName":      true,
	"getElementsByTagName":   true,
	"getElementsByTagNameNS": true,
	"getElementById":         true,
}

// noDocumentQuery ports no-document-query.
func noDocumentQuery(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := node.Callee.(*ast.MemberExpression)
			if !ok {
				return
			}
			isDocument := false
			switch object := callee.Object.(type) {
			case *ast.Identifier:
				isDocument = object.Name == "document"
			case *ast.MemberExpression:
				id, ok := object.Property.(*ast.Identifier)
				isDocument = ok && id.Name == "document"
			}
			property, ok := callee.Property.(*ast.Identifier)
			if isDocument && ok && restrictedQueryOperations[property.Name] {
				ctx.Report(linter.ReportDescriptor{
					Node:    node,
					Message: `Invalid usage of "` + property.Name + `". DOM query at the document level is forbidden.`,
				})
			}
		},
	}
}

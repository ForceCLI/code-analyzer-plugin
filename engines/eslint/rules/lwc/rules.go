// Package lwc ports the rules of @lwc/eslint-plugin-lwc 3.5.0 that code
// analyzer's LWC configuration turns on, and the deprecated
// no-dupe-class-members, which a user configuration can turn on. The rules
// report literal messages, as upstream's do, except no-dupe-class-members,
// whose message comes from the catalog.
package lwc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{
	"@lwc/lwc/newer-version-available":                        newerVersionAvailable,
	"@lwc/lwc/no-api-reassignments":                           noAPIReassignments,
	"@lwc/lwc/no-async-operation":                             noAsyncOperation,
	"@lwc/lwc/no-attributes-during-construction":              noAttributesDuringConstruction,
	"@lwc/lwc/no-deprecated":                                  noDeprecated,
	"@lwc/lwc/no-disallowed-lwc-imports":                      noDisallowedLWCImports,
	"@lwc/lwc/no-document-query":                              noDocumentQuery,
	"@lwc/lwc/no-dupe-class-members":                          noDupeClassMembers,
	"@lwc/lwc/no-inner-html":                                  noInnerHTML,
	"@lwc/lwc/no-leading-uppercase-api-name":                  noLeadingUppercaseAPIName,
	"@lwc/lwc/no-template-children":                           noTemplateChildren,
	"@lwc/lwc/no-unexpected-wire-adapter-usages":              noUnexpectedWireAdapterUsages,
	"@lwc/lwc/no-unknown-wire-adapters":                       noUnknownWireAdapters,
	"@lwc/lwc/prefer-custom-event":                            preferCustomEvent,
	"@lwc/lwc/valid-api":                                      validAPI,
	"@lwc/lwc/valid-graphql-wire-adapter-callback-parameters": validGraphQLWireAdapterCallbackParameters,
	"@lwc/lwc/valid-track":                                    validTrack,
	"@lwc/lwc/valid-wire":                                     validWire,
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

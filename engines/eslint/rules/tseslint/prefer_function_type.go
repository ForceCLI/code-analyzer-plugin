package tseslint

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-function-type", preferFunctionType) }

var preferFunctionTypePhrases = map[string]string{
	"TSInterfaceDeclaration": "Interface",
	"TSTypeLiteral":          "Type literal",
}

// preferFunctionType ports prefer-function-type.
func preferFunctionType(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	hasOneSupertype := func(node *ast.TSInterfaceDeclaration) bool {
		if len(node.Extends) == 0 {
			return false
		}
		if len(node.Extends) != 1 {
			return true
		}
		expr, _ := node.Extends[0].Prop("expression")
		id, ok := expr.(*ast.Identifier)
		return !ok || id.Name != "Function"
	}
	shouldWrapSuggestion := func(parent ast.Node) bool {
		if parent == nil {
			return false
		}
		switch parent.Type() {
		case "TSUnionType", "TSIntersectionType", "TSArrayType":
			return true
		}
		return false
	}
	checkMember := func(member, node ast.Node, tsThisTypes []ast.Node) {
		var returnType ast.Node
		switch m := member.(type) {
		case *ast.TSCallSignatureDeclaration:
			returnType = m.ReturnType
		case *ast.TSConstructSignatureDeclaration:
			returnType = m.ReturnType
		default:
			return
		}
		if returnType == nil {
			return
		}
		iface, isInterface := node.(*ast.TSInterfaceDeclaration)
		if len(tsThisTypes) > 0 && isInterface {
			ctx.Report(linter.ReportDescriptor{
				Node:      tsThisTypes[0],
				MessageID: "unexpectedThisOnFunctionOnlyInterface",
				Data:      map[string]any{"interfaceName": iface.ID.(*ast.Identifier).Name},
			})
			return
		}
		d := linter.ReportDescriptor{
			Node:      member,
			MessageID: "functionTypeOverCallableType",
			Data:      map[string]any{"literalOrInterface": preferFunctionTypePhrases[node.Type()]},
		}
		if node.GetParent().Type() != "ExportDefaultDeclaration" {
			d.Fix = func(f *linter.RuleFixer) []linter.Fix {
				var fixes []linter.Fix
				mr := member.GetRange()
				colon := returnType.GetRange()[0]
				comments := append(sc.GetCommentsBefore(member), sc.GetCommentsAfter(member)...)
				suggestion := sc.Slice(mr[0], colon) + " =>" + sc.Slice(colon+1, mr[1])
				lastChar := ""
				if strings.HasSuffix(suggestion, ";") {
					lastChar = ";"
					suggestion = strings.TrimSuffix(suggestion, ";")
				}
				if shouldWrapSuggestion(node.GetParent()) {
					suggestion = "(" + suggestion + ")"
				}
				if isInterface {
					if iface.TypeParameters != nil {
						suggestion = "type " + sc.Slice(iface.ID.GetRange()[0], iface.TypeParameters.GetRange()[1]) + " = " + suggestion + lastChar
					} else {
						suggestion = "type " + iface.ID.(*ast.Identifier).Name + " = " + suggestion + lastChar
					}
				}
				commentText := func(c *linter.Token) string {
					if c.Type == "Line" {
						return "//" + c.Value
					}
					return "/*" + c.Value + "*/"
				}
				if isInterface && node.GetParent().Type() == "ExportNamedDeclaration" {
					var text strings.Builder
					for _, c := range comments {
						text.WriteString(commentText(c) + "\n")
					}
					fixes = append(fixes, f.InsertTextBefore(node.GetParent(), text.String()))
				} else {
					for _, c := range comments {
						text := commentText(c)
						if c.Loc.Start.Line != member.GetLoc().Start.Line {
							text += "\n"
						} else {
							text += " "
						}
						suggestion = text + suggestion
					}
				}
				r := node.GetRange()
				return append(fixes, f.ReplaceTextRange(ast.Range{r[0], r[1]}, suggestion))
			}
		}
		ctx.Report(d)
	}
	var tsThisTypes []ast.Node
	inInterface := false
	literalNesting := 0
	return linter.Listeners{
		"TSInterfaceDeclaration": func(ast.Node) {
			tsThisTypes = []ast.Node{}
			inInterface = true
		},
		"TSInterfaceDeclaration:exit": func(n ast.Node) {
			node := n.(*ast.TSInterfaceDeclaration)
			body := node.Body.(*ast.TSInterfaceBody)
			if !hasOneSupertype(node) && len(body.Body) == 1 {
				checkMember(body.Body[0], node, tsThisTypes)
			}
			tsThisTypes = nil
			inInterface = false
		},
		"TSInterfaceDeclaration TSThisType": func(node ast.Node) {
			if literalNesting == 0 && inInterface {
				tsThisTypes = append(tsThisTypes, node)
			}
		},
		"TSInterfaceDeclaration TSTypeLiteral":      func(ast.Node) { literalNesting++ },
		"TSInterfaceDeclaration TSTypeLiteral:exit": func(ast.Node) { literalNesting-- },
		"TSTypeLiteral[members.length = 1]": func(n ast.Node) {
			checkMember(n.(*ast.TSTypeLiteral).Members[0], n, nil)
		},
	}
}

package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("array-type", arrayType) }

// arrayTypeIsSimpleType is isSimpleType of array-type.
func arrayTypeIsSimpleType(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.TSTypeReference:
		args, _ := n.TypeArguments.(*ast.TSTypeParameterInstantiation)
		if id, ok := n.TypeName.(*ast.Identifier); ok && id.Name == "Array" {
			if args == nil {
				return true
			}
			if len(args.Params) == 1 {
				return arrayTypeIsSimpleType(args.Params[0])
			}
		} else {
			if args != nil {
				return false
			}
			return arrayTypeIsSimpleType(n.TypeName)
		}
		return false
	}
	switch node.Type() {
	case "Identifier", "TSAnyKeyword", "TSBooleanKeyword", "TSNeverKeyword", "TSNumberKeyword", "TSBigIntKeyword", "TSObjectKeyword", "TSStringKeyword", "TSSymbolKeyword", "TSUnknownKeyword", "TSVoidKeyword", "TSNullKeyword", "TSArrayType", "TSUndefinedKeyword", "TSThisType", "TSQualifiedName":
		return true
	}
	return false
}

// arrayTypeNeedsParentheses is typeNeedsParentheses of array-type.
func arrayTypeNeedsParentheses(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.TSTypeReference:
		return arrayTypeNeedsParentheses(n.TypeName)
	case *ast.Identifier:
		return n.Name == "ReadonlyArray"
	}
	switch node.Type() {
	case "TSUnionType", "TSFunctionType", "TSIntersectionType", "TSTypeOperator", "TSInferType", "TSConstructorType", "TSConditionalType":
		return true
	}
	return false
}

// arrayType ports array-type.
func arrayType(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	defaultOption, _ := options["default"].(string)
	readonlyOption, ok := options["readonly"].(string)
	if !ok {
		readonlyOption = defaultOption
	}
	messageType := func(node ast.Node) string {
		if arrayTypeIsSimpleType(node) {
			return sc.GetText(node)
		}
		return "T"
	}
	return linter.Listeners{
		"TSArrayType": func(n ast.Node) {
			node := n.(*ast.TSArrayType)
			op, isOp := node.Parent.(*ast.TSTypeOperator)
			isReadonly := isOp && op.Operator == "readonly"
			currentOption := defaultOption
			if isReadonly {
				currentOption = readonlyOption
			}
			if currentOption == "array" || (currentOption == "array-simple" && arrayTypeIsSimpleType(node.ElementType)) {
				return
			}
			messageID := "errorStringGenericSimple"
			if currentOption == "generic" {
				messageID = "errorStringGeneric"
			}
			var errorNode ast.Node = node
			className, readonlyPrefix := "Array", ""
			if isReadonly {
				errorNode = node.Parent
				className, readonlyPrefix = "ReadonlyArray", "readonly "
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      errorNode,
				MessageID: messageID,
				Data:      map[string]any{"type": messageType(node.ElementType), "className": className, "readonlyPrefix": readonlyPrefix},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					typeRange := node.ElementType.GetRange()
					errorRange := errorNode.GetRange()
					return linter.Fixes(
						f.ReplaceTextRange(ast.Range{errorRange[0], typeRange[0]}, className+"<"),
						f.ReplaceTextRange(ast.Range{typeRange[1], errorRange[1]}, ">"),
					)
				},
			})
		},
		"TSTypeReference": func(n ast.Node) {
			node := n.(*ast.TSTypeReference)
			id, ok := node.TypeName.(*ast.Identifier)
			if !ok || !(id.Name == "Array" || id.Name == "ReadonlyArray" || id.Name == "Readonly") {
				return
			}
			args, _ := node.TypeArguments.(*ast.TSTypeParameterInstantiation)
			firstIsArray := args != nil && len(args.Params) > 0 && args.Params[0].Type() == "TSArrayType"
			if id.Name == "Readonly" && !firstIsArray {
				return
			}
			for s := sc.GetScope(node); s.Upper != nil; s = s.Upper {
				if _, ok := s.Set[id.Name]; ok {
					return
				}
			}
			isReadonlyWithGenericArrayType := id.Name == "Readonly" && firstIsArray
			isReadonlyArrayType := id.Name == "ReadonlyArray" || isReadonlyWithGenericArrayType
			currentOption := defaultOption
			if isReadonlyArrayType {
				currentOption = readonlyOption
			}
			if currentOption == "generic" {
				return
			}
			readonlyPrefix := ""
			if isReadonlyArrayType {
				readonlyPrefix = "readonly "
			}
			var messageID string
			switch {
			case currentOption == "array" && isReadonlyWithGenericArrayType:
				messageID = "errorStringArrayReadonly"
			case currentOption == "array":
				messageID = "errorStringArray"
			case isReadonlyArrayType && id.Name != "ReadonlyArray":
				messageID = "errorStringArraySimpleReadonly"
			default:
				messageID = "errorStringArraySimple"
			}
			if args == nil {
				return
			}
			if len(args.Params) != 1 || (currentOption == "array-simple" && !arrayTypeIsSimpleType(args.Params[0])) {
				return
			}
			typ := args.Params[0]
			typeParens := arrayTypeNeedsParentheses(typ)
			// A readonly array type as the element type of an array type or
			// the object type of an indexed access type needs parentheses.
			parentParens := false
			if readonlyPrefix != "" {
				switch parent := node.Parent.(type) {
				case *ast.TSArrayType:
					parentParens = true
				case *ast.TSIndexedAccessType:
					parentParens = parent.ObjectType == ast.Node(node)
				}
				parentParens = parentParens && !tsutil.IsParenthesized(node, sc)
			}
			start, end := "", ""
			if parentParens {
				start += "("
			}
			start += readonlyPrefix
			if typeParens {
				start += "("
				end += ")"
			}
			if !isReadonlyWithGenericArrayType {
				end += "[]"
			}
			if parentParens {
				end += ")"
			}
			className := "Array"
			if isReadonlyArrayType {
				className = id.Name
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: messageID,
				Data:      map[string]any{"type": messageType(typ), "className": className, "readonlyPrefix": readonlyPrefix},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					r, tr := node.GetRange(), typ.GetRange()
					return linter.Fixes(
						f.ReplaceTextRange(ast.Range{r[0], tr[0]}, start),
						f.ReplaceTextRange(ast.Range{tr[1], r[1]}, end),
					)
				},
			})
		},
	}
}

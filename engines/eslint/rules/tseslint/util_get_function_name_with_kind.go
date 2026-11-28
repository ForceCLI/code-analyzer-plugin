package tseslint

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// getFunctionNameWithKind ports getFunctionNameWithKind of eslint-utils
// 4.10.1, which @typescript-eslint/utils re-exports. It differs from
// ESLint's ast-utils function: it names functions by the variable,
// assignment target or default export they are assigned to, and, when sc
// is not nil, by the text of a computed key.
func getFunctionNameWithKind(node ast.Node, sc *linter.SourceCode) string {
	parent := node.GetParent()
	if parent == nil {
		return ""
	}
	var tokens []string
	var key ast.Node
	isObjectMethod, isClassMethod, isClassFieldMethod := false, false, false
	static := false
	kind := ""
	switch p := parent.(type) {
	case *ast.Property:
		isObjectMethod = p.Value == node
		key, kind = p.Key, p.Kind
	case *ast.MethodDefinition:
		isClassMethod = p.Value == node
		key, kind, static = p.Key, p.Kind, p.Static
	case *ast.PropertyDefinition:
		isClassFieldMethod = p.Value == node
		key, static = p.Key, p.Static
	}
	if isClassMethod || isClassFieldMethod {
		if static {
			tokens = append(tokens, "static")
		}
		if key.Type() == "PrivateIdentifier" {
			tokens = append(tokens, "private")
		}
	}
	async, generator := astutils.FunctionFlags(node)
	if async {
		tokens = append(tokens, "async")
	}
	if generator {
		tokens = append(tokens, "generator")
	}
	switch {
	case isObjectMethod || isClassMethod:
		switch kind {
		case "constructor":
			return "constructor"
		case "get":
			tokens = append(tokens, "getter")
		case "set":
			tokens = append(tokens, "setter")
		default:
			tokens = append(tokens, "method")
		}
	case isClassFieldMethod:
		tokens = append(tokens, "method")
	default:
		if node.Type() == "ArrowFunctionExpression" {
			tokens = append(tokens, "arrow")
		}
		tokens = append(tokens, "function")
	}
	if isObjectMethod || isClassMethod || isClassFieldMethod {
		if pid, ok := key.(*ast.PrivateIdentifier); ok {
			tokens = append(tokens, "#"+pid.Name)
		} else if name, ok := astutils.GetPropertyName(parent, nil); ok && name != "" {
			tokens = append(tokens, "'"+name+"'")
		} else if sc != nil {
			keyText := sc.GetText(key)
			if !strings.Contains(keyText, "\n") {
				tokens = append(tokens, "["+keyText+"]")
			}
		}
	} else if id, ok := astutils.FunctionID(node).(*ast.Identifier); ok && id != nil {
		tokens = append(tokens, "'"+id.Name+"'")
	} else {
		switch p := parent.(type) {
		case *ast.VariableDeclarator:
			if id, ok := p.ID.(*ast.Identifier); ok {
				tokens = append(tokens, "'"+id.Name+"'")
			}
		case *ast.AssignmentExpression:
			if id, ok := p.Left.(*ast.Identifier); ok {
				tokens = append(tokens, "'"+id.Name+"'")
			}
		case *ast.AssignmentPattern:
			if id, ok := p.Left.(*ast.Identifier); ok {
				tokens = append(tokens, "'"+id.Name+"'")
			}
		case *ast.ExportDefaultDeclaration:
			if p.Declaration == node {
				tokens = append(tokens, "'default'")
			}
		}
	}
	return strings.Join(tokens, " ")
}

package lwc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// undefinedRead is the TypeError JavaScript throws for reading a property
// of undefined, which upstream's rules throw for some nodes.
func undefinedRead(property string) linter.TypeError {
	return linter.TypeError("Cannot read properties of undefined (reading '" + property + "')")
}

// nodeProp returns the child node in an ESTree property of n, or nil when n
// is nil or has no such property.
func nodeProp(n ast.Node, name string) ast.Node {
	if n == nil {
		return nil
	}
	v, _ := n.Prop(name)
	child, _ := v.(ast.Node)
	return child
}

// boolProp returns a boolean ESTree property of n, false when it is absent.
func boolProp(n ast.Node, name string) bool {
	if n == nil {
		return false
	}
	v, _ := n.Prop(name)
	b, _ := v.(bool)
	return b
}

// stringProp returns a string ESTree property of n and whether it is set.
func stringProp(n ast.Node, name string) (string, bool) {
	if n == nil {
		return "", false
	}
	v, _ := n.Prop(name)
	s, ok := v.(string)
	return s, ok
}

// decoratorsOf returns the decorators of a node, or nil.
func decoratorsOf(n ast.Node) []ast.Node {
	if n == nil {
		return nil
	}
	v, _ := n.Prop("decorators")
	d, _ := v.([]ast.Node)
	return d
}

// identifierName returns the name of an Identifier (node.name), or "" and
// false for other nodes.
func identifierName(n ast.Node) (string, bool) {
	if id, ok := n.(*ast.Identifier); ok {
		return id.Name, true
	}
	return "", false
}

// nameProp returns node.name for nodes that have a name (Identifier,
// PrivateIdentifier, JSXIdentifier), and false for others, for which
// upstream reads undefined.
func nameProp(n ast.Node) (string, bool) {
	switch v := n.(type) {
	case *ast.Identifier:
		return v.Name, true
	case *ast.PrivateIdentifier:
		return v.Name, true
	case *ast.JSXIdentifier:
		return v.Name, true
	}
	return "", false
}

// isClassField ports util/isClassField.js.
func isClassField(n ast.Node) bool {
	if n == nil {
		return false
	}
	t := n.Type()
	return t == "ClassProperty" || t == "PropertyDefinition"
}

// isWireDecorator ports isWireDecorator of util/decorator.js.
func isWireDecorator(n ast.Node) bool {
	d, ok := n.(*ast.Decorator)
	if !ok {
		return false
	}
	call, ok := d.Expression.(*ast.CallExpression)
	if !ok {
		return false
	}
	name, ok := identifierName(call.Callee)
	return ok && name == "wire"
}

// isGlobalIdentifier ports util/scope.js: the identifier's reference in
// the scope is unresolved or resolves to a global variable.
func isGlobalIdentifier(identifier ast.Node, s *scope.Scope) bool {
	ref := findReference(s, identifier)
	return ref != nil && (ref.Resolved == nil || ref.Resolved.Scope.Type == scope.TypeGlobal)
}

// findReference returns the reference of the scope whose identifier is the
// node, or nil.
func findReference(s *scope.Scope, identifier ast.Node) *scope.Reference {
	for _, r := range s.References {
		if r.Identifier == identifier {
			return r
		}
	}
	return nil
}

// importedName returns specifier.imported.name of an ImportSpecifier, and
// false when the imported name is a string literal.
func importedName(specifier *ast.ImportSpecifier) (string, bool) {
	return identifierName(specifier.Imported)
}

// isComponent ports util/component.js: the class extends the local name
// of LightningElement imported from the first import declaration of "lwc".
func isComponent(class ast.Node, sc *linter.SourceCode) bool {
	superClass := nodeProp(class, "superClass")
	if superClass == nil {
		return false
	}
	var program *ast.Program
	for _, a := range sc.GetAncestors(class) {
		if p, ok := a.(*ast.Program); ok {
			program = p
			break
		}
	}
	if program == nil {
		return false
	}
	for _, statement := range program.Body {
		decl, ok := statement.(*ast.ImportDeclaration)
		if !ok || !isStringLiteral(decl.Source, "lwc") {
			continue
		}
		for _, s := range decl.Specifiers {
			// Upstream reads imported.name of every specifier and throws
			// for a default or namespace import, which has no imported
			// name; the port skips them while it looks for the import of
			// LightningElement.
			imported := nodeProp(s, "imported")
			if imported == nil {
				continue
			}
			if name, ok := identifierName(imported); !ok || name != "LightningElement" {
				continue
			}
			superName, ok := nameProp(superClass)
			localName, _ := nameProp(nodeProp(s, "local"))
			return ok && superName == localName
		}
		return false
	}
	return false
}

// isStringLiteral reports whether n is a Literal whose value is the string.
func isStringLiteral(n ast.Node, value string) bool {
	lit, ok := n.(*ast.Literal)
	if !ok {
		return false
	}
	s, ok := lit.Value.(string)
	return ok && s == value
}

// literalString returns the value of a string Literal.
func literalString(n ast.Node) (string, bool) {
	lit, ok := n.(*ast.Literal)
	if !ok {
		return "", false
	}
	s, ok := lit.Value.(string)
	return s, ok
}

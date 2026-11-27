package scope

import "github.com/octoberswimmer/skyfire/estree/ast"

// Definition types (eslint-scope's Variable.CatchClause and so on).
const (
	DefCatchClause            = "CatchClause"
	DefParameter              = "Parameter"
	DefFunctionName           = "FunctionName"
	DefClassName              = "ClassName"
	DefVariable               = "Variable"
	DefImportBinding          = "ImportBinding"
	DefImplicitGlobalVariable = "ImplicitGlobalVariable"
	// Definition types of the TypeScript scope manager.
	DefTSEnumName   = "TSEnumName"
	DefTSEnumMember = "TSEnumMemberName"
	DefTSModuleName = "TSModuleName"
	DefType         = "Type"
)

// variableKind is the class that created a variable.
type variableKind int

const (
	// eslintScopeVariable is eslint-scope's Variable, which ESLint also
	// creates for configured globals.
	eslintScopeVariable variableKind = iota
	// tsVariable is the Variable of the TypeScript scope manager.
	tsVariable
	// tsImplicitLibVariable is the ImplicitLibVariable of the TypeScript
	// scope manager: a global from a TypeScript lib.
	tsImplicitLibVariable
)

// Variable is a name declared in a scope (eslint-scope's Variable), with
// the properties that ESLint adds.
type Variable struct {
	Name string
	// Identifiers are the identifier nodes that declare the variable.
	Identifiers []ast.Node
	// References are the references that resolve to the variable.
	References []*Reference
	// Defs are the definitions of the variable, in source order.
	Defs []*Definition
	// Tainted is true when the variable may be changed through a with
	// statement or eval.
	Tainted bool
	// Stack is true when the variable is used only in the function that
	// declares it.
	Stack bool
	// Scope is the scope that holds the variable.
	Scope *Scope

	// EslintUsed is set by ESLint's markVariableAsUsed and by /* exported */
	// comments.
	EslintUsed bool
	// EslintExported is set for names listed in /* exported */ comments.
	EslintExported bool
	// EslintImplicitGlobalSetting is the normalized configured value
	// ("readonly", "writable") of a global from the configuration, or ""
	// when the configuration does not declare the name.
	EslintImplicitGlobalSetting string
	// EslintExplicitGlobal is true when a /* global */ comment declares the
	// name.
	EslintExplicitGlobal bool
	// EslintExplicitGlobalComments are the /* global */ comments that
	// declare the name, or nil.
	EslintExplicitGlobalComments []*ast.Comment
	// Writeable is set for globals from the configuration or from
	// comments, and nil for other variables (undefined in ESLint).
	Writeable *bool

	kind              variableKind
	libType, libValue bool
}

// IsTypeVariable reports whether the variable may be used as a type
// (isTypeVariable of the TypeScript scope manager). It is false for
// variables of eslint-scope and for globals that ESLint adds, which do
// not have the property.
func (v *Variable) IsTypeVariable() bool {
	switch v.kind {
	case tsImplicitLibVariable:
		return v.libType
	case tsVariable:
		if len(v.Defs) == 0 {
			return true
		}
		for _, d := range v.Defs {
			if d.IsTypeDefinition() {
				return true
			}
		}
	}
	return false
}

// IsValueVariable reports whether the variable may be used as a value
// (isValueVariable of the TypeScript scope manager). It is false for
// variables of eslint-scope and for globals that ESLint adds, which do
// not have the property.
func (v *Variable) IsValueVariable() bool {
	switch v.kind {
	case tsImplicitLibVariable:
		return v.libValue
	case tsVariable:
		if len(v.Defs) == 0 {
			return true
		}
		for _, d := range v.Defs {
			if d.IsVariableDefinition() {
				return true
			}
		}
	}
	return false
}

func newVariable(name string, scope *Scope) *Variable {
	return &Variable{Name: name, Stack: true, Scope: scope}
}

// Definition is a declaration of a variable (eslint-scope's Definition
// and ParameterDefinition).
type Definition struct {
	// Type is one of the Def* constants, or "TypeParameter" and the other
	// types of the TypeScript scope manager.
	Type string
	// Name is the identifier node of the declared name. For a catch
	// clause parameter in @babel/eslint-parser's analysis it is the whole
	// parameter pattern.
	Name ast.Node
	// Node is the declaring node: the VariableDeclarator, the function,
	// the class, the CatchClause, the import specifier.
	Node ast.Node
	// Parent is the VariableDeclaration of a Variable definition and the
	// ImportDeclaration of an ImportBinding definition, otherwise nil.
	Parent ast.Node
	// Index is the index of the declarator in its declaration, or of the
	// parameter in the parameter list; -1 when eslint-scope sets null.
	Index int
	// Kind is the declaration kind ("var", "let", "const", "using",
	// "await using") of a Variable definition, otherwise "".
	Kind string
	// Rest is true for a parameter definition of a rest element.
	Rest bool
}

// IsTypeDefinition reports whether the definition declares a type, as the
// definition classes of the TypeScript scope manager set it.
func (d *Definition) IsTypeDefinition() bool {
	switch d.Type {
	case DefClassName, DefImportBinding, DefTSEnumMember, DefTSEnumName, DefTSModuleName, DefType:
		return true
	}
	return false
}

// IsVariableDefinition reports whether the definition declares a value,
// as the definition classes of the TypeScript scope manager set it.
func (d *Definition) IsVariableDefinition() bool {
	return d.Type != DefType
}

func newDefinition(typ string, name, node, parent ast.Node, index int, kind string) *Definition {
	return &Definition{Type: typ, Name: name, Node: node, Parent: parent, Index: index, Kind: kind}
}

func newParameterDefinition(name, node ast.Node, index int, rest bool) *Definition {
	return &Definition{Type: DefParameter, Name: name, Node: node, Index: index, Rest: rest}
}

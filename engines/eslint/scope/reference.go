package scope

import "github.com/octoberswimmer/skyfire/estree/ast"

// Reference flags.
const (
	Read  = 0x1
	Write = 0x2
	RW    = Read | Write
)

// Reference is an occurrence of an identifier that reads or writes a
// variable (eslint-scope's Reference).
type Reference struct {
	// Identifier is the Identifier (or JSXIdentifier) node.
	Identifier ast.Node
	// From is the scope the reference occurs in.
	From *Scope
	// Tainted is true when the reference may be affected by a with
	// statement or eval.
	Tainted bool
	// Resolved is the variable the reference resolves to, or nil.
	Resolved *Variable
	// Flag is Read, Write or RW.
	Flag int
	// WriteExpr is the expression written for a write reference; it is
	// nil for read references and for updates such as x++.
	WriteExpr ast.Node
	// Partial is true when a write reference writes part of the value,
	// as in destructuring.
	Partial bool
	// Init is true when a write reference initializes the variable.
	Init bool

	// IsTypeReference and IsValueReference tell whether the reference
	// may resolve to a type and to a value (TypeScript scope manager).
	// eslint-scope references are value references.
	IsTypeReference  bool
	IsValueReference bool

	maybeImplicitGlobal *implicitGlobalInfo
}

type implicitGlobalInfo struct {
	pattern ast.Node
	node    ast.Node
}

func newReference(ident ast.Node, scope *Scope, flag int, writeExpr ast.Node, maybeImplicitGlobal *implicitGlobalInfo, partial, init bool) *Reference {
	r := &Reference{
		Identifier:          ident,
		From:                scope,
		Flag:                flag,
		IsValueReference:    true,
		maybeImplicitGlobal: maybeImplicitGlobal,
	}
	if r.IsWrite() {
		r.WriteExpr = writeExpr
		r.Partial = partial
		r.Init = init
	}
	return r
}

// Name returns the name of the identifier.
func (r *Reference) Name() string {
	return identifierName(r.Identifier)
}

// IsStatic reports whether the reference is resolved statically.
func (r *Reference) IsStatic() bool {
	return !r.Tainted && r.Resolved != nil && r.Resolved.Scope.IsStatic()
}

// IsWrite reports whether the reference writes the variable.
func (r *Reference) IsWrite() bool { return r.Flag&Write != 0 }

// IsRead reports whether the reference reads the variable.
func (r *Reference) IsRead() bool { return r.Flag&Read != 0 }

// IsReadOnly reports whether the reference only reads the variable.
func (r *Reference) IsReadOnly() bool { return r.Flag == Read }

// IsWriteOnly reports whether the reference only writes the variable.
func (r *Reference) IsWriteOnly() bool { return r.Flag == Write }

// IsReadWrite reports whether the reference reads and writes the
// variable, as in x += 1.
func (r *Reference) IsReadWrite() bool { return r.Flag == RW }

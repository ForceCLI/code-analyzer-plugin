package babel

import (
	"fmt"
	"sort"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// hermesReject returns why hermes-parser 0.25.1 rejects a file that
// skyfire's FlavorBabel parse accepts, or "". The cases were found by
// parsing the same sources with both parsers (testdata/cases/hermes/reject-*
// and the corpora of hermes_test.go):
//
//   - decorators, class static blocks, accessor fields, using and await
//     using declarations;
//   - import attributes (with or assert after the source of an import or
//     export);
//   - string names in import and export specifiers;
//   - await and for await outside every function, including class field
//     initializers at the top level, since hermes-parser has no top-level
//     await;
//   - return outside every function;
//   - identifiers with characters that are not in hermes-parser's
//     identifier tables (Other_ID_Start, Other_ID_Continue and the
//     characters added in Unicode 16).
func hermesReject(program *ast.Program, source string) string {
	r := &hermesRejecter{program: program}
	r.walk(program, 0)
	return r.reason
}

type hermesRejecter struct {
	program *ast.Program
	reason  string
}

func (r *hermesRejecter) reject(n ast.Node, format string, args ...any) {
	if r.reason == "" {
		loc := n.GetLoc().Start
		r.reason = fmt.Sprintf("%s (%d:%d)", fmt.Sprintf(format, args...), loc.Line, loc.Column)
	}
}

// walk visits n; functions is the number of functions around n.
func (r *hermesRejecter) walk(n ast.Node, functions int) {
	if r.reason != "" {
		return
	}
	switch n := n.(type) {
	case *ast.FunctionDeclaration, *ast.FunctionExpression, *ast.ArrowFunctionExpression:
		functions++
	case *ast.Decorator:
		r.reject(n, "unrecognized character '@'")
	case *ast.StaticBlock:
		r.reject(n, "invalid property name - must be a string, number or identifier")
	case *ast.AccessorProperty:
		r.reject(n, "';' expected after class property")
	case *ast.VariableDeclaration:
		if n.Kind == "using" || n.Kind == "await using" {
			r.reject(n, "';' expected")
		}
	case *ast.AwaitExpression:
		if functions == 0 {
			r.reject(n, "';' expected")
		}
	case *ast.ForOfStatement:
		if n.Await && functions == 0 {
			r.reject(n, "'(' expected after 'for'")
		}
	case *ast.ReturnStatement:
		if functions == 0 {
			r.reject(n, "'return' not in a function")
		}
	case *ast.ImportDeclaration:
		r.checkAttributes(n, n.Source, len(n.Attributes))
	case *ast.ExportNamedDeclaration:
		if n.Source != nil {
			r.checkAttributes(n, n.Source, len(n.Attributes))
		}
	case *ast.ExportAllDeclaration:
		r.checkAttributes(n, n.Source, len(n.Attributes))
		if isStringLiteral(n.Exported) {
			r.reject(n.Exported, "'identifier' expected in export clause")
		}
	case *ast.ImportSpecifier:
		if isStringLiteral(n.Imported) {
			r.reject(n.Imported, "'identifier' expected in import specifier")
		}
	case *ast.ExportSpecifier:
		if isStringLiteral(n.Local) {
			r.reject(n.Local, "'identifier' expected in export clause")
		} else if isStringLiteral(n.Exported) {
			r.reject(n.Exported, "'identifier' expected in export clause")
		}
	case *ast.Identifier:
		r.checkName(n, n.Name, false)
	case *ast.PrivateIdentifier:
		r.checkName(n, n.Name, false)
	case *ast.JSXIdentifier:
		r.checkName(n, n.Name, true)
	}
	n.EachChild(func(c ast.Node) {
		r.walk(c, functions)
	})
}

func isStringLiteral(n ast.Node) bool {
	lit, ok := n.(*ast.Literal)
	if !ok {
		return false
	}
	_, ok = lit.Value.(string)
	return ok
}

// checkAttributes rejects an import or export whose source is followed by
// with or assert: hermes-parser reads no import attributes.
func (r *hermesRejecter) checkAttributes(n ast.Node, source ast.Node, attributes int) {
	if attributes > 0 {
		r.reject(n, "';' expected")
		return
	}
	end := source.GetRange()[1]
	tokens := r.program.Tokens
	i := sort.Search(len(tokens), func(i int) bool { return tokens[i].Range[0] >= end })
	if i < len(tokens) && tokens[i].Range[1] <= n.GetRange()[1] && (tokens[i].Value == "with" || tokens[i].Value == "assert") {
		r.reject(n, "';' expected")
	}
}

// checkName rejects a name with a character that hermes-parser does not
// read as part of an identifier. jsx allows the "-" of JSX names.
func (r *hermesRejecter) checkName(n ast.Node, name string, jsx bool) {
	for i, ch := range name {
		if ch < 0x80 || jsx && ch == '-' {
			continue
		}
		bad := hermesNotIDPart
		if i == 0 {
			bad = hermesNotIDStart
		}
		if hermesInRanges(bad, ch) {
			r.reject(n, "unrecognized Unicode character \\u%x", ch)
			return
		}
	}
}

func hermesInRanges(ranges [][2]rune, ch rune) bool {
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i][1] >= ch })
	return i < len(ranges) && ranges[i][0] <= ch
}

// hermesNotIDStart and hermesNotIDPart are the characters that
// JavaScript (Unicode 16, as Node.js has it) allows at the start and in the
// rest of an identifier and hermes-parser 0.25.1 does not, found by parsing
// "var <c>;" and "var a<c>;" for every code point, escaped and unescaped
// (the results are the same).
var hermesNotIDStart = [][2]rune{
	{0x1885, 0x1886}, {0x2118, 0x2118}, {0x212e, 0x212e}, {0x309b, 0x309c}, {0x10d4a, 0x10d65},
	{0x10d6f, 0x10d85}, {0x10ec2, 0x10ec4}, {0x11380, 0x11389}, {0x1138b, 0x1138b}, {0x1138e, 0x1138e},
	{0x11390, 0x113b5}, {0x113b7, 0x113b7}, {0x113d1, 0x113d1}, {0x113d3, 0x113d3}, {0x11bc0, 0x11be0},
	{0x13460, 0x143fa}, {0x1e5d0, 0x1e5ed}, {0x1e5f0, 0x1e5f0},
}

var hermesNotIDPart = [][2]rune{
	{0xb7, 0xb7}, {0x387, 0x387}, {0x897, 0x897}, {0x1369, 0x1371}, {0x19da, 0x19da},
	{0x2118, 0x2118}, {0x212e, 0x212e}, {0x309b, 0x309c}, {0x30fb, 0x30fb}, {0xff65, 0xff65},
	{0x10d40, 0x10d65}, {0x10d69, 0x10d6d}, {0x10d6f, 0x10d85}, {0x10ec2, 0x10ec4}, {0x10efc, 0x10efc},
	{0x11380, 0x11389}, {0x1138b, 0x1138b}, {0x1138e, 0x1138e}, {0x11390, 0x113b5}, {0x113b7, 0x113c0},
	{0x113c2, 0x113c2}, {0x113c5, 0x113c5}, {0x113c7, 0x113ca}, {0x113cc, 0x113d3}, {0x113e1, 0x113e2},
	{0x116d0, 0x116e3}, {0x11bc0, 0x11be0}, {0x11bf0, 0x11bf9}, {0x11f5a, 0x11f5a}, {0x13460, 0x143fa},
	{0x1ccf0, 0x1ccf9}, {0x1e5d0, 0x1e5fa},
}

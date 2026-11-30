package typeutil

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Specifier is a TypeOrValueSpecifier of type-utils: a type name, or an
// object with from "file" (and an optional path), "lib" or "package" (and
// a package).
type Specifier struct {
	// Name is set for a string specifier.
	Name    string
	From    string
	Names   []string
	Path    *string
	Package string
}

// ParseSpecifiers reads a list of specifiers from rule options, as the
// options' schema allows them.
func ParseSpecifiers(value any) []Specifier {
	list, _ := value.([]any)
	var specs []Specifier
	for _, item := range list {
		switch v := item.(type) {
		case string:
			specs = append(specs, Specifier{Name: v})
		case map[string]any:
			spec := Specifier{}
			spec.From, _ = v["from"].(string)
			switch name := v["name"].(type) {
			case string:
				spec.Names = []string{name}
			case []any:
				for _, n := range name {
					if s, ok := n.(string); ok {
						spec.Names = append(spec.Names, s)
					}
				}
			}
			if path, ok := v["path"].(string); ok {
				spec.Path = &path
			}
			spec.Package, _ = v["package"].(string)
			specs = append(specs, spec)
		}
	}
	return specs
}

func (s Specifier) isString() bool { return s.From == "" }

// specifierNameMatches is type-utils's specifierNameMatches.
func specifierNameMatches(t *tsapi.Type, names []string) bool {
	symbol := AliasSymbol(t)
	if symbol == nil {
		symbol = t.Symbol()
	}
	intrinsic := IntrinsicName(t)
	for _, name := range names {
		if symbol != nil && symbol.Name == name {
			return true
		}
		if intrinsic != "" && intrinsic == name {
			return true
		}
	}
	return false
}

func declarationsOf(t *tsapi.Type) []*tsapi.Node {
	symbol := t.Symbol()
	if symbol == nil {
		symbol = AliasSymbol(t)
	}
	if symbol == nil {
		return nil
	}
	return symbol.Declarations
}

// TypeMatchesSpecifier is type-utils's typeMatchesSpecifier.
func TypeMatchesSpecifier(program *tsapi.Program, t *tsapi.Type, spec Specifier) bool {
	if t.Flags()&tsapi.TypeFlagsUnion != 0 {
		for _, part := range t.Types() {
			if !TypeMatchesSpecifier(program, part, spec) {
				return false
			}
		}
		return true
	}
	if wholeTypeMatches(program, t, spec) {
		return true
	}
	if t.Flags()&tsapi.TypeFlagsIntersection != 0 {
		for _, part := range IntersectionConstituents(t) {
			if TypeMatchesSpecifier(program, part, spec) {
				return true
			}
		}
	}
	return false
}

func wholeTypeMatches(program *tsapi.Program, t *tsapi.Type, spec Specifier) bool {
	if IsIntrinsicErrorType(t) {
		return false
	}
	if spec.isString() {
		return specifierNameMatches(t, []string{spec.Name})
	}
	if !specifierNameMatches(t, spec.Names) {
		return false
	}
	declarations := declarationsOf(t)
	switch spec.From {
	case "file":
		return typeDeclaredInFile(spec.Path, declarations, program)
	case "lib":
		if len(declarations) == 0 {
			return true
		}
		for _, d := range declarations {
			if program.IsSourceFileDefaultLibrary(tsapi.SourceFileOfNode(d)) {
				return true
			}
		}
		return false
	case "package":
		return typeDeclaredInPackageDeclarationFile(spec.Package, declarations, program)
	}
	return false
}

// TypeMatchesSomeSpecifier is type-utils's typeMatchesSomeSpecifier.
func TypeMatchesSomeSpecifier(program *tsapi.Program, t *tsapi.Type, specs []Specifier) bool {
	for _, spec := range specs {
		if TypeMatchesSpecifier(program, t, spec) {
			return true
		}
	}
	return false
}

func staticName(node ast.Node) (string, bool) {
	switch n := node.(type) {
	case *ast.Identifier:
		return n.Name, true
	case *ast.JSXIdentifier:
		return n.Name, true
	case *ast.PrivateIdentifier:
		return n.Name, true
	case *ast.Literal:
		if s, ok := n.Value.(string); ok {
			return s, true
		}
	}
	return "", false
}

// ValueMatchesSomeSpecifier is type-utils's valueMatchesSomeSpecifier.
func ValueMatchesSomeSpecifier(program *tsapi.Program, node ast.Node, specs []Specifier, t *tsapi.Type) bool {
	name, ok := staticName(node)
	if !ok || name == "" {
		return false
	}
	for _, spec := range specs {
		if spec.isString() {
			if spec.Name == name {
				return true
			}
			continue
		}
		if !slices.Contains(spec.Names, name) {
			continue
		}
		if spec.From == "package" {
			if typeDeclaredInPackageDeclarationFile(spec.Package, declarationsOf(t), program) {
				return true
			}
			continue
		}
		return true
	}
	return false
}

// typeDeclaredInFile is type-utils's typeDeclaredInFile. File names are
// compared as typescript-estree's getCanonicalFileName does on a file
// system with case-sensitive names.
func typeDeclaredInFile(relativePath *string, declarations []*tsapi.Node, program *tsapi.Program) bool {
	cwd := program.CurrentDirectory()
	if relativePath == nil {
		for _, d := range declarations {
			if strings.HasPrefix(tsapi.SourceFileOfNode(d).FileName(), cwd) {
				return true
			}
		}
		return false
	}
	absolute := filepath.ToSlash(filepath.Join(cwd, *relativePath))
	for _, d := range declarations {
		if tsapi.SourceFileOfNode(d).FileName() == absolute {
			return true
		}
	}
	return false
}

func findParentModuleDeclaration(node *tsapi.Node) *tsapi.Node {
	for ; node != nil; node = node.Parent {
		switch node.Kind {
		case tsapi.KindModuleDeclaration:
			// "namespace x {...}" is not a module.
			if node.AsModuleDeclaration().Keyword == tsapi.KindNamespaceKeyword {
				continue
			}
			if node.Name().Kind == tsapi.KindStringLiteral {
				return node
			}
			return nil
		case tsapi.KindSourceFile:
			return nil
		}
	}
	return nil
}

var scopedPackage = regexp.MustCompile(`^@([^/]+)/`)

// typeDeclaredInPackageDeclarationFile is type-utils's
// typeDeclaredInPackageDeclarationFile. TypeScript 5 records the package
// name of each file that module resolution finds in a package
// (program.sourceFileToPackageName); TypeScript 7 does not, so the port
// takes the package folder that follows the last node_modules folder of
// the file's path.
func typeDeclaredInPackageDeclarationFile(packageName string, declarations []*tsapi.Node, program *tsapi.Program) bool {
	for _, d := range declarations {
		if m := findParentModuleDeclaration(d); m != nil && m.Name().Text() == packageName {
			return true
		}
	}
	typesPackageName := scopedPackage.ReplaceAllString(packageName, "${1}__")
	// An invalid pattern throws, as new RegExp does upstream.
	matcher := jsregex.MustNew(packageName+"|"+typesPackageName, "")
	for _, d := range declarations {
		file := tsapi.SourceFileOfNode(d)
		name := packageNameOfPath(file.FileName())
		if name == "" {
			continue
		}
		if ok, _ := matcher.Test(jsregex.TextFromString(name)); ok && program.IsSourceFileFromExternalLibrary(file) {
			return true
		}
	}
	return false
}

func packageNameOfPath(path string) string {
	i := strings.LastIndex(path, "/node_modules/")
	if i < 0 {
		return ""
	}
	parts := strings.Split(path[i+len("/node_modules/"):], "/")
	if len(parts) >= 2 && strings.HasPrefix(parts[0], "@") {
		return parts[0] + "/" + parts[1]
	}
	if len(parts) >= 2 {
		return parts[0]
	}
	return ""
}

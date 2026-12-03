package typeutil

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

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

// symbolOf is the symbol a specifier's source is checked with: the type's
// symbol, or its alias symbol.
func symbolOf(t *tsapi.Type) *tsapi.Symbol {
	if symbol := t.Symbol(); symbol != nil {
		return symbol
	}
	return AliasSymbol(t)
}

// TypeMatchesSpecifier is type-utils's typeMatchesSpecifier.
func TypeMatchesSpecifier(program *tsapi.Program, c *tsapi.Checker, t *tsapi.Type, spec Specifier) bool {
	if t.Flags()&tsapi.TypeFlagsUnion != 0 {
		for _, part := range t.Types() {
			if !TypeMatchesSpecifier(program, c, part, spec) {
				return false
			}
		}
		return true
	}
	if wholeTypeMatches(program, c, t, spec) {
		return true
	}
	if t.Flags()&tsapi.TypeFlagsIntersection != 0 {
		for _, part := range IntersectionConstituents(t) {
			if TypeMatchesSpecifier(program, c, part, spec) {
				return true
			}
		}
	}
	return false
}

func wholeTypeMatches(program *tsapi.Program, c *tsapi.Checker, t *tsapi.Type, spec Specifier) bool {
	if IsIntrinsicErrorType(t) {
		return false
	}
	if spec.isString() {
		return specifierNameMatches(t, []string{spec.Name})
	}
	if !specifierNameMatches(t, spec.Names) {
		return false
	}
	return specifierSourceMatches(program, c, spec, symbolOf(t))
}

// specifierSourceMatches is type-utils's specifierSourceMatches: whether a
// symbol is declared where an object specifier's from (file, lib or
// package) says.
func specifierSourceMatches(program *tsapi.Program, c *tsapi.Checker, spec Specifier, symbol *tsapi.Symbol) bool {
	var declarations []*tsapi.Node
	if symbol != nil {
		declarations = symbol.Declarations
	}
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
		return typeDeclaredInPackageDeclarationFile(program, c, spec.Package, symbol, declarations)
	}
	return false
}

// TypeMatchesSomeSpecifier is type-utils's typeMatchesSomeSpecifier.
func TypeMatchesSomeSpecifier(program *tsapi.Program, c *tsapi.Checker, t *tsapi.Type, specs []Specifier) bool {
	for _, spec := range specs {
		if TypeMatchesSpecifier(program, c, t, spec) {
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
func ValueMatchesSomeSpecifier(program *tsapi.Program, c *tsapi.Checker, node ast.Node, specs []Specifier, t *tsapi.Type) bool {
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
			symbol := symbolOf(t)
			var declarations []*tsapi.Node
			if symbol != nil {
				declarations = symbol.Declarations
			}
			if typeDeclaredInPackageDeclarationFile(program, c, spec.Package, symbol, declarations) {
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
			// "namespace x {...}" and "global {...}" are not modules.
			if keyword := node.AsModuleDeclaration().Keyword; keyword == tsapi.KindNamespaceKeyword || keyword == tsapi.KindGlobalKeyword {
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
// typeDeclaredInPackageDeclarationFile: the symbol is declared in a
// `declare module "<package>"`, in a declaration file of the package (or
// of its @types package), or exported from a `declare module "<package>"`.
func typeDeclaredInPackageDeclarationFile(program *tsapi.Program, c *tsapi.Checker, packageName string, symbol *tsapi.Symbol, declarations []*tsapi.Node) bool {
	for _, d := range declarations {
		if m := findParentModuleDeclaration(d); m != nil && m.Name().Text() == packageName {
			return true
		}
	}
	return typeDeclaredInDeclarationFile(program, packageName, declarations) || typeExportedFromDeclareModule(c, packageName, symbol)
}

func typeExportedFromDeclareModule(c *tsapi.Checker, packageName string, symbol *tsapi.Symbol) bool {
	if symbol == nil {
		return false
	}
	moduleSymbol := c.ResolveName(`"`+packageName+`"`, nil, tsapi.SymbolFlagsValueModule, false)
	if moduleSymbol == nil {
		return false
	}
	for _, exported := range c.GetExportsOfModule(moduleSymbol) {
		if exported.Flags&tsapi.SymbolFlagsAlias != 0 {
			exported = c.GetAliasedSymbol(exported)
		}
		if exported == symbol {
			return true
		}
	}
	return false
}

// pathIsInPackage reports whether a path within packages is the package
// or a file in it, comparing whole path components: semver covers semver
// and semver/classes/semver.d.ts but not semver-compare.
func pathIsInPackage(packagePath, packageName string) bool {
	return packagePath == packageName || strings.HasPrefix(packagePath, packageName+"/")
}

// typeDeclaredInDeclarationFile compares the package id name of each
// declaration file from an external library (the package name followed by
// the file's path in the package) with the package and its @types package.
// TypeScript 5 records the package id names of the files that module
// resolution finds in a package with a version
// (program.sourceFileToPackageName); TypeScript 7 does not, so the port
// takes the path that follows the file's last node_modules folder, as
// TypeScript 5 records it, and otherwise the name of the nearest
// package.json with a name, as upstream does for files TypeScript 5 does
// not record.
func typeDeclaredInDeclarationFile(program *tsapi.Program, packageName string, declarations []*tsapi.Node) bool {
	typesPackageName := scopedPackage.ReplaceAllString(packageName, "${1}__")
	for _, d := range declarations {
		file := tsapi.SourceFileOfNode(d)
		if !program.IsSourceFileFromExternalLibrary(file) {
			continue
		}
		packageIDName, ok := packageIDNameOfPath(file.FileName())
		if !ok {
			continue
		}
		if pathIsInPackage(packageIDName, packageName) || pathIsInPackage(strings.TrimPrefix(packageIDName, "@types/"), typesPackageName) {
			return true
		}
	}
	return false
}

func packageIDNameOfPath(fileName string) (string, bool) {
	if i := strings.LastIndex(fileName, "/node_modules/"); i >= 0 {
		return fileName[i+len("/node_modules/"):], true
	}
	return resolvePackageIDName(fileName)
}

// resolvePackageIDName is the name of the nearest package.json with a name
// field above the file, followed by the file's path from that folder.
func resolvePackageIDName(fileName string) (string, bool) {
	root, ok := findPackageRoot(path.Dir(fileName))
	if !ok {
		return "", false
	}
	return root.name + fileName[len(root.directory):], true
}

type packageRoot struct {
	directory, name string
}

var packageRoots sync.Map // directory -> *packageRoot (nil when there is none)

func findPackageRoot(directory string) (packageRoot, bool) {
	if cached, ok := packageRoots.Load(directory); ok {
		root := cached.(*packageRoot)
		if root == nil {
			return packageRoot{}, false
		}
		return *root, true
	}
	var root *packageRoot
	if name := packageJSONName(directory); name != "" {
		root = &packageRoot{directory: directory, name: name}
	} else if parent := path.Dir(directory); parent != directory {
		if found, ok := findPackageRoot(parent); ok {
			root = &found
		}
	}
	packageRoots.Store(directory, root)
	if root == nil {
		return packageRoot{}, false
	}
	return *root, true
}

func packageJSONName(directory string) string {
	data, err := os.ReadFile(filepath.FromSlash(path.Join(directory, "package.json")))
	if err != nil {
		return ""
	}
	var config struct {
		Name any `json:"name"`
	}
	if json.Unmarshal(data, &config) != nil {
		return ""
	}
	name, _ := config.Name.(string)
	return name
}

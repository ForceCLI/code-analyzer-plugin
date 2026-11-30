package typeutil

import "github.com/microsoft/typescript-go/pkg/tsapi"

// IsTypeOnlyImportOrExportDeclaration is TypeScript's
// isTypeOnlyImportOrExportDeclaration: an import or export specifier,
// import clause, namespace import, import-equals declaration or namespace
// export that is type-only, or `export type * from`.
func IsTypeOnlyImportOrExportDeclaration(node *tsapi.Node) bool {
	switch node.Kind {
	case tsapi.KindImportSpecifier, tsapi.KindExportSpecifier:
		return node.IsTypeOnly() || node.Parent.Parent.IsTypeOnly()
	case tsapi.KindNamespaceImport, tsapi.KindNamespaceExport:
		return node.Parent.IsTypeOnly()
	case tsapi.KindImportClause, tsapi.KindImportEqualsDeclaration:
		return node.IsTypeOnly()
	case tsapi.KindExportDeclaration:
		d := node.AsExportDeclaration()
		return d.IsTypeOnly && d.ModuleSpecifier != nil && d.ExportClause == nil
	}
	return false
}

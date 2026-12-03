package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("adjacent-overload-signatures", adjacentOverloadSignatures) }

// overloadMethod is the name and kind of a member that
// adjacent-overload-signatures compares. static is "true", "false" or ""
// for a member without the property.
type overloadMethod struct {
	name          string
	nameType      tsutil.MemberNameType
	callSignature bool
	static        string
}

type adjacentOverloadSignaturesOptions struct {
	IgnoreAccessors bool `json:"ignoreAccessors"`
}

// adjacentOverloadSignatures ports adjacent-overload-signatures.
func adjacentOverloadSignatures(ctx *linter.RuleContext) linter.Listeners {
	var options adjacentOverloadSignaturesOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	var getMemberMethod func(member ast.Node) *overloadMethod
	getMemberMethod = func(member ast.Node) *overloadMethod {
		switch m := member.(type) {
		case *ast.ExportDefaultDeclaration:
			if m.Declaration == nil {
				return nil
			}
			return getMemberMethod(m.Declaration)
		case *ast.ExportNamedDeclaration:
			if m.Declaration == nil {
				return nil
			}
			return getMemberMethod(m.Declaration)
		case *ast.TSDeclareFunction, *ast.FunctionDeclaration:
			id, ok := nodeProp(m, "id").(*ast.Identifier)
			if !ok {
				return nil
			}
			return &overloadMethod{name: id.Name, nameType: tsutil.MemberNameNormal}
		case *ast.TSMethodSignature, *ast.MethodDefinition:
			// Getters and setters cannot be overloaded.
			if options.IgnoreAccessors {
				if kind := stringProp(m, "kind"); kind == "get" || kind == "set" {
					return nil
				}
			}
			name, nameType := tsutil.GetNameFromMember(m, ctx.SourceCode)
			static := ""
			if v, ok := boolPropOK(m, "static"); ok {
				static = "false"
				if v {
					static = "true"
				}
			}
			return &overloadMethod{name: name, nameType: nameType, static: static}
		case *ast.TSCallSignatureDeclaration:
			return &overloadMethod{name: "call", nameType: tsutil.MemberNameNormal, callSignature: true}
		case *ast.TSConstructSignatureDeclaration:
			return &overloadMethod{name: "new", nameType: tsutil.MemberNameNormal}
		}
		return nil
	}
	isSameMethod := func(a, b *overloadMethod) bool {
		return b != nil && a.name == b.name && a.static == b.static && a.callSignature == b.callSignature && a.nameType == b.nameType
	}
	check := func(node ast.Node) {
		var members []ast.Node
		if lit, ok := node.(*ast.TSTypeLiteral); ok {
			members = lit.Members
		} else {
			members = nodesProp(node, "body")
		}
		var lastMethod *overloadMethod
		var seen []*overloadMethod
		for _, member := range members {
			method := getMemberMethod(member)
			if method == nil {
				lastMethod = nil
				continue
			}
			index := -1
			for i, s := range seen {
				if isSameMethod(method, s) {
					index = i
					break
				}
			}
			if index > -1 && !isSameMethod(method, lastMethod) {
				name := method.name
				if method.static == "true" {
					name = "static " + name
				}
				ctx.Report(linter.ReportDescriptor{Node: member, MessageID: "adjacentSignature", Data: map[string]any{"name": name}})
			} else if index == -1 {
				seen = append(seen, method)
			}
			lastMethod = method
		}
	}
	return linter.Listeners{
		"BlockStatement":  check,
		"ClassBody":       check,
		"Program":         check,
		"TSInterfaceBody": check,
		"TSModuleBlock":   check,
		"TSTypeLiteral":   check,
	}
}

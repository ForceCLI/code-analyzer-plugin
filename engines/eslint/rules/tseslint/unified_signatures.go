package tseslint

import (
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("unified-signatures", unifiedSignatures) }

type unifiedSignaturesScope struct {
	keys           []string
	overloads      map[string][]ast.Node
	parent         ast.Node
	typeParameters ast.Node
}

type unifiedSignaturesFailure struct {
	only2 bool
	kind  string
	// single-parameter-difference
	p0, p1 ast.Node
	// extra-parameter
	extraParameter, otherSignature ast.Node
	// all-parameters-are-same
	signature0, signature1 ast.Node
}

// unifiedSignatures ports unified-signatures.
func unifiedSignatures(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	ignoreDifferentlyNamedParameters, _ := options["ignoreDifferentlyNamedParameters"].(bool)
	ignoreOverloadsWithDifferentJSDoc, _ := options["ignoreOverloadsWithDifferentJSDoc"].(bool)
	sc := ctx.SourceCode

	failureStringStart := func(otherLine int) string {
		overloads := "These overloads"
		if otherLine > 0 {
			overloads = "This overload and the one on line " + strconv.Itoa(otherLine)
		}
		return overloads + " can be combined into one signature"
	}
	isTSParameterProperty := func(node ast.Node) bool { return node.Type() == "TSParameterProperty" }
	getParameterTypeAnnotation := func(parameter ast.Node) ast.Node {
		if isTSParameterProperty(parameter) {
			parameter = nodeProp(parameter, "parameter")
		}
		return nodeProp(nodeProp(parameter, "typeAnnotation"), "typeAnnotation")
	}
	typesAreEqual := func(a, b ast.Node) bool {
		return a == b || (a != nil && b != nil && sc.GetText(a) == sc.GetText(b))
	}
	var getUnionMembers func(t ast.Node) []ast.Node
	getUnionMembers = func(t ast.Node) []ast.Node {
		if u, ok := t.(*ast.TSUnionType); ok {
			var out []ast.Node
			for _, member := range u.Types {
				out = append(out, getUnionMembers(member)...)
			}
			return out
		}
		return []ast.Node{t}
	}
	getUnionMemberText := func(t ast.Node) string {
		text := sc.GetText(t)
		switch t.Type() {
		case "TSConditionalType", "TSConstructorType", "TSFunctionType":
			return "(" + text + ")"
		}
		return text
	}
	getUnifiedTypeText := func(type0, type1 ast.Node) string {
		if type0 == nil || type1 == nil {
			if type0 == nil {
				type0 = type1
			}
			return getUnionMemberText(type0)
		}
		var unique []ast.Node
		for _, member := range append(getUnionMembers(type0), getUnionMembers(type1)...) {
			found := false
			for _, other := range unique {
				if typesAreEqual(other, member) {
					found = true
					break
				}
			}
			if !found {
				unique = append(unique, member)
			}
		}
		texts := make([]string, len(unique))
		for i, member := range unique {
			texts[i] = getUnionMemberText(member)
		}
		return strings.Join(texts, " | ")
	}
	isThisParam := func(param ast.Node) bool {
		id, ok := param.(*ast.Identifier)
		return ok && id.Name == "this"
	}
	isThisVoidParam := func(param ast.Node) bool {
		if !isThisParam(param) {
			return false
		}
		t := nodeProp(nodeProp(param, "typeAnnotation"), "typeAnnotation")
		return t != nil && t.Type() == "TSVoidKeyword"
	}
	optionalOf := func(p ast.Node) bool {
		if isTSParameterProperty(p) {
			return boolProp(nodeProp(p, "parameter"), "optional")
		}
		return boolProp(p, "optional")
	}
	parametersHaveEqualSigils := func(a, b ast.Node) bool {
		return (a.Type() == "RestElement") == (b.Type() == "RestElement") && optionalOf(a) == optionalOf(b)
	}
	parametersAreEqual := func(a, b ast.Node) bool {
		return parametersHaveEqualSigils(a, b) && typesAreEqual(getParameterTypeAnnotation(a), getParameterTypeAnnotation(b))
	}
	parameterMayBeMissing := func(p ast.Node) bool {
		return p.Type() == "RestElement" || optionalOf(p)
	}
	nodesAreEqual := func(a, b []ast.Node, eq func(a, b ast.Node) bool) bool {
		if len(a) != len(b) {
			return false
		}
		for i := range a {
			if !eq(a[i], b[i]) {
				return false
			}
		}
		return true
	}
	var getStaticParameterName func(param ast.Node) (string, bool)
	getStaticParameterName = func(param ast.Node) (string, bool) {
		switch p := param.(type) {
		case *ast.Identifier:
			return p.Name, true
		case *ast.RestElement:
			return getStaticParameterName(p.Argument)
		}
		return "", false
	}
	getBlockCommentForNode := func(node ast.Node) (string, bool) {
		comments := sc.GetCommentsBefore(node)
		for i := len(comments) - 1; i >= 0; i-- {
			if comments[i].Type == "Block" {
				return comments[i].Value, true
			}
		}
		return "", false
	}
	typeParametersAreEqual := func(a, b ast.Node) bool {
		an, bn := nodeProp(a, "name"), nodeProp(b, "name")
		if identifierName(an) != identifierName(bn) {
			return false
		}
		ac, bc := nodeProp(a, "constraint"), nodeProp(b, "constraint")
		return ac == bc || (ac != nil && bc != nil && ac.Type() == bc.Type())
	}
	signatureUsesTypeParameter := func(sig ast.Node, isTypeParameter func(string) bool) bool {
		var typeContainsTypeParameter func(t ast.Node) bool
		typeContainsTypeParameter = func(t ast.Node) bool {
			if t == nil {
				return false
			}
			if ref, ok := t.(*ast.TSTypeReference); ok {
				if id, ok := ref.TypeName.(*ast.Identifier); ok && isTypeParameter(id.Name) {
					return true
				}
			}
			next := nodeProp(t, "typeAnnotation")
			if next == nil {
				next = nodeProp(t, "elementType")
			}
			return typeContainsTypeParameter(next)
		}
		for _, p := range nodesProp(sig, "params") {
			if isTSParameterProperty(p) {
				p = nodeProp(p, "parameter")
			}
			if typeContainsTypeParameter(nodeProp(p, "typeAnnotation")) {
				return true
			}
		}
		return false
	}
	signaturesCanBeUnified := func(a, b ast.Node, isTypeParameter func(string) bool) bool {
		aParams, bParams := nodesProp(a, "params"), nodesProp(b, "params")
		if ignoreDifferentlyNamedParameters {
			for i := 0; i < len(aParams) && i < len(bParams); i++ {
				if aParams[i].Type() == bParams[i].Type() {
					an, aok := getStaticParameterName(aParams[i])
					bn, bok := getStaticParameterName(bParams[i])
					if an != bn || aok != bok {
						return false
					}
				}
			}
		}
		if ignoreOverloadsWithDifferentJSDoc {
			ac, aok := getBlockCommentForNode(unifiedSignaturesCommentTargetNode(a))
			bc, bok := getBlockCommentForNode(unifiedSignaturesCommentTargetNode(b))
			if ac != bc || aok != bok {
				return false
			}
		}
		aTypeParameters, bTypeParameters := nodeProp(a, "typeParameters"), nodeProp(b, "typeParameters")
		typeParametersEqual := aTypeParameters == nil && bTypeParameters == nil
		if aTypeParameters != nil && bTypeParameters != nil {
			typeParametersEqual = nodesAreEqual(nodesProp(aTypeParameters, "params"), nodesProp(bTypeParameters, "params"), typeParametersAreEqual)
		}
		return typesAreEqual(nodeProp(nodeProp(a, "returnType"), "typeAnnotation"), nodeProp(nodeProp(b, "returnType"), "typeAnnotation")) &&
			typeParametersEqual &&
			signatureUsesTypeParameter(a, isTypeParameter) == signatureUsesTypeParameter(b, isTypeParameter)
	}
	signaturesHaveSameAmountOfParameters := func(signature0, signature1 ast.Node) *unifiedSignaturesFailure {
		types1, types2 := nodesProp(signature0, "params"), nodesProp(signature1, "params")
		if len(types1) > 0 && isThisVoidParam(types1[0]) || len(types2) > 0 && isThisVoidParam(types2[0]) {
			return nil
		}
		index := -1
		for i := 0; i < len(types1) && i < len(types2); i++ {
			if !parametersAreEqual(types1[i], types2[i]) {
				index = i
				break
			}
		}
		if index == -1 {
			return &unifiedSignaturesFailure{kind: "all-parameters-are-same", signature0: signature0, signature1: signature1}
		}
		if !nodesAreEqual(types1[index+1:], types2[index+1:], parametersAreEqual) {
			return nil
		}
		a, b := types1[index], types2[index]
		if parametersHaveEqualSigils(a, b) && a.Type() != "RestElement" {
			return &unifiedSignaturesFailure{kind: "single-parameter-difference", p0: a, p1: b}
		}
		return nil
	}
	signaturesDifferByOptionalOrRestParameter := func(a, b ast.Node) *unifiedSignaturesFailure {
		sig1, sig2 := nodesProp(a, "params"), nodesProp(b, "params")
		minLength := min(len(sig1), len(sig2))
		longer, shorter, shorterSig := sig1, sig2, b
		if len(sig1) < len(sig2) {
			longer, shorter, shorterSig = sig2, sig1, a
		}
		var first1, first2 ast.Node
		if len(sig1) > 0 {
			first1 = sig1[0]
		}
		if len(sig2) > 0 {
			first2 = sig2[0]
		}
		if isThisParam(first1) != isThisParam(first2) {
			return nil
		}
		if isThisVoidParam(first1) || isThisVoidParam(first2) {
			return nil
		}
		for i := minLength + 1; i < len(longer); i++ {
			if !parameterMayBeMissing(longer[i]) {
				return nil
			}
		}
		for i := 0; i < minLength; i++ {
			if !typesAreEqual(getParameterTypeAnnotation(sig1[i]), getParameterTypeAnnotation(sig2[i])) {
				return nil
			}
		}
		if minLength > 0 && shorter[minLength-1].Type() == "RestElement" {
			return nil
		}
		return &unifiedSignaturesFailure{kind: "extra-parameter", extraParameter: longer[len(longer)-1], otherSignature: shorterSig}
	}
	compareSignatures := func(a, b ast.Node, isTypeParameter func(string) bool) *unifiedSignaturesFailure {
		if !signaturesCanBeUnified(a, b, isTypeParameter) {
			return nil
		}
		if len(nodesProp(a, "params")) == len(nodesProp(b, "params")) {
			return signaturesHaveSameAmountOfParameters(a, b)
		}
		return signaturesDifferByOptionalOrRestParameter(a, b)
	}
	addFailures := func(failures []*unifiedSignaturesFailure) {
		for _, f := range failures {
			switch f.kind {
			case "single-parameter-difference":
				line := 0
				if !f.only2 {
					line = f.p0.GetLoc().Start.Line
				}
				ctx.Report(linter.ReportDescriptor{
					Loc:       linter.LocOf(f.p1.GetLoc()),
					Node:      f.p1,
					MessageID: "singleParameterDifference",
					Data: map[string]any{
						"failureStringStart": failureStringStart(line),
						"types":              getUnifiedTypeText(getParameterTypeAnnotation(f.p0), getParameterTypeAnnotation(f.p1)),
					},
				})
			case "extra-parameter":
				line := 0
				if !f.only2 {
					line = f.otherSignature.GetLoc().Start.Line
				}
				messageID := "omittingSingleParameter"
				if f.extraParameter.Type() == "RestElement" {
					messageID = "omittingRestParameter"
				}
				ctx.Report(linter.ReportDescriptor{
					Loc:       linter.LocOf(f.extraParameter.GetLoc()),
					Node:      f.extraParameter,
					MessageID: messageID,
					Data:      map[string]any{"failureStringStart": failureStringStart(line)},
				})
			case "all-parameters-are-same":
				line := 0
				if !f.only2 {
					line = f.signature0.GetLoc().Start.Line
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      f.signature1,
					MessageID: "allParametersAreSame",
					Data:      map[string]any{"failureStringStart": failureStringStart(line)},
				})
			}
		}
	}
	checkOverloads := func(s *unifiedSignaturesScope) []*unifiedSignaturesFailure {
		names := map[string]bool{}
		if s.typeParameters != nil {
			for _, t := range nodesProp(s.typeParameters, "params") {
				names[identifierName(nodeProp(t, "name"))] = true
			}
		}
		isTypeParameter := func(name string) bool { return names[name] }
		var result []*unifiedSignaturesFailure
		for _, key := range s.keys {
			overloads := s.overloads[key]
			for i := 0; i < len(overloads); i++ {
				for j := i + 1; j < len(overloads); j++ {
					a, b := overloads[i], overloads[j]
					if v := nodeProp(a, "value"); v != nil {
						a = v
					}
					if v := nodeProp(b, "value"); v != nil {
						b = v
					}
					if f := compareSignatures(a, b, isTypeParameter); f != nil {
						f.only2 = len(overloads) == 2
						result = append(result, f)
					}
				}
			}
		}
		return result
	}

	var scopes []*unifiedSignaturesScope
	currentScope := &unifiedSignaturesScope{overloads: map[string][]ast.Node{}}
	createScope := func(parent, typeParameters ast.Node) {
		if currentScope != nil {
			scopes = append(scopes, currentScope)
		}
		currentScope = &unifiedSignaturesScope{overloads: map[string][]ast.Node{}, parent: parent, typeParameters: typeParameters}
	}
	checkScope := func(ast.Node) {
		if currentScope == nil {
			panic(linter.TypeError("checkScope() called without a current scope"))
		}
		addFailures(checkOverloads(currentScope))
		if len(scopes) > 0 {
			currentScope = scopes[len(scopes)-1]
			scopes = scopes[:len(scopes)-1]
		} else {
			currentScope = nil
		}
	}
	addOverload := func(signature ast.Node, key string, hasKey bool, containingNode ast.Node) {
		if !hasKey {
			key = unifiedSignaturesOverloadKey(signature)
		}
		if containingNode == nil {
			containingNode = signature
		}
		if currentScope != nil && containingNode.GetParent() == currentScope.parent {
			if _, ok := currentScope.overloads[key]; !ok {
				currentScope.keys = append(currentScope.keys, key)
			}
			currentScope.overloads[key] = append(currentScope.overloads[key], signature)
		}
	}
	isGetterOrSetter := func(node ast.Node) bool {
		kind := stringProp(node, "kind")
		return kind == "get" || kind == "set"
	}
	methodOverload := func(node ast.Node) {
		if nodeProp(nodeProp(node, "value"), "body") == nil && !isGetterOrSetter(node) {
			addOverload(node, "", false, nil)
		}
	}
	scopeWithTypeParameters := func(node ast.Node) {
		createScope(nodeProp(node, "body"), nodeProp(node, "typeParameters"))
	}
	scopeOfNode := func(node ast.Node) { createScope(node, nil) }
	return linter.Listeners{
		"ClassDeclaration":           scopeWithTypeParameters,
		"Program":                    scopeOfNode,
		"TSInterfaceDeclaration":     scopeWithTypeParameters,
		"TSModuleBlock":              scopeOfNode,
		"TSTypeLiteral":              scopeOfNode,
		"MethodDefinition":           methodOverload,
		"TSAbstractMethodDefinition": methodOverload,
		"TSCallSignatureDeclaration": func(node ast.Node) { addOverload(node, "", false, nil) },
		"TSConstructSignatureDeclaration": func(node ast.Node) {
			addOverload(node, "", false, nil)
		},
		"TSDeclareFunction": func(node ast.Node) {
			exporting := unifiedSignaturesExportingNode(node)
			if id, ok := nodeProp(node, "id").(*ast.Identifier); ok {
				addOverload(node, id.Name, true, exporting)
			} else if exporting != nil {
				addOverload(node, exporting.Type(), true, exporting)
			} else {
				addOverload(node, "", false, exporting)
			}
		},
		"TSMethodSignature": func(node ast.Node) {
			if !isGetterOrSetter(node) {
				addOverload(node, "", false, nil)
			}
		},
		"ClassDeclaration:exit":       checkScope,
		"Program:exit":                checkScope,
		"TSInterfaceDeclaration:exit": checkScope,
		"TSModuleBlock:exit":          checkScope,
		"TSTypeLiteral:exit":          checkScope,
	}
}

func unifiedSignaturesCommentTargetNode(node ast.Node) ast.Node {
	if node.Type() == "TSEmptyBodyFunctionExpression" {
		return node.GetParent()
	}
	if exporting := unifiedSignaturesExportingNode(node); exporting != nil {
		return exporting
	}
	return node
}

func unifiedSignaturesExportingNode(node ast.Node) ast.Node {
	switch node.GetParent().Type() {
	case "ExportNamedDeclaration", "ExportDefaultDeclaration":
		return node.GetParent()
	}
	return nil
}

// unifiedSignaturesOverloadKey is getOverloadKey. A key that is neither an
// identifier nor a private name gives its `raw` property, which only
// literals have; other keys give "undefined", as the string concatenation
// upstream does.
func unifiedSignaturesOverloadKey(node ast.Node) string {
	prefix := "1"
	if boolProp(node, "computed") {
		prefix = "0"
	}
	if boolProp(node, "static") {
		prefix += "0"
	} else {
		prefix += "1"
	}
	switch node.Type() {
	case "TSConstructSignatureDeclaration":
		return prefix + "constructor"
	case "TSCallSignatureDeclaration":
		return prefix + "()"
	}
	switch key := nodeProp(node, "key").(type) {
	case *ast.PrivateIdentifier:
		return prefix + "private_identifier_" + key.Name
	case *ast.Identifier:
		return prefix + "identifier_" + key.Name
	case *ast.Literal:
		return prefix + key.Raw
	}
	return prefix + "undefined"
}

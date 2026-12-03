package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
	"slices"
)

func init() { register("no-unused-vars", noUnusedVars) }

// unusedVarType is VariableType of no-unused-vars: DefinitionType with
// ArrayDestructure added.
type unusedVarType int

const (
	varArrayDestructure unusedVarType = iota
	varCatchClause
	varClassName
	varFunctionName
	varImportBinding
	varImplicitGlobalVariable
	varParameter
	varTSEnumMember
	varTSEnumName
	varTSModuleName
	varType
	varVariable
	varUnknown
)

// ignorePattern is a RegExp of an ignore pattern option, with the "u"
// flag.
type ignorePattern struct {
	re *jsregex.RegExp
}

func newIgnorePattern(source string) *ignorePattern {
	re, err := jsregex.New(source, "u")
	if err != nil {
		panic(linter.SyntaxError("Invalid regular expression: /" + source + "/u: " + err.Error()))
	}
	return &ignorePattern{re: re}
}

func (p *ignorePattern) test(s string) bool {
	if p == nil {
		return false
	}
	ok, err := p.re.Test(jsregex.TextFromString(s))
	return err == nil && ok
}

func (p *ignorePattern) String() string {
	if p == nil {
		return ""
	}
	return p.re.String()
}

type noUnusedVarsOptions struct {
	args                           string
	caughtErrors                   string
	autofixImports                 bool
	ignoreClassWithStaticInitBlock bool
	ignoreRestSiblings             bool
	ignoreUsingDeclarations        bool
	reportUsedIgnorePattern        bool
	vars                           string
	varsIgnorePattern              *ignorePattern
	argsIgnorePattern              *ignorePattern
	caughtErrorsIgnorePattern      *ignorePattern
	destructuredArrayIgnorePattern *ignorePattern
}

func parseNoUnusedVarsOptions(first any) noUnusedVarsOptions {
	options := noUnusedVarsOptions{args: "after-used", caughtErrors: "all", vars: "all"}
	if s, ok := first.(string); ok {
		options.vars = s
		return options
	}
	m, _ := first.(map[string]any)
	str := func(key, fallback string) string {
		if s, ok := m[key].(string); ok {
			return s
		}
		return fallback
	}
	flag := func(key string, fallback bool) bool {
		if b, ok := m[key].(bool); ok {
			return b
		}
		return fallback
	}
	options.vars = str("vars", options.vars)
	options.args = str("args", options.args)
	options.ignoreRestSiblings = flag("ignoreRestSiblings", false)
	options.ignoreUsingDeclarations = flag("ignoreUsingDeclarations", false)
	options.caughtErrors = str("caughtErrors", options.caughtErrors)
	options.ignoreClassWithStaticInitBlock = flag("ignoreClassWithStaticInitBlock", false)
	options.reportUsedIgnorePattern = flag("reportUsedIgnorePattern", false)
	if s := str("varsIgnorePattern", ""); s != "" {
		options.varsIgnorePattern = newIgnorePattern(s)
	}
	if s := str("argsIgnorePattern", ""); s != "" {
		options.argsIgnorePattern = newIgnorePattern(s)
	}
	if s := str("caughtErrorsIgnorePattern", ""); s != "" {
		options.caughtErrorsIgnorePattern = newIgnorePattern(s)
	}
	if s := str("destructuredArrayIgnorePattern", ""); s != "" {
		options.destructuredArrayIgnorePattern = newIgnorePattern(s)
	}
	if autofix, ok := m["enableAutofixRemoval"].(map[string]any); ok {
		if b, ok := autofix["imports"].(bool); ok {
			options.autofixImports = b
		}
	}
	return options
}

// noUnusedVars ports no-unused-vars.
func noUnusedVars(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := parseNoUnusedVarsOptions(ctx.Option(0))
	moduleDeclCache := map[ast.Node]bool{}
	reported := map[*scope.Variable]bool{}

	defToVariableType := func(def *scope.Definition) unusedVarType {
		if options.destructuredArrayIgnorePattern != nil && parentType(def.Name) == "ArrayPattern" {
			return varArrayDestructure
		}
		switch def.Type {
		case scope.DefCatchClause:
			return varCatchClause
		case scope.DefClassName:
			return varClassName
		case scope.DefFunctionName:
			return varFunctionName
		case scope.DefImplicitGlobalVariable:
			return varImplicitGlobalVariable
		case scope.DefImportBinding:
			return varImportBinding
		case scope.DefParameter:
			return varParameter
		case scope.DefTSEnumName:
			return varTSEnumName
		case scope.DefTSEnumMember:
			return varTSEnumMember
		case scope.DefTSModuleName:
			return varTSModuleName
		case scope.DefType:
			return varType
		case scope.DefVariable:
			return varVariable
		}
		return varUnknown
	}
	variableDescription := func(t unusedVarType) (string, string) {
		switch t {
		case varArrayDestructure:
			return options.destructuredArrayIgnorePattern.String(), "elements of array destructuring"
		case varCatchClause:
			return options.caughtErrorsIgnorePattern.String(), "caught errors"
		case varParameter:
			return options.argsIgnorePattern.String(), "args"
		}
		return options.varsIgnorePattern.String(), "vars"
	}
	messageData := func(v *scope.Variable, action string) map[string]any {
		additional := ""
		if len(v.Defs) > 0 {
			if pattern, description := variableDescription(defToVariableType(v.Defs[0])); pattern != "" {
				additional = ". Allowed unused " + description + " must match " + pattern
			}
		}
		return map[string]any{"action": action, "additional": additional, "varName": v.Name}
	}
	usedIgnoredData := func(v *scope.Variable, t unusedVarType) map[string]any {
		additional := ""
		if pattern, description := variableDescription(t); pattern != "" {
			additional = ". Used " + description + " must not match " + pattern
		}
		return map[string]any{"additional": additional, "varName": v.Name}
	}

	areAllSpecifiersUnused := func(decl ast.Node) bool {
		for _, v := range sc.GetDeclaredVariables(decl) {
			if !reported[v] {
				return false
			}
		}
		return true
	}
	removeNodeWithTrailingNewline := func(f *linter.RuleFixer, node ast.Node) linter.Fix {
		loc := node.GetLoc()
		lineRangeStart := sc.GetIndexFromLoc(ast.Position{Line: loc.Start.Line, Column: 0})
		lineRangeEnd := sc.Length()
		if loc.End.Line < len(sc.Lines) {
			lineRangeEnd = sc.GetIndexFromLoc(ast.Position{Line: loc.End.Line + 1, Column: 0})
		}
		if sc.GetText(node) == jsvalue.Trim(sc.Slice(lineRangeStart, lineRangeEnd)) {
			return f.RemoveRange(ast.Range{lineRangeStart, lineRangeEnd})
		}
		return f.Remove(node)
	}
	assertToken := func(token *linter.Token, value string) *linter.Token {
		if token == nil {
			panic(linter.TypeError(`Expected a valid "` + value + `" token, but found no token`))
		}
		if token.Type != "Punctuator" || token.Value != value {
			panic(linter.TypeError(`Expected a valid "` + value + `" token, but got "` + token.Value + `" instead`))
		}
		return token
	}
	isPunctuator := func(value string) linter.CursorOption {
		return linter.Filter(func(t *linter.Token) bool { return t.Type == "Punctuator" && t.Value == value })
	}
	removeWithComma := func(f *linter.RuleFixer, node ast.Node, comma *linter.Token) linter.Fix {
		r := node.GetRange()
		return f.RemoveRange(ast.Range{min(r[0], comma.Range[0]), max(r[1], comma.Range[1])})
	}
	// importFixer returns the message of the suggestion and the fix that
	// removes an unused import binding, or nil.
	importFixer := func(def *scope.Definition) (string, func(*linter.RuleFixer) []linter.Fix) {
		switch node := def.Node.(type) {
		case *ast.TSImportEqualsDeclaration:
			return "removeUnusedImportDeclaration", func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(removeNodeWithTrailingNewline(f, node))
			}
		case *ast.ImportDefaultSpecifier:
			importDecl := node.Parent.(*ast.ImportDeclaration)
			if len(importDecl.Specifiers) == 1 || areAllSpecifiersUnused(importDecl) {
				return "removeUnusedImportDeclaration", func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(removeNodeWithTrailingNewline(f, importDecl))
				}
			}
			return "removeUnusedVar", func(f *linter.RuleFixer) []linter.Fix {
				comma := assertToken(sc.GetTokenAfter(node), ",")
				return linter.Fixes(removeWithComma(f, node, comma))
			}
		case *ast.ImportSpecifier:
			importDecl := node.Parent.(*ast.ImportDeclaration)
			if len(importDecl.Specifiers) == 1 || areAllSpecifiersUnused(importDecl) {
				return "removeUnusedImportDeclaration", func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(removeNodeWithTrailingNewline(f, importDecl))
				}
			}
			return "removeUnusedVar", func(f *linter.RuleFixer) []linter.Fix {
				usedNamed := 0
				for _, v := range sc.GetDeclaredVariables(importDecl) {
					if reported[v] {
						continue
					}
					if v.Defs[0].Node.Type() == "ImportSpecifier" {
						usedNamed++
					}
				}
				if usedNamed == 0 {
					leftCurly := assertToken(sc.GetFirstToken(importDecl, isPunctuator("{")), "{")
					leftToken := assertToken(sc.GetTokenBefore(leftCurly), ",")
					rightToken := assertToken(sc.GetFirstToken(importDecl, isPunctuator("}")), "}")
					return linter.Fixes(f.RemoveRange(ast.Range{leftToken.Range[0], rightToken.Range[1]}))
				}
				comma := sc.GetTokenBefore(node)
				if comma == nil || comma.Type != "Punctuator" || comma.Value != "," {
					comma = assertToken(sc.GetTokenAfter(node), ",")
				}
				return linter.Fixes(removeWithComma(f, node, comma))
			}
		case *ast.ImportNamespaceSpecifier:
			importDecl := node.Parent
			return "removeUnusedImportDeclaration", func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(removeNodeWithTrailingNewline(f, importDecl))
			}
		}
		return "", nil
	}

	report := func(unusedVar *scope.Variable, messageID string, data map[string]any) {
		reported[unusedVar] = true
		var id ast.Node
		for _, ref := range unusedVar.References {
			if ref.IsWrite() && ref.From.VariableScope == unusedVar.Scope.VariableScope {
				id = ref.Identifier
			}
		}
		if id == nil && len(unusedVar.Identifiers) > 0 {
			id = unusedVar.Identifiers[0]
		}
		if id == nil {
			return
		}
		start := id.GetLoc().Start
		name := ""
		switch n := id.(type) {
		case *ast.Identifier:
			name = n.Name
		case *ast.JSXIdentifier:
			name = n.Name
		}
		descriptor := linter.ReportDescriptor{
			Node:      id,
			Loc:       &linter.ReportLoc{Start: start, End: &ast.Position{Line: start.Line, Column: start.Column + jsvalue.UTF16Len(name)}},
			MessageID: messageID,
			Data:      data,
		}
		if len(unusedVar.Defs) == 1 && defToVariableType(unusedVar.Defs[0]) == varImportBinding {
			suggestionID, fix := importFixer(unusedVar.Defs[0])
			if fix != nil {
				if options.autofixImports {
					descriptor.Fix = fix
				} else {
					descriptor.Suggest = []linter.SuggestionDescriptor{{MessageID: suggestionID, Data: map[string]any{"varName": unusedVar.Name}, Fix: fix}}
				}
			}
		}
		ctx.Report(descriptor)
	}

	hasRestSibling := func(node ast.Node) bool {
		p, ok := node.(*ast.Property)
		if !ok {
			return false
		}
		pattern, ok := p.Parent.(*ast.ObjectPattern)
		return ok && pattern.Properties[len(pattern.Properties)-1].Type() == "RestElement"
	}
	hasRestSpreadSibling := func(v *scope.Variable) bool {
		if !options.ignoreRestSiblings {
			return false
		}
		for _, def := range v.Defs {
			if hasRestSibling(def.Name.GetParent()) {
				return true
			}
		}
		for _, ref := range v.References {
			if hasRestSibling(ref.Identifier.GetParent()) {
				return true
			}
		}
		return false
	}
	isAfterLastUsedArg := func(v *scope.Variable) bool {
		params := sc.GetDeclaredVariables(v.Defs[0].Node)
		index := -1
		for i, p := range params {
			if p == v {
				index = i
				break
			}
		}
		// A later parameter used only as a type (b is true) does not make
		// this one used.
		for _, p := range params[index+1:] {
			if p.EslintUsed || slices.ContainsFunc(p.References, func(ref *scope.Reference) bool { return !isTypeOnlyReference(p, ref) }) {
				return false
			}
		}
		return true
	}
	identifierName := func(node ast.Node) (string, bool) {
		id, ok := node.(*ast.Identifier)
		if !ok {
			return "", false
		}
		return id.Name, true
	}

	collectUnused := func() []*scope.Variable {
		results := collectVariables(sc)
		type entry struct {
			used     bool
			variable *scope.Variable
		}
		var entries []entry
		for _, v := range results.unused {
			entries = append(entries, entry{false, v})
		}
		for _, v := range results.used {
			entries = append(entries, entry{true, v})
		}
		var unused []*scope.Variable
		for _, e := range entries {
			used, variable := e.used, e.variable
			if len(variable.Defs) == 0 {
				if !used {
					unused = append(unused, variable)
				}
				continue
			}
			def := variable.Defs[0]
			if variable.Scope.Type == scope.TypeGlobal && options.vars == "local" {
				continue
			}
			refUsedInArrayPatterns := false
			for _, ref := range variable.References {
				if parentType(ref.Identifier) == "ArrayPattern" {
					refUsedInArrayPatterns = true
					break
				}
			}
			if name, ok := identifierName(def.Name); ok && (parentType(def.Name) == "ArrayPattern" || refUsedInArrayPatterns) && options.destructuredArrayIgnorePattern.test(name) {
				if options.reportUsedIgnorePattern && used {
					report(variable, "usedIgnoredVar", usedIgnoredData(variable, varArrayDestructure))
				}
				continue
			}
			if def.Type == scope.DefClassName {
				hasStaticBlock := false
				if body, _ := def.Node.Prop("body"); body != nil {
					if classBody, ok := body.(*ast.ClassBody); ok {
						for _, member := range classBody.Body {
							if member.Type() == "StaticBlock" {
								hasStaticBlock = true
							}
						}
					}
				}
				if options.ignoreClassWithStaticInitBlock && hasStaticBlock {
					continue
				}
			}
			if def.Type == scope.DefCatchClause {
				if options.caughtErrors == "none" {
					continue
				}
				name, _ := identifierName(def.Name)
				if options.caughtErrorsIgnorePattern.test(name) {
					if options.reportUsedIgnorePattern && used {
						report(variable, "usedIgnoredVar", usedIgnoredData(variable, varCatchClause))
					}
					continue
				}
			} else if def.Type == scope.DefParameter {
				if options.args == "none" {
					continue
				}
				if name, ok := identifierName(def.Name); ok && options.argsIgnorePattern.test(name) {
					if options.reportUsedIgnorePattern && used {
						report(variable, "usedIgnoredVar", usedIgnoredData(variable, varParameter))
					}
					continue
				}
				if options.args == "after-used" && tsutil.IsFunction(def.Name.GetParent()) && !isAfterLastUsedArg(variable) {
					continue
				}
			} else if name, ok := identifierName(def.Name); ok && options.varsIgnorePattern.test(name) {
				if options.reportUsedIgnorePattern && used && def.Type != scope.DefTSEnumMember {
					report(variable, "usedIgnoredVar", usedIgnoredData(variable, varVariable))
				}
				continue
			}
			if def.Type == scope.DefVariable && options.ignoreUsingDeclarations && def.Parent != nil {
				if kind, _ := def.Parent.Prop("kind"); kind == "await using" || kind == "using" {
					continue
				}
			}
			if hasRestSpreadSibling(variable) {
				continue
			}
			if variable.EslintUsed {
				continue
			}
			if !used {
				unused = append(unused, variable)
			}
		}
		return unused
	}

	checkForOverridingExportStatements := func(node ast.Node) bool {
		if cached, ok := moduleDeclCache[node]; ok {
			return cached
		}
		var body []ast.Node
		switch n := node.(type) {
		case *ast.Program:
			body = n.Body
		case *ast.TSModuleDeclaration:
			if block, ok := n.Body.(*ast.TSModuleBlock); ok {
				body = block.Body
			}
		}
		result := hasOverridingExportStatement(body)
		moduleDeclCache[node] = result
		return result
	}
	markDeclarationChildAsUsed := func(node ast.Node) {
		var identifiers []*ast.Identifier
		switch n := node.(type) {
		case *ast.VariableDeclaration:
			for _, declaration := range n.Declarations {
				visitPattern(declaration, false, func(id *ast.Identifier) {
					identifiers = append(identifiers, id)
				})
			}
		default:
			if id, _ := node.Prop("id"); id != nil {
				if ident, ok := id.(*ast.Identifier); ok {
					identifiers = append(identifiers, ident)
				}
			}
		}
		s := sc.GetScope(node)
		shouldUseUpperScope := node.Type() == "TSDeclareFunction" || node.Type() == "TSModuleDeclaration"
		if s.VariableScope != s {
			s = s.VariableScope
		} else if shouldUseUpperScope && s.Upper != nil {
			s = s.Upper
		}
		for _, id := range identifiers {
			if v := s.Set[id.Name]; v != nil {
				v.EslintUsed = true
			}
		}
	}
	ambientDeclarationSelector := func(parent string) string {
		return parent + " > :matches(TSInterfaceDeclaration, TSTypeAliasDeclaration), " +
			parent + " > :matches(ClassDeclaration, TSDeclareFunction, TSEnumDeclaration, TSModuleDeclaration, VariableDeclaration)"
	}

	return linter.Listeners{
		ambientDeclarationSelector("Program"): func(node ast.Node) {
			if !tsutil.IsDefinitionFile(ctx.Filename) {
				return
			}
			if checkForOverridingExportStatements(node.GetParent()) {
				return
			}
			markDeclarationChildAsUsed(node)
		},
		ambientDeclarationSelector("TSModuleDeclaration[declare = true] > TSModuleBlock TSModuleDeclaration > TSModuleBlock"): func(node ast.Node) {
			if checkForOverridingExportStatements(node.GetParent().GetParent()) {
				return
			}
			markDeclarationChildAsUsed(node)
		},
		ambientDeclarationSelector("TSModuleDeclaration[declare = true] > TSModuleBlock"): func(node ast.Node) {
			if checkForOverridingExportStatements(node.GetParent().GetParent()) {
				return
			}
			markDeclarationChildAsUsed(node)
		},
		ambientDeclarationSelector("TSModuleDeclaration > TSModuleBlock"): func(node ast.Node) {
			if !tsutil.IsDefinitionFile(ctx.Filename) {
				return
			}
			if checkForOverridingExportStatements(node.GetParent().GetParent()) {
				return
			}
			markDeclarationChildAsUsed(node)
		},
		"Program:exit": func(programNode ast.Node) {
			for _, unusedVar := range collectUnused() {
				if len(unusedVar.Defs) > 0 {
					usedOnlyAsType := false
					for _, ref := range unusedVar.References {
						if isTypeOnlyReference(unusedVar, ref) {
							usedOnlyAsType = true
							break
						}
					}
					messageID := "unusedVar"
					if usedOnlyAsType {
						messageID = "usedOnlyAsType"
						isImport := false
						for _, def := range unusedVar.Defs {
							if def.Type == scope.DefImportBinding {
								isImport = true
							}
						}
						if isImport {
							continue
						}
					}
					action := "defined"
					for _, ref := range unusedVar.References {
						if ref.IsWrite() {
							action = "assigned a value"
							break
						}
					}
					report(unusedVar, messageID, messageData(unusedVar, action))
				} else if len(unusedVar.EslintExplicitGlobalComments) > 0 {
					c := unusedVar.EslintExplicitGlobalComments[0]
					comment := &linter.Token{Type: c.Type, Value: c.Value, Range: c.Range, Loc: c.Loc}
					ctx.Report(linter.ReportDescriptor{
						Node:      programNode,
						Loc:       linter.LocOf(astutils.GetNameLocationInGlobalDirectiveComment(sc, comment, unusedVar.Name)),
						MessageID: "unusedVar",
						Data:      messageData(unusedVar, "defined"),
					})
				}
			}
		},
	}
}

func hasOverridingExportStatement(body []ast.Node) bool {
	for _, statement := range body {
		switch s := statement.(type) {
		case *ast.ExportNamedDeclaration:
			if s.Declaration == nil {
				return true
			}
		case *ast.ExportAllDeclaration, *ast.TSExportAssignment:
			return true
		case *ast.ExportDefaultDeclaration:
			if s.Declaration != nil && s.Declaration.Type() == "Identifier" {
				return true
			}
		}
	}
	return false
}

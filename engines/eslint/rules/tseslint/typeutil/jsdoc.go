package typeutil

import (
	"strings"

	"github.com/microsoft/typescript-go/pkg/tsapi"
)

// JSDocTagInfo is TypeScript's JSDocTagInfo with its text as
// ts.displayPartsToString gives it. HasText is false where TypeScript
// gives no display parts (a tag without a comment).
type JSDocTagInfo struct {
	Name    string
	Text    string
	HasText bool
}

// JSDocTags gives the JSDoc tags of symbols and signatures as TypeScript
// 5.9's language service objects do (Symbol.getJsDocTags(checker),
// Signature.getJsDocTags()), which typescript-eslint's rules read.
// TypeScript 7 has no such methods on its symbols; this ports
// services.ts's getJsDocTagsOfDeclarations and findBaseOfDeclaration,
// jsDoc.ts's getJsDocTagsFromDeclarations and getCommentDisplayParts, and
// utilities.ts's getJSDocTags, on the JSDoc nodes that TypeScript 7's
// parser attaches. As TypeScript 5.9 does, it caches the tags of a symbol
// or signature, and a symbol whose tags are being computed has none.
type JSDocTags struct {
	checker    *tsapi.Checker
	symbols    map[*tsapi.Symbol][]JSDocTagInfo
	getters    map[*tsapi.Symbol][]JSDocTagInfo
	setters    map[*tsapi.Symbol][]JSDocTagInfo
	signatures map[*tsapi.Signature][]JSDocTagInfo
}

// NewJSDocTags returns the JSDoc tags reader of a checker.
func NewJSDocTags(checker *tsapi.Checker) *JSDocTags {
	return &JSDocTags{
		checker:    checker,
		symbols:    map[*tsapi.Symbol][]JSDocTagInfo{},
		getters:    map[*tsapi.Symbol][]JSDocTagInfo{},
		setters:    map[*tsapi.Symbol][]JSDocTagInfo{},
		signatures: map[*tsapi.Signature][]JSDocTagInfo{},
	}
}

// errThrows stands for the TypeError that TypeScript 5.9 throws while it
// gathers tags in findBaseOfDeclaration for a member declaration without
// a symbol (it reads declaration.symbol.name).
type errThrows struct{}

// OfSymbol is Symbol.getJsDocTags(checker). ok is false where TypeScript
// 5.9 throws.
func (j *JSDocTags) OfSymbol(symbol *tsapi.Symbol) (tags []JSDocTagInfo, ok bool) {
	defer j.recoverThrows(&ok)
	return j.ofSymbol(symbol), true
}

// OfSignature is Signature.getJsDocTags(). ok is false where TypeScript
// 5.9 throws.
func (j *JSDocTags) OfSignature(signature *tsapi.Signature) (tags []JSDocTagInfo, ok bool) {
	defer j.recoverThrows(&ok)
	if tags, cached := j.signatures[signature]; cached {
		return tags, true
	}
	var declarations []*tsapi.Node
	if d := signature.Declaration(); d != nil {
		declarations = []*tsapi.Node{d}
	}
	tags = j.ofDeclarations(declarations)
	j.signatures[signature] = tags
	return tags, true
}

func (j *JSDocTags) recoverThrows(ok *bool) {
	if r := recover(); r != nil {
		if _, throws := r.(errThrows); !throws {
			panic(r)
		}
		*ok = false
	}
}

func (j *JSDocTags) ofSymbol(symbol *tsapi.Symbol) []JSDocTagInfo {
	if tags, cached := j.symbols[symbol]; cached {
		return tags
	}
	j.symbols[symbol] = nil
	tags := j.ofDeclarations(symbol.Declarations)
	j.symbols[symbol] = tags
	return tags
}

// contextualTags is Symbol.getContextualJsDocTags.
func (j *JSDocTags) contextualTags(symbol *tsapi.Symbol, context *tsapi.Node) []JSDocTagInfo {
	accessorTags := func(cache map[*tsapi.Symbol][]JSDocTagInfo, kind tsapi.Kind) []JSDocTagInfo {
		tags, cached := cache[symbol]
		if !cached {
			cache[symbol] = nil
			var declarations []*tsapi.Node
			for _, d := range symbol.Declarations {
				if d.Kind == kind {
					declarations = append(declarations, d)
				}
			}
			tags = j.ofDeclarations(declarations)
			cache[symbol] = tags
		}
		return tags
	}
	if context.Kind == tsapi.KindGetAccessor {
		if tags := accessorTags(j.getters, tsapi.KindGetAccessor); len(tags) > 0 {
			return tags
		}
	}
	if context.Kind == tsapi.KindSetAccessor {
		if tags := accessorTags(j.setters, tsapi.KindSetAccessor); len(tags) > 0 {
			return tags
		}
	}
	return j.ofSymbol(symbol)
}

// ofDeclarations is services.ts's getJsDocTagsOfDeclarations.
func (j *JSDocTags) ofDeclarations(declarations []*tsapi.Node) []JSDocTagInfo {
	if len(declarations) == 0 {
		return nil
	}
	tags := j.fromDeclarations(declarations)
	inherit := len(tags) == 0
	if !inherit {
		for _, d := range declarations {
			if hasJSDocInheritDocTag(d) {
				inherit = true
				break
			}
		}
	}
	if !inherit {
		return tags
	}
	seenSymbols := map[*tsapi.Symbol]bool{}
	for _, declaration := range declarations {
		inherited := j.findBaseOfDeclaration(declaration, func(symbol *tsapi.Symbol) []JSDocTagInfo {
			if seenSymbols[symbol] {
				return nil
			}
			seenSymbols[symbol] = true
			// An empty result stops the search, as an empty array does.
			if declaration.Kind == tsapi.KindGetAccessor || declaration.Kind == tsapi.KindSetAccessor {
				return append([]JSDocTagInfo{}, j.contextualTags(symbol, declaration)...)
			}
			if len(symbol.Declarations) == 1 {
				return append([]JSDocTagInfo{}, j.ofSymbol(symbol)...)
			}
			return nil
		})
		if inherited != nil {
			tags = append(append([]JSDocTagInfo{}, inherited...), tags...)
		}
	}
	return tags
}

// findBaseOfDeclaration is services.ts's findBaseOfDeclaration: the
// first result of cb for the property of the declaration's name in the
// types of the class's or interface's extends and implements clauses.
// cb's nil result means none (undefined), an empty one a result.
func (j *JSDocTags) findBaseOfDeclaration(declaration *tsapi.Node, cb func(*tsapi.Symbol) []JSDocTagInfo) []JSDocTagInfo {
	parent := declaration.Parent
	if parent != nil && parent.Kind == tsapi.KindConstructor {
		parent = parent.Parent
	}
	if parent == nil {
		return nil
	}
	isStaticMember := declaration.ModifierFlags()&tsapi.ModifierFlagsStatic != 0
	for _, superTypeNode := range allSuperTypeNodes(parent) {
		if declaration.Symbol() == nil {
			panic(errThrows{})
		}
		baseType := j.checker.GetTypeAtLocation(superTypeNode)
		t := baseType
		if isStaticMember && baseType.Symbol() != nil {
			t = j.checker.GetTypeOfSymbol(baseType.Symbol())
		}
		if symbol := j.checker.GetPropertyOfType(t, declaration.Symbol().Name); symbol != nil {
			if result := cb(symbol); result != nil {
				return result
			}
		}
	}
	return nil
}

// allSuperTypeNodes is TypeScript's getAllSuperTypeNodes: the types of an
// interface's extends clause, or a class's extends type and the types of
// its implements clause.
func allSuperTypeNodes(node *tsapi.Node) []*tsapi.Node {
	var clauses *tsapi.NodeList
	switch node.Kind {
	case tsapi.KindInterfaceDeclaration:
		clauses = node.AsInterfaceDeclaration().HeritageClauses
	case tsapi.KindClassDeclaration:
		clauses = node.AsClassDeclaration().HeritageClauses
	case tsapi.KindClassExpression:
		clauses = node.AsClassExpression().HeritageClauses
	default:
		return nil
	}
	if clauses == nil {
		return nil
	}
	var extends, implements []*tsapi.Node
	for _, clause := range clauses.Nodes {
		c := clause.AsHeritageClause()
		switch c.Token {
		case tsapi.KindExtendsKeyword:
			if extends == nil && c.Types != nil {
				extends = c.Types.Nodes
			}
		case tsapi.KindImplementsKeyword:
			if implements == nil && c.Types != nil {
				implements = c.Types.Nodes
			}
		}
	}
	if node.Kind == tsapi.KindInterfaceDeclaration {
		return extends
	}
	var nodes []*tsapi.Node
	if len(extends) > 0 {
		nodes = append(nodes, extends[0])
	}
	return append(nodes, implements...)
}

func hasJSDocInheritDocTag(node *tsapi.Node) bool {
	for _, tag := range JSDocTagsOfNode(node) {
		if name := tag.TagName().Text(); name == "inheritDoc" || name == "inheritdoc" {
			return true
		}
	}
	return false
}

// fromDeclarations is jsDoc.ts's getJsDocTagsFromDeclarations.
func (j *JSDocTags) fromDeclarations(declarations []*tsapi.Node) []JSDocTagInfo {
	var infos []JSDocTagInfo
	seen := map[*tsapi.Node]bool{}
	for _, declaration := range declarations {
		if seen[declaration] {
			continue
		}
		seen[declaration] = true
		tags := JSDocTagsOfNode(declaration)
		hasTypedef, hasParamOrReturn := false, false
		for _, t := range tags {
			switch t.Kind {
			case tsapi.KindJSDocTypedefTag, tsapi.KindJSDocCallbackTag:
				hasTypedef = true
			case tsapi.KindJSDocParameterTag, tsapi.KindJSDocReturnTag:
				hasParamOrReturn = true
			}
		}
		if hasTypedef && !hasParamOrReturn {
			continue
		}
		for _, tag := range tags {
			text, hasText := j.commentDisplayText(tag)
			infos = append(infos, JSDocTagInfo{Name: tag.TagName().Text(), Text: text, HasText: hasText})
		}
	}
	return infos
}

// commentDisplayText is displayPartsToString of getCommentDisplayParts
// for the tags whose display parts are their comment, which @deprecated
// is.
func (j *JSDocTags) commentDisplayText(tag *tsapi.Node) (string, bool) {
	comment := tag.CommentList()
	if comment == nil {
		return "", false
	}
	var b strings.Builder
	for _, part := range comment.Nodes {
		switch part.Kind {
		case tsapi.KindJSDocText:
			b.WriteString(part.Text())
		case tsapi.KindJSDocLink, tsapi.KindJSDocLinkCode, tsapi.KindJSDocLinkPlain:
			b.WriteString(j.linkText(part))
		}
	}
	return b.String(), true
}

// linkText is displayPartsToString of jsDoc.ts's buildLinkParts.
func (j *JSDocTags) linkText(link *tsapi.Node) string {
	prefix := "linkplain"
	switch link.Kind {
	case tsapi.KindJSDocLink:
		prefix = "link"
	case tsapi.KindJSDocLinkCode:
		prefix = "linkcode"
	}
	var b strings.Builder
	b.WriteString("{@" + prefix + " ")
	text := link.Text()
	if name := link.Name(); name == nil {
		b.WriteString(text)
	} else {
		var decl *tsapi.Node
		if symbol := j.checker.GetSymbolAtLocation(name); symbol != nil {
			for symbol.Flags&tsapi.SymbolFlagsAlias != 0 {
				target := j.checker.SkipAlias(symbol)
				if target == nil || target == symbol {
					break
				}
				symbol = target
			}
			decl = symbol.ValueDeclaration
			if decl == nil && len(symbol.Declarations) > 0 {
				decl = symbol.Declarations[0]
			}
		}
		suffix := findLinkNameEnd(text)
		linkName := tsapi.NodeText(name) + text[:suffix]
		rest := skipSeparatorFromLinkText(text[suffix:])
		if decl != nil {
			b.WriteString(linkName)
			b.WriteString(rest)
		} else {
			separator := ""
			if suffix == 0 || suffix < len(text) && text[suffix] == '|' && !strings.HasSuffix(linkName, " ") {
				separator = " "
			}
			b.WriteString(linkName + separator + rest)
		}
	}
	b.WriteString("}")
	return b.String()
}

func skipSeparatorFromLinkText(text string) string {
	if strings.HasPrefix(text, "|") {
		return strings.TrimLeft(text[1:], " ")
	}
	return text
}

func findLinkNameEnd(text string) int {
	if pos := strings.Index(text, "://"); pos == 0 {
		for pos < len(text) && text[pos] != '|' {
			pos++
		}
		return pos
	}
	if strings.HasPrefix(text, "()") {
		return 2
	}
	if strings.HasPrefix(text, "<") {
		brackets := 0
		for i := 0; i < len(text); {
			if text[i] == '<' {
				brackets++
			}
			if text[i] == '>' {
				brackets--
			}
			i++
			if brackets == 0 {
				return i
			}
		}
	}
	return 0
}

// JSDocTagsOfNode is TypeScript 5.9's getJSDocTags: the tags of the last
// JSDoc comment of the node and of each node that getNextJSDocCommentLocation
// leads to (with the @overload tags of the earlier comments), and the
// @param tags of a parameter.
func JSDocTagsOfNode(host *tsapi.Node) []*tsapi.Node {
	if !canHaveJSDoc(host) {
		return nil
	}
	var result []*tsapi.Node
	// A shorthand property assignment has no initializer property.
	if isVariableLike(host) && host.Kind != tsapi.KindShorthandPropertyAssignment {
		if init := host.Initializer(); init != nil && len(init.JSDoc(nil)) > 0 {
			result = append(result, ownedJSDocTags(init.JSDoc(nil))...)
		}
	}
	for node := host; node != nil && node.Parent != nil; node = nextJSDocCommentLocation(node) {
		if jsdocs := node.JSDoc(nil); len(jsdocs) > 0 {
			result = append(result, ownedJSDocTags(jsdocs)...)
		}
		if node.Kind == tsapi.KindParameter {
			result = append(result, jsdocParameterTags(node)...)
			break
		}
		if node.Kind == tsapi.KindTypeParameter {
			result = append(result, jsdocTypeParameterTags(node)...)
			break
		}
	}
	return result
}

// ownedJSDocTags is filterOwnedJSDocTags flattened to tags. The @type
// and @satisfies tags of a comment on a parenthesized expression, which
// it leaves out for other hosts, are tags of JavaScript files.
func ownedJSDocTags(jsdocs []*tsapi.Node) []*tsapi.Node {
	var tags []*tsapi.Node
	for i, jsdoc := range jsdocs {
		list := jsdoc.AsJSDoc().Tags
		if list == nil {
			continue
		}
		for _, tag := range list.Nodes {
			if i == len(jsdocs)-1 || tag.Kind == tsapi.KindJSDocOverloadTag {
				tags = append(tags, tag)
			}
		}
	}
	return tags
}

func jsdocParameterTags(param *tsapi.Node) []*tsapi.Node {
	name := param.Name()
	if name == nil {
		return nil
	}
	var paramTags []*tsapi.Node
	for _, tag := range JSDocTagsOfNode(param.Parent) {
		if tag.Kind == tsapi.KindJSDocParameterTag {
			paramTags = append(paramTags, tag)
		}
	}
	if name.Kind == tsapi.KindIdentifier {
		var tags []*tsapi.Node
		for _, tag := range paramTags {
			if n := tag.Name(); n != nil && n.Kind == tsapi.KindIdentifier && n.Text() == name.Text() {
				tags = append(tags, tag)
			}
		}
		return tags
	}
	for i, p := range param.Parent.Parameters() {
		if p == param && i < len(paramTags) {
			return []*tsapi.Node{paramTags[i]}
		}
	}
	return nil
}

func jsdocTypeParameterTags(param *tsapi.Node) []*tsapi.Node {
	name := param.Name().Text()
	var tags []*tsapi.Node
	for _, tag := range JSDocTagsOfNode(param.Parent) {
		if tag.Kind != tsapi.KindJSDocTemplateTag {
			continue
		}
		if list := tag.AsJSDocTemplateTag().TypeParameters; list != nil {
			for _, tp := range list.Nodes {
				if tp.Name().Text() == name {
					tags = append(tags, tag)
					break
				}
			}
		}
	}
	return tags
}

// nextJSDocCommentLocation is TypeScript 5.9's getNextJSDocCommentLocation.
// TypeScript 7's GetNextJSDocCommentLocation differs from it. The
// defaulted assignments of getSourceOfDefaultedAssignment are assignment
// declarations of JavaScript files.
func nextJSDocCommentLocation(node *tsapi.Node) *tsapi.Node {
	parent := node.Parent
	switch {
	case parent.Kind == tsapi.KindPropertyAssignment,
		parent.Kind == tsapi.KindExportAssignment,
		parent.Kind == tsapi.KindPropertyDeclaration,
		parent.Kind == tsapi.KindExpressionStatement && node.Kind == tsapi.KindPropertyAccessExpression,
		parent.Kind == tsapi.KindReturnStatement,
		isNestedModuleParent(parent),
		isAssignmentExpression(node):
		return parent
	}
	grand := parent.Parent
	if grand == nil {
		return nil
	}
	if v := singleVariableOfVariableStatement(grand); v != nil && v == node || isAssignmentExpression(parent) {
		return grand
	}
	great := grand.Parent
	if great == nil {
		return nil
	}
	if singleVariableOfVariableStatement(great) != nil || singleInitializerOfVariableStatementOrPropertyDeclaration(great) == node {
		return great
	}
	return nil
}

func isNestedModuleParent(node *tsapi.Node) bool {
	if node.Kind != tsapi.KindModuleDeclaration {
		return false
	}
	body := node.Body()
	return body != nil && body.Kind == tsapi.KindModuleDeclaration
}

func isAssignmentExpression(node *tsapi.Node) bool {
	if node.Kind != tsapi.KindBinaryExpression {
		return false
	}
	op := node.AsBinaryExpression().OperatorToken.Kind
	return op >= tsapi.KindFirstAssignment && op <= tsapi.KindLastAssignment
}

func singleVariableOfVariableStatement(node *tsapi.Node) *tsapi.Node {
	if node.Kind != tsapi.KindVariableStatement {
		return nil
	}
	list := node.AsVariableStatement().DeclarationList.AsVariableDeclarationList().Declarations
	if list == nil || len(list.Nodes) == 0 {
		return nil
	}
	return list.Nodes[0]
}

func singleInitializerOfVariableStatementOrPropertyDeclaration(node *tsapi.Node) *tsapi.Node {
	switch node.Kind {
	case tsapi.KindVariableStatement:
		if v := singleVariableOfVariableStatement(node); v != nil {
			return v.Initializer()
		}
	case tsapi.KindPropertyDeclaration, tsapi.KindPropertyAssignment:
		return node.Initializer()
	}
	return nil
}

func isVariableLike(node *tsapi.Node) bool {
	switch node.Kind {
	case tsapi.KindBindingElement, tsapi.KindEnumMember, tsapi.KindParameter, tsapi.KindPropertyAssignment,
		tsapi.KindPropertyDeclaration, tsapi.KindPropertySignature, tsapi.KindShorthandPropertyAssignment,
		tsapi.KindVariableDeclaration:
		return true
	}
	return false
}

// canHaveJSDoc is TypeScript 5.9's canHaveJSDoc (TypeScript 7 has no
// JSDocFunctionType, a JavaScript type).
func canHaveJSDoc(node *tsapi.Node) bool {
	switch node.Kind {
	case tsapi.KindArrowFunction, tsapi.KindBinaryExpression, tsapi.KindBlock, tsapi.KindBreakStatement,
		tsapi.KindCallSignature, tsapi.KindCaseClause, tsapi.KindClassDeclaration, tsapi.KindClassExpression,
		tsapi.KindClassStaticBlockDeclaration, tsapi.KindConstructor, tsapi.KindConstructorType,
		tsapi.KindConstructSignature, tsapi.KindContinueStatement, tsapi.KindDebuggerStatement, tsapi.KindDoStatement,
		tsapi.KindElementAccessExpression, tsapi.KindEmptyStatement, tsapi.KindEndOfFile, tsapi.KindEnumDeclaration,
		tsapi.KindEnumMember, tsapi.KindExportAssignment, tsapi.KindExportDeclaration, tsapi.KindExportSpecifier,
		tsapi.KindExpressionStatement, tsapi.KindForInStatement, tsapi.KindForOfStatement, tsapi.KindForStatement,
		tsapi.KindFunctionDeclaration, tsapi.KindFunctionExpression, tsapi.KindFunctionType, tsapi.KindGetAccessor,
		tsapi.KindIdentifier, tsapi.KindIfStatement, tsapi.KindImportDeclaration, tsapi.KindImportEqualsDeclaration,
		tsapi.KindIndexSignature, tsapi.KindInterfaceDeclaration, tsapi.KindJSDocSignature,
		tsapi.KindLabeledStatement, tsapi.KindMethodDeclaration, tsapi.KindMethodSignature, tsapi.KindModuleDeclaration,
		tsapi.KindNamedTupleMember, tsapi.KindNamespaceExportDeclaration, tsapi.KindObjectLiteralExpression,
		tsapi.KindParameter, tsapi.KindParenthesizedExpression, tsapi.KindPropertyAccessExpression,
		tsapi.KindPropertyAssignment, tsapi.KindPropertyDeclaration, tsapi.KindPropertySignature,
		tsapi.KindReturnStatement, tsapi.KindSemicolonClassElement, tsapi.KindSetAccessor,
		tsapi.KindShorthandPropertyAssignment, tsapi.KindSpreadAssignment, tsapi.KindSwitchStatement,
		tsapi.KindThrowStatement, tsapi.KindTryStatement, tsapi.KindTypeAliasDeclaration, tsapi.KindTypeParameter,
		tsapi.KindVariableDeclaration, tsapi.KindVariableStatement, tsapi.KindWhileStatement, tsapi.KindWithStatement:
		return true
	}
	return false
}

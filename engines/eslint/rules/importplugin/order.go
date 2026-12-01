package importplugin

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// orderTypes are the import types the groups option names.
var orderTypes = []string{"builtin", "external", "internal", "unknown", "parent", "sibling", "index", "object", "type"}

var orderDefaultGroups = []any{"builtin", "external", "parent", "sibling", "index"}

// orderEntry is an import, require, export or named specifier the rule
// ranks. The rule shares entries between the lists it reports, and the
// out-of-order reports change their display names.
type orderEntry struct {
	node        ast.Node
	value       string
	displayName string
	// typ is "import", "import:object", "require" or "export".
	typ string
	// kind is the specifier's importKind or exportKind, "" when undefined.
	kind        string
	alias       string
	hasAlias    bool
	rank        float64
	isMultiline bool
}

// orderPathGroup is a pathGroups item with its computed position.
type orderPathGroup struct {
	pattern        string
	patternOptions map[string]any
	hasOptions     bool
	group          string
	position       float64
}

type orderRanks struct {
	groups       map[string]float64
	omittedTypes []string
	pathGroups   []orderPathGroup
	maxPosition  float64
}

// orderReverse ports reverse: copies of the entries in reverse order with
// negated ranks.
func orderReverse(entries []*orderEntry) []*orderEntry {
	out := make([]*orderEntry, len(entries))
	for i, e := range entries {
		copied := *e
		copied.rank = -e.rank
		out[len(entries)-1-i] = &copied
	}
	return out
}

func orderTokensOrCommentsAfter(sc *linter.SourceCode, node linter.Ranged, count int) []*linter.Token {
	var result []*linter.Token
	current := node
	for i := 0; i < count; i++ {
		t := sc.GetTokenOrCommentAfter(current, 0)
		if t == nil {
			break
		}
		result = append(result, t)
		current = t
	}
	return result
}

func orderTokensOrCommentsBefore(sc *linter.SourceCode, node linter.Ranged, count int) []*linter.Token {
	var result []*linter.Token
	current := node
	for i := 0; i < count; i++ {
		t := sc.GetTokenOrCommentBefore(current, 0)
		if t == nil {
			break
		}
		result = append(result, t)
		current = t
	}
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result
}

func orderTakeTokensAfterWhile(sc *linter.SourceCode, node linter.Ranged, condition func(*linter.Token) bool) []*linter.Token {
	var result []*linter.Token
	for _, t := range orderTokensOrCommentsAfter(sc, node, 100) {
		if !condition(t) {
			break
		}
		result = append(result, t)
	}
	return result
}

func orderTakeTokensBeforeWhile(sc *linter.SourceCode, node linter.Ranged, condition func(*linter.Token) bool) []*linter.Token {
	tokens := orderTokensOrCommentsBefore(sc, node, 100)
	var result []*linter.Token
	for i := len(tokens) - 1; i >= 0; i-- {
		if !condition(tokens[i]) {
			break
		}
		result = append(result, tokens[i])
	}
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	return result
}

func orderFindOutOfOrder(imported []*orderEntry) []*orderEntry {
	if len(imported) == 0 {
		return nil
	}
	maxSeen := imported[0]
	var out []*orderEntry
	for _, e := range imported {
		if e.rank < maxSeen.rank {
			out = append(out, e)
		}
		if maxSeen.rank < e.rank {
			maxSeen = e
		}
	}
	return out
}

// orderFindRootNode ports findRootNode: the node's ancestor whose parent
// has a body.
func orderFindRootNode(node ast.Node) ast.Node {
	current := node
	for {
		parent := nodeParent(current)
		if parent == nil || nodeHasBody(parent) {
			return current
		}
		current = parent
	}
}

func orderCommentOnSameLineAs(node ast.Node) func(*linter.Token) bool {
	return func(t *linter.Token) bool {
		return (t.Type == "Block" || t.Type == "Line") && t.Loc.Start.Line == t.Loc.End.Line && t.Loc.End.Line == node.GetLoc().End.Line
	}
}

func orderFindEndOfLineWithComments(sc *linter.SourceCode, node ast.Node) int {
	tokens := orderTakeTokensAfterWhile(sc, node, orderCommentOnSameLineAs(node))
	endOfTokens := node.GetRange()[1]
	if len(tokens) > 0 {
		endOfTokens = tokens[len(tokens)-1].Range[1]
	}
	result := endOfTokens
	for i := endOfTokens; i < sc.Length(); i++ {
		c := jsUnitAt(sc, i)
		if c == '\n' {
			result = i + 1
			break
		}
		if c != ' ' && c != '\t' && c != '\r' {
			break
		}
		result = i + 1
	}
	return result
}

func orderFindStartOfLineWithComments(sc *linter.SourceCode, node ast.Node) int {
	tokens := orderTakeTokensBeforeWhile(sc, node, orderCommentOnSameLineAs(node))
	startOfTokens := node.GetRange()[0]
	if len(tokens) > 0 {
		startOfTokens = tokens[0].Range[0]
	}
	result := startOfTokens
	for i := startOfTokens - 1; i > 0; i-- {
		c := jsUnitAt(sc, i)
		if c != ' ' && c != '\t' {
			break
		}
		result = i
	}
	return result
}

// orderFindSpecifierStart ports findSpecifierStart: the end of the comma
// or brace before a specifier.
func orderFindSpecifierStart(sc *linter.SourceCode, node ast.Node) int {
	return sc.GetTokenBefore(node).Range[1]
}

// orderFindSpecifierEnd ports findSpecifierEnd: the start of the comma or
// brace after a specifier.
func orderFindSpecifierEnd(sc *linter.SourceCode, node ast.Node) int {
	return sc.GetTokenAfter(node).Range[0]
}

// orderIsRequireExpression ports isRequireExpression.
func orderIsRequireExpression(expr ast.Node) bool {
	call, ok := expr.(*ast.CallExpression)
	if !ok || nodeIsNil(call) {
		return false
	}
	callee, ok := call.Callee.(*ast.Identifier)
	if !ok || callee.Name != "require" || len(call.Arguments) != 1 {
		return false
	}
	return call.Arguments[0].Type() == "Literal"
}

func orderIsSupportedRequireModule(node ast.Node) bool {
	declaration, ok := node.(*ast.VariableDeclaration)
	if !ok || len(declaration.Declarations) != 1 {
		return false
	}
	decl := declaration.Declarations[0].(*ast.VariableDeclarator)
	if nodeIsNil(decl.ID) || (decl.ID.Type() != "Identifier" && decl.ID.Type() != "ObjectPattern") {
		return false
	}
	if orderIsRequireExpression(decl.Init) {
		return true
	}
	call, ok := decl.Init.(*ast.CallExpression)
	if !ok || nodeIsNil(call) {
		return false
	}
	member, ok := call.Callee.(*ast.MemberExpression)
	return ok && orderIsRequireExpression(member.Object)
}

func orderCanCrossNodeWhileReorder(node ast.Node) bool {
	if orderIsSupportedRequireModule(node) {
		return true
	}
	switch n := node.(type) {
	case *ast.ImportDeclaration:
		return len(n.Specifiers) > 0
	case *ast.TSImportEqualsDeclaration:
		v, _ := n.ModuleReference.Prop("expression")
		expression, _ := v.(ast.Node)
		return !nodeIsNil(expression)
	}
	return false
}

// orderCanReorderItems ports canReorderItems: whether every statement
// from the first to the second node can be moved across. Upstream sorts
// the two indexes with Array#sort without a comparator, which compares
// them as strings (10 before 9); the port sorts them as numbers.
func orderCanReorderItems(firstNode, secondNode ast.Node) bool {
	body, _ := nodeBody(nodeParent(firstNode))
	indexOf := func(n ast.Node) int {
		for i, s := range body {
			if s == n {
				return i
			}
		}
		return -1
	}
	firstIndex, secondIndex := indexOf(firstNode), indexOf(secondNode)
	if firstIndex > secondIndex {
		firstIndex, secondIndex = secondIndex, firstIndex
	}
	start := firstIndex
	if start < 0 {
		start += len(body)
		if start < 0 {
			start = 0
		}
	}
	end := secondIndex + 1
	if end < 0 {
		end += len(body)
	}
	end = min(end, len(body))
	for i := start; i < end; i++ {
		if !orderCanCrossNodeWhileReorder(body[i]) {
			return false
		}
	}
	return true
}

func orderImportDescription(sc *linter.SourceCode, e *orderEntry) string {
	if e.typ == "export" {
		if nodeKind(sc, e.node, "exportKind") == "type" {
			return "type export"
		}
		return "export"
	}
	switch nodeKind(sc, e.node, "importKind") {
	case "type":
		return "type import"
	case "typeof":
		return "typeof import"
	}
	return "import"
}

const (
	orderCategoryNamed   = "named"
	orderCategoryImport  = "import"
	orderCategoryExports = "exports"
)

func orderFixOutOfOrder(ctx *linter.RuleContext, firstNode, secondNode *orderEntry, order, category string) {
	isNamed := category == orderCategoryNamed
	isExports := category == orderCategoryExports
	sc := ctx.SourceCode
	var firstRoot, secondRoot ast.Node
	var firstRootStart, firstRootEnd, secondRootStart, secondRootEnd int
	if isNamed {
		firstRoot, secondRoot = firstNode.node, secondNode.node
		firstRootStart = orderFindSpecifierStart(sc, firstRoot)
		firstRootEnd = orderFindSpecifierEnd(sc, firstRoot)
		secondRootStart = orderFindSpecifierStart(sc, secondRoot)
		secondRootEnd = orderFindSpecifierEnd(sc, secondRoot)
	} else {
		firstRoot, secondRoot = orderFindRootNode(firstNode.node), orderFindRootNode(secondNode.node)
		firstRootStart = orderFindStartOfLineWithComments(sc, firstRoot)
		firstRootEnd = orderFindEndOfLineWithComments(sc, firstRoot)
		secondRootStart = orderFindStartOfLineWithComments(sc, secondRoot)
		secondRootEnd = orderFindEndOfLineWithComments(sc, secondRoot)
	}
	if firstNode.displayName == secondNode.displayName {
		if firstNode.hasAlias && firstNode.alias != "" {
			firstNode.displayName = firstNode.displayName + " as " + firstNode.alias
		}
		if secondNode.hasAlias && secondNode.alias != "" {
			secondNode.displayName = secondNode.displayName + " as " + secondNode.alias
		}
	}
	firstImport := orderImportDescription(sc, firstNode) + " of `" + firstNode.displayName + "`"
	secondImport := "`" + secondNode.displayName + "` " + orderImportDescription(sc, secondNode)
	message := secondImport + " should occur " + order + " " + firstImport
	descriptor := linter.ReportDescriptor{Node: secondNode.node, Message: message}
	text := func(start, end int) string { return jsSlice(sc, start, end) }
	if isNamed {
		firstCode := text(firstRootStart, firstRoot.GetRange()[1])
		firstTrivia := text(firstRoot.GetRange()[1], firstRootEnd)
		secondCode := text(secondRootStart, secondRoot.GetRange()[1])
		secondTrivia := text(secondRoot.GetRange()[1], secondRootEnd)
		switch order {
		case "before":
			trimmedTrivia := jsTrimEnd(secondTrivia)
			gapCode := text(firstRootEnd, secondRootStart-1)
			whitespaces := secondTrivia[len(trimmedTrivia):]
			descriptor.Fix = func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceTextRange(ast.Range{firstRootStart, secondRootEnd}, secondCode+","+trimmedTrivia+firstCode+firstTrivia+gapCode+whitespaces))
			}
		case "after":
			trimmedTrivia := jsTrimEnd(firstTrivia)
			gapCode := text(secondRootEnd+1, firstRootStart)
			whitespaces := firstTrivia[len(trimmedTrivia):]
			descriptor.Fix = func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceTextRange(ast.Range{secondRootStart, firstRootEnd}, gapCode+firstCode+","+trimmedTrivia+secondCode+whitespaces))
			}
		}
	} else {
		canFix := isExports || orderCanReorderItems(firstRoot, secondRoot)
		newCode := jsSubstring(sc, secondRootStart, secondRootEnd)
		if !strings.HasSuffix(newCode, "\n") {
			newCode += "\n"
		}
		if canFix {
			switch order {
			case "before":
				replacement := newCode + jsSubstring(sc, firstRootStart, secondRootStart)
				descriptor.Fix = func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceTextRange(ast.Range{firstRootStart, secondRootEnd}, replacement))
				}
			case "after":
				replacement := jsSubstring(sc, secondRootEnd, firstRootEnd) + newCode
				descriptor.Fix = func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceTextRange(ast.Range{secondRootStart, firstRootEnd}, replacement))
				}
			}
		}
	}
	ctx.Report(descriptor)
}

func orderReportOutOfOrder(ctx *linter.RuleContext, imported, outOfOrder []*orderEntry, order, category string) {
	for _, imp := range outOfOrder {
		var found *orderEntry
		for _, item := range imported {
			if item.rank > imp.rank {
				found = item
				break
			}
		}
		orderFixOutOfOrder(ctx, found, imp, order, category)
	}
}

func orderMakeOutOfOrderReport(ctx *linter.RuleContext, imported []*orderEntry, category string) {
	outOfOrder := orderFindOutOfOrder(imported)
	if len(outOfOrder) == 0 {
		return
	}
	reversedImported := orderReverse(imported)
	reversedOrder := orderFindOutOfOrder(reversedImported)
	if len(reversedOrder) < len(outOfOrder) {
		orderReportOutOfOrder(ctx, reversedImported, reversedOrder, "after", category)
		return
	}
	orderReportOutOfOrder(ctx, imported, outOfOrder, "before", category)
}

type orderAlphabetize struct {
	order           string
	orderImportKind string
	caseInsensitive bool
}

// orderToLowerCase ports String.prototype.toLowerCase, whose mapping of
// U+0130 has two code points.
func orderToLowerCase(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "\u0130", "i\u0307"))
}

func orderSorter(sc *linter.SourceCode, options orderAlphabetize) func(a, b *orderEntry) float64 {
	multiplier := -1.0
	if options.order == "asc" {
		multiplier = 1
	}
	multiplierImportKind := 0.0
	if options.orderImportKind != "ignore" {
		multiplierImportKind = -1
		if options.orderImportKind == "asc" {
			multiplierImportKind = 1
		}
	}
	normalized := func(e *orderEntry) string {
		if options.caseInsensitive {
			return orderToLowerCase(e.value)
		}
		return e.value
	}
	kindOf := func(e *orderEntry) string {
		if k := nodeKind(sc, e.node, "importKind"); k != "" {
			return k
		}
		return "value"
	}
	return func(nodeA, nodeB *orderEntry) float64 {
		importA, importB := normalized(nodeA), normalized(nodeB)
		result := 0
		if !strings.Contains(importA, "/") && !strings.Contains(importB, "/") {
			result = jsvalue.CompareUTF16(importA, importB)
		} else {
			partsA, partsB := strings.Split(importA, "/"), strings.Split(importB, "/")
			a, b := len(partsA), len(partsB)
			for i := 0; i < min(a, b); i++ {
				relative := func(s string) bool { return s == "." || s == ".." }
				if i == 0 && relative(partsA[i]) && relative(partsB[i]) {
					if partsA[i] != partsB[i] {
						break
					}
					continue
				}
				result = jsvalue.CompareUTF16(partsA[i], partsB[i])
				if result != 0 {
					break
				}
			}
			if result == 0 && a != b {
				if a < b {
					result = -1
				} else {
					result = 1
				}
			}
		}
		r := float64(result) * multiplier
		if r == 0 && multiplierImportKind != 0 {
			r = multiplierImportKind * float64(jsvalue.CompareUTF16(kindOf(nodeA), kindOf(nodeB)))
		}
		return r
	}
}

// orderParseInt ports parseInt(string, 10).
func orderParseInt(s string) float64 {
	s = strings.TrimLeftFunc(s, jsvalue.IsWhiteSpaceOrLineTerminator)
	sign := 1.0
	if strings.HasPrefix(s, "-") {
		sign = -1
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	end := 0
	for end < len(s) && s[end] >= '0' && s[end] <= '9' {
		end++
	}
	if end == 0 {
		return math.NaN()
	}
	v, _ := strconv.ParseFloat(s[:end], 64)
	return sign * v
}

// orderUndefinedKind is ${importKind} of a node without one.
func orderKeyKind(sc *linter.SourceCode, e *orderEntry) string {
	if k := nodeKind(sc, e.node, "importKind"); k != "" {
		return k
	}
	return "undefined"
}

// orderMutateRanksToAlphabetize ports mutateRanksToAlphabetize: each
// entry gets a rank that orders the entries of its group alphabetically.
// Entries with the same value and import kind share the rank given last.
func orderMutateRanksToAlphabetize(sc *linter.SourceCode, imported []*orderEntry, options orderAlphabetize) {
	groups := map[string][]*orderEntry{}
	var keys []string
	for _, e := range imported {
		key := jsvalue.NumberToString(e.rank)
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], e)
	}
	sorter := orderSorter(sc, options)
	sort.SliceStable(keys, func(i, j int) bool {
		return jsvalue.StringToNumber(keys[i]) < jsvalue.StringToNumber(keys[j])
	})
	for _, key := range keys {
		v8V8Sort(groups[key], sorter)
	}
	ranks := map[string]float64{}
	newRank := 0.0
	for _, key := range keys {
		for _, e := range groups[key] {
			ranks[e.value+"|"+orderKeyKind(sc, e)] = orderParseInt(key) + newRank
			newRank++
		}
	}
	for _, e := range imported {
		e.rank = ranks[e.value+"|"+orderKeyKind(sc, e)]
	}
}

func orderComputePathRank(ranks *orderRanks, path string) (float64, bool) {
	for _, pg := range ranks.pathGroups {
		options := pg.patternOptions
		if !pg.hasOptions {
			options = map[string]any{"nocomment": true}
		}
		if importMinimatch(path, pg.pattern, options) {
			return ranks.groups[pg.group] + pg.position/ranks.maxPosition, true
		}
	}
	return 0, false
}

// orderConvertGroupsToRanks ports convertGroupsToRanks.
func orderConvertGroupsToRanks(groups []any) (map[string]float64, []string) {
	ranks := map[string]float64{}
	for index, group := range groups {
		items, ok := group.([]any)
		if !ok {
			items = []any{group}
		}
		for _, item := range items {
			ranks[jsString(item)] = float64(index * 2)
		}
	}
	var omitted []string
	for _, t := range orderTypes {
		if _, ok := ranks[t]; !ok {
			omitted = append(omitted, t)
		}
	}
	for _, t := range omitted {
		ranks[t] = float64(len(groups) * 2)
	}
	return ranks, omitted
}

// orderConvertPathGroups ports convertPathGroupsForRanks.
func orderConvertPathGroups(pathGroups []any) ([]orderPathGroup, float64) {
	after := map[string]float64{}
	before := map[string][]int{}
	var beforeOrder, afterOrder []string
	var transformed []orderPathGroup
	for index, item := range pathGroups {
		m, _ := item.(map[string]any)
		pg := orderPathGroup{group: jsString(m["group"])}
		pg.pattern, _ = m["pattern"].(string)
		if opts, ok := m["patternOptions"]; ok && jsTruthy(opts) {
			pg.patternOptions, _ = opts.(map[string]any)
			pg.hasOptions = true
		}
		switch m["position"] {
		case "after":
			if after[pg.group] == 0 {
				if _, ok := after[pg.group]; !ok {
					afterOrder = append(afterOrder, pg.group)
				}
				after[pg.group] = 1
			}
			pg.position = after[pg.group]
			after[pg.group]++
		case "before":
			if _, ok := before[pg.group]; !ok {
				beforeOrder = append(beforeOrder, pg.group)
			}
			before[pg.group] = append(before[pg.group], index)
		}
		transformed = append(transformed, pg)
	}
	maxPosition := 1.0
	for _, group := range beforeOrder {
		indexes := before[group]
		for i, groupIndex := range indexes {
			transformed[groupIndex].position = -1 * float64(len(indexes)-i)
		}
		maxPosition = math.Max(maxPosition, float64(len(indexes)))
	}
	for _, group := range afterOrder {
		maxPosition = math.Max(maxPosition, after[group]-1)
	}
	if maxPosition > 10 {
		return transformed, math.Pow(10, math.Ceil(math.Log10(maxPosition)))
	}
	return transformed, 10
}

// importOrder ports rules/order.js.
func importOrder(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	stringOption := func(key, fallback string) string {
		if v, ok := options[key]; ok && jsTruthy(v) {
			return jsString(v)
		}
		return fallback
	}
	newlinesBetweenImports := stringOption("newlines-between", "ignore")
	newlinesBetweenTypeOnlyImports := stringOption("newlines-between-types", newlinesBetweenImports)
	excludedImportTypes := map[string]bool{"builtin": true, "external": true, "object": true}
	if v, ok := options["pathGroupsExcludedImportTypes"]; ok && jsTruthy(v) {
		excludedImportTypes = map[string]bool{}
		if list, ok := v.([]any); ok {
			for _, item := range list {
				if s, ok := item.(string); ok {
					excludedImportTypes[s] = true
				}
			}
		}
	}
	sortTypesGroup := jsTruthy(options["sortTypesGroup"])
	consolidateIslands := stringOption("consolidateIslands", "never")

	namedTypes := "mixed"
	var namedImport, namedExport, namedRequire, namedCJSExports bool
	switch named := options["named"].(type) {
	case map[string]any:
		pick := func(key string) bool {
			if v, ok := named[key]; ok {
				return jsTruthy(v)
			}
			return jsTruthy(named["enabled"])
		}
		namedImport, namedExport, namedRequire, namedCJSExports = pick("import"), pick("export"), pick("require"), pick("cjsExports")
		if v, ok := named["types"]; ok {
			namedTypes = jsString(v)
		}
	default:
		enabled := jsTruthy(named)
		namedImport, namedExport, namedRequire, namedCJSExports = enabled, enabled, enabled, enabled
	}
	var namedGroups []string
	switch namedTypes {
	case "mixed":
	case "types-last":
		namedGroups = []string{"value"}
	default:
		namedGroups = []string{"type"}
	}

	alphabetize := orderAlphabetize{order: "ignore", orderImportKind: "ignore"}
	if a, ok := options["alphabetize"].(map[string]any); ok {
		if v, ok := a["order"]; ok && jsTruthy(v) {
			alphabetize.order = jsString(v)
		}
		if v, ok := a["orderImportKind"]; ok && jsTruthy(v) {
			alphabetize.orderImportKind = jsString(v)
		}
		alphabetize.caseInsensitive = jsTruthy(a["caseInsensitive"])
	}
	distinctGroup := true
	if v, ok := options["distinctGroup"]; ok && v != nil {
		distinctGroup = jsTruthy(v)
	}

	pathGroupsOption, _ := options["pathGroups"].([]any)
	pathGroups, maxPosition := orderConvertPathGroups(pathGroupsOption)
	groupsOption := orderDefaultGroups
	if v, ok := options["groups"]; ok && jsTruthy(v) {
		groupsOption, _ = v.([]any)
	}
	groups, omittedTypes := orderConvertGroupsToRanks(groupsOption)
	ranks := &orderRanks{groups: groups, omittedTypes: omittedTypes, pathGroups: pathGroups, maxPosition: maxPosition}

	isTypeGroupInGroups := true
	for _, t := range omittedTypes {
		if t == "type" {
			isTypeGroupInGroups = false
		}
	}
	isSortingTypesGroup := isTypeGroupInGroups && sortTypesGroup

	// The imports and exports of each block, in the order of the blocks'
	// first entries.
	var importBlocks, exportBlocks []ast.Node
	importMap := map[ast.Node][]*orderEntry{}
	exportMap := map[ast.Node][]*orderEntry{}
	addImport := func(block ast.Node, e *orderEntry) {
		if _, ok := importMap[block]; !ok {
			importBlocks = append(importBlocks, block)
		}
		importMap[block] = append(importMap[block], e)
	}
	touchImports := func(block ast.Node) {
		if _, ok := importMap[block]; !ok {
			importBlocks = append(importBlocks, block)
			importMap[block] = nil
		}
	}

	// computeRank ports computeRank. Upstream returns -1 for an import
	// without a rank, which is also the rank of an import that the first
	// of ten pathGroups positioned "before" a group of rank 0 matches
	// (0 + -10/10); upstream leaves that import out. The port returns
	// whether there is a rank separately.
	computeRank := func(e *orderEntry) (float64, bool) {
		isTypeOnlyImport := nodeKind(sc, e.node, "importKind") == "type"
		isExcludedFromPathRank := isTypeOnlyImport && isTypeGroupInGroups && excludedImportTypes["type"]
		var impType string
		switch {
		case e.typ == "import:object":
			impType = "object"
		case isTypeOnlyImport && isTypeGroupInGroups && !isSortingTypesGroup:
			impType = "type"
		default:
			impType = importType(e.value, ctx)
		}
		rank, found := 0.0, false
		if !excludedImportTypes[impType] && !isExcludedFromPathRank {
			rank, found = orderComputePathRank(ranks, e.value)
		}
		if !found {
			r, ok := ranks.groups[impType]
			if !ok {
				return 0, false
			}
			rank = r
		}
		if isTypeOnlyImport && isSortingTypesGroup {
			rank = ranks.groups["type"] + rank/10
		}
		if e.typ != "import" && !strings.HasPrefix(e.typ, "import:") {
			rank += 100
		}
		return rank, true
	}
	registerNode := func(block ast.Node, e *orderEntry) {
		touchImports(block)
		rank, ok := computeRank(e)
		if !ok {
			return
		}
		importNode := e.node
		if e.typ == "require" {
			if grand := nodeParent(nodeParent(importNode)); grand != nil && grand.Type() == "VariableDeclaration" {
				importNode = grand
			}
		}
		e.rank = rank
		e.isMultiline = importNode.GetLoc().End.Line != importNode.GetLoc().Start.Line
		addImport(block, e)
	}

	makeNamedOrderReport := func(namedImports []*orderEntry) {
		if len(namedImports) <= 1 {
			return
		}
		for _, e := range namedImports {
			kind := e.kind
			if kind == "" {
				kind = "value"
			}
			rank := -1
			for i, g := range namedGroups {
				if g == kind {
					rank = i
					break
				}
			}
			if rank == -1 {
				rank = len(namedGroups)
			}
			e.rank = float64(rank)
			e.displayName = e.value
			e.value = e.value + ":" + e.alias
		}
		if alphabetize.order != "ignore" {
			orderMutateRanksToAlphabetize(sc, namedImports, alphabetize)
		}
		orderMakeOutOfOrderReport(ctx, namedImports, orderCategoryNamed)
	}

	isCJSExports := func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.MemberExpression:
			object, ok := n.Object.(*ast.Identifier)
			property, ok2 := n.Property.(*ast.Identifier)
			if !ok || !ok2 || object.Name != "module" || property.Name != "exports" {
				return false
			}
			return !orderScopeDeclares(sc, node, "module")
		case *ast.Identifier:
			if n.Name != "exports" {
				return false
			}
			return !orderScopeDeclares(sc, node, "exports")
		}
		return false
	}
	getNamedCJSExports := func(node ast.Node) []string {
		if _, ok := node.(*ast.MemberExpression); !ok {
			return nil
		}
		var result []string
		root := node
		var parent ast.Node
		for {
			member, ok := root.(*ast.MemberExpression)
			if !ok {
				break
			}
			property, ok := member.Property.(*ast.Identifier)
			if !ok {
				return nil
			}
			result = append([]string{property.Name}, result...)
			parent = root
			root = member.Object
		}
		if isCJSExports(root) {
			return result
		}
		if isCJSExports(parent) {
			return result[1:]
		}
		return nil
	}

	listeners := linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			if len(node.Specifiers) == 0 && !jsTruthy(options["warnOnUnassignedImports"]) {
				return
			}
			name, _ := literalValue(node.Source)
			registerNode(nodeParent(node), &orderEntry{node: node, value: name, displayName: name, typ: "import"})
			if namedImport {
				var named []*orderEntry
				for _, s := range node.Specifiers {
					specifier, ok := s.(*ast.ImportSpecifier)
					if !ok {
						continue
					}
					e := &orderEntry{node: specifier, value: orderIdentifierName(specifier.Imported), typ: "import", kind: nodeKind(sc, specifier, "importKind")}
					if specifier.Local.GetRange()[0] != specifier.Imported.GetRange()[0] {
						e.alias, e.hasAlias = orderAliasName(specifier.Local), true
					}
					named = append(named, e)
				}
				makeNamedOrderReport(named)
			}
		},
		"TSImportEqualsDeclaration": func(n ast.Node) {
			node := n.(*ast.TSImportEqualsDeclaration)
			e := &orderEntry{node: node}
			if reference, ok := node.ModuleReference.(*ast.TSExternalModuleReference); ok {
				e.value, _ = literalValue(reference.Expression)
				e.displayName = e.value
				e.typ = "import"
			} else {
				e.displayName = sc.GetText(node.ModuleReference)
				e.typ = "import:object"
			}
			registerNode(nodeParent(node), e)
		},
		"CallExpression": func(n ast.Node) {
			if !isStaticRequire(n) {
				return
			}
			block := orderRequireBlock(n)
			if block == nil {
				return
			}
			name, _ := literalValue(n.(*ast.CallExpression).Arguments[0])
			registerNode(block, &orderEntry{node: n, value: name, displayName: name, typ: "require"})
		},
		"Program:exit": func(ast.Node) {
			for _, block := range importBlocks {
				imported := importMap[block]
				if newlinesBetweenImports != "ignore" || newlinesBetweenTypeOnlyImports != "ignore" {
					orderMakeNewlinesBetweenReport(ctx, imported, newlinesBetweenImports, newlinesBetweenTypeOnlyImports, distinctGroup, isSortingTypesGroup,
						consolidateIslands == "inside-groups" && (newlinesBetweenImports == "always-and-inside-groups" || newlinesBetweenTypeOnlyImports == "always-and-inside-groups"))
				}
				if alphabetize.order != "ignore" {
					orderMutateRanksToAlphabetize(sc, imported, alphabetize)
				}
				orderMakeOutOfOrderReport(ctx, imported, orderCategoryImport)
			}
			for _, block := range exportBlocks {
				if alphabetize.order != "ignore" {
					exported := exportMap[block]
					orderMutateRanksToAlphabetize(sc, exported, alphabetize)
					orderMakeOutOfOrderReport(ctx, exported, orderCategoryExports)
				}
			}
			importBlocks, exportBlocks = nil, nil
			importMap = map[ast.Node][]*orderEntry{}
			exportMap = map[ast.Node][]*orderEntry{}
		},
	}
	if namedRequire {
		listeners["VariableDeclarator"] = func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			pattern, ok := node.ID.(*ast.ObjectPattern)
			if !ok || !orderIsRequireExpression(node.Init) {
				return
			}
			var named []*orderEntry
			for _, p := range pattern.Properties {
				// Upstream reads .key.type of a rest element, which has no
				// key, and throws; the port leaves such a pattern out, as it
				// does other patterns it does not sort.
				property, ok := p.(*ast.Property)
				if !ok {
					return
				}
				if property.Key.Type() != "Identifier" || property.Value.Type() != "Identifier" {
					return
				}
			}
			for _, p := range pattern.Properties {
				property := p.(*ast.Property)
				e := &orderEntry{node: property, value: orderIdentifierName(property.Key), typ: "require"}
				if property.Key.GetRange()[0] != property.Value.GetRange()[0] {
					e.alias, e.hasAlias = orderAliasName(property.Value), true
				}
				named = append(named, e)
			}
			makeNamedOrderReport(named)
		}
	}
	if namedExport {
		listeners["ExportNamedDeclaration"] = func(n ast.Node) {
			node := n.(*ast.ExportNamedDeclaration)
			var named []*orderEntry
			for _, s := range node.Specifiers {
				specifier, ok := s.(*ast.ExportSpecifier)
				if !ok {
					continue
				}
				e := &orderEntry{node: specifier, value: orderIdentifierName(specifier.Local), typ: "export", kind: nodeKind(sc, specifier, "exportKind")}
				if specifier.Local.GetRange()[0] != specifier.Exported.GetRange()[0] {
					e.alias, e.hasAlias = orderAliasName(specifier.Exported), true
				}
				named = append(named, e)
			}
			makeNamedOrderReport(named)
		}
	}
	if namedCJSExports {
		listeners["AssignmentExpression"] = func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			statement := nodeParent(node)
			if statement == nil || statement.Type() != "ExpressionStatement" {
				return
			}
			if isCJSExports(node.Left) {
				object, ok := node.Right.(*ast.ObjectExpression)
				if !ok {
					return
				}
				for _, p := range object.Properties {
					property, ok := p.(*ast.Property)
					if !ok || nodeIsNil(property.Key) || property.Key.Type() != "Identifier" || nodeIsNil(property.Value) || property.Value.Type() != "Identifier" {
						return
					}
				}
				var named []*orderEntry
				for _, p := range object.Properties {
					property := p.(*ast.Property)
					e := &orderEntry{node: property, value: orderIdentifierName(property.Key), typ: "export"}
					if property.Key.GetRange()[0] != property.Value.GetRange()[0] {
						e.alias, e.hasAlias = orderAliasName(property.Value), true
					}
					named = append(named, e)
				}
				makeNamedOrderReport(named)
				return
			}
			nameParts := getNamedCJSExports(node.Left)
			if len(nameParts) == 0 {
				return
			}
			name := strings.Join(nameParts, ".")
			block := nodeParent(statement)
			if _, ok := exportMap[block]; !ok {
				exportBlocks = append(exportBlocks, block)
			}
			exportMap[block] = append(exportMap[block], &orderEntry{node: node, value: name, displayName: name, typ: "export"})
		}
	}
	return listeners
}

// orderIdentifierName returns node.name, "undefined" for nodes without
// one.
func orderIdentifierName(n ast.Node) string {
	if id, ok := n.(*ast.Identifier); ok {
		return id.Name
	}
	return "undefined"
}

// orderAliasName returns the name of an alias identifier, "" for other
// nodes (whose name is undefined).
func orderAliasName(n ast.Node) string {
	if id, ok := n.(*ast.Identifier); ok {
		return id.Name
	}
	return ""
}

// orderScopeDeclares reports whether the scope of the node declares a
// variable of the name.
func orderScopeDeclares(sc *linter.SourceCode, node ast.Node, name string) bool {
	for _, v := range sc.GetScope(node).Variables {
		if v.Name == name {
			return true
		}
	}
	return false
}

// orderRequireBlock ports getRequireBlock: the Program of a require call
// whose value (or a member or call of it) initializes a variable of a
// top-level declaration.
func orderRequireBlock(node ast.Node) ast.Node {
	n := node
	for {
		parent := nodeParent(n)
		if parent == nil {
			return nil
		}
		if member, ok := parent.(*ast.MemberExpression); ok && member.Object == n {
			n = parent
			continue
		}
		if call, ok := parent.(*ast.CallExpression); ok && call.Callee == n {
			n = parent
			continue
		}
		break
	}
	declarator, ok := nodeParent(n).(*ast.VariableDeclarator)
	if !ok {
		return nil
	}
	declaration, ok := nodeParent(declarator).(*ast.VariableDeclaration)
	if !ok {
		return nil
	}
	program, ok := nodeParent(declaration).(*ast.Program)
	if !ok {
		return nil
	}
	return program
}

func orderFixNewLineAfterImport(sc *linter.SourceCode, previous *orderEntry) func(*linter.RuleFixer) []linter.Fix {
	prevRoot := orderFindRootNode(previous.node)
	tokens := orderTakeTokensAfterWhile(sc, prevRoot, orderCommentOnSameLineAs(prevRoot))
	endOfLine := prevRoot.GetRange()[1]
	if len(tokens) > 0 {
		endOfLine = tokens[len(tokens)-1].Range[1]
	}
	return func(f *linter.RuleFixer) []linter.Fix {
		return linter.Fixes(f.InsertTextAfterRange(ast.Range{prevRoot.GetRange()[0], endOfLine}, "\n"))
	}
}

func orderRemoveNewLineAfterImport(sc *linter.SourceCode, current, previous *orderEntry) func(*linter.RuleFixer) []linter.Fix {
	prevRoot := orderFindRootNode(previous.node)
	currRoot := orderFindRootNode(current.node)
	start := orderFindEndOfLineWithComments(sc, prevRoot)
	end := orderFindStartOfLineWithComments(sc, currRoot)
	if !jsIsBlank(jsSubstring(sc, start, end)) {
		return nil
	}
	return func(f *linter.RuleFixer) []linter.Fix {
		return linter.Fixes(f.RemoveRange(ast.Range{start, end}))
	}
}

func orderMakeNewlinesBetweenReport(ctx *linter.RuleContext, imported []*orderEntry, newlinesBetweenImportsOption, newlinesBetweenTypeOnlyImportsOption string, distinctGroup, isSortingTypesGroup, isConsolidatingSpaceBetweenImports bool) {
	sc := ctx.SourceCode
	lines := sc.GetLines()
	emptyLinesBetween := func(current, previous *orderEntry) int {
		start := previous.node.GetLoc().End.Line
		end := min(current.node.GetLoc().Start.Line-1, len(lines))
		count := 0
		for i := start; i < end; i++ {
			if jsvalue.Trim(lines[i]) == "" {
				count++
			}
		}
		return count
	}
	if len(imported) == 0 {
		return
	}
	previous := imported[0]
	for _, current := range imported[1:] {
		empty := emptyLinesBetween(current, previous)
		isStartOfDistinctGroup := current.rank-1 >= previous.rank
		isTypeOnlyImport := nodeKind(sc, current.node, "importKind") == "type"
		isPreviousTypeOnlyImport := nodeKind(sc, previous.node, "importKind") == "type"
		isNormalNextToTypeOnly := isTypeOnlyImport != isPreviousTypeOnlyImport && isSortingTypesGroup
		isTypeOnlyRelevant := isTypeOnlyImport && isSortingTypesGroup

		newlinesBetweenImports := newlinesBetweenImportsOption
		if isSortingTypesGroup && isConsolidatingSpaceBetweenImports && (previous.isMultiline || current.isMultiline) && newlinesBetweenImportsOption == "never" {
			newlinesBetweenImports = "always-and-inside-groups"
		}
		newlinesBetweenTypeOnlyImports := newlinesBetweenTypeOnlyImportsOption
		if isSortingTypesGroup && isConsolidatingSpaceBetweenImports && (isNormalNextToTypeOnly || previous.isMultiline || current.isMultiline) && newlinesBetweenTypeOnlyImportsOption == "never" {
			newlinesBetweenTypeOnlyImports = "always-and-inside-groups"
		}
		isNotIgnored := isTypeOnlyRelevant && newlinesBetweenTypeOnlyImports != "ignore" || !isTypeOnlyRelevant && newlinesBetweenImports != "ignore"
		if isNotIgnored {
			always := func(v string) bool { return v == "always" || v == "always-and-inside-groups" }
			typeRelevant := isTypeOnlyRelevant || isNormalNextToTypeOnly
			shouldAssertNewlineBetweenGroups := typeRelevant && always(newlinesBetweenTypeOnlyImports) || !typeRelevant && always(newlinesBetweenImports)
			shouldAssertNoNewlineWithinGroup := typeRelevant && newlinesBetweenTypeOnlyImports != "always-and-inside-groups" || !typeRelevant && newlinesBetweenImports != "always-and-inside-groups"
			shouldAssertNoNewlineBetweenGroup := !isSortingTypesGroup || !isNormalNextToTypeOnly || newlinesBetweenTypeOnlyImports == "never"
			isNewlineInSameGroup := distinctGroup && current.rank == previous.rank || !distinctGroup && !isStartOfDistinctGroup
			alreadyReported := false
			report := func(message string, fix func(*linter.RuleFixer) []linter.Fix) {
				ctx.Report(linter.ReportDescriptor{Node: previous.node, Message: message, Fix: fix})
			}
			if shouldAssertNewlineBetweenGroups {
				if current.rank != previous.rank && empty == 0 {
					if distinctGroup || isStartOfDistinctGroup {
						alreadyReported = true
						report("There should be at least one empty line between import groups", orderFixNewLineAfterImport(sc, previous))
					}
				} else if empty > 0 && shouldAssertNoNewlineWithinGroup {
					if isNewlineInSameGroup {
						alreadyReported = true
						report("There should be no empty line within import group", orderRemoveNewLineAfterImport(sc, current, previous))
					}
				}
			} else if empty > 0 && shouldAssertNoNewlineBetweenGroup {
				alreadyReported = true
				report("There should be no empty line between import groups", orderRemoveNewLineAfterImport(sc, current, previous))
			}
			if !alreadyReported && isConsolidatingSpaceBetweenImports {
				switch {
				case empty == 0 && current.isMultiline:
					report("There should be at least one empty line between this import and the multi-line import that follows it", orderFixNewLineAfterImport(sc, previous))
				case empty == 0 && previous.isMultiline:
					report("There should be at least one empty line between this multi-line import and the import that follows it", orderFixNewLineAfterImport(sc, previous))
				case empty > 0 && !previous.isMultiline && !current.isMultiline && isNewlineInSameGroup:
					report("There should be no empty lines between this single-line import and the single-line import that follows it", orderRemoveNewLineAfterImport(sc, current, previous))
				}
			}
		}
		previous = current
	}
}

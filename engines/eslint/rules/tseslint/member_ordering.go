package tseslint

import (
	"math"
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("member-ordering", memberOrdering) }

// memberOrderNodeType is getNodeType of member-ordering; "" for null.
func memberOrderNodeType(node ast.Node) string {
	switch n := node.(type) {
	case *ast.TSAbstractMethodDefinition, *ast.MethodDefinition, *ast.TSMethodSignature:
		return stringProp(n, "kind")
	case *ast.TSCallSignatureDeclaration:
		return "call-signature"
	case *ast.TSConstructSignatureDeclaration:
		return "constructor"
	case *ast.TSAbstractPropertyDefinition, *ast.TSPropertySignature:
		if readonly, _ := boolPropOK(n, "readonly"); readonly {
			return "readonly-field"
		}
		return "field"
	case *ast.TSAbstractAccessorProperty, *ast.AccessorProperty:
		return "accessor"
	case *ast.PropertyDefinition:
		if n.Value != nil && (n.Value.Type() == "FunctionExpression" || n.Value.Type() == "ArrowFunctionExpression") {
			return "method"
		}
		if n.Readonly {
			return "readonly-field"
		}
		return "field"
	case *ast.TSIndexSignature:
		if n.Readonly {
			return "readonly-signature"
		}
		return "signature"
	case *ast.StaticBlock:
		return "static-initialization"
	}
	return ""
}

func memberRawName(member ast.Node, sc *linter.SourceCode) string {
	name, nameType := tsutil.GetNameFromMember(member, sc)
	u := utf16Units(name)
	switch nameType {
	case tsutil.MemberNameQuoted:
		if len(u) >= 2 {
			return utf16String(u[1 : len(u)-1])
		}
		return ""
	case tsutil.MemberNamePrivate:
		if len(u) >= 1 {
			return utf16String(u[1:])
		}
	}
	return name
}

// memberOrderName is getMemberName of member-ordering; the second result
// is false for null.
func memberOrderName(node ast.Node, sc *linter.SourceCode) (string, bool) {
	switch n := node.(type) {
	case *ast.TSPropertySignature, *ast.TSMethodSignature, *ast.TSAbstractAccessorProperty, *ast.TSAbstractPropertyDefinition, *ast.AccessorProperty, *ast.PropertyDefinition:
		return memberRawName(n, sc), true
	case *ast.TSAbstractMethodDefinition, *ast.MethodDefinition:
		if stringProp(n, "kind") == "constructor" {
			return "constructor", true
		}
		return memberRawName(n, sc), true
	case *ast.TSConstructSignatureDeclaration:
		return "new", true
	case *ast.TSCallSignatureDeclaration:
		return "call", true
	case *ast.TSIndexSignature:
		return tsutil.GetNameFromIndexSignature(n), true
	case *ast.StaticBlock:
		return "static block", true
	}
	return "", false
}

func isMemberOptional(node ast.Node) bool {
	switch node.Type() {
	case "TSPropertySignature", "TSMethodSignature", "TSAbstractAccessorProperty", "TSAbstractPropertyDefinition", "AccessorProperty", "PropertyDefinition", "TSAbstractMethodDefinition", "MethodDefinition":
		optional, _ := boolPropOK(node, "optional")
		return optional
	}
	return false
}

// memberTypeEntry is an entry of a memberTypes option: a member type or a
// list of member types of the same rank.
type memberTypeEntry struct {
	types   []string
	isArray bool
}

func (e memberTypeEntry) matches(group string) bool {
	return slices.Contains(e.types, group)
}

func memberTypeEntries(v any) ([]memberTypeEntry, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	entries := make([]memberTypeEntry, 0, len(list))
	for _, item := range list {
		switch x := item.(type) {
		case string:
			entries = append(entries, memberTypeEntry{types: []string{x}})
		case []any:
			e := memberTypeEntry{isArray: true}
			for _, s := range x {
				if str, ok := s.(string); ok {
					e.types = append(e.types, str)
				}
			}
			entries = append(entries, e)
		default:
			entries = append(entries, memberTypeEntry{})
		}
	}
	return entries, true
}

func getRankOrder(memberGroups []string, orderConfig []memberTypeEntry) int {
	rank := -1
	for _, group := range memberGroups {
		if rank != -1 {
			break
		}
		rank = slices.IndexFunc(orderConfig, func(e memberTypeEntry) bool { return e.matches(group) })
	}
	return rank
}

func memberAccessibility(node ast.Node) string {
	if a := stringProp(node, "accessibility"); a != "" {
		return a
	}
	if key := tsutil.MemberKey(node); key != nil && key.Type() == "PrivateIdentifier" {
		return "#private"
	}
	return "public"
}

func memberRank(node ast.Node, orderConfig []memberTypeEntry, supportsModifiers bool) int {
	typ := memberOrderNodeType(node)
	if m, ok := node.(*ast.MethodDefinition); ok && m.Value.Type() == "TSEmptyBodyFunctionExpression" {
		return -1
	}
	if typ == "" {
		return len(orderConfig) - 1
	}
	abstract := false
	switch node.Type() {
	case "TSAbstractAccessorProperty", "TSAbstractPropertyDefinition", "TSAbstractMethodDefinition":
		abstract = true
	}
	memberScope := "instance"
	if static, _ := boolPropOK(node, "static"); static {
		memberScope = "static"
	} else if abstract {
		memberScope = "abstract"
	}
	accessibility := memberAccessibility(node)
	var groups []string
	if supportsModifiers {
		decorated := len(tsutil.Decorators(node)) > 0
		switch typ {
		case "readonly-field", "field", "method", "accessor", "get", "set":
			if decorated {
				groups = append(groups, accessibility+"-decorated-"+typ, "decorated-"+typ)
				if typ == "readonly-field" {
					groups = append(groups, accessibility+"-decorated-field", "decorated-field")
				}
			}
		}
		if typ != "readonly-signature" && typ != "signature" && typ != "static-initialization" {
			if typ != "constructor" {
				groups = append(groups, accessibility+"-"+memberScope+"-"+typ, memberScope+"-"+typ)
				if typ == "readonly-field" {
					groups = append(groups, accessibility+"-"+memberScope+"-field", memberScope+"-field")
				}
			}
			groups = append(groups, accessibility+"-"+typ)
			if typ == "readonly-field" {
				groups = append(groups, accessibility+"-field")
			}
		}
	}
	groups = append(groups, typ)
	if typ == "readonly-signature" {
		groups = append(groups, "signature")
	} else if typ == "readonly-field" {
		groups = append(groups, "field")
	}
	return getRankOrder(groups, orderConfig)
}

func groupMembersByType(members []ast.Node, memberTypes []memberTypeEntry, supportsModifiers bool) [][]ast.Node {
	var grouped [][]ast.Node
	ranks := make([]int, len(members))
	for i, m := range members {
		ranks[i] = memberRank(m, memberTypes, supportsModifiers)
	}
	previousRank, hasPrevious := 0, false
	for index, member := range members {
		if index == len(members)-1 {
			continue
		}
		current, next := ranks[index], ranks[index+1]
		if hasPrevious && current == previousRank {
			if len(grouped) > 0 {
				grouped[len(grouped)-1] = append(grouped[len(grouped)-1], member)
			}
		} else if current == next {
			grouped = append(grouped, []ast.Node{member})
			previousRank, hasPrevious = current, true
		}
	}
	return grouped
}

func getLowestRank(ranks []int, target int, order []memberTypeEntry) string {
	lowest := ranks[len(ranks)-1]
	for _, rank := range ranks {
		if rank > target {
			lowest = int(math.Min(float64(lowest), float64(rank)))
		}
	}
	var names []string
	for _, t := range order[lowest].types {
		names = append(names, strings.ReplaceAll(t, "-", " "))
	}
	return strings.Join(names, ", ")
}

// memberOrderConfig is an option value of member-ordering: "never", a
// list of member types, or an object.
type memberOrderConfig struct {
	never            bool
	memberTypes      []memberTypeEntry
	hasMemberTypes   bool
	order            string
	optionalityOrder string
}

func parseMemberOrderConfig(v any) memberOrderConfig {
	switch x := v.(type) {
	case string:
		return memberOrderConfig{never: x == "never"}
	case []any:
		entries, _ := memberTypeEntries(x)
		return memberOrderConfig{memberTypes: entries, hasMemberTypes: true}
	case map[string]any:
		c := memberOrderConfig{}
		c.memberTypes, c.hasMemberTypes = memberTypeEntries(x["memberTypes"])
		c.order, _ = x["order"].(string)
		c.optionalityOrder, _ = x["optionalityOrder"].(string)
		return c
	}
	return memberOrderConfig{}
}

// memberOrdering ports member-ordering.
func memberOrdering(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	configFor := func(key string) memberOrderConfig {
		if v, ok := options[key]; ok && v != nil {
			return parseMemberOrderConfig(v)
		}
		return parseMemberOrderConfig(options["default"])
	}
	checkGroupSort := func(members []ast.Node, groupOrder []memberTypeEntry, supportsModifiers bool) ([][]ast.Node, bool) {
		var previousRanks []int
		var memberGroups [][]ast.Node
		sorted := true
		for _, member := range members {
			rank := memberRank(member, groupOrder, supportsModifiers)
			name, _ := memberOrderName(member, sc)
			if rank == -1 {
				continue
			}
			if len(previousRanks) > 0 && rank < previousRanks[len(previousRanks)-1] {
				ctx.Report(linter.ReportDescriptor{
					Node:      member,
					MessageID: "incorrectGroupOrder",
					Data:      map[string]any{"name": name, "rank": getLowestRank(previousRanks, rank, groupOrder)},
				})
				sorted = false
			} else if len(previousRanks) > 0 && rank == previousRanks[len(previousRanks)-1] {
				memberGroups[len(memberGroups)-1] = append(memberGroups[len(memberGroups)-1], member)
			} else {
				previousRanks = append(previousRanks, rank)
				memberGroups = append(memberGroups, []ast.Node{member})
			}
		}
		return memberGroups, sorted
	}
	naturalOutOfOrder := func(name, previousName, order string) bool {
		if name == previousName {
			return false
		}
		switch order {
		case "alphabetically":
			return jsvalue.CompareUTF16(name, previousName) < 0
		case "alphabetically-case-insensitive":
			return jsvalue.CompareUTF16(strings.ToLower(name), strings.ToLower(previousName)) < 0
		case "natural":
			return naturalCompare(name, previousName) != 1
		case "natural-case-insensitive":
			return naturalCompare(strings.ToLower(name), strings.ToLower(previousName)) != 1
		}
		return false
	}
	checkAlphaSort := func(members []ast.Node, order string) bool {
		previousName := ""
		previousIndex := 0
		sorted := true
		for index, member := range members {
			name, ok := memberOrderName(member, sc)
			if !ok || name == "" {
				continue
			}
			if naturalOutOfOrder(name, previousName, order) {
				// A field whose initializer reads an earlier field cannot
				// move before it.
				if isBlockedByEarlierMemberReferences(member, members[previousIndex:index], sc) {
					continue
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      member,
					MessageID: "incorrectOrder",
					Data:      map[string]any{"beforeMember": previousName, "member": name},
				})
				sorted = false
			}
			previousName = name
			previousIndex = index
		}
		return sorted
	}
	optionalSwitchIndex := func(members []ast.Node) int {
		for i := 1; i < len(members); i++ {
			if isMemberOptional(members[i]) != isMemberOptional(members[i-1]) {
				return i
			}
		}
		return -1
	}
	checkRequiredOrder := func(members []ast.Node, optionalityOrder string) bool {
		switchIndex := optionalSwitchIndex(members)
		report := func(member ast.Node) {
			name, _ := memberOrderName(member, sc)
			optionalOrRequired := "optional"
			if optionalityOrder == "required-first" {
				optionalOrRequired = "required"
			}
			ctx.Report(linter.ReportDescriptor{
				Loc:       linter.LocOf(member.GetLoc()),
				MessageID: "incorrectRequiredMembersOrder",
				Data:      map[string]any{"member": name, "optionalOrRequired": optionalOrRequired},
			})
		}
		if isMemberOptional(members[0]) != (optionalityOrder == "optional-first") {
			report(members[0])
			return false
		}
		for i := switchIndex + 1; i < len(members); i++ {
			if isMemberOptional(members[i]) != isMemberOptional(members[switchIndex]) {
				report(members[switchIndex])
				return false
			}
		}
		return true
	}
	validateMembersOrder := func(members []ast.Node, config memberOrderConfig, supportsModifiers bool) {
		if config.never {
			return
		}
		hasAlphaSort := config.order != "" && config.order != "as-written"
		checkAlphaSortForAllMembers := func(memberSet []ast.Node) {
			if hasAlphaSort && config.hasMemberTypes {
				for _, group := range groupMembersByType(memberSet, config.memberTypes, supportsModifiers) {
					checkAlphaSort(group, config.order)
				}
			}
		}
		checkOrder := func(memberSet []ast.Node) {
			if config.hasMemberTypes {
				grouped, sorted := checkGroupSort(memberSet, config.memberTypes, supportsModifiers)
				if !sorted {
					// Upstream passes all members of the body here, not
					// only memberSet.
					checkAlphaSortForAllMembers(members)
					return
				}
				if hasAlphaSort {
					for _, group := range grouped {
						checkAlphaSort(group, config.order)
					}
				}
			} else if hasAlphaSort {
				checkAlphaSort(memberSet, config.order)
			}
		}
		if config.optionalityOrder == "" {
			checkOrder(members)
			return
		}
		switchIndex := optionalSwitchIndex(members)
		if switchIndex != -1 {
			if !checkRequiredOrder(members, config.optionalityOrder) {
				return
			}
			checkOrder(members[:switchIndex])
			checkOrder(members[switchIndex:])
		} else {
			checkOrder(members)
		}
	}
	classBody := func(node ast.Node) []ast.Node {
		body, _ := nodeProp(node, "body").(*ast.ClassBody)
		if body == nil {
			return nil
		}
		return body.Body
	}
	return linter.Listeners{
		"ClassDeclaration": func(node ast.Node) {
			validateMembersOrder(classBody(node), configFor("classes"), true)
		},
		"ClassExpression": func(node ast.Node) {
			validateMembersOrder(classBody(node), configFor("classExpressions"), true)
		},
		"TSInterfaceDeclaration": func(node ast.Node) {
			body, _ := node.(*ast.TSInterfaceDeclaration).Body.(*ast.TSInterfaceBody)
			if body != nil {
				validateMembersOrder(body.Body, configFor("interfaces"), false)
			}
		},
		"TSTypeLiteral": func(node ast.Node) {
			validateMembersOrder(node.(*ast.TSTypeLiteral).Members, configFor("typeLiterals"), false)
		},
	}
}

// memberInitializer is the initializer of a field or accessor property.
func memberInitializer(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.AccessorProperty:
		return n.Value
	case *ast.PropertyDefinition:
		return n.Value
	}
	return nil
}

// isEvaluatedLater reports whether a node of an initializer is inside a
// function or class of the initializer, which does not run when the
// initializer does.
func isEvaluatedLater(node, initializer ast.Node) bool {
	for current := node; current != initializer.GetParent(); current = current.GetParent() {
		if current == nil {
			panic(linter.TypeError("Expected node to have a parent."))
		}
		switch current.(type) {
		case *ast.ArrowFunctionExpression, *ast.ClassBody, *ast.FunctionExpression:
			return true
		}
	}
	return false
}

// collectImmediateThisPropertyNames is the names of the properties of this
// that an initializer reads when it runs.
func collectImmediateThisPropertyNames(initializer ast.Node) map[string]bool {
	names := map[string]bool{}
	tsutil.ForEachChildESTree(initializer, func(node ast.Node) bool {
		member, ok := node.(*ast.MemberExpression)
		if !ok {
			return false
		}
		if _, isThis := member.Object.(*ast.ThisExpression); !isThis || isEvaluatedLater(node, initializer) {
			return false
		}
		if member.Computed {
			if name, ok := tsutil.GetStaticStringValue(member.Property); ok {
				names[name] = true
			}
			return false
		}
		switch property := member.Property.(type) {
		case *ast.Identifier:
			names[property.Name] = true
		case *ast.PrivateIdentifier:
			names[property.Name] = true
		}
		return false
	})
	return names
}

// isBlockedByEarlierMemberReferences reports whether a member's initializer
// reads one of the members between the previous named member and it that
// has an initializer.
func isBlockedByEarlierMemberReferences(member ast.Node, between []ast.Node, sc *linter.SourceCode) bool {
	initializer := memberInitializer(member)
	if initializer == nil {
		return false
	}
	referencedNames := collectImmediateThisPropertyNames(initializer)
	for _, other := range between {
		otherName, ok := memberOrderName(other, sc)
		if ok && memberInitializer(other) != nil && referencedNames[otherName] {
			return true
		}
	}
	return false
}

package tseslint

import (
	"slices"
	"strings"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("switch-exhaustiveness-check", switchExhaustivenessCheck) }

type switchExhaustivenessCheckOptions struct {
	AllowDefaultCaseForExhaustiveSwitch bool    `json:"allowDefaultCaseForExhaustiveSwitch"`
	ConsiderDefaultExhaustiveForUnions  bool    `json:"considerDefaultExhaustiveForUnions"`
	DefaultCaseCommentPattern           *string `json:"defaultCaseCommentPattern"`
	RequireDefaultForNonUnion           bool    `json:"requireDefaultForNonUnion"`
}

type switchMetadata struct {
	containsNonLiteralType bool
	// defaultCase is the default case, or the comment after the last case
	// that stands for one, or nil.
	defaultCase               linter.Locatable
	missingLiteralBranchTypes []*tsapi.Type
	symbolName                string
	hasSymbol                 bool
}

func isTypeLiteralLikeType(t *tsapi.Type) bool {
	return tu.HasTypeFlags(t, tsapi.TypeFlagsLiteral|tsapi.TypeFlagsUndefined|tsapi.TypeFlagsNull|tsapi.TypeFlagsUniqueESSymbol)
}

// doesTypeContainNonLiteralType reports whether a constituent of a union
// has no literal-like part ("foo" | number, "foo" & { bar: 1 }). A default
// case is never unnecessary for such a type.
func doesTypeContainNonLiteralType(t *tsapi.Type) bool {
	for _, part := range tu.UnionConstituents(t) {
		if !slices.ContainsFunc(tu.IntersectionConstituents(part), isTypeLiteralLikeType) {
			return true
		}
	}
	return false
}

// switchExhaustivenessCheck ports switch-exhaustiveness-check.
func switchExhaustivenessCheck(ctx *linter.RuleContext) linter.Listeners {
	var options switchExhaustivenessCheckOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	commentRegExp := jsregex.MustNew("^no default$", "iu")
	if options.DefaultCaseCommentPattern != nil {
		commentRegExp = optionJSRegExp(*options.DefaultCaseCommentPattern, "u")
	}

	getCommentDefaultCase := func(node *ast.SwitchStatement) linter.Locatable {
		if len(node.Cases) == 0 {
			return nil
		}
		comments := sc.GetCommentsAfter(node.Cases[len(node.Cases)-1])
		if len(comments) == 0 {
			return nil
		}
		comment := comments[len(comments)-1]
		if testJSRegExp(commentRegExp, jsvalue.Trim(comment.Value)) {
			return comment
		}
		return nil
	}
	typeToString := func(t *tsapi.Type) string {
		return services.Checker().TypeToStringEx(t, nil, tsapi.TypeFormatFlagsAllowUniqueESSymbolType|tsapi.TypeFormatFlagsUseAliasDefinedOutsideCurrentScope|tsapi.TypeFormatFlagsUseFullyQualifiedType, nil)
	}
	getSwitchMetadata := func(node *ast.SwitchStatement) switchMetadata {
		var metadata switchMetadata
		for _, c := range node.Cases {
			if c.(*ast.SwitchCase).Test == nil {
				metadata.defaultCase = c
				break
			}
		}
		discriminantType := tu.GetConstrainedTypeAtLocation(services, node.Discriminant)
		if symbol := discriminantType.Symbol(); symbol != nil {
			metadata.symbolName, metadata.hasSymbol = symbol.Name, true
		}
		metadata.containsNonLiteralType = doesTypeContainNonLiteralType(discriminantType)
		var caseTypes []*tsapi.Type
		for _, c := range node.Cases {
			if test := c.(*ast.SwitchCase).Test; test != nil {
				caseType := tu.GetConstrainedTypeAtLocation(services, test)
				if !slices.Contains(caseTypes, caseType) {
					caseTypes = append(caseTypes, caseType)
				}
			}
		}
		isIntrinsicUndefinedType := func(t *tsapi.Type) bool { return tu.HasTypeFlags(t, tsapi.TypeFlagsUndefined) }
		for _, unionPart := range tu.UnionConstituents(discriminantType) {
			for _, intersectionPart := range tu.IntersectionConstituents(unionPart) {
				if slices.Contains(caseTypes, intersectionPart) || !isTypeLiteralLikeType(intersectionPart) {
					continue
				}
				// The missing, optional and undefined types are different
				// objects, all with the Undefined flag.
				if slices.ContainsFunc(caseTypes, isIntrinsicUndefinedType) && isIntrinsicUndefinedType(intersectionPart) {
					continue
				}
				metadata.missingLiteralBranchTypes = append(metadata.missingLiteralBranchTypes, intersectionPart)
			}
		}
		if metadata.defaultCase == nil {
			metadata.defaultCase = getCommentDefaultCase(node)
		}
		// Upstream sorts with localeCompare, which collate approximates.
		collator := collate.New(language.English)
		slices.SortStableFunc(metadata.missingLiteralBranchTypes, func(a, b *tsapi.Type) int {
			return collator.CompareString(typeToString(a), typeToString(b))
		})
		return metadata
	}
	// fixSwitch adds cases for the missing branch types; a nil type
	// stands for the default case.
	fixSwitch := func(f *linter.RuleFixer, node *ast.SwitchStatement, missingBranchTypes []*tsapi.Type, defaultCase linter.Locatable, symbolName string) []linter.Fix {
		var lastCase ast.Node
		if len(node.Cases) > 0 {
			lastCase = node.Cases[len(node.Cases)-1]
		}
		var caseIndent string
		if lastCase != nil {
			caseIndent = strings.Repeat(" ", lastCase.GetLoc().Start.Column)
		} else {
			// Without cases, the indentation of the switch statement; the
			// user formats the result.
			caseIndent = strings.Repeat(" ", node.Loc.Start.Column)
		}
		var missingCases []string
		for _, missingBranchType := range missingBranchTypes {
			if missingBranchType == nil {
				missingCases = append(missingCases, "default: { throw new Error('default case') }")
				continue
			}
			var missingBranchName string
			hasName := false
			if symbol := missingBranchType.Symbol(); symbol != nil {
				missingBranchName, hasName = symbol.Name, true
			}
			var caseTest string
			if tu.HasTypeFlags(missingBranchType, tsapi.TypeFlagsESSymbolLike) {
				caseTest = missingBranchName
			} else {
				caseTest = typeToString(missingBranchType)
			}
			if symbolName != "" && hasName && tsutil.RequiresQuoting(missingBranchName) {
				escaped := strings.NewReplacer("'", "\\'", "\n", "\\n", "\r", "\\r").Replace(missingBranchName)
				caseTest = symbolName + "['" + escaped + "']"
			}
			missingCases = append(missingCases, "case "+caseTest+": { throw new Error('Not implemented yet: "+strings.NewReplacer("\\", "\\\\", "'", "\\'").Replace(caseTest)+" case') }")
		}
		lines := make([]string, len(missingCases))
		for i, code := range missingCases {
			lines[i] = caseIndent + code
		}
		fixString := strings.Join(lines, "\n")
		if lastCase != nil {
			if defaultCase != nil {
				before := ""
				for _, code := range missingCases {
					before += code + "\n" + caseIndent
				}
				return linter.Fixes(f.InsertTextBefore(defaultCase, before))
			}
			return linter.Fixes(f.InsertTextAfter(lastCase, "\n"+fixString))
		}
		openingBrace := sc.GetTokenAfter(node.Discriminant, linter.Filter(astutils.IsOpeningBraceToken))
		closingBrace := sc.GetTokenAfter(node.Discriminant, linter.Filter(astutils.IsClosingBraceToken))
		return linter.Fixes(f.ReplaceTextRange(ast.Range{openingBrace.Range[0], closingBrace.Range[1]}, strings.Join([]string{"{", fixString, caseIndent + "}"}, "\n")))
	}
	checkSwitchExhaustive := func(node *ast.SwitchStatement, metadata switchMetadata) {
		if options.ConsiderDefaultExhaustiveForUnions && metadata.defaultCase != nil {
			return
		}
		if len(metadata.missingLiteralBranchTypes) == 0 {
			return
		}
		names := make([]string, len(metadata.missingLiteralBranchTypes))
		for i, missingType := range metadata.missingLiteralBranchTypes {
			if tu.HasTypeFlags(missingType, tsapi.TypeFlagsESSymbolLike) {
				name := "undefined"
				if symbol := missingType.Symbol(); symbol != nil {
					name = symbol.Name
				}
				names[i] = "typeof " + name
			} else {
				names[i] = typeToString(missingType)
			}
		}
		symbolName := ""
		if metadata.hasSymbol {
			symbolName = metadata.symbolName
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      node.Discriminant,
			MessageID: "switchIsNotExhaustive",
			Data:      map[string]any{"missingBranches": strings.Join(names, " | ")},
			Suggest: []linter.SuggestionDescriptor{{
				MessageID: "addMissingCases",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return fixSwitch(f, node, metadata.missingLiteralBranchTypes, metadata.defaultCase, symbolName)
				},
			}},
		})
	}
	checkSwitchUnnecessaryDefaultCase := func(metadata switchMetadata) {
		if options.AllowDefaultCaseForExhaustiveSwitch {
			return
		}
		if len(metadata.missingLiteralBranchTypes) == 0 && metadata.defaultCase != nil && !metadata.containsNonLiteralType {
			ctx.Report(linter.ReportDescriptor{Node: metadata.defaultCase, MessageID: "dangerousDefaultCase"})
		}
	}
	checkSwitchNoUnionDefaultCase := func(node *ast.SwitchStatement, metadata switchMetadata) {
		if !options.RequireDefaultForNonUnion {
			return
		}
		if metadata.containsNonLiteralType && metadata.defaultCase == nil {
			ctx.Report(linter.ReportDescriptor{
				Node:      node.Discriminant,
				MessageID: "switchIsNotExhaustive",
				Data:      map[string]any{"missingBranches": "default"},
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "addMissingCases",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return fixSwitch(f, node, []*tsapi.Type{nil}, metadata.defaultCase, "")
					},
				}},
			})
		}
	}
	return linter.Listeners{
		"SwitchStatement": func(n ast.Node) {
			node := n.(*ast.SwitchStatement)
			metadata := getSwitchMetadata(node)
			checkSwitchExhaustive(node, metadata)
			checkSwitchUnnecessaryDefaultCase(metadata)
			checkSwitchNoUnionDefaultCase(node, metadata)
		},
	}
}

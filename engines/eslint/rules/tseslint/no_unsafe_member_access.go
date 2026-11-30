package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unsafe-member-access", noUnsafeMemberAccess) }

type memberAccessState int

const (
	memberAccessUnsafe memberAccessState = iota + 1
	memberAccessSafe
	memberAccessChained
)

// noUnsafeMemberAccess ports no-unsafe-member-access.
func noUnsafeMemberAccess(ctx *linter.RuleContext) linter.Listeners {
	allowOptionalChaining := optionBool(ctx.ObjectOption(0), "allowOptionalChaining")
	services := tu.GetParserServices(ctx)
	isNoImplicitThis := tu.IsStrictCompilerOptionEnabled(services.Program.CompilerOptions(), "noImplicitThis")
	stateCache := map[*ast.MemberExpression]memberAccessState{}

	// In value?.outer.middle.inner the innermost member expression is
	// reported; the ChainExpression is above all of them.
	var checkMemberExpression func(node *ast.MemberExpression) memberAccessState
	checkMemberExpression = func(node *ast.MemberExpression) memberAccessState {
		if allowOptionalChaining && node.Optional {
			stateCache[node] = memberAccessChained
			return memberAccessChained
		}
		if cached, ok := stateCache[node]; ok {
			return cached
		}
		if object, ok := node.Object.(*ast.MemberExpression); ok {
			// An unsafe object was reported already; its member is unsafe
			// too.
			if objectState := checkMemberExpression(object); objectState == memberAccessUnsafe {
				stateCache[node] = objectState
				return objectState
			}
		}
		t := services.GetTypeAtLocation(node.Object)
		state := memberAccessSafe
		if tu.IsTypeAnyType(t) {
			state = memberAccessUnsafe
		}
		stateCache[node] = state
		if state == memberAccessUnsafe {
			propertyName := ctx.SourceCode.GetText(node.Property)
			messageID := ""
			if !isNoImplicitThis {
				// this.foo or this.foo[bar]
				if thisExpression := tsutil.GetThisExpression(node); thisExpression != nil {
					thisType := tu.GetConstrainedTypeAtLocation(services, thisExpression)
					if tu.IsTypeAnyType(thisType) {
						messageID = "unsafeThisMemberExpression"
						if tu.IsIntrinsicErrorType(thisType) {
							messageID = "errorThisMemberExpression"
						}
					}
				}
			}
			if messageID == "" {
				messageID = "unsafeMemberExpression"
				if tu.IsIntrinsicErrorType(t) {
					messageID = "errorMemberExpression"
				}
			}
			property := "." + propertyName
			if node.Computed {
				property = "[" + propertyName + "]"
			}
			ctx.Report(linter.ReportDescriptor{Node: node.Property, MessageID: messageID, Data: map[string]any{"property": property}})
		}
		return state
	}

	return linter.Listeners{
		"MemberExpression:not(TSClassImplements MemberExpression, TSInterfaceHeritage MemberExpression)": func(n ast.Node) {
			checkMemberExpression(n.(*ast.MemberExpression))
		},
		"MemberExpression[computed = true] > *.property": func(n ast.Node) {
			if allowOptionalChaining && n.GetParent().(*ast.MemberExpression).Optional {
				return
			}
			// A literal is never any, and an update expression is always a
			// number.
			switch n.Type() {
			case "Literal", "UpdateExpression":
				return
			}
			t := services.GetTypeAtLocation(n)
			if tu.IsTypeAnyType(t) {
				messageID := "unsafeComputedMemberAccess"
				if tu.IsIntrinsicErrorType(t) {
					messageID = "errorComputedMemberAccess"
				}
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: messageID, Data: map[string]any{"property": "[" + ctx.SourceCode.GetText(n) + "]"}})
			}
		},
	}
}

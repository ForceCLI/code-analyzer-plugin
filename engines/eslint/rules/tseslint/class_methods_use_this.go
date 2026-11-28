package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("class-methods-use-this", classMethodsUseThis) }

type classMethodsUseThisContext struct {
	class    ast.Node
	member   ast.Node
	parent   *classMethodsUseThisContext
	usesThis bool
}

// classMethodsUseThis ports class-methods-use-this.
func classMethodsUseThis(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	enforceForClassFields, _ := options["enforceForClassFields"].(bool)
	ignoreOverrideMethods, _ := options["ignoreOverrideMethods"].(bool)
	ignoreImplements := options["ignoreClassesThatImplementAnInterface"]
	exceptMethods := map[string]bool{}
	if list, ok := options["exceptMethods"].([]any); ok {
		for _, m := range list {
			if s, ok := m.(string); ok {
				exceptMethods[s] = true
			}
		}
	}
	sc := ctx.SourceCode
	var stack *classMethodsUseThisContext
	pushContext := func(member ast.Node) {
		if member != nil && member.GetParent().Type() == "ClassBody" {
			stack = &classMethodsUseThisContext{class: member.GetParent().GetParent(), member: member, parent: stack}
		} else {
			stack = &classMethodsUseThisContext{parent: stack}
		}
	}
	enterFunction := func(node ast.Node) {
		switch node.GetParent().Type() {
		case "MethodDefinition", "PropertyDefinition", "AccessorProperty":
			pushContext(node.GetParent())
		default:
			pushContext(nil)
		}
	}
	popContext := func() *classMethodsUseThisContext {
		old := stack
		if stack != nil {
			stack = stack.parent
		}
		return old
	}
	boolProp := func(node ast.Node, name string) bool {
		v, _ := node.Prop(name)
		b, _ := v.(bool)
		return b
	}
	isIncludedInstanceMethod := func(node ast.Node) bool {
		if boolProp(node, "static") {
			return false
		}
		if m, ok := node.(*ast.MethodDefinition); ok && m.Kind == "constructor" {
			return false
		}
		if (node.Type() == "PropertyDefinition" || node.Type() == "AccessorProperty") && !enforceForClassFields {
			return false
		}
		if tsutil.IsComputed(node) || len(exceptMethods) == 0 {
			return true
		}
		hash := ""
		if tsutil.MemberKey(node).Type() == "PrivateIdentifier" {
			hash = "#"
		}
		name, ok := tsutil.GetStaticMemberAccessValue(node, sc)
		return !ok || !exceptMethods[hash+name]
	}
	implementsCount := func(class ast.Node) int {
		v, _ := class.Prop("implements")
		list, _ := v.([]ast.Node)
		return len(list)
	}
	isPublicField := func(member ast.Node) bool {
		v, _ := member.Prop("accessibility")
		s, _ := v.(string)
		return s == "" || s == "public"
	}
	exitFunction := func(node ast.Node) {
		c := popContext()
		if c == nil || c.member == nil || c.usesThis ||
			(ignoreOverrideMethods && boolProp(c.member, "override")) ||
			(ignoreImplements == true && implementsCount(c.class) > 0) ||
			(ignoreImplements == "public-fields" && implementsCount(c.class) > 0 && isPublicField(c.member)) {
			return
		}
		if isIncludedInstanceMethod(c.member) {
			ctx.Report(linter.ReportDescriptor{
				Loc:       linter.LocOf(tsutil.GetFunctionHeadLoc(node, sc)),
				Node:      node,
				MessageID: "missingThis",
				Data:      map[string]any{"name": getFunctionNameWithKind(node, nil)},
			})
		}
	}
	listeners := linter.Listeners{
		"FunctionDeclaration":           func(ast.Node) { pushContext(nil) },
		"FunctionDeclaration:exit":      func(ast.Node) { popContext() },
		"FunctionExpression":            enterFunction,
		"FunctionExpression:exit":       exitFunction,
		"AccessorProperty:exit":         func(ast.Node) { popContext() },
		"AccessorProperty > *.key:exit": func(ast.Node) { pushContext(nil) },
		"PropertyDefinition:exit":       func(ast.Node) { popContext() },
		"PropertyDefinition > *.key:exit": func(ast.Node) {
			pushContext(nil)
		},
		"StaticBlock":      func(ast.Node) { pushContext(nil) },
		"StaticBlock:exit": func(ast.Node) { popContext() },
		"ThisExpression, Super": func(ast.Node) {
			if stack != nil {
				stack.usesThis = true
			}
		},
	}
	if enforceForClassFields {
		listeners["AccessorProperty > ArrowFunctionExpression.value"] = enterFunction
		listeners["AccessorProperty > ArrowFunctionExpression.value:exit"] = exitFunction
		listeners["PropertyDefinition > ArrowFunctionExpression.value"] = enterFunction
		listeners["PropertyDefinition > ArrowFunctionExpression.value:exit"] = exitFunction
	}
	return listeners
}

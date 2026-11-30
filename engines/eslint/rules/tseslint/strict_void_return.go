package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("strict-void-return", strictVoidReturn) }

type strictVoidReturnOptions struct {
	AllowReturnAny bool `json:"allowReturnAny"`
}

// strictVoidReturn ports strict-void-return.
func strictVoidReturn(ctx *linter.RuleContext) linter.Listeners {
	var options strictVoidReturnOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	sc := ctx.SourceCode
	services := tu.GetParserServices(ctx)
	checker := services.Checker()

	isVoidReturningFunctionType := func(t *tsapi.Type) bool {
		var returnTypes []*tsapi.Type
		for _, signature := range tu.GetCallSignaturesOfType(checker, t) {
			returnTypes = append(returnTypes, tu.UnionConstituents(checker.GetReturnTypeOfSignature(signature))...)
		}
		if len(returnTypes) == 0 {
			return false
		}
		for _, rt := range returnTypes {
			if !tu.HasTypeFlags(rt, tsapi.TypeFlagsVoid) {
				return false
			}
		}
		return true
	}
	isNullishOrAny := func(t *tsapi.Type) bool {
		return tu.HasTypeFlags(t, tsapi.TypeFlagsVoidLike|tsapi.TypeFlagsUndefined|tsapi.TypeFlagsNull|tsapi.TypeFlagsAny|tsapi.TypeFlagsNever)
	}
	isVoid := func(t *tsapi.Type) bool {
		return tu.HasTypeFlags(t, tsapi.TypeFlagsVoid)
	}

	// makeSyncFuncFix removes the async keyword and replaces the return
	// type with void.
	makeSyncFuncFix := func(f *linter.RuleFixer, funcNode ast.Node) []linter.Fix {
		var fixes []linter.Fix
		if isAsyncFunction(funcNode) {
			funcHeadNode := funcNode
			switch funcNode.GetParent().(type) {
			case *ast.Property, *ast.MethodDefinition:
				funcHeadNode = funcNode.GetParent()
			}
			asyncToken := sc.GetFirstToken(funcHeadNode, linter.Filter(func(t *linter.Token) bool { return t.Value == "async" }))
			fixes = append(fixes, f.Remove(asyncToken))
		}
		if returnType, ok := signatureReturnType(funcNode).(*ast.TSTypeAnnotation); ok {
			fixes = append(fixes, f.ReplaceText(returnType.TypeAnnotation, "void"))
		}
		return fixes
	}
	addVoidToArrowFix := func(funcNode ast.Node) func(*linter.RuleFixer) []linter.Fix {
		return func(f *linter.RuleFixer) []linter.Fix {
			fixes := makeSyncFuncFix(f, funcNode)
			wrap := tsutil.GetWrappingFixer(sc, tsutil.WrappingFixer{
				Node: functionBody(funcNode),
				Wrap: func(codes ...string) string { return "void " + codes[0] },
			})
			return append(fixes, wrap(f)...)
		}
	}
	wrapInAsyncIIFEFix := func(funcNode ast.Node) func(*linter.RuleFixer) []linter.Fix {
		return func(f *linter.RuleFixer) []linter.Fix {
			fixes := makeSyncFuncFix(f, funcNode)
			body := functionBody(funcNode)
			if _, ok := funcNode.(*ast.ArrowFunctionExpression); ok {
				arrowToken := sc.GetTokenBefore(body, linter.Filter(func(t *linter.Token) bool { return t.Value == "=>" }))
				return append(fixes, f.InsertTextAfter(arrowToken, " void (async () =>"), f.InsertTextAfter(funcNode, ")()"))
			}
			return append(fixes, f.InsertTextBefore(body, "{ (async () => "), f.InsertTextAfter(body, ")(); }"))
		}
	}

	// reportIfNonVoidFunction reports a function that is not allowed where
	// a void function is expected.
	reportIfNonVoidFunction := func(funcNode ast.Node) {
		allowedReturnType := tsapi.TypeFlagsVoid | tsapi.TypeFlagsNever | tsapi.TypeFlagsUndefined
		if options.AllowReturnAny {
			allowedReturnType |= tsapi.TypeFlagsAny
		}
		tsNode := services.ESTreeNodeToTSNode(funcNode)
		actualType := checker.GetApparentType(checker.GetTypeAtLocation(tsNode))
		allowed := true
		for _, signature := range tu.GetCallSignaturesOfType(checker, actualType) {
			for _, rt := range tu.UnionConstituents(checker.GetReturnTypeOfSignature(signature)) {
				if !tu.HasTypeFlags(rt, allowedReturnType) {
					allowed = false
				}
			}
		}
		if allowed {
			return
		}
		switch funcNode.(type) {
		case *ast.ArrowFunctionExpression, *ast.FunctionExpression:
		default:
			ctx.Report(linter.ReportDescriptor{Node: funcNode, MessageID: "nonVoidFunc"})
			return
		}
		if isGeneratorFunction(funcNode) {
			ctx.Report(linter.ReportDescriptor{Loc: linter.LocOf(tsutil.GetFunctionHeadLoc(funcNode, sc)), MessageID: "nonVoidFunc"})
			return
		}
		body := functionBody(funcNode)
		_, blockBody := body.(*ast.BlockStatement)
		if isAsyncFunction(funcNode) {
			if !blockBody {
				var suggest []linter.SuggestionDescriptor
				if astutils.HasSideEffect(body, sc, astutils.SideEffectOptions{}) {
					suggest = []linter.SuggestionDescriptor{{MessageID: "suggestAddVoidOp", Fix: addVoidToArrowFix(funcNode)}}
				}
				ctx.Report(linter.ReportDescriptor{Loc: linter.LocOf(tsutil.GetFunctionHeadLoc(funcNode, sc)), MessageID: "asyncFunc", Suggest: suggest})
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Loc:       linter.LocOf(tsutil.GetFunctionHeadLoc(funcNode, sc)),
				MessageID: "asyncFunc",
				Suggest:   []linter.SuggestionDescriptor{{MessageID: "suggestWrapInAsyncIIFE", Fix: wrapInAsyncIIFEFix(funcNode)}},
			})
			return
		}
		if !blockBody {
			var suggest []linter.SuggestionDescriptor
			if astutils.HasSideEffect(body, sc, astutils.SideEffectOptions{}) {
				suggest = []linter.SuggestionDescriptor{{MessageID: "suggestAddVoidOp", Fix: addVoidToArrowFix(funcNode)}}
			}
			ctx.Report(linter.ReportDescriptor{Node: body, MessageID: "nonVoidReturn", Suggest: suggest})
			return
		}
		if returnType, ok := signatureReturnType(funcNode).(*ast.TSTypeAnnotation); ok {
			if _, isVoidKeyword := returnType.TypeAnnotation.(*ast.TSVoidKeyword); !isVoidKeyword {
				ctx.Report(linter.ReportDescriptor{Node: returnType.TypeAnnotation, MessageID: "nonVoidFunc"})
				return
			}
		}
		for _, statement := range walkStatements(body.(*ast.BlockStatement).Body) {
			ret, ok := statement.(*ast.ReturnStatement)
			if !ok || ret.Argument == nil {
				continue
			}
			returnType := checker.GetTypeAtLocation(services.ESTreeNodeToTSNode(ret.Argument))
			if tu.HasTypeFlags(returnType, allowedReturnType) {
				continue
			}
			returnKeyword := sc.GetFirstToken(ret, linter.Filter(func(t *linter.Token) bool { return t.Value == "return" }))
			ctx.Report(linter.ReportDescriptor{Node: returnKeyword, MessageID: "nonVoidReturn"})
		}
	}

	// checkExpressionNode compares the type of the node with its contextual
	// type and reports whether that is a void function type.
	checkExpressionNode := func(node ast.Node) bool {
		expectedType := services.GetContextualType(node)
		if expectedType != nil && isVoidReturningFunctionType(expectedType) {
			reportIfNonVoidFunction(node)
			return true
		}
		return false
	}

	checkFunctionCallNode := func(callNode ast.Node) {
		var arguments []ast.Node
		switch n := callNode.(type) {
		case *ast.CallExpression:
			arguments = n.Arguments
		case *ast.NewExpression:
			arguments = n.Arguments
		}
		if len(arguments) == 0 {
			return
		}
		callTsNode := services.ESTreeNodeToTSNode(callNode)
		funcType := checker.GetTypeAtLocation(callTsNode.Expression())
		kind := tsapi.SignatureKindConstruct
		if callTsNode.Kind == tsapi.KindCallExpression {
			kind = tsapi.SignatureKindCall
		}
		var funcSignatures []*tsapi.Signature
		for _, t := range tu.UnionConstituents(funcType) {
			funcSignatures = append(funcSignatures, checker.GetSignaturesOfType(t, kind)...)
		}
		for argIdx, argNode := range arguments {
			if _, ok := argNode.(*ast.SpreadElement); ok {
				continue
			}
			var argExpectedReturnTypes []*tsapi.Type
			for _, s := range funcSignatures {
				parameters := s.Parameters()
				if argIdx >= len(parameters) {
					continue
				}
				paramType := checker.GetTypeOfSymbolAtLocation(parameters[argIdx], callTsNode.Expression())
				for _, part := range tu.UnionConstituents(paramType) {
					for _, paramSignature := range checker.GetSignaturesOfType(part, tsapi.SignatureKindCall) {
						argExpectedReturnTypes = append(argExpectedReturnTypes, checker.GetReturnTypeOfSignature(paramSignature))
					}
				}
			}
			allSignaturesReturnVoid := true
			someVoid := false
			allNullishOrAny := true
			for _, t := range argExpectedReturnTypes {
				if !(isVoid(t) || isNullishOrAny(t) || tu.IsTypeParameter(t)) {
					allSignaturesReturnVoid = false
				}
				if isVoid(t) {
					someVoid = true
				}
				if !isNullishOrAny(t) {
					allNullishOrAny = false
				}
			}
			if (len(funcSignatures) == 1 || allSignaturesReturnVoid) && checkExpressionNode(argNode) {
				continue
			}
			if someVoid && allNullishOrAny {
				reportIfNonVoidFunction(argNode)
			}
		}
	}

	checkObjectPropertyNode := func(propNode *ast.Property) {
		valueNode := propNode.Value
		propTsNode := services.ESTreeNodeToTSNode(propNode)
		if propTsNode.Kind == tsapi.KindMethodDeclaration {
			if propTsNode.Name().Kind == tsapi.KindComputedPropertyName {
				return
			}
			objType := services.GetContextualType(propNode.GetParent())
			if objType == nil {
				return
			}
			propSymbol := checker.GetPropertyOfType(objType, propTsNode.Name().Text())
			if propSymbol == nil {
				return
			}
			propExpectedType := checker.GetTypeOfSymbolAtLocation(propSymbol, propTsNode)
			if isVoidReturningFunctionType(propExpectedType) {
				reportIfNonVoidFunction(valueNode)
			}
			return
		}
		checkExpressionNode(valueNode)
	}

	checkClassPropertyNode := func(n ast.Node) {
		propNode := n.(*ast.PropertyDefinition)
		if propNode.Value == nil {
			return
		}
		for _, base := range tu.GetBaseTypesOfClassMember(services, propNode) {
			if isVoidReturningFunctionType(base.BaseMemberType) {
				reportIfNonVoidFunction(propNode.Value)
				return
			}
		}
		checkExpressionNode(propNode.Value)
	}

	checkClassMethodNode := func(n ast.Node) {
		methodNode := n.(*ast.MethodDefinition)
		if _, ok := methodNode.Value.(*ast.TSEmptyBodyFunctionExpression); ok {
			return
		}
		for _, base := range tu.GetBaseTypesOfClassMember(services, methodNode) {
			if isVoidReturningFunctionType(base.BaseMemberType) {
				reportIfNonVoidFunction(methodNode.Value)
				return
			}
		}
	}

	return linter.Listeners{
		"ArrayExpression": func(n ast.Node) {
			for _, element := range n.(*ast.ArrayExpression).Elements {
				if element == nil {
					continue
				}
				if _, ok := element.(*ast.SpreadElement); !ok {
					checkExpressionNode(element)
				}
			}
		},
		"ArrowFunctionExpression": func(n ast.Node) {
			node := n.(*ast.ArrowFunctionExpression)
			if _, ok := node.Body.(*ast.BlockStatement); !ok {
				checkExpressionNode(node.Body)
			}
		},
		"AssignmentExpression": func(n ast.Node) {
			checkExpressionNode(n.(*ast.AssignmentExpression).Right)
		},
		"CallExpression, NewExpression": checkFunctionCallNode,
		"JSXAttribute": func(n ast.Node) {
			if container, ok := n.(*ast.JSXAttribute).Value.(*ast.JSXExpressionContainer); ok {
				if _, empty := container.Expression.(*ast.JSXEmptyExpression); !empty {
					checkExpressionNode(container.Expression)
				}
			}
		},
		"MethodDefinition": checkClassMethodNode,
		"ObjectExpression": func(n ast.Node) {
			for _, prop := range n.(*ast.ObjectExpression).Properties {
				if p, ok := prop.(*ast.Property); ok {
					checkObjectPropertyNode(p)
				}
			}
		},
		"PropertyDefinition": checkClassPropertyNode,
		"ReturnStatement": func(n ast.Node) {
			if argument := n.(*ast.ReturnStatement).Argument; argument != nil {
				checkExpressionNode(argument)
			}
		},
		"VariableDeclarator": func(n ast.Node) {
			if init := n.(*ast.VariableDeclarator).Init; init != nil {
				checkExpressionNode(init)
			}
		},
	}
}

func isAsyncFunction(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.ArrowFunctionExpression:
		return n.Async
	case *ast.FunctionExpression:
		return n.Async
	case *ast.FunctionDeclaration:
		return n.Async
	}
	return false
}

func isGeneratorFunction(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.FunctionExpression:
		return n.Generator
	case *ast.FunctionDeclaration:
		return n.Generator
	}
	return false
}

func functionBody(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.ArrowFunctionExpression:
		return n.Body
	case *ast.FunctionExpression:
		return n.Body
	case *ast.FunctionDeclaration:
		return n.Body
	}
	return nil
}

// walkStatements is the plugin's walkStatements: the statements of a
// block, with those of nested blocks, switch cases, if branches, loops,
// labeled statements and try statements in place of those statements.
func walkStatements(body []ast.Node) []ast.Node {
	var out []ast.Node
	var walk func(statements []ast.Node)
	walk = func(statements []ast.Node) {
		for _, statement := range statements {
			switch s := statement.(type) {
			case *ast.BlockStatement:
				walk(s.Body)
			case *ast.SwitchStatement:
				for _, c := range s.Cases {
					walk(c.(*ast.SwitchCase).Consequent)
				}
			case *ast.IfStatement:
				walk([]ast.Node{s.Consequent})
				if s.Alternate != nil {
					walk([]ast.Node{s.Alternate})
				}
			case *ast.WhileStatement:
				walk([]ast.Node{s.Body})
			case *ast.DoWhileStatement:
				walk([]ast.Node{s.Body})
			case *ast.ForStatement:
				walk([]ast.Node{s.Body})
			case *ast.ForInStatement:
				walk([]ast.Node{s.Body})
			case *ast.ForOfStatement:
				walk([]ast.Node{s.Body})
			case *ast.WithStatement:
				walk([]ast.Node{s.Body})
			case *ast.LabeledStatement:
				walk([]ast.Node{s.Body})
			case *ast.TryStatement:
				walk([]ast.Node{s.Block})
				if s.Handler != nil {
					walk([]ast.Node{s.Handler.(*ast.CatchClause).Body})
				}
				if s.Finalizer != nil {
					walk([]ast.Node{s.Finalizer})
				}
			default:
				out = append(out, statement)
			}
		}
	}
	walk(body)
	return out
}

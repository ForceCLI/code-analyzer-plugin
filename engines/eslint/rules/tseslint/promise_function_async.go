package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("promise-function-async", promiseFunctionAsync) }

type promiseFunctionAsyncOptions struct {
	AllowAny                  bool     `json:"allowAny"`
	AllowedPromiseNames       []string `json:"allowedPromiseNames"`
	CheckArrowFunctions       bool     `json:"checkArrowFunctions"`
	CheckFunctionDeclarations bool     `json:"checkFunctionDeclarations"`
	CheckFunctionExpressions  bool     `json:"checkFunctionExpressions"`
	CheckMethodDeclarations   bool     `json:"checkMethodDeclarations"`
}

// promiseFunctionAsync ports promise-function-async.
func promiseFunctionAsync(ctx *linter.RuleContext) linter.Listeners {
	var options promiseFunctionAsyncOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	allowedNames := map[string]bool{"Promise": true}
	for _, name := range options.AllowedPromiseNames {
		allowedNames[name] = true
	}
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode

	validateNode := func(node ast.Node) {
		parent := node.GetParent()
		switch p := parent.(type) {
		case *ast.TSAbstractMethodDefinition:
			// An abstract method cannot be async.
			return
		case *ast.Property:
			if p.Kind == "get" || p.Kind == "set" {
				return
			}
		case *ast.MethodDefinition:
			if p.Kind == "get" || p.Kind == "set" {
				return
			}
		}
		checker := services.Checker()
		signatures := checker.GetCallSignatures(services.GetTypeAtLocation(node))
		if len(signatures) == 0 {
			return
		}
		returnTypes := make([]*tsapi.Type, len(signatures))
		for i, signature := range signatures {
			returnTypes[i] = checker.GetReturnTypeOfSignature(signature)
		}
		loc := linter.LocOf(tsutil.GetFunctionHeadLoc(node, sc))
		if !options.AllowAny {
			for _, t := range returnTypes {
				if tu.IsTypeFlagSet(t, tsapi.TypeFlagsAny|tsapi.TypeFlagsUnknown) {
					// No fix, since the return type is not known.
					ctx.Report(linter.ReportDescriptor{Loc: loc, Node: node, MessageID: "missingAsync"})
					return
				}
			}
		}
		// Without a return type annotation, one constituent of the return
		// type that is a promise is enough.
		matchAny := functionReturnTypeOf(node) == nil
		for _, t := range returnTypes {
			if !tu.ContainsAllTypesByName(checker, t, options.AllowAny, allowedNames, matchAny) {
				return
			}
		}
		isHybridReturnType := false
		for _, t := range returnTypes {
			if t.Flags()&tsapi.TypeFlagsUnion == 0 {
				continue
			}
			for _, part := range t.Types() {
				if !tu.ContainsAllTypesByName(checker, part, options.AllowAny, allowedNames, false) {
					isHybridReturnType = true
					break
				}
			}
		}
		messageID := "missingAsync"
		if isHybridReturnType {
			messageID = "missingAsyncHybridReturn"
		}
		ctx.Report(linter.ReportDescriptor{
			Loc:       loc,
			Node:      node,
			MessageID: messageID,
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				method, isMethod := parent.(*ast.MethodDefinition)
				property, isProperty := parent.(*ast.Property)
				if !isMethod && !(isProperty && property.Method) {
					return linter.Fixes(f.InsertTextBefore(node, "async "))
				}
				// A class method or a method shorthand of an object: put
				// `async` before the key, after decorators and modifiers.
				keyToken := sc.GetFirstToken(parent)
				var key ast.Node
				if isMethod {
					key = method.Key
					if len(method.Decorators) > 0 {
						keyToken = sc.GetTokenAfter(method.Decorators[len(method.Decorators)-1])
					}
				} else {
					key = property.Key
				}
				for (keyToken.Type == "Keyword" || keyToken.Type == "Identifier" && keyToken.Value == "override") && keyToken.Range[0] < key.GetRange()[0] {
					keyToken = sc.GetTokenAfter(keyToken)
				}
				code := "async "
				if !sc.IsSpaceBetween(sc.GetTokenBefore(keyToken), keyToken) {
					code = " " + code
				}
				return linter.Fixes(f.InsertTextBefore(keyToken, code))
			},
		})
	}

	listeners := linter.Listeners{
		"FunctionExpression[async = false]": func(n ast.Node) {
			if m, ok := n.GetParent().(*ast.MethodDefinition); ok && m.Kind == "method" {
				if options.CheckMethodDeclarations {
					validateNode(n)
				}
				return
			}
			if options.CheckFunctionExpressions {
				validateNode(n)
			}
		},
	}
	if options.CheckArrowFunctions {
		listeners["ArrowFunctionExpression[async = false]"] = validateNode
	}
	if options.CheckFunctionDeclarations {
		listeners["FunctionDeclaration[async = false]"] = validateNode
	}
	return listeners
}

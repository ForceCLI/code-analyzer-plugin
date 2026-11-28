package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-deprecated"] = noDeprecated
}

// deprecatedModules are no-deprecated's MODULES, in their order.
var deprecatedModules = []struct {
	module string
	names  []string
}{
	{"react", []string{"React"}},
	{"react-addons-perf", []string{"ReactPerf", "Perf"}},
	{"react-dom", []string{"ReactDOM"}},
	{"react-dom/server", []string{"ReactDOMServer"}},
}

func deprecatedModuleNames(module string) ([]string, bool) {
	for _, m := range deprecatedModules {
		if m.module == module {
			return m.names, true
		}
	}
	return nil, false
}

// objectPrototypeKeys are the properties of Object.prototype, which a
// lookup in a plain object finds.
var objectPrototypeKeys = map[string]bool{
	"constructor": true, "__defineGetter__": true, "__defineSetter__": true, "hasOwnProperty": true,
	"__lookupGetter__": true, "__lookupSetter__": true, "isPrototypeOf": true, "propertyIsEnumerable": true,
	"toString": true, "valueOf": true, "__proto__": true, "toLocaleString": true,
}

type deprecation struct {
	version, newMethod, refs string
}

const unsafeLifecycleCodemod = "Use https://github.com/reactjs/react-codemod#rename-unsafe-lifecycles to automatically update your components."

func getDeprecated(pragma string) map[string]deprecation {
	d := map[string]deprecation{}
	d[pragma+".renderComponent"] = deprecation{"0.12.0", pragma + ".render", ""}
	d[pragma+".renderComponentToString"] = deprecation{"0.12.0", pragma + ".renderToString", ""}
	d[pragma+".renderComponentToStaticMarkup"] = deprecation{"0.12.0", pragma + ".renderToStaticMarkup", ""}
	d[pragma+".isValidComponent"] = deprecation{"0.12.0", pragma + ".isValidElement", ""}
	d[pragma+".PropTypes.component"] = deprecation{"0.12.0", pragma + ".PropTypes.element", ""}
	d[pragma+".PropTypes.renderable"] = deprecation{"0.12.0", pragma + ".PropTypes.node", ""}
	d[pragma+".isValidClass"] = deprecation{"0.12.0", "", ""}
	d["this.transferPropsTo"] = deprecation{"0.12.0", "spread operator ({...})", ""}
	d[pragma+".addons.classSet"] = deprecation{"0.13.0", "the npm module classnames", ""}
	d[pragma+".addons.cloneWithProps"] = deprecation{"0.13.0", pragma + ".cloneElement", ""}
	d[pragma+".render"] = deprecation{"0.14.0", "ReactDOM.render", ""}
	d[pragma+".unmountComponentAtNode"] = deprecation{"0.14.0", "ReactDOM.unmountComponentAtNode", ""}
	d[pragma+".findDOMNode"] = deprecation{"0.14.0", "ReactDOM.findDOMNode", ""}
	d[pragma+".renderToString"] = deprecation{"0.14.0", "ReactDOMServer.renderToString", ""}
	d[pragma+".renderToStaticMarkup"] = deprecation{"0.14.0", "ReactDOMServer.renderToStaticMarkup", ""}
	d[pragma+".addons.LinkedStateMixin"] = deprecation{"15.0.0", "", ""}
	d["ReactPerf.printDOM"] = deprecation{"15.0.0", "ReactPerf.printOperations", ""}
	d["Perf.printDOM"] = deprecation{"15.0.0", "Perf.printOperations", ""}
	d["ReactPerf.getMeasurementsSummaryMap"] = deprecation{"15.0.0", "ReactPerf.getWasted", ""}
	d["Perf.getMeasurementsSummaryMap"] = deprecation{"15.0.0", "Perf.getWasted", ""}
	d[pragma+".createClass"] = deprecation{"15.5.0", "the npm module create-react-class", ""}
	d[pragma+".addons.TestUtils"] = deprecation{"15.5.0", "ReactDOM.TestUtils", ""}
	d[pragma+".PropTypes"] = deprecation{"15.5.0", "the npm module prop-types", ""}
	d[pragma+".DOM"] = deprecation{"15.6.0", "the npm module react-dom-factories", ""}
	d["componentWillMount"] = deprecation{"16.9.0", "UNSAFE_componentWillMount", "https://reactjs.org/docs/react-component.html#unsafe_componentwillmount. " + unsafeLifecycleCodemod}
	d["componentWillReceiveProps"] = deprecation{"16.9.0", "UNSAFE_componentWillReceiveProps", "https://reactjs.org/docs/react-component.html#unsafe_componentwillreceiveprops. " + unsafeLifecycleCodemod}
	d["componentWillUpdate"] = deprecation{"16.9.0", "UNSAFE_componentWillUpdate", "https://reactjs.org/docs/react-component.html#unsafe_componentwillupdate. " + unsafeLifecycleCodemod}
	d["ReactDOM.render"] = deprecation{"18.0.0", "createRoot", "https://reactjs.org/link/switch-to-createroot"}
	d["ReactDOM.hydrate"] = deprecation{"18.0.0", "hydrateRoot", "https://reactjs.org/link/switch-to-createroot"}
	d["ReactDOM.unmountComponentAtNode"] = deprecation{"18.0.0", "root.unmount", "https://reactjs.org/link/switch-to-createroot"}
	d["ReactDOMServer.renderToNodeStream"] = deprecation{"18.0.0", "renderToPipeableStream", "https://reactjs.org/docs/react-dom-server.html#rendertonodestream"}
	return d
}

// noDeprecated ports no-deprecated.
func noDeprecated(ctx *linter.RuleContext) linter.Listeners {
	pragma := reactutil.GetFromContext(ctx)
	deprecated := getDeprecated(pragma)
	checkDeprecation := func(node ast.Node, methodName string, methodNode ast.Node) {
		d, ok := deprecated[methodName]
		if !ok || !reactutil.TestReactVersion(ctx, ">= "+d.version) {
			return
		}
		newMethod, refs := "", ""
		if d.newMethod != "" {
			newMethod = ", use " + d.newMethod + " instead"
		}
		if d.refs != "" {
			refs = ", see " + d.refs
		}
		if methodNode == nil {
			methodNode = node
		}
		ctx.Report(linter.ReportDescriptor{Node: methodNode, MessageID: "deprecated", Data: map[string]any{
			"oldMethod": methodName, "version": d.version, "newMethod": newMethod, "refs": refs,
		}})
	}
	getReactModuleName := func(node *ast.VariableDeclarator) string {
		if node.Init == nil {
			return ""
		}
		args := reactutil.Children(node.Init, "arguments")
		initName, _ := reactutil.Name(node.Init)
		moduleName := ""
		for _, m := range deprecatedModules {
			moduleName = ""
			if len(args) > 0 && args[0] != nil {
				if s, ok := stringValue(args[0]); ok && s == m.module {
					moduleName = m.names[0]
				} else {
					moduleName = findName(m.names, initName, node.Init)
				}
			} else {
				moduleName = findName(m.names, initName, node.Init)
			}
			if moduleName != "" {
				break
			}
		}
		return moduleName
	}
	checkLifeCycleMethods := func(n ast.Node) {
		if !reactutil.IsES5Component(ctx, n) && !reactutil.IsES6Component(ctx, n) {
			return
		}
		for _, property := range reactutil.GetComponentProperties(n) {
			checkDeprecation(n, reactutil.GetPropertyName(property), reactutil.GetPropertyNameNode(property))
		}
	}
	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			checkDeprecation(n, ctx.SourceCode.GetText(n), nil)
		},
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			source, _ := stringValue(node.Source)
			names, ok := deprecatedModuleNames(source)
			if !ok {
				return
			}
			for _, s := range node.Specifiers {
				spec, ok := s.(*ast.ImportSpecifier)
				if !ok || spec.Imported == nil {
					continue
				}
				name, ok := reactutil.Name(spec.Imported)
				if !ok {
					continue
				}
				checkDeprecation(n, names[0]+"."+name, spec)
			}
		},
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			reactModuleName := getReactModuleName(node)
			isRequire := false
			isReactRequire := false
			if node.Init != nil {
				isRequire = reactutil.NameIs(reactutil.Child(node.Init, "callee"), "require")
				if args := reactutil.Children(node.Init, "arguments"); len(args) > 0 {
					if s, ok := stringValue(args[0]); ok {
						_, known := deprecatedModuleNames(s)
						isReactRequire = known || objectPrototypeKeys[s]
					}
				}
			}
			pattern, isDestructuring := node.ID.(*ast.ObjectPattern)
			if !(isDestructuring && reactModuleName != "") && !(isDestructuring && isRequire && isReactRequire) {
				return
			}
			prefix := reactModuleName
			if prefix == "" {
				prefix = pragma
			}
			for _, p := range pattern.Properties {
				property, ok := p.(*ast.Property)
				if !ok || property.Key == nil {
					continue
				}
				name, ok := reactutil.Name(property.Key)
				if !ok {
					continue
				}
				checkDeprecation(n, prefix+"."+name, property)
			}
		},
		"ClassDeclaration": checkLifeCycleMethods,
		"ClassExpression":  checkLifeCycleMethods,
		"ObjectExpression": checkLifeCycleMethods,
	}
}

// findName returns the name of names that equals the name of init.
func findName(names []string, initName string, init ast.Node) string {
	if _, ok := init.(*ast.Identifier); !ok {
		return ""
	}
	for _, name := range names {
		if name == initName {
			return name
		}
	}
	return ""
}

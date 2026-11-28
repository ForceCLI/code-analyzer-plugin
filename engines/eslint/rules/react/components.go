package react

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// usedProp is a prop that a component uses (usedPropTypes.js).
type usedProp struct {
	name string
	// allNames is nil when the prop has no path (upstream's undefined).
	allNames []string
	node     ast.Node
}

// defaultProp is a default prop of a component (defaultProps.js).
type defaultProp struct {
	name string
	node ast.Node
}

// component is an entry of Components.js's component list. The fields
// below confidence are those that the shared instructions and the rules
// set with Components.set.
type component struct {
	node       ast.Node
	confidence int

	// declaredPropTypes is nil until a prop types declaration is seen.
	declaredPropTypes     *propMap
	ignorePropsValidation bool

	// usedPropTypes is upstream's usedPropTypes array, nil while it is
	// undefined. It is a pointer so that markPropTypesAsUsed can add to
	// the list the component holds, as upstream pushes to the array.
	usedPropTypes *usedList
	// hasUsedPropTypes is set once Components.set has given the component
	// a usedPropTypes array (possibly empty).
	hasUsedPropTypes                bool
	ignoreUnusedPropTypesValidation bool

	// defaultPropsUnresolved is upstream's defaultProps === 'unresolved';
	// otherwise defaultProps holds the default props in key order, nil
	// when there are none.
	defaultPropsUnresolved bool
	defaultProps           *orderedMap[*defaultProp]

	// extra holds the properties that rules set.
	extra map[string]any
}

func (c *component) flag(name string) bool {
	v, _ := c.extra[name].(bool)
	return v
}

func (c *component) setExtra(name string, value any) {
	if c.extra == nil {
		c.extra = map[string]any{}
	}
	c.extra[name] = value
}

// orderedMap is a JavaScript object with string keys: integer keys come
// first in ascending order, then the other keys in insertion order.
type orderedMap[V any] struct {
	keys   []string
	values map[string]V
}

func newOrderedMap[V any]() *orderedMap[V] {
	return &orderedMap[V]{values: map[string]V{}}
}

func (m *orderedMap[V]) set(key string, v V) {
	if _, ok := m.values[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.values[key] = v
}

func (m *orderedMap[V]) get(key string) (V, bool) {
	v, ok := m.values[key]
	return v, ok
}

func (m *orderedMap[V]) has(key string) bool {
	_, ok := m.values[key]
	return ok
}

func (m *orderedMap[V]) len() int { return len(m.keys) }

// orderedKeys returns the keys in JavaScript's property order.
func (m *orderedMap[V]) orderedKeys() []string {
	var ints, others []string
	for _, k := range m.keys {
		if isArrayIndex(k) {
			ints = append(ints, k)
		} else {
			others = append(others, k)
		}
	}
	if len(ints) > 1 {
		sortNumericStrings(ints)
	}
	return append(ints, others...)
}

func isArrayIndex(k string) bool {
	if k == "" || (len(k) > 1 && k[0] == '0') {
		return false
	}
	n, err := strconv.ParseUint(k, 10, 32)
	return err == nil && n < 4294967295
}

func sortNumericStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0; j-- {
			a, _ := strconv.ParseUint(s[j-1], 10, 32)
			b, _ := strconv.ParseUint(s[j], 10, 32)
			if a <= b {
				break
			}
			s[j-1], s[j] = s[j], s[j-1]
		}
	}
}

func getID(node ast.Node) ast.Range {
	if node == nil {
		return ast.Range{-1, -1}
	}
	return node.GetRange()
}

func usedPropTypesAreEquivalent(a, b *usedProp) bool {
	if a.name != b.name {
		return false
	}
	if a.allNames == nil && b.allNames == nil {
		return true
	}
	if a.allNames != nil && b.allNames != nil && strings.Join(a.allNames, "") == strings.Join(b.allNames, "") {
		return true
	}
	return false
}

// usedList is a usedPropTypes array.
type usedList struct {
	props []*usedProp
}

// used returns the props of the component's usedPropTypes.
func (c *component) used() []*usedProp {
	if c.usedPropTypes == nil {
		return nil
	}
	return c.usedPropTypes.props
}

func mergeUsedPropTypes(list, newList []*usedProp) []*usedProp {
	out := append([]*usedProp{}, list...)
	for _, p := range newList {
		found := false
		for _, q := range list {
			if usedPropTypesAreEquivalent(q, p) {
				found = true
				break
			}
		}
		if !found {
			out = append(out, p)
		}
	}
	return out
}

// components is Components.js's Components: the components of a file by
// the range of their node, in insertion order.
type components struct {
	order []ast.Range
	byID  map[ast.Range]*component

	defaultReactImports []*ast.ImportDefaultSpecifier
	namedReactImports   []*ast.ImportSpecifier
}

func newComponents() *components {
	return &components{byID: map[ast.Range]*component{}}
}

// add adds a node with a confidence (0 banned, 1 maybe, 2 yes), or
// updates the confidence of the entry with the node's range.
func (c *components) add(node ast.Node, confidence int) *component {
	id := getID(node)
	if existing, ok := c.byID[id]; ok {
		if confidence == 0 || existing.confidence == 0 {
			existing.confidence = 0
		} else if confidence > existing.confidence {
			existing.confidence = confidence
		}
		return existing
	}
	comp := &component{node: node, confidence: confidence}
	c.byID[id] = comp
	c.order = append(c.order, id)
	return comp
}

// get returns the component of a node with confidence of at least 1.
func (c *components) get(node ast.Node) *component {
	if node == nil {
		return nil
	}
	if comp, ok := c.byID[getID(node)]; ok && comp.confidence >= 1 {
		return comp
	}
	return nil
}

// set updates the component of node, or of its closest ancestor that is a
// component: used is merged into its used props, and update (when not
// nil) changes the other fields.
func (c *components) set(node ast.Node, used []*usedProp, update func(*component)) {
	comp := c.byID[getID(node)]
	for comp == nil || comp.confidence < 1 {
		if node == nil {
			return
		}
		node = node.GetParent()
		if node == nil {
			return
		}
		comp = c.byID[getID(node)]
	}
	merged := mergeUsedPropTypes(comp.used(), used)
	if update != nil {
		update(comp)
	}
	comp.usedPropTypes = &usedList{props: merged}
	comp.hasUsedPropTypes = true
}

// list returns the components with confidence 2, in insertion order,
// after adding the props used in the components with lower confidence to
// their enclosing component.
func (c *components) list() []*component {
	used := map[ast.Range][]*usedProp{}
	for _, id := range c.order {
		item := c.byID[id]
		if item.confidence >= 2 {
			continue
		}
		var comp *component
		node := item.node
		for comp == nil && node.GetParent() != nil {
			node = node.GetParent()
			if node.Type() == "Decorator" {
				break
			}
			comp = c.get(node)
		}
		if comp != nil {
			var newUsed []*usedProp
			for _, p := range item.used() {
				if p.node != nil {
					if prop, ok := p.node.(*ast.Property); ok && prop.Kind == "init" {
						continue
					}
				}
				newUsed = append(newUsed, p)
			}
			cid := getID(comp.node)
			used[cid] = mergeUsedPropTypes(used[cid], newUsed)
		}
	}
	var out []*component
	for _, id := range c.order {
		item := c.byID[id]
		if item.confidence < 2 {
			continue
		}
		if u, ok := used[getID(item.node)]; ok {
			item.usedPropTypes = &usedList{props: mergeUsedPropTypes(item.used(), u)}
			item.hasUsedPropTypes = true
		}
		out = append(out, item)
	}
	return out
}

// length returns the number of components with confidence 2.
func (c *components) length() int {
	n := 0
	for _, id := range c.order {
		if c.byID[id].confidence >= 2 {
			n++
		}
	}
	return n
}

// wrapperFunction is an entry of settings.componentWrapperFunctions, or
// one of the pragma's forwardRef and memo.
type wrapperFunction struct {
	property any
	object   any
}

func getWrapperFunctions(ctx *linter.RuleContext, pragma string) []wrapperFunction {
	var out []wrapperFunction
	list, _ := ctx.Settings["componentWrapperFunctions"].([]any)
	for _, w := range list {
		switch v := w.(type) {
		case string:
			out = append(out, wrapperFunction{property: v})
		case map[string]any:
			object := v["object"]
			if object == "<pragma>" {
				object = pragma
			}
			out = append(out, wrapperFunction{property: v["property"], object: object})
		default:
			out = append(out, wrapperFunction{})
		}
	}
	return append(out, wrapperFunction{property: "forwardRef", object: pragma}, wrapperFunction{property: "memo", object: pragma})
}

var useHookPrefix = regexp.MustCompile(`^use[A-Z]`)

// detector holds the state and the utilities that Components.detect gives
// a rule (componentRule's utils).
type detector struct {
	ctx              *linter.RuleContext
	components       *components
	pragma           string
	wrapperFunctions []wrapperFunction
}

func (d *detector) isDestructuredFromPragmaImport(node ast.Node, variable string) bool {
	return reactutil.IsDestructuredFromPragmaImport(d.ctx, node, variable)
}

func (d *detector) isReturningJSX(node ast.Node, strict bool) bool {
	return reactutil.IsReturningJSX(d.ctx, node, strict, true)
}

func (d *detector) isReturningJSXOrNull(node ast.Node, strict bool) bool {
	return reactutil.IsReturningJSX(d.ctx, node, strict, false)
}

func (d *detector) isReturningOnlyNull(node ast.Node) bool {
	return reactutil.IsReturningOnlyNull(node)
}

func (d *detector) getPragmaComponentWrapper(node ast.Node) ast.Node {
	var prev ast.Node
	current := node
	for {
		current = current.GetParent()
		if !d.isPragmaComponentWrapper(current) {
			break
		}
		prev = current
	}
	return prev
}

func getComponentNameFromJSXElement(node ast.Node) (string, bool) {
	el, ok := node.(*ast.JSXElement)
	if !ok {
		return "", false
	}
	if opening, ok := el.OpeningElement.(*ast.JSXOpeningElement); ok && opening.Name != nil {
		if name, ok := reactutil.Name(opening.Name); ok && name != "" {
			return name, true
		}
	}
	return "", false
}

func (d *detector) getNameOfWrappedComponent(args []ast.Node) (string, bool) {
	if len(args) < 1 {
		return "", false
	}
	body := reactutil.Child(args[0], "body")
	if body == nil {
		return "", false
	}
	if body.Type() == "JSXElement" {
		return getComponentNameFromJSXElement(body)
	}
	if block, ok := body.(*ast.BlockStatement); ok {
		for _, item := range block.Body {
			if ret, ok := item.(*ast.ReturnStatement); ok {
				if ret.Argument == nil {
					return "", false
				}
				return getComponentNameFromJSXElement(ret.Argument)
			}
		}
	}
	return "", false
}

// getDetectedComponents returns the names of the class components and of
// the arrow function components assigned to variables found so far.
func (d *detector) getDetectedComponents() []string {
	var names []string
	for _, c := range d.components.list() {
		switch n := c.node.(type) {
		case *ast.ClassDeclaration:
			name, _ := reactutil.Name(n.ID)
			names = append(names, name)
		case *ast.ArrowFunctionExpression:
			if decl, ok := n.GetParent().(*ast.VariableDeclarator); ok && decl.ID != nil {
				name, _ := reactutil.Name(decl.ID)
				names = append(names, name)
			}
		}
	}
	return names
}

func (d *detector) nodeWrapsComponent(node *ast.CallExpression) bool {
	child, ok := d.getNameOfWrappedComponent(node.Arguments)
	if !ok {
		return false
	}
	for _, name := range d.getDetectedComponents() {
		if name == child {
			return true
		}
	}
	return false
}

func (d *detector) isPragmaComponentWrapper(node ast.Node) bool {
	call, ok := node.(*ast.CallExpression)
	if !ok {
		return false
	}
	for _, w := range d.wrapperFunctions {
		if m, ok := call.Callee.(*ast.MemberExpression); ok {
			objectName, objectOK := reactutil.Name(m.Object)
			propertyName, propertyOK := reactutil.Name(m.Property)
			if truthy(w.object) && objectOK && w.object == any(objectName) && propertyOK && w.property == any(propertyName) && !d.nodeWrapsComponent(call) {
				return true
			}
			continue
		}
		calleeName, calleeOK := reactutil.Name(call.Callee)
		if calleeOK && w.property == any(calleeName) &&
			(!truthy(w.object) || (w.object == any(d.pragma) && d.isDestructuredFromPragmaImport(call, calleeName))) {
			return true
		}
		if !calleeOK && w.property == nil && !truthy(w.object) {
			// undefined === undefined: an entry without property matches
			// a callee without a name.
			return true
		}
	}
	return false
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return x != ""
	case bool:
		return x
	case float64:
		return x != 0 && x == x
	}
	return true
}

// getParentComponent returns the class, createReactClass or function
// component that encloses node, or nil.
func (d *detector) getParentComponent(node ast.Node) ast.Node {
	if c := reactutil.GetParentES6Component(d.ctx, node); c != nil {
		return c
	}
	if c := reactutil.GetParentES5Component(d.ctx, node); c != nil {
		return c
	}
	return d.getParentStatelessComponent(node)
}

func (d *detector) isInAllowedPositionForComponent(node ast.Node) bool {
	parent := node.GetParent()
	switch p := parent.(type) {
	case *ast.VariableDeclarator, *ast.AssignmentExpression, *ast.Property, *ast.ReturnStatement, *ast.ExportDefaultDeclaration, *ast.ArrowFunctionExpression:
		return true
	case *ast.SequenceExpression:
		return d.isInAllowedPositionForComponent(p) && node == p.Expressions[len(p.Expressions)-1]
	}
	return false
}

func nameOf(n ast.Node) string {
	s, _ := reactutil.Name(n)
	return s
}

// firstLetterCapitalized is isFirstLetterCapitalized of a node's name,
// which is false for a node without a string name.
func firstLetterCapitalized(n ast.Node) bool {
	name, ok := reactutil.Name(n)
	return ok && reactutil.IsFirstLetterCapitalized(name)
}

// getStatelessComponent returns node when it is a function component, the
// pragma wrapper call (memo, forwardRef) around it, or nil.
func (d *detector) getStatelessComponent(node ast.Node) ast.Node {
	if node == nil {
		return nil
	}
	parent := node.GetParent()
	if fd, ok := node.(*ast.FunctionDeclaration); ok {
		if (fd.ID == nil || firstLetterCapitalized(fd.ID)) && d.isReturningJSXOrNull(node, false) {
			return node
		}
		return nil
	}
	if node.Type() != "FunctionExpression" && node.Type() != "ArrowFunctionExpression" {
		return nil
	}
	assign, parentIsAssign := parent.(*ast.AssignmentExpression)
	isPropertyAssignment := parentIsAssign && assign.Left.Type() == "MemberExpression"
	isModuleExportsAssignment := false
	if isPropertyAssignment {
		left := assign.Left.(*ast.MemberExpression)
		isModuleExportsAssignment = nameOf(left.Object) == "module" && nameOf(left.Property) == "exports"
	}
	id := reactutil.Child(node, "id")

	switch parent.Type() {
	case "ExportDefaultDeclaration":
		if d.isReturningJSX(node, false) {
			return node
		}
		return nil
	}
	if decl, ok := parent.(*ast.VariableDeclarator); ok && d.isReturningJSXOrNull(node, false) {
		if firstLetterCapitalized(decl.ID) {
			return node
		}
		return nil
	}
	if arrow, ok := parent.(*ast.ArrowFunctionExpression); (parent.Type() == "ReturnStatement" || (ok && arrow.Expression)) && !d.isReturningJSX(node, false) {
		return nil
	}
	if parentIsAssign && !isPropertyAssignment && d.isReturningJSXOrNull(node, false) {
		if firstLetterCapitalized(assign.Left) {
			return node
		}
		return nil
	}
	if parent.Type() == "ArrowFunctionExpression" {
		if a, ok := parent.GetParent().(*ast.AssignmentExpression); ok && !isPropertyAssignment && d.isReturningJSXOrNull(node, false) {
			if firstLetterCapitalized(a.Left) {
				return node
			}
			return nil
		}
		if p, ok := parent.GetParent().(*ast.Property); ok && !isPropertyAssignment && d.isReturningJSXOrNull(node, false) {
			if firstLetterCapitalized(p.Key) {
				return node
			}
			return nil
		}
	}
	if parent.Type() == "ReturnStatement" {
		if firstLetterCapitalized(id) {
			return node
		}
		var functionParent ast.Node
		if grand := parent.GetParent(); grand != nil {
			if functionExpr := grand.GetParent(); functionExpr != nil {
				functionParent = functionExpr.GetParent()
			}
		}
		if fa, ok := functionParent.(*ast.AssignmentExpression); ok && !isPropertyAssignment && d.isReturningJSXOrNull(node, false) {
			if firstLetterCapitalized(fa.Left) {
				return node
			}
			return nil
		}
		if fp, ok := functionParent.(*ast.Property); ok && !isPropertyAssignment && d.isReturningJSXOrNull(node, false) {
			if firstLetterCapitalized(fp.Key) {
				return node
			}
			return nil
		}
	}
	if key := reactutil.Child(parent, "key"); key != nil && key.Type() == "MemberExpression" &&
		!d.isReturningJSX(node, false) && !d.isReturningOnlyNull(node) {
		return nil
	}
	if p, ok := parent.(*ast.Property); ok && ((p.Method && !p.Computed) || (id == nil && !p.Computed)) {
		if firstLetterCapitalized(p.Key) && d.isReturningJSX(node, false) {
			return node
		}
		return nil
	}
	if wrapper := d.getPragmaComponentWrapper(node); wrapper != nil && d.isReturningJSXOrNull(node, false) {
		return wrapper
	}
	if !(d.isInAllowedPositionForComponent(node) && d.isReturningJSXOrNull(node, false)) {
		return nil
	}
	if d.isParentComponentNotStatelessComponent(node) {
		return nil
	}
	if id != nil {
		if firstLetterCapitalized(id) {
			return node
		}
		return nil
	}
	if isPropertyAssignment && !isModuleExportsAssignment && !firstLetterCapitalized(assign.Left.(*ast.MemberExpression).Property) {
		return nil
	}
	if parent.Type() == "Property" && d.isReturningOnlyNull(node) {
		return nil
	}
	return node
}

// getParentStatelessComponent returns the function component that
// encloses node, or nil.
func (d *detector) getParentStatelessComponent(node ast.Node) ast.Node {
	for s := d.ctx.SourceCode.GetScope(node); s != nil; s = s.Upper {
		if c := d.getStatelessComponent(s.Block); c != nil {
			return c
		}
	}
	return nil
}

// getRelatedComponent returns the component that a member expression such
// as Foo.propTypes belongs to, adding it with confidence 1, or nil.
func (d *detector) getRelatedComponent(node ast.Node) *component {
	var componentPath []string
	for n := node; n != nil; n = reactutil.Child(n, "object") {
		if p := reactutil.Child(n, "property"); p != nil && p.Type() == "Identifier" {
			componentPath = append(componentPath, nameOf(p))
		}
		if o := reactutil.Child(n, "object"); o != nil && o.Type() == "Identifier" {
			componentPath = append(componentPath, nameOf(o))
		}
	}
	for i, j := 0, len(componentPath)-1; i < j; i, j = i+1, j-1 {
		componentPath[i], componentPath[j] = componentPath[j], componentPath[i]
	}
	componentName := ""
	if len(componentPath) > 0 {
		componentName = strings.Join(componentPath[:len(componentPath)-1], ".")
	}
	if len(componentPath) == 0 || componentPath[0] == "" {
		return nil
	}
	variableName := componentPath[0]
	componentPath = componentPath[1:]
	variable := reactutil.GetVariableFromContext(d.ctx, node, variableName)
	if variable == nil {
		return nil
	}
	var componentNode ast.Node
	for _, ref := range variable.References {
		refID := ref.Identifier
		if m, ok := refID.GetParent().(*ast.MemberExpression); ok {
			refID = m
		}
		if d.ctx.SourceCode.GetText(refID) != componentName {
			continue
		}
		if refID.Type() == "MemberExpression" {
			componentNode = reactutil.Child(refID.GetParent(), "right")
		} else if decl, ok := refID.GetParent().(*ast.VariableDeclarator); ok && decl.Init != nil && decl.Init.Type() != "Identifier" {
			componentNode = decl.Init
		}
		break
	}
	if componentNode != nil {
		return d.components.add(componentNode, 1)
	}
	var defInScope *scope.Definition
	for _, def := range variable.Defs {
		if def.Type == scope.DefClassName || def.Type == scope.DefFunctionName || def.Type == scope.DefVariable {
			defInScope = def
			break
		}
	}
	if defInScope == nil || defInScope.Node == nil {
		return nil
	}
	componentNode = reactutil.Child(defInScope.Node, "init")
	if componentNode == nil {
		componentNode = defInScope.Node
	}
	for _, part := range componentPath {
		properties, hasProperties := componentNode.Prop("properties")
		props, _ := properties.([]ast.Node)
		if !hasProperties || properties == nil {
			continue
		}
		for _, p := range props {
			if key := reactutil.Child(p, "key"); key != nil && nameOf(key) == part {
				if _, ok := reactutil.Name(key); ok {
					componentNode = p
					break
				}
			}
		}
		value := reactutil.Child(componentNode, "value")
		if value == nil {
			return nil
		}
		componentNode = value
	}
	return d.components.add(componentNode, 1)
}

func (d *detector) isParentComponentNotStatelessComponent(node ast.Node) bool {
	key := reactutil.Child(node.GetParent(), "key")
	id, ok := key.(*ast.Identifier)
	if !ok {
		return false
	}
	first := firstCodeUnit(id.Name)
	return first == strings.ToLower(first) && len(reactutil.Children(node, "params")) > 0
}

func firstCodeUnit(s string) string {
	for _, r := range s {
		return string(r)
	}
	return ""
}

// isReactHookCall reports whether a call is a call of a React hook: a
// member of the default React import, or a named import from react whose
// name starts with "use", that is not shadowed. With expectedHookNames,
// the hook must be one of them.
func (d *detector) isReactHookCall(node ast.Node, expectedHookNames []string) bool {
	call, ok := node.(*ast.CallExpression)
	if !ok {
		return false
	}
	defaultReactImportName := ""
	if len(d.components.defaultReactImports) > 0 {
		defaultReactImportName = nameOf(d.components.defaultReactImports[0].Local)
	}
	var reactHookImportNames map[string]string
	if d.components.namedReactImports != nil {
		reactHookImportNames = map[string]string{}
		for _, s := range d.components.namedReactImports {
			if useHookPrefix.MatchString(nameOf(s.Imported)) {
				reactHookImportNames[nameOf(s.Local)] = nameOf(s.Imported)
			}
		}
	}
	isPotentialReactHookCall := false
	if m, ok := call.Callee.(*ast.MemberExpression); ok && defaultReactImportName != "" {
		isPotentialReactHookCall = m.Object.Type() == "Identifier" && nameOf(m.Object) == defaultReactImportName &&
			m.Property.Type() == "Identifier" && useHookPrefix.MatchString(nameOf(m.Property))
	}
	isPotentialHookCall := reactHookImportNames != nil && call.Callee.Type() == "Identifier" && useHookPrefix.MatchString(nameOf(call.Callee))
	var sc *scope.Scope
	if isPotentialReactHookCall || isPotentialHookCall {
		sc = d.ctx.SourceCode.GetScope(node)
	}
	isReactShadowed := false
	if isPotentialReactHookCall {
		var found *scope.Reference
		for _, r := range sc.References {
			if nameOf(r.Identifier) == defaultReactImportName {
				found = r
				break
			}
		}
		if found != nil && found.Resolved != nil {
			for _, def := range found.Resolved.Defs {
				if def.Type != scope.DefImportBinding {
					isReactShadowed = true
				}
			}
		}
	}
	var potentialHookReference *scope.Reference
	if isPotentialHookCall {
		for _, r := range sc.References {
			if reactHookImportNames[nameOf(r.Identifier)] != "" {
				potentialHookReference = r
				break
			}
		}
	}
	localHookName := ""
	if isPotentialReactHookCall {
		localHookName = nameOf(call.Callee.(*ast.MemberExpression).Property)
	} else if isPotentialHookCall && potentialHookReference != nil {
		localHookName = nameOf(call.Callee)
	}
	isHookShadowed := false
	if isPotentialHookCall && potentialHookReference != nil && potentialHookReference.Resolved != nil {
		for _, def := range potentialHookReference.Resolved.Defs {
			if nameOf(def.Name) == localHookName && def.Type != scope.DefImportBinding {
				isHookShadowed = true
			}
		}
	}
	isHookCall := (isPotentialReactHookCall && !isReactShadowed) || (isPotentialHookCall && localHookName != "" && !isHookShadowed)
	if !isHookCall {
		return false
	}
	if expectedHookNames == nil {
		return true
	}
	name := localHookName
	if imported, ok := reactHookImportNames[localHookName]; ok && imported != "" {
		name = imported
	}
	for _, e := range expectedHookNames {
		if e == name {
			return true
		}
	}
	return false
}

// componentRuleFunc is the create function of a rule that
// Components.detect wraps.
type componentRuleFunc func(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners

// detect ports Components.detect: the rule's listeners merged with the
// component detection listeners and the prop types, used prop types,
// default props and React import listeners, which run first for each
// selector.
func detect(rule componentRuleFunc) func(*linter.RuleContext) linter.Listeners {
	return func(ctx *linter.RuleContext) linter.Listeners {
		pragma := reactutil.GetFromContext(ctx)
		comps := newComponents()
		d := &detector{ctx: ctx, components: comps, pragma: pragma, wrapperFunctions: getWrapperFunctions(ctx, pragma)}

		detection := linter.Listeners{
			"CallExpression": func(n ast.Node) {
				if !d.isPragmaComponentWrapper(n) {
					return
				}
				call := n.(*ast.CallExpression)
				if len(call.Arguments) > 0 && reactutil.IsFunctionLikeExpression(call.Arguments[0]) {
					comps.add(n, 2)
				}
			},
			"ClassExpression": func(n ast.Node) {
				if reactutil.IsES6Component(ctx, n) {
					comps.add(n, 2)
				}
			},
			"ClassDeclaration": func(n ast.Node) {
				if reactutil.IsES6Component(ctx, n) {
					comps.add(n, 2)
				}
			},
			"ObjectExpression": func(n ast.Node) {
				if reactutil.IsES5Component(ctx, n) {
					comps.add(n, 2)
				}
			},
			"FunctionExpression": func(n ast.Node) {
				f := n.(*ast.FunctionExpression)
				if f.Async && f.Generator {
					comps.add(n, 0)
					return
				}
				if c := d.getStatelessComponent(n); c != nil {
					comps.add(c, 2)
				}
			},
			"FunctionDeclaration": func(n ast.Node) {
				f := n.(*ast.FunctionDeclaration)
				if f.Async && f.Generator {
					comps.add(n, 0)
					return
				}
				if c := d.getStatelessComponent(n); c != nil {
					comps.add(c, 2)
				}
			},
			"ArrowFunctionExpression": func(n ast.Node) {
				if c := d.getStatelessComponent(n); c != nil {
					comps.add(c, 2)
				}
			},
			"ThisExpression": func(n ast.Node) {
				c := d.getParentStatelessComponent(n)
				if c == nil || !strings.Contains(c.Type(), "Function") || reactutil.Child(n.GetParent(), "property") == nil {
					return
				}
				comps.add(n, 0)
			},
		}
		reactImports := linter.Listeners{
			"ImportDeclaration": func(n ast.Node) {
				imp := n.(*ast.ImportDeclaration)
				lit, ok := imp.Source.(*ast.Literal)
				if !ok || lit.Value != any("react") {
					return
				}
				for _, s := range imp.Specifiers {
					switch spec := s.(type) {
					case *ast.ImportDefaultSpecifier:
						comps.defaultReactImports = append(comps.defaultReactImports, spec)
					case *ast.ImportSpecifier:
						comps.namedReactImports = append(comps.namedReactImports, spec)
					}
				}
			},
		}
		ruleListeners := rule(ctx, comps, d)
		propTypes := propTypesInstructions(ctx, comps, d)
		usedPropTypes := usedPropTypesInstructions(ctx, comps, d)
		defaultProps := defaultPropsInstructions(ctx, comps, d)
		return mergeListeners(detection, propTypes, usedPropTypes, defaultProps, reactImports, ruleListeners)
	}
}

// mergeListeners ports mergeRules: one listener per selector that calls
// the listeners of each set for that selector in order.
func mergeListeners(sets ...linter.Listeners) linter.Listeners {
	handlers := map[string][]func(ast.Node){}
	for _, set := range sets {
		for key, f := range set {
			var h func(ast.Node)
			switch fn := f.(type) {
			case func(ast.Node):
				h = fn
			case func():
				h = func(ast.Node) { fn() }
			default:
				panic("react: unsupported listener type for " + key)
			}
			handlers[key] = append(handlers[key], h)
		}
	}
	merged := linter.Listeners{}
	for key, hs := range handlers {
		hs := hs
		if len(hs) == 1 {
			merged[key] = hs[0]
			continue
		}
		merged[key] = func(n ast.Node) {
			for _, h := range hs {
				h(n)
			}
		}
	}
	return merged
}

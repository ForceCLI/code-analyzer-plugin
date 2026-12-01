package babel

//go:generate node generate/extract-babel-types-tables.js $HOME/.local/share/sf/node_modules/@salesforce/plugin-code-analyzer/node_modules types_tables_gen.go
//go:generate gofmt -w types_tables_gen.go

// Types holds the definitions of one copy of @babel/types. The compiler
// calls the copy in its bundle (Bundled); @babel/core and @babel/traverse
// use code analyzer's copy (Installed). The two differ in some aliases,
// visitor keys and validators.
type Types struct {
	name string
	// types lists the node types in the order of their definition.
	types            []string
	visitorKeys      map[string][]string
	aliasKeys        map[string][]string
	flippedAliasKeys map[string][]string
	builderKeys      map[string][]string
	deprecatedKeys   map[string]string
	// bindingIdentifierKeys is getBindingIdentifiers.keys.
	bindingIdentifierKeys map[string][]string
	// fields is NODE_FIELDS, with the fields of each type in their order.
	fields map[string][]fieldDef
	// customs names the validators that are functions written by hand in
	// @babel/types; validateCustom implements them.
	customs []string
}

// fieldDef is an entry of NODE_FIELDS.
type fieldDef struct {
	name       string
	optional   bool
	deprecated bool
	// def is the default value: nil (null), a bool, a string, a float64 or
	// an empty []*Node.
	def      any
	validate *validator
}

type validatorKind int

const (
	// vNoop accepts every value.
	vNoop validatorKind = iota
	// vValueType is assertValueType(types[0]).
	vValueType
	// vOneOf is assertOneOf(values...).
	vOneOf
	// vNodeType is assertNodeType(types...).
	vNodeType
	// vNodeOrValueType is assertNodeOrValueType(types...).
	vNodeOrValueType
	// vEach is assertEach(each).
	vEach
	// vChain is chain(chain...).
	vChain
	// vShape is assertShape(shape).
	vShape
	// vCustom is a function of @babel/types written by hand, named by
	// custom.
	vCustom
)

// validator describes the validate function of a field.
type validator struct {
	kind   validatorKind
	types  []string
	values []any
	each   *validator
	chain  []*validator
	shape  []fieldDef
	custom string
}

// field returns the definition of a field of a node type.
func (t *Types) field(nodeType, name string) *fieldDef {
	fields := t.fields[nodeType]
	for i := range fields {
		if fields[i].name == name {
			return &fields[i]
		}
	}
	return nil
}

// isType is isType of @babel/types: whether a node of type nodeType is a
// targetType, either the same type or a type of the alias targetType.
func (t *Types) isType(nodeType, targetType string) bool {
	if nodeType == targetType {
		return true
	}
	if nodeType == "" {
		return false
	}
	if _, ok := t.aliasKeys[targetType]; ok {
		return false
	}
	for _, typ := range t.flippedAliasKeys[targetType] {
		if typ == nodeType {
			return true
		}
	}
	return false
}

// IsType is isType of @babel/types: whether a node of type nodeType is a
// targetType, either the same type or a type of the alias targetType.
func (t *Types) IsType(nodeType, targetType string) bool {
	return t.isType(nodeType, targetType)
}

// Is is is(type, node) of @babel/types without the opts argument: whether
// node is a typ, a node type or an alias. The parsers do not produce
// Placeholder nodes, so the Placeholder case of is is not ported.
func (t *Types) Is(typ string, node *Node) bool {
	if node == nil {
		return false
	}
	return t.isType(node.Type, typ)
}

// VisitorKeys returns VISITOR_KEYS[nodeType].
func (t *Types) VisitorKeys(nodeType string) []string {
	return t.visitorKeys[nodeType]
}

// Aliases returns ALIAS_KEYS[nodeType].
func (t *Types) Aliases(nodeType string) []string {
	return t.aliasKeys[nodeType]
}

// AliasTypes returns FLIPPED_ALIAS_KEYS[alias]: the node types of an
// alias, in the order of their definition.
func (t *Types) AliasTypes(alias string) []string {
	return t.flippedAliasKeys[alias]
}

// IsNodeType reports whether typ is a node type (a key of VISITOR_KEYS).
func (t *Types) IsNodeType(typ string) bool {
	_, ok := t.visitorKeys[typ]
	return ok
}

// IsAlias reports whether typ is an alias (a key of FLIPPED_ALIAS_KEYS).
func (t *Types) IsAlias(typ string) bool {
	_, ok := t.flippedAliasKeys[typ]
	return ok
}

// NodeTypes returns the node types in the order of their definition.
func (t *Types) NodeTypes() []string {
	return t.types
}

// Is is t.is(typ, node) of the copy of @babel/types that the compiler
// calls (Bundled).
func Is(typ string, node *Node) bool {
	return Bundled.Is(typ, node)
}

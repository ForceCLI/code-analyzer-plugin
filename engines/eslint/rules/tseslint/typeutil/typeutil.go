// Package typeutil ports the helpers with type information that the
// typed rules of @typescript-eslint/eslint-plugin 8.74.0 use: those of
// ts-api-utils 2.5.0, @typescript-eslint/type-utils 8.74.0 and the
// plugin's dist/util, on TypeScript 7's checker (tsapi).
//
// TypeScript 7 does not escape symbol names: a property named __a is
// named "__a", where TypeScript 5 names it "___a", and the names that no
// identifier can give start with tsapi.InternalSymbolNamePrefix, where
// TypeScript 5 starts them with "__". The ports compare names the
// TypeScript 7 way.
package typeutil

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/typeinfo"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

const requiresParserServices = "You have used a rule which requires type information, but don't have parserOptions set to generate type information for this file. See https://tseslint.com/typed-linting for enabling linting with type information."

// GetParserServices is @typescript-eslint/utils's getParserServices: the
// services of the file, or the error that typescript-eslint throws when
// the file has no program.
func GetParserServices(ctx *linter.RuleContext) *typeinfo.Services {
	if s, ok := ctx.SourceCode.ParserServices[typeinfo.ServicesKey].(*typeinfo.Services); ok && s != nil {
		return s
	}
	panic(linter.TypeError(requiresParserServices + "\nParser: typescript-eslint/parser"))
}

// UnionConstituents is ts-api-utils's unionConstituents.
func UnionConstituents(t *tsapi.Type) []*tsapi.Type {
	if t.Flags()&tsapi.TypeFlagsUnion != 0 {
		return t.Types()
	}
	return []*tsapi.Type{t}
}

// IntersectionConstituents is ts-api-utils's intersectionConstituents.
func IntersectionConstituents(t *tsapi.Type) []*tsapi.Type {
	if t.Flags()&tsapi.TypeFlagsIntersection != 0 {
		return t.Types()
	}
	return []*tsapi.Type{t}
}

// IsTypeFlagSet is type-utils's isTypeFlagSet: whether a flag is set on
// the type or, for a union, on one of its constituents.
func IsTypeFlagSet(t *tsapi.Type, flags tsapi.TypeFlags) bool {
	var all tsapi.TypeFlags
	for _, part := range UnionConstituents(t) {
		all |= part.Flags()
	}
	return all&flags != 0
}

// IsTypeReference is ts-api-utils's isTypeReference.
func IsTypeReference(t *tsapi.Type) bool {
	return t.Flags()&tsapi.TypeFlagsObject != 0 && t.ObjectFlags()&tsapi.ObjectFlagsReference != 0
}

// IsTupleTypeReference is ts-api-utils's isTupleTypeReference.
func IsTupleTypeReference(t *tsapi.Type) bool {
	if !IsTypeReference(t) {
		return false
	}
	target := t.Target()
	return target != nil && target.Flags()&tsapi.TypeFlagsObject != 0 && target.ObjectFlags()&tsapi.ObjectFlagsTuple != 0
}

// IsTypeParameter is ts-api-utils's isTypeParameter.
func IsTypeParameter(t *tsapi.Type) bool {
	return t.Flags()&tsapi.TypeFlagsTypeParameter != 0
}

// IsBooleanLiteralType is ts-api-utils's isBooleanLiteralType.
func IsBooleanLiteralType(t *tsapi.Type) bool {
	return t.Flags()&tsapi.TypeFlagsBooleanLiteral != 0
}

// IsLiteral is TypeScript's Type.isLiteral: a string, number or bigint
// literal type.
func IsLiteral(t *tsapi.Type) bool {
	return t.Flags()&(tsapi.TypeFlagsStringLiteral|tsapi.TypeFlagsNumberLiteral|tsapi.TypeFlagsBigIntLiteral) != 0
}

// IntrinsicName is the intrinsicName of an intrinsic type, or "".
// TypeScript 5's true and false types are intrinsic types named "true"
// and "false"; TypeScript 7's are literal types with a boolean value,
// whose names this gives too.
func IntrinsicName(t *tsapi.Type) string {
	if t.Flags()&tsapi.TypeFlagsBooleanLiteral != 0 {
		if t.AsLiteralType().Value() == true {
			return "true"
		}
		return "false"
	}
	if t.Flags()&tsapi.TypeFlagsIntrinsic == 0 {
		return ""
	}
	if it := t.AsIntrinsicType(); it != nil {
		return it.IntrinsicName()
	}
	return ""
}

// IsIntrinsicErrorType is ts-api-utils's isIntrinsicErrorType.
func IsIntrinsicErrorType(t *tsapi.Type) bool {
	return IntrinsicName(t) == "error"
}

// IsTypeAnyType is type-utils's isTypeAnyType.
func IsTypeAnyType(t *tsapi.Type) bool {
	return IsTypeFlagSet(t, tsapi.TypeFlagsAny)
}

// IsTypeUnknownType is type-utils's isTypeUnknownType.
func IsTypeUnknownType(t *tsapi.Type) bool {
	return IsTypeFlagSet(t, tsapi.TypeFlagsUnknown)
}

// IsNullableType is type-utils's isNullableType.
func IsNullableType(t *tsapi.Type) bool {
	return IsTypeFlagSet(t, tsapi.TypeFlagsAny|tsapi.TypeFlagsUnknown|tsapi.TypeFlagsNull|tsapi.TypeFlagsUndefined|tsapi.TypeFlagsVoid)
}

// AliasSymbol is TypeScript's Type.aliasSymbol.
func AliasSymbol(t *tsapi.Type) *tsapi.Symbol {
	return t.Alias().Symbol()
}

// AliasTypeArguments is TypeScript's Type.aliasTypeArguments.
func AliasTypeArguments(t *tsapi.Type) []*tsapi.Type {
	return t.Alias().TypeArguments()
}

// GetConstrainedTypeAtLocation is type-utils's
// getConstrainedTypeAtLocation.
func GetConstrainedTypeAtLocation(s *typeinfo.Services, node ast.Node) *tsapi.Type {
	t := s.GetTypeAtLocation(node)
	if constrained := s.Checker().GetBaseConstraintOfType(t); constrained != nil {
		return constrained
	}
	return t
}

// IsThenableType is ts-api-utils's isThenableType; t nil is the type at
// node.
func IsThenableType(c *tsapi.Checker, node *tsapi.Node, t *tsapi.Type) bool {
	if t == nil {
		t = c.GetTypeAtLocation(node)
	}
	for _, part := range UnionConstituents(c.GetApparentType(t)) {
		then := c.GetPropertyOfType(part, "then")
		if then == nil {
			continue
		}
		thenType := c.GetTypeOfSymbolAtLocation(then, node)
		for _, sub := range UnionConstituents(thenType) {
			for _, signature := range c.GetCallSignatures(sub) {
				if params := signature.Parameters(); len(params) != 0 && isCallback(c, params[0], node) {
					return true
				}
			}
		}
	}
	return false
}

func isCallback(c *tsapi.Checker, param *tsapi.Symbol, node *tsapi.Node) bool {
	t := c.GetApparentType(c.GetTypeOfSymbolAtLocation(param, node))
	if decl := param.ValueDeclaration; decl != nil && decl.Kind == tsapi.KindParameter && decl.AsParameterDeclaration().DotDotDotToken != nil {
		t = c.GetNumberIndexType(t)
		if t == nil {
			return false
		}
	}
	for _, sub := range UnionConstituents(t) {
		if len(c.GetCallSignatures(sub)) != 0 {
			return true
		}
	}
	return false
}

// GetWellKnownSymbolPropertyOfType is ts-api-utils's
// getWellKnownSymbolPropertyOfType: the property of a type named by the
// well-known symbol Symbol.<name>.
func GetWellKnownSymbolPropertyOfType(t *tsapi.Type, name string, c *tsapi.Checker) *tsapi.Symbol {
	prefix := tsapi.InternalSymbolNamePrefix + "@" + name
	for _, prop := range c.GetPropertiesOfType(t) {
		if !strings.HasPrefix(prop.Name, prefix) {
			continue
		}
		declaration := prop.ValueDeclaration
		if declaration == nil && len(prop.Declarations) > 0 {
			declaration = prop.Declarations[0]
		}
		if declaration == nil {
			continue
		}
		declName := declaration.Name()
		if declName == nil || declName.Kind != tsapi.KindComputedPropertyName {
			continue
		}
		globalSymbol := c.GetApparentType(c.GetTypeAtLocation(declName.Expression())).Symbol()
		if prop.Name == propertyNameOfWellKnownSymbol(c, globalSymbol, name) {
			return prop
		}
	}
	return nil
}

func propertyNameOfWellKnownSymbol(c *tsapi.Checker, symbolConstructor *tsapi.Symbol, name string) string {
	if symbolConstructor != nil {
		known := c.GetPropertyOfType(c.GetTypeOfSymbolAtLocation(symbolConstructor, symbolConstructor.ValueDeclaration), name)
		if known != nil {
			knownType := c.GetTypeOfSymbolAtLocation(known, known.ValueDeclaration)
			if knownType != nil && knownType.Flags()&tsapi.TypeFlagsUniqueESSymbol != 0 {
				return tsapi.PropertyNameFromType(knownType)
			}
		}
	}
	return tsapi.InternalSymbolNamePrefix + "@" + name
}

var numericPropertyName = regexp.MustCompile(`^(?:[1-9]\d*|0)$`)

// isNumericPropertyName is ts-api-utils's isNumericPropertyName,
// String(+name) === name.
func isNumericPropertyName(name string) bool {
	f, err := strconv.ParseFloat(name, 64)
	if err != nil {
		return false
	}
	return strconv.FormatFloat(f, 'f', -1, 64) == name
}

// IsPropertyReadonlyInType is ts-api-utils's isPropertyReadonlyInType.
func IsPropertyReadonlyInType(t *tsapi.Type, name string, c *tsapi.Checker) bool {
	seenProperty, seenReadonlySignature := false, false
	for _, sub := range UnionConstituents(t) {
		if c.GetPropertyOfType(sub, name) == nil {
			var index *tsapi.IndexInfo
			if isNumericPropertyName(name) {
				index = c.GetIndexInfoOfType(sub, c.GetNumberType())
			}
			if index == nil {
				index = c.GetIndexInfoOfType(sub, c.GetStringType())
			}
			if index != nil && index.IsReadonly() {
				if seenProperty {
					return true
				}
				seenReadonlySignature = true
			}
		} else if seenReadonlySignature || isReadonlyPropertyIntersection(sub, name, c) {
			return true
		} else {
			seenProperty = true
		}
	}
	return false
}

func isReadonlyPropertyIntersection(t *tsapi.Type, name string, c *tsapi.Checker) bool {
	for _, constituent := range IntersectionConstituents(t) {
		prop := c.GetPropertyOfType(constituent, name)
		if prop == nil {
			continue
		}
		if prop.Flags&tsapi.SymbolFlagsTransient != 0 {
			if numericPropertyName.MatchString(name) && IsTupleTypeReference(constituent) {
				if constituent.Target().AsTupleType().IsReadonly() {
					return true
				}
				continue
			}
			switch readonlyPropertyFromMappedType(constituent, name, c) {
			case 1:
				return true
			case 0:
				continue
			}
		}
		if prop.Flags&tsapi.SymbolFlagsValueModule != 0 || symbolHasReadonlyDeclaration(prop, c) {
			return true
		}
	}
	return false
}

// readonlyPropertyFromMappedType is ts-api-utils's
// isReadonlyPropertyFromMappedType: 1 for true, 0 for false, -1 for
// undefined.
func readonlyPropertyFromMappedType(t *tsapi.Type, name string, c *tsapi.Checker) int {
	if t.Flags()&tsapi.TypeFlagsObject == 0 || t.ObjectFlags()&tsapi.ObjectFlagsMapped == 0 {
		return -1
	}
	if symbol := t.Symbol(); symbol != nil && len(symbol.Declarations) > 0 {
		declaration := symbol.Declarations[0]
		if declaration.Kind == tsapi.KindMappedType {
			if token := declaration.AsMappedTypeNode().ReadonlyToken; token != nil && !isWellKnownSymbolName(name) {
				if token.Kind != tsapi.KindMinusToken {
					return 1
				}
				return 0
			}
		}
	}
	modifiers := c.GetModifiersTypeFromMappedType(t)
	if modifiers == nil {
		return -1
	}
	if IsPropertyReadonlyInType(modifiers, name, c) {
		return 1
	}
	return 0
}

// isWellKnownSymbolName is ts-api-utils's /^__@[^@]+$/ test of a property
// name, in TypeScript 7's naming.
func isWellKnownSymbolName(name string) bool {
	rest, ok := strings.CutPrefix(name, tsapi.InternalSymbolNamePrefix+"@")
	return ok && rest != "" && !strings.Contains(rest, "@")
}

func symbolHasReadonlyDeclaration(symbol *tsapi.Symbol, c *tsapi.Checker) bool {
	if symbol.Flags&tsapi.SymbolFlagsAccessor == tsapi.SymbolFlagsGetAccessor {
		return true
	}
	for _, node := range symbol.Declarations {
		if tsapi.CombinedModifierFlags(node)&tsapi.ModifierFlagsReadonly != 0 {
			return true
		}
		if node.Kind == tsapi.KindVariableDeclaration && node.Parent != nil && node.Parent.Flags&tsapi.NodeFlagsConst != 0 {
			return true
		}
		// A call is a declaration of a property only in JavaScript files
		// (Object.defineProperty), which the typed rules do not lint.
		if node.Kind == tsapi.KindEnumMember {
			return true
		}
		if (node.Kind == tsapi.KindPropertyAssignment || node.Kind == tsapi.KindShorthandPropertyAssignment) && isInConstContext(node, c) {
			return true
		}
	}
	return false
}

// isInConstContext is ts-api-utils's isInConstContext.
func isInConstContext(node *tsapi.Node, c *tsapi.Checker) bool {
	current := node
	for {
		parent := current.Parent
		if parent == nil {
			return false
		}
		switch parent.Kind {
		case tsapi.KindArrayLiteralExpression, tsapi.KindObjectLiteralExpression, tsapi.KindParenthesizedExpression, tsapi.KindTemplateExpression:
			current = parent
		case tsapi.KindAsExpression, tsapi.KindTypeAssertionExpression:
			return isConstAssertionExpression(parent)
		case tsapi.KindCallExpression:
			// ts-api-utils reads the readonly check flag of the property of
			// the parameter's type at the argument's index; a const type
			// parameter gives it.
			signature := c.GetResolvedSignature(parent)
			if signature == nil {
				return false
			}
			index := -1
			for i, arg := range parent.Arguments() {
				if arg == current {
					index = i
				}
			}
			params := signature.Parameters()
			if index < 0 || index >= len(params) || params[index].Flags&tsapi.SymbolFlagsTransient == 0 {
				return false
			}
			props := c.GetPropertiesOfType(c.GetTypeOfSymbol(params[index]))
			if index >= len(props) {
				return false
			}
			return props[index].Flags&tsapi.SymbolFlagsTransient != 0 && props[index].CheckFlags&tsapi.CheckFlagsReadonly != 0
		case tsapi.KindPrefixUnaryExpression:
			if current.Kind != tsapi.KindNumericLiteral {
				return false
			}
			switch parent.AsPrefixUnaryExpression().Operator {
			case tsapi.KindMinusToken, tsapi.KindPlusToken:
				current = parent
			default:
				return false
			}
		case tsapi.KindPropertyAssignment:
			if parent.Initializer() != current {
				return false
			}
			current = parent.Parent
		case tsapi.KindShorthandPropertyAssignment:
			current = parent.Parent
		default:
			return false
		}
	}
}

func isConstAssertionExpression(node *tsapi.Node) bool {
	typeNode := node.Type()
	if typeNode == nil || typeNode.Kind != tsapi.KindTypeReference {
		return false
	}
	name := typeNode.AsTypeReferenceNode().TypeName
	return name.Kind == tsapi.KindIdentifier && name.Text() == "const"
}

// IsStrictCompilerOptionEnabled is ts-api-utils's
// isStrictCompilerOptionEnabled for TypeScript 5.9, which upstream runs:
// an unset option follows strict, and an unset strict is false.
func IsStrictCompilerOptionEnabled(options *tsapi.CompilerOptions, option string) bool {
	var value tsapi.Tristate
	switch option {
	case "strictNullChecks":
		value = options.StrictNullChecks
	case "strictPropertyInitialization":
		if !IsStrictCompilerOptionEnabled(options, "strictNullChecks") {
			return false
		}
		value = options.StrictPropertyInitialization
	case "noImplicitAny":
		value = options.NoImplicitAny
	case "noImplicitThis":
		value = options.NoImplicitThis
	case "strictBindCallApply":
		value = options.StrictBindCallApply
	case "strictFunctionTypes":
		value = options.StrictFunctionTypes
	case "alwaysStrict":
		value = options.AlwaysStrict
	case "useUnknownInCatchVariables":
		value = options.UseUnknownInCatchVariables
	}
	if value != tsapi.TSUnknown {
		return value == tsapi.TSTrue
	}
	return options.Strict == tsapi.TSTrue
}

// IsExactOptionalPropertyTypesEnabled is ts-api-utils's
// isCompilerOptionEnabled(options, "exactOptionalPropertyTypes").
func IsExactOptionalPropertyTypesEnabled(options *tsapi.CompilerOptions) bool {
	return options.ExactOptionalPropertyTypes == tsapi.TSTrue
}

// IsSymbolFromDefaultLibrary is type-utils's isSymbolFromDefaultLibrary.
func IsSymbolFromDefaultLibrary(program *tsapi.Program, symbol *tsapi.Symbol) bool {
	if symbol == nil {
		return false
	}
	for _, declaration := range symbol.Declarations {
		if program.IsSourceFileDefaultLibrary(tsapi.SourceFileOfNode(declaration)) {
			return true
		}
	}
	return false
}

// isBuiltinSymbolLikeRecurser is type-utils's
// isBuiltinSymbolLikeRecurser; predicate returns 1 for true, 0 for false
// and -1 to look at the base types.
func isBuiltinSymbolLikeRecurser(c *tsapi.Checker, t *tsapi.Type, predicate func(*tsapi.Type) int) bool {
	if t.Flags()&tsapi.TypeFlagsIntersection != 0 {
		for _, part := range t.Types() {
			if isBuiltinSymbolLikeRecurser(c, part, predicate) {
				return true
			}
		}
		return false
	}
	if t.Flags()&tsapi.TypeFlagsUnion != 0 {
		for _, part := range t.Types() {
			if !isBuiltinSymbolLikeRecurser(c, part, predicate) {
				return false
			}
		}
		return true
	}
	if IsTypeParameter(t) {
		// TypeScript's Type.getConstraint is the base constraint.
		if constraint := c.GetBaseConstraintOfType(t); constraint != nil {
			return isBuiltinSymbolLikeRecurser(c, constraint, predicate)
		}
		return false
	}
	switch predicate(t) {
	case 1:
		return true
	case 0:
		return false
	}
	symbol := t.Symbol()
	if symbol != nil && symbol.Flags&(tsapi.SymbolFlagsClass|tsapi.SymbolFlagsInterface) != 0 {
		declared := c.GetDeclaredTypeOfSymbol(symbol)
		for _, base := range c.GetBaseTypes(declared) {
			if isBuiltinSymbolLikeRecurser(c, base, predicate) {
				return true
			}
		}
	}
	return false
}

// IsBuiltinSymbolLike is type-utils's isBuiltinSymbolLike.
func IsBuiltinSymbolLike(program *tsapi.Program, c *tsapi.Checker, t *tsapi.Type, names ...string) bool {
	return isBuiltinSymbolLikeRecurser(c, t, func(sub *tsapi.Type) int {
		symbol := sub.Symbol()
		if symbol == nil {
			return 0
		}
		for _, name := range names {
			if symbol.Name == name && IsSymbolFromDefaultLibrary(program, symbol) {
				return 1
			}
		}
		return -1
	})
}

// IsPromiseLike is type-utils's isPromiseLike.
func IsPromiseLike(program *tsapi.Program, c *tsapi.Checker, t *tsapi.Type) bool {
	return IsBuiltinSymbolLike(program, c, t, "Promise")
}

// IsPromiseConstructorLike is type-utils's isPromiseConstructorLike.
func IsPromiseConstructorLike(program *tsapi.Program, c *tsapi.Checker, t *tsapi.Type) bool {
	return IsBuiltinSymbolLike(program, c, t, "PromiseConstructor")
}

// GetContextualType is type-utils's getContextualType.
func GetContextualType(c *tsapi.Checker, node *tsapi.Node) *tsapi.Type {
	parent := node.Parent
	switch {
	case parent.Kind == tsapi.KindCallExpression || parent.Kind == tsapi.KindNewExpression:
		if node == parent.Expression() {
			return nil
		}
	case parent.Kind == tsapi.KindVariableDeclaration || parent.Kind == tsapi.KindPropertyDeclaration || parent.Kind == tsapi.KindParameter:
		if typeNode := parent.Type(); typeNode != nil {
			return c.GetTypeFromTypeNode(typeNode)
		}
		return nil
	case parent.Kind == tsapi.KindJsxExpression:
		return c.GetContextualType(parent, tsapi.ContextFlagsNone)
	case node.Kind == tsapi.KindIdentifier && (parent.Kind == tsapi.KindPropertyAssignment || parent.Kind == tsapi.KindShorthandPropertyAssignment):
		return c.GetContextualType(node, tsapi.ContextFlagsNone)
	case parent.Kind == tsapi.KindBinaryExpression && parent.AsBinaryExpression().OperatorToken.Kind == tsapi.KindEqualsToken && parent.AsBinaryExpression().Right == node:
		return c.GetTypeAtLocation(parent.AsBinaryExpression().Left)
	case parent.Kind != tsapi.KindJsxExpression && parent.Kind != tsapi.KindTemplateSpan:
		return nil
	}
	return c.GetContextualType(node, tsapi.ContextFlagsNone)
}

// GetDeclaration is type-utils's getDeclaration: the first declaration of
// the symbol at an ESTree node.
func GetDeclaration(s *typeinfo.Services, node ast.Node) *tsapi.Node {
	symbol := s.GetSymbolAtLocation(node)
	if symbol == nil || len(symbol.Declarations) == 0 {
		return nil
	}
	return symbol.Declarations[0]
}

// IsRestParameterDeclaration is the plugin's isRestParameterDeclaration.
func IsRestParameterDeclaration(decl *tsapi.Node) bool {
	return decl.Kind == tsapi.KindParameter && decl.AsParameterDeclaration().DotDotDotToken != nil
}

// Awaitable is the plugin's Awaitable.
type Awaitable int

// The Awaitable values.
const (
	AwaitableAlways Awaitable = iota
	AwaitableNever
	AwaitableMay
)

// NeedsToBeAwaited is the plugin's needsToBeAwaited.
func NeedsToBeAwaited(c *tsapi.Checker, node *tsapi.Node, t *tsapi.Type) Awaitable {
	constraint := t
	if IsTypeParameter(t) {
		constraint = c.GetBaseConstraintOfType(t)
		if constraint == nil {
			return AwaitableMay
		}
	}
	if IsTypeAnyType(constraint) || IsTypeUnknownType(constraint) {
		return AwaitableMay
	}
	if IsThenableType(c, node, constraint) {
		return AwaitableAlways
	}
	return AwaitableNever
}

// IsFunctionLike is TypeScript 5.9's isFunctionLike: a function, method,
// accessor or constructor declaration, a function or arrow function
// expression, or a signature or function type node.
func IsFunctionLike(node *tsapi.Node) bool {
	if node == nil {
		return false
	}
	switch node.Kind {
	case tsapi.KindFunctionDeclaration, tsapi.KindMethodDeclaration, tsapi.KindConstructor, tsapi.KindGetAccessor,
		tsapi.KindSetAccessor, tsapi.KindFunctionExpression, tsapi.KindArrowFunction, tsapi.KindMethodSignature,
		tsapi.KindCallSignature, tsapi.KindJSDocSignature, tsapi.KindConstructSignature, tsapi.KindIndexSignature,
		tsapi.KindFunctionType, tsapi.KindConstructorType:
		return true
	}
	return false
}

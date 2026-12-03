package typeutil

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// UnsafeAssignment is the result of IsUnsafeAssignment: the receiving and
// the sending type of an unsafe assignment.
type UnsafeAssignment struct {
	Receiver *tsapi.Type
	Sender   *tsapi.Type
}

// IsUnsafeAssignment is type-utils's isUnsafeAssignment: whether a value of
// type t assigned to receiver gives an any to a type that is not any or
// unknown, directly or in the type arguments of the same generic type.
// senderNode, which may be nil, is the ESTree node of the value. It
// returns nil for a safe assignment.
func IsUnsafeAssignment(t, receiver *tsapi.Type, c *tsapi.Checker, senderNode ast.Node) *UnsafeAssignment {
	return isUnsafeAssignment(t, receiver, c, senderNode, map[*tsapi.Type]map[*tsapi.Type]bool{})
}

func isUnsafeAssignment(t, receiver *tsapi.Type, c *tsapi.Checker, senderNode ast.Node, visited map[*tsapi.Type]map[*tsapi.Type]bool) *UnsafeAssignment {
	if IsTypeAnyType(t) {
		// any may be assigned to unknown.
		if IsTypeUnknownType(receiver) {
			return nil
		}
		if !IsTypeAnyType(receiver) {
			return &UnsafeAssignment{Receiver: receiver, Sender: t}
		}
	}
	if receivers := visited[t]; receivers != nil {
		if receivers[receiver] {
			return nil
		}
		receivers[receiver] = true
	} else {
		visited[t] = map[*tsapi.Type]bool{receiver: true}
	}
	if !IsTypeReference(t) || !IsTypeReference(receiver) {
		return nil
	}
	// The type arguments of different generic types need not correspond,
	// so the assignment is taken as safe.
	if t.Target() != receiver.Target() {
		return nil
	}
	// new Map() is typed Map<any, any>.
	if n, ok := senderNode.(*ast.NewExpression); ok && n.TypeArguments == nil && len(n.Arguments) == 0 {
		if id, ok := n.Callee.(*ast.Identifier); ok && id.Name == "Map" {
			return nil
		}
	}
	typeArguments := c.GetTypeArguments(t)
	receiverTypeArguments := c.GetTypeArguments(receiver)
	for i, argument := range typeArguments {
		if i >= len(receiverTypeArguments) {
			break
		}
		if isUnsafeAssignment(argument, receiverTypeArguments[i], c, senderNode, visited) != nil {
			return &UnsafeAssignment{Receiver: receiver, Sender: t}
		}
	}
	return nil
}

// AnyType is type-utils's AnyType.
type AnyType int

// The AnyType values.
const (
	AnyTypeAny AnyType = iota
	AnyTypePromiseAny
	AnyTypeAnyArray
	AnyTypeSafe
)

// DiscriminateAnyType is type-utils's discriminateAnyType: whether a type
// is any, an array of any, a thenable of any, or none of these.
func DiscriminateAnyType(t *tsapi.Type, c *tsapi.Checker, program *tsapi.Program, node *tsapi.Node) AnyType {
	return discriminateAnyType(t, c, program, node, map[*tsapi.Type]bool{})
}

func discriminateAnyType(t *tsapi.Type, c *tsapi.Checker, program *tsapi.Program, node *tsapi.Node, visited map[*tsapi.Type]bool) AnyType {
	if visited[t] {
		return AnyTypeSafe
	}
	visited[t] = true
	if IsTypeAnyType(t) {
		return AnyTypeAny
	}
	if IsTypeAnyArrayType(t, c) {
		return AnyTypeAnyArray
	}
	for _, part := range TypeConstituents(t) {
		// A generic Awaited<T> is already awaited.
		if alias := AliasSymbol(part); alias != nil && alias.Name == "Awaited" && IsSymbolFromDefaultLibrary(program, alias) {
			continue
		}
		if !IsThenableType(c, node, part) {
			continue
		}
		if awaited := c.GetAwaitedType(part); awaited != nil && discriminateAnyType(awaited, c, program, node, visited) == AnyTypeAny {
			return AnyTypePromiseAny
		}
	}
	return AnyTypeSafe
}

type restTypeKind int

const (
	restTypeArray restTypeKind = iota
	restTypeOther
	restTypeTuple
)

type restType struct {
	index         int
	kind          restTypeKind
	t             *tsapi.Type
	typeArguments []*tsapi.Type
}

// FunctionSignature is the plugin's FunctionSignature: the parameter
// types of the signature of a call, consumed one argument at a time.
type FunctionSignature struct {
	paramTypes           []*tsapi.Type
	rest                 *restType
	hasConsumedArguments bool
	parameterTypeIndex   int
}

// NewFunctionSignature is FunctionSignature.create: the signature that a
// call, new or tagged template expression resolves to.
func NewFunctionSignature(c *tsapi.Checker, node *tsapi.Node) *FunctionSignature {
	signature := c.GetResolvedSignature(node)
	if signature == nil {
		panic(linter.TypeError("Expected the call-like node to resolve to a signature."))
	}
	s := &FunctionSignature{}
	for index, param := range signature.Parameters() {
		t := c.GetTypeOfSymbolAtLocation(param, node)
		constrained := c.GetBaseConstraintOfType(t)
		if constrained == nil {
			constrained = t
		}
		if len(param.Declarations) > 0 && IsRestParameterDeclaration(param.Declarations[0]) {
			if tsapi.IsTupleType(constrained) {
				s.rest = &restType{index: index, kind: restTypeTuple, typeArguments: c.GetTypeArguments(constrained)}
			} else if element := c.GetNumberIndexType(constrained); element != nil {
				s.rest = &restType{index: index, kind: restTypeArray, t: element}
			} else {
				s.rest = &restType{index: index, kind: restTypeOther, t: constrained}
			}
			break
		}
		s.paramTypes = append(s.paramTypes, t)
	}
	return s
}

// ConsumeRemainingArguments is consumeRemainingArguments: the following
// arguments are compared with the rest parameter's type.
func (s *FunctionSignature) ConsumeRemainingArguments() {
	s.hasConsumedArguments = true
}

// GetNextParameterType is getNextParameterType: the type of the parameter
// of the next argument, or nil.
func (s *FunctionSignature) GetNextParameterType() *tsapi.Type {
	index := s.parameterTypeIndex
	s.parameterTypeIndex++
	if index >= len(s.paramTypes) || s.hasConsumedArguments {
		if s.rest == nil {
			return nil
		}
		switch s.rest.kind {
		case restTypeTuple:
			args := s.rest.typeArguments
			if len(args) == 0 {
				return nil
			}
			if s.hasConsumedArguments {
				return args[len(args)-1]
			}
			typeIndex := index - s.rest.index
			if typeIndex >= len(args) {
				return args[len(args)-1]
			}
			return args[typeIndex]
		default:
			return s.rest.t
		}
	}
	return s.paramTypes[index]
}

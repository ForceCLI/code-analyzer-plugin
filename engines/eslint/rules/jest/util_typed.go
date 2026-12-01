package jest

import (
	"github.com/microsoft/typescript-go/pkg/tsapi"
)

// typedIsBuiltinSymbolLikeRecurser ports isBuiltinSymbolLikeRecurser of
// utils/ts.ts; predicate returns 1 for true, 0 for false and -1 to look at
// the base types of a class or interface.
func typedIsBuiltinSymbolLikeRecurser(c *tsapi.Checker, t *tsapi.Type, predicate func(*tsapi.Type) int) bool {
	if t.Flags()&tsapi.TypeFlagsIntersection != 0 {
		for _, part := range t.Types() {
			if typedIsBuiltinSymbolLikeRecurser(c, part, predicate) {
				return true
			}
		}
		return false
	}
	if t.Flags()&tsapi.TypeFlagsUnion != 0 {
		for _, part := range t.Types() {
			if !typedIsBuiltinSymbolLikeRecurser(c, part, predicate) {
				return false
			}
		}
		return true
	}
	if t.Flags()&tsapi.TypeFlagsTypeParameter != 0 {
		// TypeScript's Type.getConstraint is the base constraint.
		if constraint := c.GetBaseConstraintOfType(t); constraint != nil {
			return typedIsBuiltinSymbolLikeRecurser(c, constraint, predicate)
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
		for _, base := range c.GetBaseTypes(c.GetDeclaredTypeOfSymbol(symbol)) {
			if typedIsBuiltinSymbolLikeRecurser(c, base, predicate) {
				return true
			}
		}
	}
	return false
}

func typedUnionParts(t *tsapi.Type) []*tsapi.Type {
	if t.Flags()&tsapi.TypeFlagsUnion != 0 {
		return t.Types()
	}
	return []*tsapi.Type{t}
}

// typedIsFunctionParam ports isFunctionParam of utils/ts.ts.
func typedIsFunctionParam(c *tsapi.Checker, node *tsapi.Node, param *tsapi.Symbol) bool {
	for _, sub := range typedUnionParts(c.GetApparentType(c.GetTypeOfSymbolAtLocation(param, node))) {
		if len(c.GetCallSignatures(sub)) > 0 {
			return true
		}
	}
	return false
}

// typedIsThenableType ports isThenableType of utils/ts.ts: the type has a
// `then` method whose first two parameters are callbacks.
func typedIsThenableType(c *tsapi.Checker, node *tsapi.Node, t *tsapi.Type) bool {
	return typedIsBuiltinSymbolLikeRecurser(c, t, func(sub *tsapi.Type) int {
		then := c.GetPropertyOfType(sub, "then")
		if then == nil {
			return 0
		}
		for _, thenType := range typedUnionParts(c.GetTypeOfSymbolAtLocation(then, node)) {
			for _, signature := range c.GetCallSignatures(thenType) {
				params := signature.Parameters()
				if len(params) >= 2 && typedIsFunctionParam(c, node, params[0]) && typedIsFunctionParam(c, node, params[1]) {
					return 1
				}
			}
		}
		return 0
	})
}

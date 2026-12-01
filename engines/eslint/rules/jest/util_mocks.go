package jest

import "github.com/octoberswimmer/skyfire/estree/ast"

// mocksWithOnce is withOnce of prefer-mock-promise-shorthand and
// prefer-mock-return-shorthand.
func mocksWithOnce(name string, addOnce bool) string {
	if addOnce {
		return name + "Once"
	}
	return name
}

// mocksFindSingleReturnArgumentNode ports findSingleReturnArgumentNode:
// the expression body of an arrow function, or the argument of a return
// statement that is the first statement of the body (nil without one).
func mocksFindSingleReturnArgumentNode(fn ast.Node) ast.Node {
	body := functionBody(fn)
	block, ok := body.(*ast.BlockStatement)
	if !ok {
		return body
	}
	if len(block.Body) > 0 {
		if ret, ok := block.Body[0].(*ast.ReturnStatement); ok {
			return ret.Argument
		}
	}
	return nil
}

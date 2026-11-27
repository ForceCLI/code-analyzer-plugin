package js

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	preferConstPatternType           = regexp.MustCompile(`^(?:.+?Pattern|RestElement|SpreadProperty|ExperimentalRestProperty|Property)$`)
	preferConstDeclarationHostType   = regexp.MustCompile(`^(?:Program|BlockStatement|StaticBlock|SwitchCase)$`)
	preferConstDestructuringHostType = regexp.MustCompile(`^(?:VariableDeclarator|AssignmentExpression)$`)
)

func preferConstCanBecomeVariableDeclaration(identifier ast.Node) bool {
	node := identifier.GetParent()
	for preferConstPatternType.MatchString(node.Type()) {
		node = node.GetParent()
	}
	if node.Type() == "VariableDeclarator" {
		return true
	}
	if node.Type() == "AssignmentExpression" && node.GetParent().Type() == "ExpressionStatement" {
		return preferConstDeclarationHostType.MatchString(node.GetParent().GetParent().Type())
	}
	return false
}

func preferConstIsOuterVariableInDestructing(name string, initScope *scope.Scope) bool {
	for _, ref := range initScope.Through {
		if ref.Resolved != nil && ref.Resolved.Name == name {
			return true
		}
	}
	if v := astutils.GetVariableByName(initScope, name); v != nil {
		for _, def := range v.Defs {
			if def.Type == scope.DefParameter {
				return true
			}
		}
	}
	return false
}

func preferConstDestructuringHost(reference *scope.Reference) ast.Node {
	if !reference.IsWrite() {
		return nil
	}
	node := reference.Identifier.GetParent()
	for preferConstPatternType.MatchString(node.Type()) {
		node = node.GetParent()
	}
	if !preferConstDestructuringHostType.MatchString(node.Type()) {
		return nil
	}
	return node
}

func hasMemberExpressionAssignment(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.ObjectPattern:
		for _, prop := range n.Properties {
			switch p := prop.(type) {
			case *ast.RestElement:
				if hasMemberExpressionAssignment(p.Argument) {
					return true
				}
			case *ast.Property:
				if hasMemberExpressionAssignment(p.Value) {
					return true
				}
			}
		}
	case *ast.ArrayPattern:
		for _, e := range n.Elements {
			if e != nil && hasMemberExpressionAssignment(e) {
				return true
			}
		}
	case *ast.AssignmentPattern:
		return hasMemberExpressionAssignment(n.Left)
	case *ast.MemberExpression:
		return true
	}
	return false
}

func preferConstIdentifierIfShouldBeConst(variable *scope.Variable, ignoreReadBeforeAssign bool) ast.Node {
	if variable.EslintUsed && variable.Scope.Type == scope.TypeGlobal {
		return nil
	}
	var writer *scope.Reference
	isReadBeforeInit := false
	for _, reference := range variable.References {
		if reference.IsWrite() {
			if writer != nil && writer.Identifier != reference.Identifier {
				return nil
			}
			if assignment, ok := preferConstDestructuringHost(reference).(*ast.AssignmentExpression); ok {
				hasOuterVariables, hasNonIdentifiers := false, false
				switch left := assignment.Left.(type) {
				case *ast.ObjectPattern:
					for _, prop := range left.Properties {
						p, ok := prop.(*ast.Property)
						if !ok || p.Value == nil {
							continue
						}
						if id, ok := p.Value.(*ast.Identifier); ok && preferConstIsOuterVariableInDestructing(id.Name, variable.Scope) {
							hasOuterVariables = true
						}
					}
					hasNonIdentifiers = hasMemberExpressionAssignment(left)
				case *ast.ArrayPattern:
					for _, e := range left.Elements {
						if id, ok := e.(*ast.Identifier); ok && preferConstIsOuterVariableInDestructing(id.Name, variable.Scope) {
							hasOuterVariables = true
						}
					}
					hasNonIdentifiers = hasMemberExpressionAssignment(left)
				}
				if hasOuterVariables || hasNonIdentifiers {
					return nil
				}
			}
			writer = reference
		} else if reference.IsRead() && writer == nil {
			if ignoreReadBeforeAssign {
				return nil
			}
			isReadBeforeInit = true
		}
	}
	// The write must be in the scope of the declaration and must be able
	// to become a declaration.
	if writer == nil || writer.From != variable.Scope || !preferConstCanBecomeVariableDeclaration(writer.Identifier) {
		return nil
	}
	if isReadBeforeInit {
		return variable.Defs[0].Name
	}
	return writer.Identifier
}

// preferConstGroup is the identifiers of one destructuring host; nil
// entries are variables that must not become constants.
type preferConstGroup struct {
	host  ast.Node
	nodes []ast.Node
}

func preferConstGroupByDestructuring(variables []*scope.Variable, ignoreReadBeforeAssign bool) []*preferConstGroup {
	var groups []*preferConstGroup
	byHost := map[ast.Node]*preferConstGroup{}
	for _, variable := range variables {
		identifier := preferConstIdentifierIfShouldBeConst(variable, ignoreReadBeforeAssign)
		var prevID ast.Node
		for _, reference := range variable.References {
			id := reference.Identifier
			// A default value of a destructuring can write the same
			// identifier twice.
			if id == prevID {
				continue
			}
			prevID = id
			host := preferConstDestructuringHost(reference)
			if host == nil {
				continue
			}
			g := byHost[host]
			if g == nil {
				g = &preferConstGroup{host: host}
				byHost[host] = g
				groups = append(groups, g)
			}
			g.nodes = append(g.nodes, identifier)
		}
	}
	return groups
}

// jsName is a name that may be undefined, as in JavaScript.
type jsName struct {
	name    string
	defined bool
}

func identifierJSName(node ast.Node) jsName {
	if id, ok := node.(*ast.Identifier); ok {
		return jsName{id.Name, true}
	}
	return jsName{}
}

// preferConst ports prefer-const.
func preferConst(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	destructuring, _ := options["destructuring"].(string)
	ignoreReadBeforeAssign, _ := options["ignoreReadBeforeAssign"].(bool)
	shouldMatchAnyDestructuredVariable := destructuring != "all"
	sc := ctx.SourceCode
	var variables []*scope.Variable
	reportCount := 0
	var checkedID ast.Node
	checkedName := jsName{"", true}

	findUpVariableDeclaration := func(node ast.Node) *ast.VariableDeclaration {
		for n := node; n != nil; n = n.GetParent() {
			if strings.HasSuffix(n.Type(), "Statement") {
				return nil
			}
			if d, ok := n.(*ast.VariableDeclaration); ok {
				return d
			}
		}
		return nil
	}

	checkGroup := func(nodes []ast.Node) {
		var nodesToReport []ast.Node
		for _, n := range nodes {
			if n != nil {
				nodesToReport = append(nodesToReport, n)
			}
		}
		if len(nodes) == 0 || !(shouldMatchAnyDestructuredVariable || len(nodesToReport) == len(nodes)) {
			return
		}
		varDeclParent := findUpVariableDeclaration(nodes[0])
		if varDeclParent != nil && len(varDeclParent.Declarations) > 0 {
			firstDeclaration := varDeclParent.Declarations[0].(*ast.VariableDeclarator)
			if firstDeclaration.Init != nil {
				// Resets the count of reported names when the
				// declaration changes.
				if firstDecParent, ok := firstDeclaration.Init.GetParent().(*ast.VariableDeclarator); ok {
					if name := identifierJSName(firstDecParent.ID); name != checkedName {
						checkedName = name
						reportCount = 0
					}
					if firstDecParent.ID.Type() == "ObjectPattern" {
						if name := identifierJSName(firstDecParent.Init); name != checkedName {
							checkedName = name
							reportCount = 0
						}
					}
					if firstDecParent.ID != checkedID {
						checkedID = firstDecParent.ID
						reportCount = 0
					}
				}
			}
		}
		shouldFix := false
		if varDeclParent != nil {
			parentType := varDeclParent.GetParent().Type()
			allInitialized := true
			for _, d := range varDeclParent.Declarations {
				if d.(*ast.VariableDeclarator).Init == nil {
					allInitialized = false
				}
			}
			// The fix would change the meaning of the code when some of
			// the destructured names are reassigned.
			shouldFix = (parentType == "ForInStatement" || parentType == "ForOfStatement" || allInitialized) &&
				len(nodesToReport) == len(nodes)
		}
		if varDeclParent != nil && len(varDeclParent.Declarations) != 1 && len(varDeclParent.Declarations) >= 1 {
			// A declaration of several names is fixed only when every
			// name is reported.
			reportCount += len(nodesToReport)
			total := 0
			for _, d := range varDeclParent.Declarations {
				switch id := d.(*ast.VariableDeclarator).ID.(type) {
				case *ast.ObjectPattern:
					total += len(id.Properties)
				case *ast.ArrayPattern:
					total += len(id.Elements)
				default:
					total++
				}
			}
			shouldFix = shouldFix && reportCount == total
		}
		for _, node := range nodesToReport {
			d := linter.ReportDescriptor{Node: node, MessageID: "useConst", Data: map[string]any{"name": node.(*ast.Identifier).Name}}
			if shouldFix {
				decl := varDeclParent
				d.Fix = func(f *linter.RuleFixer) []linter.Fix {
					letKeywordToken := sc.GetFirstToken(decl, linter.Filter(func(t *linter.Token) bool { return t.Value == decl.Kind }))
					return linter.Fixes(astutils.NewFixTracker(f, sc).RetainRange(decl.GetRange()).ReplaceTextRange(letKeywordToken.Range, "const"))
				}
			}
			ctx.Report(d)
		}
	}

	return linter.Listeners{
		"Program:exit": func(ast.Node) {
			for _, g := range preferConstGroupByDestructuring(variables, ignoreReadBeforeAssign) {
				checkGroup(g.nodes)
			}
		},
		"VariableDeclaration": func(n ast.Node) {
			node := n.(*ast.VariableDeclaration)
			if node.Kind != "let" {
				return
			}
			if f, ok := node.GetParent().(*ast.ForStatement); ok && f.Init == n {
				return
			}
			variables = append(variables, sc.GetDeclaredVariables(node)...)
		},
	}
}

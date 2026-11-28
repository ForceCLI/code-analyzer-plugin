package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// apexUnitTestClassShouldHaveAsserts is
// ApexUnitTestClassShouldHaveAssertsRule (category bestpractices): a test
// method of a test class whose blocks call no assertion method of System
// or Assert, and no method whose full name matches
// additionalAssertMethodPattern (ignoring case).
type apexUnitTestClassShouldHaveAsserts struct {
	// additional is the compiled additionalAssertMethodPattern, nil when
	// the property is blank.
	additional *Regex
}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.bestpractices.ApexUnitTestClassShouldHaveAssertsRule",
		Properties: []PropertyDescriptor{
			{Name: "additionalAssertMethodPattern", Type: "String", Default: ""},
		},
		New: func(p Properties) (Rule, error) {
			r := apexUnitTestClassShouldHaveAsserts{}
			if pattern := p.String("additionalAssertMethodPattern"); strings.TrimSpace(pattern) != "" {
				re, err := CompileRegex("(?i)" + pattern)
				if err != nil {
					return nil, err
				}
				r.additional = re
			}
			return r, nil
		},
	})
}

// assertMethods are the full method names of the assertion methods, in
// lower case.
var assertMethods = map[string]bool{
	"system.assert": true, "system.assertequals": true, "system.assertnotequals": true,
	"assert.areequal": true, "assert.arenotequal": true, "assert.fail": true, "assert.isfalse": true,
	"assert.isinstanceoftype": true, "assert.isnotinstanceoftype": true, "assert.isnull": true,
	"assert.isnotnull": true, "assert.istrue": true,
	"system.system.assert": true, "system.system.assertequals": true, "system.system.assertnotequals": true,
	"system.assert.areequal": true, "system.assert.arenotequal": true, "system.assert.fail": true,
	"system.assert.isfalse": true, "system.assert.isinstanceoftype": true, "system.assert.isnotinstanceoftype": true,
	"system.assert.isnull": true, "system.assert.isnotnull": true, "system.assert.istrue": true,
}

func (r apexUnitTestClassShouldHaveAsserts) Apply(root *apex.Node, ctx *Context) {
	unitTestVisitor{visitMethod: func(method *apex.Node) {
		if !isTestNode(method) {
			return
		}
		var calls []*apex.Node
		for _, block := range method.Descendants("BlockStatement") {
			calls = append(calls, block.Descendants("MethodCallExpression")...)
		}
		for _, call := range calls {
			if assertMethods[strings.ToLower(call.Attr("FullMethodName"))] {
				return
			}
		}
		if r.additional != nil {
			for _, call := range calls {
				if r.additional.Matches(call.Attr("FullMethodName")) {
					return
				}
			}
		}
		ctx.AddViolation(method)
	}}.walk(root)
}

package vf

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The cases of PMD's DataTypeTest.
func TestDataType_maps_field_types_and_apex_types(t *testing.T) {
	for value, want := range map[string]*DataType{"AutoNumber": AutoNumber, "autonumber": AutoNumber, "": Unknown, " Text": Unknown} {
		if got := DataTypeFromString(value); got != want {
			t.Errorf("DataTypeFromString(%q) = %s, want %s", value, got.Name, want.Name)
		}
	}
	for value, want := range map[string]*DataType{"Boolean": Checkbox, "Currency": Currency, "Datetime": DateTime, "DECIMAL": Number,
		"double": Number, "string": TextType, "Object": Unknown, "": Unknown, "Id": Lookup, "Time": Time, "Date": Date} {
		if got := DataTypeFromTypeName(value); got != want {
			t.Errorf("DataTypeFromTypeName(%q) = %s, want %s", value, got.Name, want.Name)
		}
	}
	if AutoNumber.RequiresEscaping || !TextType.RequiresEscaping {
		t.Error("RequiresEscaping")
	}
}

// dataNodeNames returns the names DataNodes gives the expressions of the
// tree, each with the kind of its node, and whether each expression's
// data nodes could be found.
func expressionDataNodes(t *testing.T, root *Node) ([]map[string]NodeKind, []bool) {
	t.Helper()
	var names []map[string]NodeKind
	var oks []bool
	for _, e := range root.Descendants(Expression) {
		nodes, ok := DataNodes(e)
		m := map[string]NodeKind{}
		for _, d := range nodes {
			m[d.name] = d.node.Kind
		}
		names = append(names, m)
		oks = append(oks, ok)
	}
	return names, oks
}

// The cases of PMD's ASTExpressionTest: each expression in text, in an
// attribute value and in a script.
func TestDataNodes_name_identifiers_with_their_dot_expressions(t *testing.T) {
	templates := []string{"{!%s}", "<apex:outputText value=\"{!%s}\" escape=\"false\"/>",
		"<script>function someFunc() {var foo = \"{!%s}\";}</script>"}
	cases := []struct {
		expression string
		want       map[string]NodeKind
	}{
		{"MyValue", map[string]NodeKind{"MyValue": Identifier}},
		{"MyObject__c.Text__c", map[string]NodeKind{"MyObject__c.Text__c": Identifier}},
		{"userOptions.0", map[string]NodeKind{"userOptions.0": Literal}},
		{"MyObject__c.Text__c + ' this is a string' + MyObject__c.Text2__c",
			map[string]NodeKind{"MyObject__c.Text__c": Identifier, "MyObject__c.Text2__c": Identifier}},
		{"MyObject1__c.MyObject2__r.Text__c", map[string]NodeKind{"MyObject1__c.MyObject2__r.Text__c": Identifier}},
		{"MyObject1__c.MyObject2__r.Text__c + ' this is a string' + MyObject1__c.MyObject2__r.Text2__c",
			map[string]NodeKind{"MyObject1__c.MyObject2__r.Text__c": Identifier, "MyObject1__c.MyObject2__r.Text2__c": Identifier}},
	}
	for _, template := range templates {
		for _, tc := range cases {
			root := mustParse(t, "<apex:page>"+strings.Replace(template, "%s", tc.expression, 1)+"</apex:page>")
			names, oks := expressionDataNodes(t, root)
			if len(names) != 1 || !oks[0] || !maps.Equal(names[0], tc.want) {
				t.Errorf("%s with %s: %v %v, want %v", template, tc.expression, names, oks, tc.want)
			}
		}
		// Array notation is not supported: the expression before the
		// brackets has no data nodes.
		for _, expression := range []string{"MyObject__c['Name']", "MyObject1__c['MyObject2__r'].Text__c", "theLineItems[item.Id].UnitPrice"} {
			root := mustParse(t, "<apex:page>"+strings.Replace(template, "%s", expression, 1)+"</apex:page>")
			if _, oks := expressionDataNodes(t, root); len(oks) != 2 || oks[0] {
				t.Errorf("%s with %s: %v", template, expression, oks)
			}
		}
	}
}

func mustParse(t *testing.T, text string) *Node {
	t.Helper()
	root, err := Parse(text)
	if err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	return root
}

// The cases of PMD's VfHtmlXssStyleTagUrlPatternMatchingTest.
func TestURLMethodPattern_matches_an_open_url_call(t *testing.T) {
	for text, want := range map[string]bool{
		"div {  background: url(blah":      true,
		"div {  background: uRl(":          true,
		"div {  background: url (":         true,
		"div {  background: url('myUrl')":  false,
		"div {  background: url() ":        false,
		"div {  background: url":           false,
		"div {  background: myStyle('":     false,
		"div {  background: url(\n'x' + y": true,
	} {
		if got := urlMethodPattern.MatchString(text); got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
}

// The case of PMD's ApexClassPropertyTypesVisitorTest: the properties of
// testdata/metadata/ApexClassPropertyTypesVisitor's ApexController, each
// name once.
func TestApexClassProperties_lists_the_getters_a_page_can_use(t *testing.T) {
	path := filepath.Join("testdata", "metadata", "ApexClassPropertyTypesVisitor", "metadata", "sfdx", "classes", "ApexController.cls")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	r := &typeResolver{read: func(string) (string, error) { return string(data), nil }, classes: NewClassCache()}
	props := r.classProperties("ApexController.x", path)
	got := map[string]string{}
	for _, p := range props {
		if _, ok := got[p[0]]; ok {
			t.Errorf("%s listed twice", p[0])
		}
		got[p[0]] = p[1]
	}
	want := map[string]string{
		"ApexController.AccountIdProp":                      "ID",
		"ApexController.AccountId":                          "ID",
		"ApexController.AccountName":                        "String",
		"ApexController.InnerController":                    "InnerController",
		"ApexController.InnerController.InnerAccountIdProp": "ID",
		"ApexController.InnerController.InnerAccountId":     "ID",
		"ApexController.InnerController.InnerAccountName":   "String",
	}
	if len(props) != len(want) {
		t.Errorf("properties %v", slices.Sorted(maps.Keys(got)))
	}
	for k, v := range want {
		if !strings.EqualFold(got[k], v) {
			t.Errorf("%s: %q, want %q", k, got[k], v)
		}
	}
}

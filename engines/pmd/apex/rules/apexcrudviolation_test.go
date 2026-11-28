package rules

import (
	"slices"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// runCRUD runs ApexCRUDViolation with the properties of its ruleset on
// the source and returns the begin lines of the violations.
func runCRUD(t *testing.T, source string, values map[string]string) []int {
	t.Helper()
	def := Lookup("net.sourceforge.pmd.lang.apex.rule.security.ApexCRUDViolationRule")
	props, _, err := def.ResolveProperties(values)
	if err != nil {
		t.Fatal(err)
	}
	r, err := def.New(props)
	if err != nil {
		t.Fatal(err)
	}
	root, err := apex.Parse(source, "Foo.cls")
	if err != nil {
		t.Fatal(err)
	}
	vs := Run(root, r, "Foo.cls", "ApexCRUDViolation")
	SortViolations(vs)
	return lines(vs)
}

// PMD fails with an IndexOutOfBoundsException in extractObjectAndFields
// for a call on Schema.sObjectType without an object name, and reports
// the file as a processing error without violations of the rule. The
// port treats the call as naming no object and goes on.
func TestApexCRUDViolation_goes_on_after_a_call_on_schema_sobjecttype_without_an_object(t *testing.T) {
	source := `public with sharing class CrudSchemaOnly {
    public void m(Account a) {
        if (Schema.sObjectType.isAccessible()) {
            insert a;
        }
    }

    public void n(Contact c) {
        insert c;
    }
}`
	if got := runCRUD(t, source, nil); !slices.Equal(got, []int{4, 9}) {
		t.Errorf("lines %v, want [4 9]", got)
	}
}

// PMD maps the calls of the constructors to the methods they call in the
// order of a HashSet of nodes and stops at the DML call itself, so for a
// Database DML call in a constructor the result changes from run to run
// (sf reported the insert below in 6 of 8 runs). The port maps every call
// except the DML call, so the check in checkAccount, which the other
// constructor calls, counts.
func TestApexCRUDViolation_maps_every_constructor_call_for_a_dml_call_in_a_constructor(t *testing.T) {
	source := `public with sharing class CrudConstructorDml {
    public CrudConstructorDml(Account a) {
        Database.insert(a);
    }

    public CrudConstructorDml() {
        checkAccount();
    }

    private void checkAccount() {
        Boolean b = Schema.sObjectType.Account.isCreateable();
    }
}`
	for i := 0; i < 5; i++ {
		if got := runCRUD(t, source, nil); len(got) != 0 {
			t.Fatalf("lines %v, want none", got)
		}
	}
}

func TestApexCRUDViolation_respects_run_modes_and_query_modes(t *testing.T) {
	source := `public with sharing class Modes {
    public void m(Account a) {
        insert as user a;
        update as system a;
        Database.insert(a, AccessLevel.USER_MODE);
        Database.update(a, System.AccessLevel.SYSTEM_MODE);
        Account b = [SELECT Id FROM Account WITH SECURITY_ENFORCED];
        Account c = [select id from account with user_mode];
        Account d = [SELECT Id FROM Account WITH SYSTEM_MODE];
        Account e = [SELECT Id FROM Account WHERE Name = 'with security_enforced'];
        Database.insertAsync(a);
    }
}`
	if got := runCRUD(t, source, nil); !slices.Equal(got, []int{10, 11}) {
		t.Errorf("lines %v, want [10 11]", got)
	}
}

func TestApexCRUDViolation_uses_the_configured_authorization_methods(t *testing.T) {
	source := `public with sharing class Auth {
    public void m(Note n, Attachment att) {
        Sec.canCreate(n, Note.sObjectType);
        insert n;
        update n;
        insert att;
    }
}`
	values := map[string]string{
		"createAuthMethodPattern":        `sec\.cancreate`,
		"createAuthMethodTypeParamIndex": "1",
	}
	// The second argument is the first variable expression argument: the
	// index counts variable expressions, and n is one too, so index 1 is
	// Note.sObjectType.
	if got := runCRUD(t, source, values); !slices.Equal(got, []int{5, 6}) {
		t.Errorf("lines %v, want [5 6]", got)
	}
}

func TestApexCRUDViolation_rejects_an_authorization_pattern_that_does_not_compile(t *testing.T) {
	def := Lookup("net.sourceforge.pmd.lang.apex.rule.security.ApexCRUDViolationRule")
	props, _, err := def.ResolveProperties(map[string]string{"readAuthMethodPattern": "Auth.(is"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := def.New(props); err == nil {
		t.Error("no error")
	}
}

func TestCRUDSimpleType_extracts_list_element_types(t *testing.T) {
	cases := map[string]string{
		"List<Account>":       "Account",
		"list<list<Contact>>": "Contact",
		"Map<Id, Account>":    "Map<Id, Account>",
		"Set<Account>":        "Set<Account>",
		"Account":             "Account",
		"List<Account[]>":     "Account[]",
	}
	for in, want := range cases {
		if got := crudSimpleType(in); got != want {
			t.Errorf("crudSimpleType(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSOQLTypes_finds_each_from_clause(t *testing.T) {
	root, err := apex.Parse(`public class Q { void m() { List<Opportunity> o = [SELECT Id, (SELECT Id FROM OpportunityLineItems) FROM Opportunity]; } }`, "Q.cls")
	if err != nil {
		t.Fatal(err)
	}
	soql := root.DescendantsCrossing("SoqlExpression")[0]
	want := []string{"Q:OpportunityLineItems", "Q:Opportunity"}
	if got := soqlTypes(soql); !slices.Equal(got, want) {
		t.Errorf("soqlTypes = %v, want %v", got, want)
	}
}

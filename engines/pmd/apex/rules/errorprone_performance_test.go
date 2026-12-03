package rules

import (
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// runG3Rule runs the rule of a class with its default properties on the
// source and returns the begin lines of the violations PMD would report.
func runG3Rule(t *testing.T, class, source string) []int {
	t.Helper()
	def := Lookup(class)
	if def == nil {
		t.Fatalf("class %s is not registered", class)
	}
	props, _, err := def.ResolveProperties(nil)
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
	vs := Run(root, r, "Foo.cls", "Test")
	SortViolations(vs)
	return lines(vs)
}

const (
	apexCSRFClass                  = "net.sourceforge.pmd.lang.apex.rule.errorprone.ApexCSRFRule"
	avoidHardcodingIDClass         = "net.sourceforge.pmd.lang.apex.rule.errorprone.AvoidHardcodingIdRule"
	avoidInterfaceAsMapKeyClass    = "net.sourceforge.pmd.lang.apex.rule.errorprone.AvoidInterfaceAsMapKeyRule"
	typeShadowsClass               = "net.sourceforge.pmd.lang.apex.rule.errorprone.TypeShadowsBuiltInNamespaceRule"
	avoidNonRestrictiveQueriesRule = "net.sourceforge.pmd.lang.apex.rule.performance.AvoidNonRestrictiveQueriesRule"
	operationWithLimitsInLoopClass = "net.sourceforge.pmd.lang.apex.rule.performance.OperationWithLimitsInLoopRule"
)

// PMD reports the DML constructor of a class named Init twice, once as a
// constructor and once as a method named init (ApexCSRFRule.checkForCSRF).
// The port reports it once.
func TestApexCSRF_reports_the_constructor_of_a_class_named_init_once(t *testing.T) {
	got := runG3Rule(t, apexCSRFClass, `public class Init {
    public Init() {
        insert new Account();
    }
}`)
	if itoaSlice(got) != "2" {
		t.Errorf("lines %v, want [2]", got)
	}
}

func TestApexCSRF_skips_test_and_system_level_classes_and_their_nested_classes(t *testing.T) {
	got := runG3Rule(t, apexCSRFClass, `public class Foo implements Queueable {
    public Foo() { insert new Account(); }
    public class Inner {
        public Inner() { insert new Account(); }
    }
    public void execute(QueueableContext c) {}
}`)
	if len(got) != 0 {
		t.Errorf("lines %v, want none", got)
	}
	got = runG3Rule(t, apexCSRFClass, `public class Foo {
    { insert new Account(); }
    static { insert new Account(); }
    public void init() { insert new Account(); }
    public void other() { insert new Account(); }
    public class Inner {
        public Inner() { insert new Account(); }
    }
}`)
	if itoaSlice(got) != "2 3 4 7" {
		t.Errorf("lines %v, want [2 3 4 7]", got)
	}
}

func TestAvoidHardcodingId_checks_the_checksum_of_ids_of_18_characters(t *testing.T) {
	got := runG3Rule(t, avoidHardcodingIDClass, `public class Foo {
    String a = '001A0000006Vm9rIAC';
    String b = '001A0000006Vm9rAAA';
    String c = '001000000000001';
    String d = '001111111111111';
    String e = '00100000000001';
}`)
	if itoaSlice(got) != "2 4" {
		t.Errorf("lines %v, want [2 4]", got)
	}
}

// Java's "$" matches before a line terminator at the end of the input.
func TestAvoidHardcodingId_pattern_matches_as_java_does(t *testing.T) {
	for s, want := range map[string]bool{
		"001000000000001":     true,
		"001000000000001\n":   true,
		"001000000000001\r\n": true,
		"001000000000001\n\n": false,
		"001000000000001 ":    false,
		"001A0000006Vm9rIAC":  true,
		"001A0000006Vm9rIA9":  false,
	} {
		if got := salesforceIDPattern.MatchString(s); got != want {
			t.Errorf("%q: %v, want %v", s, got, want)
		}
	}
}

// Without ApexLink's type summaries, which code-analyzer does not
// configure, PMD's rule reports nothing.
func TestAvoidInterfaceAsMapKey_reports_nothing_without_multifile_analysis(t *testing.T) {
	got := runG3Rule(t, avoidInterfaceAsMapKeyClass, `public class Foo {
    public interface IKey {}
    public abstract class Key implements IKey {
        public Boolean equals(Object o) { return true; }
        public Integer hashCode() { return 1; }
    }
    Map<IKey, String> m = new Map<IKey, String>();
    void f(Map<IKey, Integer> p) { Map<IKey, String> l; }
}`)
	if len(got) != 0 {
		t.Errorf("lines %v, want none", got)
	}
}

func TestTypeShadowsBuiltInNamespace_compares_top_level_type_names(t *testing.T) {
	if len(systemTypes) != 180 || len(schemaTypes) != 23 {
		t.Errorf("%d System and %d Schema types, want 180 and 23", len(systemTypes), len(schemaTypes))
	}
	for source, want := range map[string]string{
		`public class database {}`:                 "1",
		`public class IntegrationTest {}`:          "1",
		`public class Foo { public class Url {} }`: "",
		`public interface sobjecttype {}`:          "1",
		`public enum TriggerOperation { A }`:       "1",
		`public class Schema {}`:                   "1",
		`public class Foo {}`:                      "",
	} {
		if got := itoaSlice(runG3Rule(t, typeShadowsClass, source)); got != want {
			t.Errorf("%s: lines %q, want %q", source, got, want)
		}
	}
}

// PMD reads seeAllData from the class's first annotation, whatever its
// name (AvoidNonRestrictiveQueriesRule.visitSoqlOrSosl), so a class
// annotated @SuppressWarnings(...) before @IsTest(SeeAllData=true) counts
// as not seeing all data. The port reads the class's @IsTest annotation.
func TestAvoidNonRestrictiveQueries_reads_see_all_data_from_the_isTest_annotation_of_the_class(t *testing.T) {
	got := runG3Rule(t, avoidNonRestrictiveQueriesRule, `@SuppressWarnings('PMD.ApexDoc')
@IsTest(SeeAllData=true)
private class FooTest {
    @IsTest
    static void m() {
        List<Account> a = [SELECT Id FROM Account];
    }
}`)
	if itoaSlice(got) != "6" {
		t.Errorf("lines %v, want [6]", got)
	}
}

func TestAvoidNonRestrictiveQueries_patterns_match_as_java_does(t *testing.T) {
	// Java's \b treats letters outside ASCII as word characters.
	for s, want := range map[string]bool{
		"SELECT Id FROM Account WHERE x = 1": true,
		"SELECT Somewhere__c FROM Account":   false,
		"SELECT Id FROM Account éwhere":      false,
		"SELECT Id FROM Account LIMIT 1":     true,
	} {
		if got, _ := restrictivePattern.MatchString(s); got != want {
			t.Errorf("%q: %v, want %v", s, got, want)
		}
	}
	if got := subQueryPattern.ReplaceAllLiteralString("SELECT Id, ( SELECT Id FROM Contacts WHERE x = 1) FROM Account", "(replaced_subquery)"); got != "SELECT Id, (replaced_subquery) FROM Account" {
		t.Errorf("sub query replaced: %q", got)
	}
}

func TestOperationWithLimitsInLoop_reports_operations_inside_loops_only(t *testing.T) {
	got := runG3Rule(t, operationWithLimitsInLoopClass, `public class Foo {
    void m(List<Account> l) {
        for (Account a : [SELECT Id FROM Account]) {
            Database.insert(a);
            System.debug('x');
        }
        for (Integer i = 0; i < 1; i++) {
            return [SELECT Id FROM Account];
        }
        insert l;
    }
}`)
	if itoaSlice(got) != "4" {
		t.Errorf("lines %v, want [4]", got)
	}
}

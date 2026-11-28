package rules

import (
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// runAppExchangeRule runs the AppExchange rule class (without the package)
// on the source parsed as the file, and returns "line:message" for each
// violation PMD would report, in PMD's order.
func runAppExchangeRule(t *testing.T, class, file, source string) []string {
	t.Helper()
	def := Lookup(appExchangeClassPrefix + class)
	if def == nil {
		t.Fatalf("%s is not registered", class)
	}
	props, _, err := def.ResolveProperties(nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := def.New(props)
	if err != nil {
		t.Fatal(err)
	}
	root, err := apex.Parse(source, file)
	if err != nil {
		t.Fatal(err)
	}
	vs := Run(root, r, file, class)
	SortViolations(vs)
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = strconv.Itoa(v.BeginLine) + ":" + v.Message
	}
	return out
}

func lineNumbers(results []string) string {
	var lines []string
	for _, r := range results {
		lines = append(lines, r[:strings.IndexByte(r, ':')])
	}
	return strings.Join(lines, ",")
}

// The Java rules UnauthorizedUseOfGetSessionId,
// DetectInvalidCRUDContentDistribution and CustomSettingsGetInstanceMisuse
// do not visit the children of a method call, so a call in the arguments
// or the receiver of another call is not checked (upstream bug); the port
// checks every call.
func TestAppExchange_checks_calls_inside_other_calls(t *testing.T) {
	sessions := `public class Sessions {
    public void m(HttpRequest req) {
        req.setHeader('Authorization', 'Bearer ' + UserInfo.getSessionId());
        String s = String.valueOf(UserInfo.getSessionId());
        s = UserInfo.getSessionId().substring(0, 5);
        s = UserInfo.getSessionId();
    }
}`
	if got := lineNumbers(runAppExchangeRule(t, "UnauthorizedUseOfGetSessionId", "/p/Sessions.cls", sessions)); got != "3,4,5,6" {
		t.Errorf("UnauthorizedUseOfGetSessionId lines = %s, want 3,4,5,6", got)
	}
	content := `public class C {
    public void m() {
        System.assert(Schema.SObjectType.ContentDistribution.isAccessible());
        Boolean b = !Schema.SObjectType.ContentDistribution.isDeletable();
    }
}`
	if got := lineNumbers(runAppExchangeRule(t, "DetectInvalidCRUDContentDistribution", "/p/C.cls", content)); got != "3,4" {
		t.Errorf("DetectInvalidCRUDContentDistribution lines = %s, want 3,4", got)
	}
	getInstance := `public class G {
    @RemoteAction
    public static String nested(Id userId) {
        return String.valueOf(Protected_Key__c.getInstance(userId));
    }
}`
	if got := lineNumbers(runAppExchangeRule(t, "CustomSettingsGetInstanceMisuse", "/p/G.cls", getInstance)); got != "4" {
		t.Errorf("CustomSettingsGetInstanceMisuse lines = %s, want 4", got)
	}
}

// DetectHardcodedCredentialsInVarAssign does not visit the children of an
// assignment, so the inner assignment of "a = secretToken = 'x...'" is not
// checked (upstream bug); the port checks it.
func TestAvoidHardcodedCredentialsInVarAssign_checks_nested_assignments(t *testing.T) {
	source := `public class A {
    String secretToken;
    public void m() {
        String other;
        other = secretToken = 'nested assignment';
        apiPassword = otherValue = 'second value';
    }
    String apiPassword;
    String otherValue;
}`
	got := runAppExchangeRule(t, "DetectHardcodedCredentialsInVarAssign", "/p/A.cls", source)
	want := []string{
		"5:Hard coded credentials assigned to variable: secretToken  matched the token: TOKEN",
		"6:Hard coded credentials assigned to variable: apiPassword  matched the token: PASSWORD",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

// DangerousChangeProtectionMethods and DangerousPasswordMethods run on
// each class with a visitor that also visits the nested classes, so PMD
// reports a call in a nested class once for each enclosing class
// (upstream bug); the port reports it once.
func TestAppExchange_reports_calls_in_nested_classes_once(t *testing.T) {
	protection := `public class P {
    public class Inner {
        @AuraEnabled
        public void m(String objectName) {
            FeatureManagement.changeProtection(objectName, 'CustomPermission', 'Unprotected');
        }
    }
}`
	if got := lineNumbers(runAppExchangeRule(t, "DangerousChangeProtectionMethods", "/p/P.cls", protection)); got != "5" {
		t.Errorf("DangerousChangeProtectionMethods lines = %s, want 5", got)
	}
	passwords := `public class P {
    public class Inner {
        public class Deeper {
            @AuraEnabled
            public void m(Id userId) {
                System.resetPassword(userId, true);
            }
        }
    }
}`
	if got := lineNumbers(runAppExchangeRule(t, "DangerousPasswordMethods", "/p/P.cls", passwords)); got != "6" {
		t.Errorf("DangerousPasswordMethods lines = %s, want 6", got)
	}
}

// DangerousPasswordMethods throws a NullPointerException for a setPassword
// call without a variable below it, and PMD then reports a processing
// error and loses the rule's other violations in the class (upstream
// bug). The port reports no violation for that call and keeps the others.
func TestAvoidUnsafePasswordManagementUse_handles_set_password_without_variables(t *testing.T) {
	source := `public class L {
    @AuraEnabled
    public static void setFixed() {
        System.setPassword('005000000000000AAA', 'fixed password');
    }
    @AuraEnabled
    public static void reset(Id userId) {
        System.resetPassword(userId, true);
    }
    @AuraEnabled
    public static void fromRecord(User u) {
        System.setPassword(u.Id, 'x');
    }
}`
	got := runAppExchangeRule(t, "DangerousPasswordMethods", "/p/L.cls", source)
	want := []string{
		"8:resetPassword() is invoked inside a controller; ensure that resetPassword() does not use tainted input",
		"12:setPassword() is invoked inside a controller; ensure that variable: Id passed to setPassword() is not tainted",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestIsTestBlock_follows_pmd_apex_utils(t *testing.T) {
	source := `public class Mock implements HttpCalloutMock {
    public HttpResponse respond(HttpRequest req) {
        String key = UserInfo.getSessionId();
        return null;
    }
}`
	if got := runAppExchangeRule(t, "UnauthorizedUseOfGetSessionId", "/p/Mock.cls", source); len(got) != 0 {
		t.Errorf("HttpCalloutMock: %q", got)
	}
	outer := `@IsTest
public class Outer {
    public class Inner {
        public class Deeper {
            public void m() { String key = UserInfo.getSessionId(); }
        }
    }
}`
	if got := runAppExchangeRule(t, "UnauthorizedUseOfGetSessionId", "/p/Outer.cls", outer); len(got) != 0 {
		t.Errorf("outermost test class: %q", got)
	}
	// Code in a file named *.trigger is never test code; the name is
	// compared case-sensitively.
	trigger := `trigger T on Account (before insert) {
    String s = UserInfo.getSessionId();
}`
	for _, file := range []string{"/p/T.trigger", "/p/T.TRIGGER"} {
		if got := lineNumbers(runAppExchangeRule(t, "UnauthorizedUseOfGetSessionId", file, trigger)); got != "2" {
			t.Errorf("%s: lines = %s, want 2", file, got)
		}
	}
}

func TestAvoidSecurityEnforcedOldApiVersion_reads_the_api_version_of_the_metadata_file(t *testing.T) {
	dir := t.TempDir()
	source := `public class Q {
    public List<Account> q() {
        String s = 'SELECT Id FROM Account WITH  SECURITY_ENFORCED';
        String other = 'with security_enforced';
        Integer n = 5;
        return [SELECT Id FROM Account WITH SECURITY_ENFORCED];
    }
    public List<Account> plain() {
        return [SELECT Id FROM Account];
    }
}`
	meta := func(version string) string {
		return "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<ApexClass xmlns=\"http://soap.sforce.com/2006/04/metadata\">\n    " + version + "\n    <status>Active</status>\n</ApexClass>\n"
	}
	cases := []struct {
		name, meta, want string
	}{
		{"old", meta("<apiVersion>47.0</apiVersion>"), "3,4,6"},
		{"new", meta("<apiVersion>48.0</apiVersion>"), ""},
		{"truncated", meta("<apiVersion>47.9</apiVersion>"), "3,4,6"},
		{"exponent", meta("<apiVersion> 4.7e1d </apiVersion>"), "3,4,6"},
		{"hex", meta("<apiVersion>0x1.7p5</apiVersion>"), "3,4,6"},
		{"nan", meta("<apiVersion>NaN</apiVersion>"), "3,4,6"},
		{"not a number", meta("<apiVersion>v47</apiVersion>"), ""},
		{"cdata and comment", meta("<apiVersion>4<!-- c --><![CDATA[5.0]]></apiVersion>"), "3,4,6"},
		{"two versions", meta("<apiVersion>47.0</apiVersion><apiVersion>40.0</apiVersion>"), ""},
		{"malformed", "<ApexClass><apiVersion>40.0</apiVersion>\n", ""},
		{"no namespace", "<ApexClass><apiVersion>40.0</apiVersion></ApexClass>", "3,4,6"},
		{"prefixed root", "<m:ApexClass xmlns:m=\"x\"><apiVersion>40.0</apiVersion></m:ApexClass>", ""},
		{"trigger root", "<ApexTrigger><apiVersion>40.0</apiVersion></ApexTrigger>", ""},
		{"missing", "", ""},
	}
	for i, c := range cases {
		file := filepath.Join(dir, "Q"+strconv.Itoa(i)+".cls")
		if c.meta != "" {
			if err := os.WriteFile(file+"-meta.xml", []byte(c.meta), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		got := runAppExchangeRule(t, "DetectInsecureUseOfWithSecurityEnforced", file, source)
		if lineNumbers(got) != c.want {
			t.Errorf("%s: lines %s, want %s", c.name, lineNumbers(got), c.want)
		}
		for _, g := range got {
			if !strings.HasSuffix(g, `:SOQL uses "WITH SECURITY_ENFORCED" with API version less than 48.0`) {
				t.Errorf("%s: message %q", c.name, g)
			}
		}
	}
	// Test code is left out.
	testSource := "@IsTest\n" + source
	file := filepath.Join(dir, "T.cls")
	if err := os.WriteFile(file+"-meta.xml", []byte(meta("<apiVersion>30.0</apiVersion>")), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := runAppExchangeRule(t, "DetectInsecureUseOfWithSecurityEnforced", file, testSource); len(got) != 0 {
		t.Errorf("test class: %q", got)
	}
}

func TestJavaDoubleValueOf_accepts_what_double_value_of_accepts(t *testing.T) {
	cases := []struct {
		in   string
		want float64
		ok   bool
	}{
		{"48.0", 48, true},
		{" 47 ", 47, true},
		{"4.7e1", 47, true},
		{"47d", 47, true},
		{"47F", 47, true},
		{".5", 0.5, true},
		{"5.", 5, true},
		{"-Infinity", math.Inf(-1), true},
		{"0x1.8p5", 48, true},
		{"0x30", 0, false},
		{"inf", 0, false},
		{"nan", 0, false},
		{"Infinityd", 0, false},
		{"1_0", 0, false},
		{"", 0, false},
	}
	for _, c := range cases {
		got, ok := javaDoubleValueOf(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("javaDoubleValueOf(%q) = %v, %v; want %v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
	if v, ok := javaDoubleValueOf("NaN"); !ok || !math.IsNaN(v) || javaDoubleToInt(v) != 0 {
		t.Errorf("NaN: %v %v", v, ok)
	}
	if javaDoubleToInt(1e20) != math.MaxInt32 || javaDoubleToInt(-47.9) != -47 {
		t.Error("javaDoubleToInt")
	}
}

func TestAvoidHardcodedCredentialsInHttpHeader_checks_names_and_values(t *testing.T) {
	source := `public class H {
    public static void m(String partAuth, String authHeaderName) {
        HttpRequest req = new HttpRequest();
        req.setHeader('Authorization', '{!$Credential.Password}');
        req.setHeader('Authorization', '   ');
        req.setHeader(authHeaderName, 'someHardcodedSecretValue');
        req.setHeader(authHeaderName + 'X-Token', 'someHardcodedSecretValue');
        req.setHeader('Content-Type', 'application/json');
        req.setHeader('Authorization', 'Bearer');
        setHeader('X-Secret', 'value12345');
    }
}`
	got := lineNumbers(runAppExchangeRule(t, "DetectHardcodedCredentialsInHttpRequests", "/p/H.cls", source))
	if got != "6,7,7,10" {
		t.Errorf("lines = %s, want 6,7,7,10", got)
	}
}

func TestNotAnInterestingString_strips_java_white_space(t *testing.T) {
	cases := map[string]bool{
		"abc":        true,
		" ab\t":      true,
		"abcd":       false,
		" token ":    true,
		"Bearer":     true,
		" abc":       false,
		" abc ":      true,
		"\u001fabc　": true,
	}
	for s, want := range cases {
		if got := notAnInterestingString(s); got != want {
			t.Errorf("notAnInterestingString(%q) = %v, want %v", s, got, want)
		}
	}
}

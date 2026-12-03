package pmd

// Tests of the XML rules: a run compared with code-analyzer 5.16.0 and the
// port of the AppExchange rule ProtectSensitiveData.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// xmlRules are the 15 rules of XML that code-analyzer describes.
var xmlRules = []string{"AvoidApiSessionId", "AvoidAuraWithLockerDisabled", "AvoidDisableProtocolSecurityRemoteSiteSetting",
	"AvoidInsecureHttpRemoteSiteSetting", "AvoidJavaScriptCustomObject", "AvoidJavaScriptHomePageComponent",
	"AvoidJavaScriptInUrls", "AvoidJavaScriptWebLink", "AvoidLmcIsExposedTrue", "AvoidSControls",
	"LimitConnectedAppScope", "MissingEncoding", "MistypedCDATASection", "ProtectSensitiveData",
	"UseHttpsCallbackUrlConnectedApp"}

// TestRunRules_matches_code_analyzer_on_the_xml_workspace compares a run of
// the 15 XML rules with what sf reported for testdata/xmlWorkspace
// (testdata/sf_run_xmlWorkspace.json, captured with code-analyzer 5.16.0
// by sf code-analyzer run -w testdata/xmlWorkspace -r pmd:XML; 5.17.0
// reports the same): every
// rule's violations, the processing errors of 22 malformed files, and
// the order.  The port differs where upstream has a bug (PORT_NOTES.md,
// "Upstream bugs not reproduced"):
//
//   - PMD does not locate a text written with a character reference or a
//     literal ">": it reports a wrong end for the parent element (two
//     violations of misc/mixed.xml) and fails to report the text itself
//     (the processing error of CharRef.remoteSite-meta.xml).
//   - ProtectSensitiveData never reports a personal data field whose
//     file declares the metadata namespace.
func TestRunRules_matches_code_analyzer_on_the_xml_workspace(t *testing.T) {
	data, err := os.ReadFile(testDataPath("sf_run_xmlWorkspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	var captured struct {
		Violations       []capturedViolation `json:"violations"`
		ProcessingErrors []struct {
			File    string `json:"file"`
			Message string `json:"message"`
		} `json:"processingErrors"`
	}
	if err := json.Unmarshal(data, &captured); err != nil {
		t.Fatal(err)
	}
	const charRef = "force-app/main/default/remoteSiteSettings/CharRef.remoteSite-meta.xml"
	const fields = "force-app/main/default/objects/"
	privacy := " is a potential privacy field and is not an EncryptedText"
	var want []string
	for _, v := range captured.Violations {
		if v.File == "force-app/main/default/misc/mixed.xml" && (v.StartLine == 7 || v.StartLine == 8) {
			if v.EndColumn != 13 {
				t.Fatalf("sf reports %v", v)
			}
			v.EndColumn = map[int]int{7: 38, 8: 39}[v.StartLine]
		}
		want = append(want, violationLine(v.Rule, testDataPath("xmlWorkspace", v.File), v.StartLine, v.StartColumn, v.EndLine, v.EndColumn, v.Message))
	}
	// The violations sf does not report.
	var notInSf []string
	for _, field := range []string{"Account/fields/National_ID__c", "Vault__c/fields/SSN__c", "Vault__c/fields/Secret_Passport__c"} {
		name := filepath.Base(field)
		notInSf = append(notInSf, violationLine("ProtectSensitiveData", testDataPath("xmlWorkspace", fields+field+".field-meta.xml"), 1, 1, 6, 14, name+privacy))
	}
	notInSf = append(notInSf, violationLine("AvoidInsecureHttpRemoteSiteSetting", testDataPath("xmlWorkspace", charRef), 4, 10, 4, 45,
		"Avoid using insecure http urls in Remote Site Settings."))
	sfCount := len(want)
	want = append(want, notInSf...)

	engine := NewEngine(DefaultConfig())
	events := collectEvents(engine)
	violations := run(t, engine, xmlRules, newWorkspace(testDataPath("xmlWorkspace")))
	var got []string
	for _, v := range violations {
		l := v.CodeLocations[0]
		got = append(got, violationLine(v.RuleName, l.File, l.StartLine, l.StartColumn, *l.EndLine, *l.EndColumn, v.Message))
	}
	sortedGot, sortedWant := slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))
	if !slices.Equal(sortedGot, sortedWant) {
		t.Errorf("violations:\n%s\nwant\n%s", strings.Join(sortedGot, "\n"), strings.Join(sortedWant, "\n"))
	}
	// Apart from the violations sf does not report, the violations come in
	// sf's order.
	var sfOrder []string
	for _, line := range got {
		if !slices.Contains(notInSf, line) {
			sfOrder = append(sfOrder, line)
		}
	}
	for i := range min(len(sfOrder), sfCount) {
		if sfOrder[i] != want[i] {
			t.Errorf("violation %d: %s, sf reports %s", i, sfOrder[i], want[i])
		}
	}

	var wantErrors []string
	for _, e := range captured.ProcessingErrors {
		if e.File == charRef {
			continue
		}
		path := testDataPath("xmlWorkspace", e.File)
		wantErrors = append(wantErrors, getMessage("ProcessingErrorForFile", "PMD", path, engineapi.Indent(e.Message, "    ")))
	}
	var gotErrors []string
	for _, e := range events.logEvents(engineapi.LogLevelError) {
		gotErrors = append(gotErrors, e.Message)
	}
	slices.Sort(gotErrors)
	slices.Sort(wantErrors)
	if len(wantErrors) != 22 || !slices.Equal(gotErrors, wantErrors) {
		t.Errorf("errors:\n%s\nwant\n%s", strings.Join(gotErrors, "\n"), strings.Join(wantErrors, "\n"))
	}
	if warnings := events.logEvents(engineapi.LogLevelWarn); len(warnings) != 0 {
		t.Errorf("warnings = %v", warnings)
	}
}

// writeFiles writes files under dir, creating their folders.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

const metadataNamespace = `xmlns="http://soap.sforce.com/2006/04/metadata"`

func fieldFile(fieldType string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<CustomField ` + metadataNamespace + `>
    <type>` + fieldType + `</type>
</CustomField>
`
}

func objectFile(body string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<CustomObject ` + metadataNamespace + `>` + body + `</CustomObject>
`
}

// protectSensitiveData runs ProtectSensitiveData on the files and returns
// the messages by the path of the file below dir.
func protectSensitiveData(t *testing.T, files map[string]string) map[string][]string {
	t.Helper()
	dir := t.TempDir()
	writeFiles(t, dir, files)
	got := map[string][]string{}
	for _, v := range run(t, NewEngine(DefaultConfig()), []string{"ProtectSensitiveData"}, newWorkspace(dir)) {
		l := v.CodeLocations[0]
		rel, _ := filepath.Rel(dir, l.File)
		if l.StartLine != 1 || l.StartColumn != 1 {
			t.Errorf("%s: violation at %d:%d", rel, l.StartLine, l.StartColumn)
		}
		got[filepath.ToSlash(rel)] = append(got[filepath.ToSlash(rel)], v.Message)
	}
	return got
}

func expectMessages(t *testing.T, got map[string][]string, want map[string][]string) {
	t.Helper()
	for file, messages := range want {
		if !slices.Equal(got[file], messages) {
			t.Errorf("%s: %q, want %q", file, got[file], messages)
		}
	}
	for file, messages := range got {
		if _, ok := want[file]; !ok {
			t.Errorf("%s: unexpected %q", file, messages)
		}
	}
}

func TestProtectSensitiveData_reports_auth_token_fields_of_custom_objects(t *testing.T) {
	got := protectSensitiveData(t, map[string]string{
		// A custom object: reported whatever its visibility, also without
		// an object file.
		"objects/Store__c/Store__c.object-meta.xml":            objectFile("<visibility>Protected</visibility>"),
		"objects/Store__c/fields/apiToken__c.field-meta.xml":   fieldFile("Text"),
		"objects/Store__c/fields/Name__c.field-meta.xml":       fieldFile("Text"),
		"objects/Orphan__c/fields/Secret__c.field-meta.xml":    fieldFile("Text"),
		"objects/Account/fields/Access_Code__c.field-meta.xml": fieldFile("Text"),
		// A custom metadata type: reported when its visibility is Public.
		"objects/Cfg__mdt/Cfg__mdt.object-meta.xml":          objectFile("<visibility>Public</visibility>"),
		"objects/Cfg__mdt/fields/Jwt__c.field-meta.xml":      fieldFile("Text"),
		"objects/Prot__mdt/Prot__mdt.object-meta.xml":        objectFile("<visibility>Protected</visibility>"),
		"objects/Prot__mdt/fields/Jwt__c.field-meta.xml":     fieldFile("Text"),
		"objects/NoFile__mdt/fields/Jwt__c.field-meta.xml":   fieldFile("Text"),
		"objects/Split__mdt/Split__mdt.object-meta.xml":      objectFile("<visibility>Pub<![CDATA[lic]]></visibility>"),
		"objects/Split__mdt/fields/Hash__c.field-meta.xml":   fieldFile("Text"),
		"objects/Comment__mdt/Comment__mdt.object-meta.xml":  objectFile("<visibility>Pub<!-- -->lic</visibility>"),
		"objects/Comment__mdt/fields/Hash__c.field-meta.xml": fieldFile("Text"),
		// A custom setting is checked as a custom metadata type, before the
		// test for custom objects.
		"objects/Set__c/Set__c.object-meta.xml":         objectFile("<customSettingsType>List</customSettingsType><visibility>Public</visibility>"),
		"objects/Set__c/fields/Cred__c.field-meta.xml":  fieldFile("Text"),
		"objects/PSet__c/PSet__c.object-meta.xml":       objectFile("<customSettingsType>List</customSettingsType><visibility>Protected</visibility>"),
		"objects/PSet__c/fields/Cred__c.field-meta.xml": fieldFile("Text"),
		// Not a field file.
		"objects/Store__c/Token__c.xml": fieldFile("Text"),
	})
	expectMessages(t, got, map[string][]string{
		"objects/Store__c/fields/apiToken__c.field-meta.xml": {"apiToken__c is a potential auth token in a custom object: Store__c"},
		"objects/Orphan__c/fields/Secret__c.field-meta.xml":  {"Secret__c is a potential auth token in a custom object: Orphan__c"},
		"objects/Cfg__mdt/fields/Jwt__c.field-meta.xml":      {"Jwt__c is a potential auth token in the object: Cfg__mdt with public visibility"},
		"objects/Split__mdt/fields/Hash__c.field-meta.xml":   {"Hash__c is a potential auth token in the object: Split__mdt with public visibility"},
		"objects/Set__c/fields/Cred__c.field-meta.xml":       {"Cred__c is a potential auth token in the object: Set__c with public visibility"},
	})
}

// The object file is parsed without namespaces: a prefixed root element
// is not CustomObject, and a malformed file is neither a custom setting
// nor public.
func TestProtectSensitiveData_reads_the_object_file_without_namespaces(t *testing.T) {
	got := protectSensitiveData(t, map[string]string{
		"objects/A__mdt/A__mdt.object-meta.xml":          `<x:CustomObject><x:visibility>Public</x:visibility><visibility>Public</visibility></x:CustomObject>`,
		"objects/A__mdt/fields/Key__c.field-meta.xml":    fieldFile("Text"),
		"objects/B__mdt/B__mdt.object-meta.xml":          `<CustomObject><y:visibility>x</y:visibility><visibility>Public</visibility></CustomObject>`,
		"objects/B__mdt/fields/Key__c.field-meta.xml":    fieldFile("Text"),
		"objects/C__mdt/C__mdt.object-meta.xml":          `<CustomObject><visibility>Public</visibility>`,
		"objects/C__mdt/fields/Key__c.field-meta.xml":    fieldFile("Text"),
		"objects/D__mdt/D__mdt.object-meta.xml":          `<CustomObject><visibility> Public</visibility></CustomObject>`,
		"objects/D__mdt/fields/Key__c.field-meta.xml":    fieldFile("Text"),
		"objects/E__c/E__c.object-meta.xml":              `<CustomObject><customSettingsType/><visibility>Public</visibility></CustomObject>`,
		"objects/E__c/fields/Sign_Key__c.field-meta.xml": fieldFile("Text"),
	})
	expectMessages(t, got, map[string][]string{
		"objects/B__mdt/fields/Key__c.field-meta.xml":    {"Key__c is a potential auth token in the object: B__mdt with public visibility"},
		"objects/E__c/fields/Sign_Key__c.field-meta.xml": {"Sign_Key__c is a potential auth token in the object: E__c with public visibility"},
	})
}

// Upstream evaluates /CustomField/type on PMD's document, which is parsed
// with namespaces, so it never reports a field whose file declares the
// metadata namespace (checked with code-analyzer 5.16.0 on
// testdata/xmlWorkspace).  The port compares element names as in the
// object file.
func TestProtectSensitiveData_reports_personal_data_fields_that_are_not_encrypted(t *testing.T) {
	got := protectSensitiveData(t, map[string]string{
		"objects/Account/fields/SSN__c.field-meta.xml":                fieldFile("Text"),
		"objects/Account/fields/Passport__c.field-meta.xml":           fieldFile("EncryptedText"),
		"objects/Account/fields/Aadhaar__c.field-meta.xml":            fieldFile("Encrypted<![CDATA[Text]]>"),
		"objects/Account/fields/Driver_License__c.field-meta.xml":     fieldFile(" EncryptedText"),
		"objects/Account/fields/National_ID__c.field-meta.xml":        `<CustomField><type>Text</type></CustomField>`,
		"objects/Account/fields/NationalIdentifier__c.field-meta.xml": `<CustomField><label>x</label></CustomField>`,
		"objects/Account/fields/SocialSecurity__c.field-meta.xml":     `<CustomField xmlns:m="u"><m:type>Text</m:type></CustomField>`,
		"objects/Vault__c/fields/Passport_Key__c.field-meta.xml":      fieldFile("Text"),
	})
	expectMessages(t, got, map[string][]string{
		"objects/Account/fields/SSN__c.field-meta.xml":            {"SSN__c is a potential privacy field and is not an EncryptedText"},
		"objects/Account/fields/Driver_License__c.field-meta.xml": {"Driver_License__c is a potential privacy field and is not an EncryptedText"},
		"objects/Account/fields/National_ID__c.field-meta.xml":    {"National_ID__c is a potential privacy field and is not an EncryptedText"},
		"objects/Vault__c/fields/Passport_Key__c.field-meta.xml": {
			"Passport_Key__c is a potential auth token in a custom object: Vault__c",
			"Passport_Key__c is a potential privacy field and is not an EncryptedText",
		},
	})
}

func TestIsAPartialMatchInList_compares_in_upper_case(t *testing.T) {
	for name, want := range map[string]bool{"apikey__c": true, "Weißpass": true, "Name__c": false, "PUBLIC_x": true} {
		if got := isAPartialMatchInList(name, authFieldMappings); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
	if !isAPartialMatchInList("straße", []string{"SS"}) {
		t.Error("ß is not SS in upper case")
	}
}

// A field file that does not parse is a processing error; the rule does
// not run on it.
func TestRunRules_reports_a_processing_error_for_a_malformed_xml_file(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"objects/A__c/fields/Token__c.field-meta.xml": "<CustomField>\n  <type>Text</type>\n",
		"good.xml": "<a/>",
	})
	engine := NewEngine(DefaultConfig())
	events := collectEvents(engine)
	violations := run(t, engine, []string{"ProtectSensitiveData", "MissingEncoding"}, newWorkspace(dir))
	if len(violations) != 1 || violations[0].RuleName != "MissingEncoding" || filepath.Base(violations[0].CodeLocations[0].File) != "good.xml" {
		t.Errorf("got %s", formatViolations(violations))
	}
	bad := filepath.Join(dir, "objects/A__c/fields/Token__c.field-meta.xml")
	want := "PMD issued a processing error for file '" + bad + "':\n" +
		"    ParseException: Parse exception: org.xml.sax.SAXParseException; lineNumber: 3; columnNumber: 1; XML document structures must start and end within the same entity."
	if errs := events.logEvents(engineapi.LogLevelError); len(errs) != 1 || errs[0].Message != want {
		t.Errorf("errors = %v\nwant %q", errs, want)
	}
}

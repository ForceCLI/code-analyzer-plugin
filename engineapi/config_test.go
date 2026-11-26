package engineapi

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"
)

func testDir(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func jsonOf(t *testing.T, value any) string {
	t.Helper()
	encoded, err := MarshalJSONNoEscape(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func assertError(t *testing.T, err error, expected string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error %q, got none", expected)
	}
	if err.Error() != expected {
		t.Fatalf("expected error:\n%s\ngot:\n%s", expected, err.Error())
	}
}

func assertNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func assertEqual(t *testing.T, actual, expected any) {
	t.Helper()
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("expected %#v, got %#v", expected, actual)
	}
}

func assertJSON(t *testing.T, actual any, expected string) {
	t.Helper()
	if got := jsonOf(t, actual); got != expected {
		t.Fatalf("expected %s, got %s", expected, got)
	}
}

const severityLevels = `["Critical","High","Moderate","Low","Info",1,2,3,4,5]`

var heRegexp = regexp.MustCompile(`(?i)^he.*`)
var lowerUnderscoreRegexp = regexp.MustCompile(`^[a-z]+_[a-z]+$`)

func validateStringElement(element any, path string) (any, error) {
	return ValidateString(element, path, nil)
}

func validateNumberElement(element any, path string) (any, error) {
	return ValidateNumber(element, path)
}

func resolvedValidator(any, string) (any, error) {
	return "resolved", nil
}

func TestValueValidator(t *testing.T) {
	dir := testDir(t)
	configTestFile := filepath.Join(dir, "config_test.go")

	t.Run("When a boolean value is given to validateBoolean, then the value is returned", func(t *testing.T) {
		v, err := ValidateBoolean(true, "someFieldName")
		assertNoError(t, err)
		assertEqual(t, v, true)
	})
	t.Run("When a non-boolean value is given to validateBoolean, then error", func(t *testing.T) {
		_, err := ValidateBoolean(nil, "someFieldName")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "someFieldName", "boolean", "null"))
	})
	t.Run("When a number value is given to validateNumber, then the value is returned", func(t *testing.T) {
		v, err := ValidateNumber(21.5, "someFieldName")
		assertNoError(t, err)
		assertEqual(t, v, 21.5)
	})
	t.Run("When a non-number value is given to validateNumber, then error", func(t *testing.T) {
		_, err := ValidateNumber("3", "someFieldName")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "someFieldName", "number", "string"))
	})
	t.Run("When a string value is given to validateString, then the value is returned", func(t *testing.T) {
		v, err := ValidateString("hello", "someFieldName", nil)
		assertNoError(t, err)
		assertEqual(t, v, "hello")
	})
	t.Run("When a non-string value is given to validateString, then error", func(t *testing.T) {
		_, err := ValidateString([]any{"hello"}, "someFieldName", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "someFieldName", "string", "array"))
	})
	t.Run("When a good number value is given to validateSeverityLevel, then the severity level is returned", func(t *testing.T) {
		v, err := ValidateSeverityLevel(3.0, "someFieldName")
		assertNoError(t, err)
		assertEqual(t, v, SeverityModerate)
	})
	t.Run("When a good string value is given to validateSeverityLevel, then the severity level is returned", func(t *testing.T) {
		v, err := ValidateSeverityLevel("high", "someFieldName")
		assertNoError(t, err)
		assertEqual(t, v, SeverityHigh)
	})
	for _, tc := range []struct {
		value    any
		received string
	}{
		{[]any{3.0}, "[3]"},
		{0.0, "0"},
		{"Medium", `"Medium"`},
		{nil, "null"},
		{"x", `"x"`},
		{true, "true"},
	} {
		t.Run("When an invalid value is given to validateSeverityLevel, then error: "+tc.received, func(t *testing.T) {
			_, err := ValidateSeverityLevel(tc.value, "someFieldName")
			assertError(t, err, sharedMessage("ConfigValueNotAValidSeverityLevel", "someFieldName", severityLevels, tc.received))
		})
	}
	t.Run("When a value matches the regular expression provided to validateString, then the value is returned", func(t *testing.T) {
		v, err := ValidateString("Hello", "someFieldName", heRegexp)
		assertNoError(t, err)
		assertEqual(t, v, "Hello")
	})
	t.Run("When a value does not match the regular expression provided to validateString, then error", func(t *testing.T) {
		_, err := ValidateString("oops", "someFieldName", heRegexp)
		assertError(t, err, sharedMessage("ConfigValueMustMatchRegExp", "someFieldName", "/^he.*/i"))
	})
	t.Run("When a bare command name is given to validateJavaCommand, then the value is returned", func(t *testing.T) {
		v, err := ValidateJavaCommand("java", "engines.pmd.java_command")
		assertNoError(t, err)
		assertEqual(t, v, "java")
	})
	t.Run("When an absolute path is given to validateJavaCommand, then the value is returned unchanged", func(t *testing.T) {
		absPath, _ := filepath.Abs("/usr/bin/java")
		v, err := ValidateJavaCommand(absPath, "engines.pmd.java_command")
		assertNoError(t, err)
		assertEqual(t, v, absPath)
		v, err = ValidateJavaCommand("/usr/bin/java", "engines.pmd.java_command")
		assertNoError(t, err)
		assertEqual(t, v, "/usr/bin/java")
	})
	for _, relPath := range []string{"./scripts/afv-pmd-java", "scripts/foo", "../x/java", "a/b"} {
		t.Run("When a relative path '"+relPath+"' is given to validateJavaCommand, then error", func(t *testing.T) {
			_, err := ValidateJavaCommand(relPath, "engines.pmd.java_command")
			assertError(t, err, sharedMessage("ConfigValueMustBeCommandNameOrAbsolutePath", "engines.pmd.java_command"))
		})
	}
	t.Run("When a non-string value is given to validateJavaCommand, then the validateString type error is thrown", func(t *testing.T) {
		_, err := ValidateJavaCommand(3.0, "engines.pmd.java_command")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.pmd.java_command", "string", "number"))
	})
	t.Run("When an object value is given to validateObject, then the value is returned", func(t *testing.T) {
		v, err := ValidateObject(ObjectOf("a", 1.0), "someFieldName")
		assertNoError(t, err)
		assertJSON(t, v, `{"a":1}`)
	})
	t.Run("When a non-object value is given to validateObject, then error", func(t *testing.T) {
		_, err := ValidateObject([]any{true}, "someFieldName")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "someFieldName", "object", "array"))
	})
	t.Run("When a non-array is given to validateArray, then error", func(t *testing.T) {
		_, err := ValidateArray(3.0, "someFieldName", validateStringElement)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "someFieldName", "array", "number"))
	})
	t.Run("When a string array is given to validateArray with a string element validator, then the value is returned", func(t *testing.T) {
		v, err := ValidateArray([]any{"a", "b"}, "someFieldName", validateStringElement)
		assertNoError(t, err)
		assertEqual(t, v, []any{"a", "b"})
	})
	t.Run("When a value that is not a string array is given to validateArray with a string element validator, then error", func(t *testing.T) {
		_, err := ValidateArray([]any{"a", 2.0}, "someFieldName", validateStringElement)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "someFieldName[1]", "string", "number"))
	})
	t.Run("When a custom element validator is given to validateArray, then the resolved elements are returned in the array", func(t *testing.T) {
		v, err := ValidateArray([]any{"a", 2.0}, "someFieldName", resolvedValidator)
		assertNoError(t, err)
		assertEqual(t, v, []any{"resolved", "resolved"})
	})
	t.Run("When an absolute file is given to validatePath, then it is returned", func(t *testing.T) {
		v, err := ValidatePath(configTestFile, "someFieldName", nil)
		assertNoError(t, err)
		assertEqual(t, v, configTestFile)
	})
	t.Run("When an relative file is given to validatePath with a correct root, then it is returned", func(t *testing.T) {
		v, err := ValidatePath("testdata/sampleWorkspace", "someFieldName", []string{filepath.Dir(dir), dir})
		assertNoError(t, err)
		assertEqual(t, v, filepath.Join(dir, "testdata", "sampleWorkspace"))
	})
	t.Run("When an non-string value is given to validatePath, then error", func(t *testing.T) {
		_, err := ValidatePath(3.0, "someFieldName", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "someFieldName", "string", "number"))
	})
	t.Run("When an absolute file that does not exist is given to validatePath, then error", func(t *testing.T) {
		input := filepath.Join(dir, "does.not.exist")
		_, err := ValidatePath(input, "someFieldName", nil)
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "someFieldName", input))
	})
	t.Run("When an relative file that does not exist is given to validatePath, then error", func(t *testing.T) {
		_, err := ValidatePath("testdata/does.not.exist", "someFieldName", []string{dir})
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "someFieldName", filepath.Join(dir, "testdata", "does.not.exist")))
	})
	t.Run("When an absolute file is given to validateFile, then it is returned", func(t *testing.T) {
		v, err := ValidateFile(configTestFile, "someFieldName", nil)
		assertNoError(t, err)
		assertEqual(t, v, configTestFile)
	})
	t.Run("When an relative file is given to validateFile with a correct root, then it is returned", func(t *testing.T) {
		v, err := ValidateFile("testdata/sampleWorkspace/someFile.cls", "someFieldName", []string{dir})
		assertNoError(t, err)
		assertEqual(t, v, filepath.Join(dir, "testdata", "sampleWorkspace", "someFile.cls"))
	})
	t.Run("When an non-string value is given to validateFile, then error", func(t *testing.T) {
		_, err := ValidateFile(3.0, "someFieldName", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "someFieldName", "string", "number"))
	})
	t.Run("When an absolute file that does not exist is given to validateFile, then error", func(t *testing.T) {
		input := filepath.Join(dir, "does.not.exist")
		_, err := ValidateFile(input, "someFieldName", nil)
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "someFieldName", input))
	})
	t.Run("When an relative file that does not exist is given to validateFile, then error", func(t *testing.T) {
		_, err := ValidateFile("testdata/does.not.exist", "someFieldName", []string{dir})
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "someFieldName", filepath.Join(dir, "testdata", "does.not.exist")))
	})
	t.Run("When a folder is given to validateFile, then error", func(t *testing.T) {
		_, err := ValidateFile(dir, "someFieldName", nil)
		assertError(t, err, sharedMessage("ConfigFileValueMustNotBeFolder", "someFieldName", dir))
	})
	t.Run("When an absolute folder is given to validateFolder, then it is returned", func(t *testing.T) {
		v, err := ValidateFolder(dir, "someFieldName", nil)
		assertNoError(t, err)
		assertEqual(t, v, dir)
	})
	t.Run("When an relative folder is given to validateFolder with a correct root, then it is returned", func(t *testing.T) {
		v, err := ValidateFolder("testdata/sampleWorkspace", "someFieldName", []string{dir})
		assertNoError(t, err)
		assertEqual(t, v, filepath.Join(dir, "testdata", "sampleWorkspace"))
	})
	t.Run("When an non-string value is given to validateFolder, then error", func(t *testing.T) {
		_, err := ValidateFolder(NewConfigObject(), "someFieldName", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "someFieldName", "string", "object"))
	})
	t.Run("When an absolute folder that does not exist is given to validateFolder, then error", func(t *testing.T) {
		input := filepath.Join(dir, "doesNotExist")
		_, err := ValidateFolder(input, "someFieldName", nil)
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "someFieldName", input))
	})
	t.Run("When an relative folder that does not exist is given to validateFolder, then error", func(t *testing.T) {
		_, err := ValidateFile("doesNotExist", "someFieldName", []string{dir})
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "someFieldName", filepath.Join(dir, "doesNotExist")))
	})
	t.Run("When a file is given to validateFolder, then error", func(t *testing.T) {
		_, err := ValidateFolder(configTestFile, "someFieldName", nil)
		assertError(t, err, sharedMessage("ConfigFolderValueMustNotBeFile", "someFieldName", configTestFile))
	})
}

func TestConfigValueExtractor(t *testing.T) {
	dir := testDir(t)
	sampleFile := filepath.Join(dir, "testdata", "sampleWorkspace", "someFile.cls")
	sampleWorkspace := filepath.Join(dir, "testdata", "sampleWorkspace")
	testData := filepath.Join(dir, "testdata")
	extractor := func(object *ConfigObject, fieldPathRoot string) *ConfigValueExtractor {
		return NewConfigValueExtractor(object, fieldPathRoot, "")
	}

	t.Run("When constructing extractor with no field root, then getFieldPath with no args returns empty string", func(t *testing.T) {
		assertEqual(t, extractor(NewConfigObject(), "").FieldPath(""), "")
	})
	t.Run("When constructing extractor with no field root, then getFieldPath with a field name returns the field name", func(t *testing.T) {
		assertEqual(t, extractor(NewConfigObject(), "").FieldPath("abc"), "abc")
	})
	t.Run("When constructing extractor with a field root, then getFieldPath with no args returns the field root", func(t *testing.T) {
		assertEqual(t, extractor(NewConfigObject(), "some.field").FieldPath(""), "some.field")
	})
	t.Run("When constructing extractor with a field root, then getFieldPath with a field name returns the full field path", func(t *testing.T) {
		assertEqual(t, extractor(NewConfigObject(), "some.field").FieldPath("abc"), "some.field.abc")
	})
	t.Run("When an extractor contains an object with no keys, then getKeys returns an empty array", func(t *testing.T) {
		assertEqual(t, len(extractor(NewConfigObject(), "").Keys()), 0)
	})
	t.Run("When an extractor contains an object with keys, then getKeys returns them", func(t *testing.T) {
		e := extractor(ObjectOf("a", 1.0, "b", ObjectOf("c", 3.0)), "")
		assertEqual(t, e.Keys(), []string{"a", "b"})
	})
	t.Run("When config root is not supplied, then getConfigRoot returns cwd", func(t *testing.T) {
		assertEqual(t, extractor(NewConfigObject(), "").ConfigRoot(), dir)
	})
	t.Run("When config root is supplied with valid folder, then getConfigRoot returns it", func(t *testing.T) {
		assertEqual(t, NewConfigValueExtractor(NewConfigObject(), "", dir).ConfigRoot(), dir)
	})
	t.Run("When validateContainsOnlySpecifiedKeys is called on an object that has extra keys, then error", func(t *testing.T) {
		top := NewConfigValueExtractor(ObjectOf("a", 3.0, "b", 2.0, "c", 3.0), "", dir)
		assertError(t, top.ValidateContainsOnlySpecifiedKeys([]string{"a", "C"}),
			sharedMessage("ConfigObjectContainsInvalidKey", "<TopLevel>", "b", `["C","a"]`))
		sub := NewConfigValueExtractor(ObjectOf("d", 5.0, "E", 6.0), "some.other[3]", dir)
		sub.AddKeysThatBypassValidation([]string{"hidden_keys"})
		assertError(t, sub.ValidateContainsOnlySpecifiedKeys([]string{"d"}),
			sharedMessage("ConfigObjectContainsInvalidKey", "some.other[3]", "E", `["d"]`))
	})
	t.Run("When validateContainsOnlySpecifiedKeys is called on an object that has exact or less keys, then do not error", func(t *testing.T) {
		e := NewConfigValueExtractor(ObjectOf("a", 3.0, "b", 2.0, "C", 3.0), "", dir)
		assertNoError(t, e.ValidateContainsOnlySpecifiedKeys([]string{"A", "b", "c"}))
		assertNoError(t, e.ValidateContainsOnlySpecifiedKeys([]string{"A", "b", "c", "d", "E"}))
		e.AddKeysThatBypassValidation([]string{"C", "d"})
		assertNoError(t, e.ValidateContainsOnlySpecifiedKeys([]string{"a", "b"}))
	})

	t.Run("When calling extractRequiredBoolean on a field that contains a boolean, then return value", func(t *testing.T) {
		v, err := extractor(ObjectOf("some_field", false), "engines.dummy").ExtractRequiredBoolean("some_field")
		assertNoError(t, err)
		assertEqual(t, v, false)
	})
	t.Run("When calling extractRequiredBoolean on a field is missing, then error", func(t *testing.T) {
		_, err := extractor(NewConfigObject(), "engines.dummy").ExtractRequiredBoolean("some_field")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "boolean", "null"))
	})
	t.Run("When calling extractRequiredBoolean on a non-boolean field, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field", []any{3.0}), "engines.dummy").ExtractRequiredBoolean("some_field")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "boolean", "array"))
	})
	t.Run("When calling extractBoolean on field that is not defined, then return default value", func(t *testing.T) {
		e := extractor(NewConfigObject(), "engines.dummy")
		v, err := e.ExtractBoolean("some_field", false)
		assertNoError(t, err)
		assertEqual(t, v, false)
		v, err = e.ExtractBoolean("some_field", true)
		assertNoError(t, err)
		assertEqual(t, v, true)
	})
	t.Run("When calling extractBoolean on a field that is a boolean, then return in", func(t *testing.T) {
		e := extractor(ObjectOf("some_field", true), "")
		v, err := e.ExtractBoolean("some_Field", false)
		assertNoError(t, err)
		assertEqual(t, v, true)
	})
	t.Run("When calling extractBoolean on a non-boolean field, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field1", NewConfigObject()), "").ExtractBoolean("some_field1", false)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "some_field1", "boolean", "object"))
		_, err = extractor(ObjectOf("some_field2", 3.0), "engines.dummy").ExtractBoolean("some_field2", false)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field2", "boolean", "number"))
	})

	t.Run("When calling extractRequiredNumber on a field that contains a number, then return value", func(t *testing.T) {
		v, err := extractor(ObjectOf("some_field", 3.0), "engines.dummy").ExtractRequiredNumber("some_field")
		assertNoError(t, err)
		assertEqual(t, v, 3.0)
	})
	t.Run("When calling extractRequiredNumber on a field is missing, then error", func(t *testing.T) {
		_, err := extractor(NewConfigObject(), "engines.dummy").ExtractRequiredNumber("some_field")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "number", "null"))
	})
	t.Run("When calling extractRequiredNumber on a non-number field, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field", false), "engines.dummy").ExtractRequiredNumber("some_field")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "number", "boolean"))
	})
	t.Run("When calling extractNumber on field that is not defined, then return default value", func(t *testing.T) {
		v, err := extractor(NewConfigObject(), "engines.dummy").ExtractNumber("some_field", 3)
		assertNoError(t, err)
		assertEqual(t, v, 3.0)
	})
	t.Run("When calling extractNumber on a field that is a number, then return in", func(t *testing.T) {
		e := extractor(ObjectOf("some_field", 5.0), "")
		v, err := e.ExtractNumber("some_field", 0)
		assertNoError(t, err)
		assertEqual(t, v, 5.0)
		v, err = e.ExtractNumber("soME_field", 1)
		assertNoError(t, err)
		assertEqual(t, v, 5.0)
	})
	t.Run("When calling extractNumber on a non-number field, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field1", true), "").ExtractNumber("some_field1", 0)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "some_field1", "number", "boolean"))
		_, err = extractor(ObjectOf("some_field2", "hello"), "engines.dummy").ExtractNumber("some_field2", 0)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field2", "number", "string"))
	})

	t.Run("When calling extractRequiredString on a field that contains a string, then return value", func(t *testing.T) {
		v, err := extractor(ObjectOf("some_field", "great"), "engines.dummy").ExtractRequiredString("some_fiEld", nil)
		assertNoError(t, err)
		assertEqual(t, v, "great")
	})
	t.Run("When calling extractRequiredString on a field is missing, then error", func(t *testing.T) {
		_, err := extractor(NewConfigObject(), "engines.dummy").ExtractRequiredString("some_field", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "string", "null"))
	})
	t.Run("When calling extractRequiredString on a non-number field, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field", 3.0), "engines.dummy").ExtractRequiredString("some_field", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "string", "number"))
	})
	t.Run("When the field matches the RegExp provided to extractRequiredString, then return it", func(t *testing.T) {
		v, err := extractor(ObjectOf("some_field", "this_matches"), "engines.dummy").ExtractRequiredString("some_field", lowerUnderscoreRegexp)
		assertNoError(t, err)
		assertEqual(t, v, "this_matches")
	})
	t.Run("When the field does not match the RegExp provided to extractRequiredString, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field", "thisDoesNotMatch"), "engines.dummy").ExtractRequiredString("some_field", lowerUnderscoreRegexp)
		assertError(t, err, sharedMessage("ConfigValueMustMatchRegExp", "engines.dummy.some_field", "/^[a-z]+_[a-z]+$/"))
	})
	t.Run("When calling extractString on field that is not defined, then return default value", func(t *testing.T) {
		e := extractor(NewConfigObject(), "engines.dummy")
		v, err := e.ExtractString("some_field", "", nil)
		assertNoError(t, err)
		assertEqual(t, v, "")
		v, err = e.ExtractString("some_field", "abc", nil)
		assertNoError(t, err)
		assertEqual(t, v, "abc")
	})
	t.Run("When calling extractString on a field that is a string, then return in", func(t *testing.T) {
		e := extractor(ObjectOf("some_field", "hello world"), "")
		v, err := e.ExtractString("some_field", "", nil)
		assertNoError(t, err)
		assertEqual(t, v, "hello world")
		v, err = e.ExtractString("some_field", "abc", nil)
		assertNoError(t, err)
		assertEqual(t, v, "hello world")
	})
	t.Run("When calling extractString on a non-string field, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field1", ObjectOf("a", "hi")), "").ExtractString("some_field1", "", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "some_field1", "string", "object"))
		_, err = extractor(ObjectOf("some_field2", 3.0), "engines.dummy").ExtractString("some_field2", "", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field2", "string", "number"))
	})
	t.Run("When the field matches the RegExp provided to extractString, then return it", func(t *testing.T) {
		v, err := extractor(ObjectOf("some_field", "this_matches"), "engines.dummy").ExtractString("some_field", "some_default", lowerUnderscoreRegexp)
		assertNoError(t, err)
		assertEqual(t, v, "this_matches")
	})
	t.Run("When the field does not match the RegExp provided to extractString, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field", "thisDoesNotMatch"), "engines.dummy").ExtractString("some_field", "some_default", lowerUnderscoreRegexp)
		assertError(t, err, sharedMessage("ConfigValueMustMatchRegExp", "engines.dummy.some_field", "/^[a-z]+_[a-z]+$/"))
	})

	t.Run("When calling extractRequiredSeverityLevel on a field that contains a valid string, then return value", func(t *testing.T) {
		v, err := extractor(ObjectOf("some_field", "INFO"), "engines.dummy").ExtractRequiredSeverityLevel("some_fiEld")
		assertNoError(t, err)
		assertEqual(t, v, SeverityInfo)
	})
	t.Run("When calling extractRequiredSeverityLevel on a field is missing, then error", func(t *testing.T) {
		_, err := extractor(NewConfigObject(), "engines.dummy").ExtractRequiredSeverityLevel("some_field")
		assertError(t, err, sharedMessage("ConfigValueNotAValidSeverityLevel", "engines.dummy.some_field", severityLevels, "null"))
	})
	t.Run("When calling extractRequiredSeverityLevel on a field that contains a invalid value, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field", "oops"), "engines.dummy").ExtractRequiredSeverityLevel("some_field")
		assertError(t, err, sharedMessage("ConfigValueNotAValidSeverityLevel", "engines.dummy.some_field", severityLevels, `"oops"`))
	})
	t.Run("When calling extractSeverityLevel on a field that contains a valid number, then return value", func(t *testing.T) {
		v, err := extractor(ObjectOf("some_field", 4.0), "engines.dummy").ExtractSeverityLevel("some_fielD", 0)
		assertNoError(t, err)
		assertEqual(t, v, SeverityLow)
	})
	t.Run("When calling extractSeverityLevel on a non-string non-number, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field", []any{3.0}), "engines.dummy").ExtractSeverityLevel("some_field", 0)
		assertError(t, err, sharedMessage("ConfigValueNotAValidSeverityLevel", "engines.dummy.some_field", severityLevels, "[3]"))
	})
	t.Run("When calling extractSeverityLevel on field that is not defined, then return default value", func(t *testing.T) {
		e := extractor(NewConfigObject(), "engines.dummy")
		v, err := e.ExtractSeverityLevel("some_field", 0)
		assertNoError(t, err)
		assertEqual(t, v, SeverityLevel(0))
		v, err = e.ExtractSeverityLevel("some_field", SeverityModerate)
		assertNoError(t, err)
		assertEqual(t, v, SeverityModerate)
	})

	t.Run("When calling extractRequiredObject on a field that contains an object, then return value", func(t *testing.T) {
		v, err := extractor(ObjectOf("some_field", ObjectOf("abc", 3.0)), "engines.dummy").ExtractRequiredObject("some_field")
		assertNoError(t, err)
		assertJSON(t, v, `{"abc":3}`)
	})
	t.Run("When calling extractRequiredObject on a field is missing, then error", func(t *testing.T) {
		_, err := extractor(NewConfigObject(), "engines.dummy").ExtractRequiredObject("some_field")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "object", "null"))
	})
	t.Run("When calling extractRequiredObject on a non-object field, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field", 3.0), "engines.dummy").ExtractRequiredObject("some_field")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "object", "number"))
	})
	t.Run("When calling extractObject on field that is not defined, then return default value", func(t *testing.T) {
		e := extractor(NewConfigObject(), "engines.dummy")
		v, err := e.ExtractObject("some_field", nil)
		assertNoError(t, err)
		if v != nil {
			t.Fatalf("expected nil, got %v", v)
		}
		v, err = e.ExtractObject("some_field", ObjectOf("a", 1.0))
		assertNoError(t, err)
		assertJSON(t, v, `{"a":1}`)
	})
	t.Run("When calling extractObject on a field that is an object, then return in", func(t *testing.T) {
		e := extractor(ObjectOf("some_field", ObjectOf("hello", "world")), "")
		v, err := e.ExtractObject("some_field", nil)
		assertNoError(t, err)
		assertJSON(t, v, `{"hello":"world"}`)
		v, err = e.ExtractObject("Some_field", NewConfigObject())
		assertNoError(t, err)
		assertJSON(t, v, `{"hello":"world"}`)
	})
	t.Run("When calling extractObject on a non-object field, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field1", 4.0), "").ExtractObject("some_field1", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "some_field1", "object", "number"))
		_, err = extractor(ObjectOf("some_field2", []any{true}), "engines.dummy").ExtractObject("some_field2", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field2", "object", "array"))
	})

	t.Run("When calling extractRequiredArray with a number element validator on field that is not defined, then error", func(t *testing.T) {
		e := extractor(NewConfigObject(), "engines.dummy")
		_, err := e.ExtractRequiredArray("some_field", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "array", "null"))
		_, err = e.ExtractRequiredArray("some_field", validateNumberElement)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "array", "null"))
	})
	t.Run("When calling extractRequiredArray with no validator on a heterogeneous array, then return it", func(t *testing.T) {
		v, err := extractor(ObjectOf("some_field", []any{"hello", 3.0}), "").ExtractRequiredArray("some_fielD", nil)
		assertNoError(t, err)
		assertEqual(t, v, []any{"hello", 3.0})
	})
	t.Run("When calling extractRequiredArray with a number element validator on a field that is an number array, then return it", func(t *testing.T) {
		v, err := extractor(ObjectOf("some_field", []any{3.0, 4.0}), "").ExtractRequiredArray("some_field", validateNumberElement)
		assertNoError(t, err)
		assertEqual(t, v, []any{3.0, 4.0})
	})
	t.Run("When calling extractRequiredArray with a number element validator on a field that is not a string array, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field1", 4.0), "").ExtractRequiredArray("some_field1", validateStringElement)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "some_field1", "array", "number"))
		_, err = extractor(ObjectOf("some_field2", []any{"a", 3.0}), "engines.dummy").ExtractRequiredArray("some_field2", validateStringElement)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field2[1]", "string", "number"))
	})
	t.Run("When calling extractRequiredArray with a custom validator, then the returned array contains resolved elements", func(t *testing.T) {
		v, err := extractor(ObjectOf("some_field", []any{1.0, 2.0, 3.0}), "").ExtractRequiredArray("some_field", resolvedValidator)
		assertNoError(t, err)
		assertEqual(t, v, []any{"resolved", "resolved", "resolved"})
	})
	t.Run("When calling extractArray on field that is not defined, then return default value", func(t *testing.T) {
		e := extractor(NewConfigObject(), "engines.dummy")
		v, err := e.ExtractArray("some_field", nil, nil)
		assertNoError(t, err)
		if v != nil {
			t.Fatalf("expected nil, got %v", v)
		}
		v, err = e.ExtractArray("some_field", validateStringElement, []any{})
		assertNoError(t, err)
		assertEqual(t, v, []any{})
	})
	t.Run("When calling extractArray with a string element validator on a field that is an string array, then return it", func(t *testing.T) {
		e := extractor(ObjectOf("some_field", []any{"hello", "world"}), "")
		v, err := e.ExtractArray("sOme_field", validateStringElement, nil)
		assertNoError(t, err)
		assertEqual(t, v, []any{"hello", "world"})
		v, err = e.ExtractArray("some_field", validateStringElement, []any{})
		assertNoError(t, err)
		assertEqual(t, v, []any{"hello", "world"})
	})
	t.Run("When calling extractArray with a string element validator on a field that is not a string array, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field1", 4.0), "").ExtractArray("some_field1", validateStringElement, nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "some_field1", "array", "number"))
		_, err = extractor(ObjectOf("some_field2", []any{"a", 3.0}), "engines.dummy").ExtractArray("some_field2", validateStringElement, nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field2[1]", "string", "number"))
	})
	t.Run("When calling extractArray with a custom validator, then the returned array contains resolved elements", func(t *testing.T) {
		v, err := extractor(ObjectOf("some_field", []any{1.0, 2.0, 3.0}), "").ExtractArray("some_field", resolvedValidator, nil)
		assertNoError(t, err)
		assertEqual(t, v, []any{"resolved", "resolved", "resolved"})
	})

	t.Run("When calling extractRequiredFile on a field that does not exist, then error", func(t *testing.T) {
		_, err := extractor(NewConfigObject(), "").ExtractRequiredFile("some_field")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "some_field", "string", "null"))
	})
	t.Run("When calling extractRequiredFile on valid file, then return it as absolute", func(t *testing.T) {
		e := NewConfigValueExtractor(ObjectOf("some_field", `testdata\sampleWorkspace\someFile.cls`), "engines.dummy", dir)
		v, err := e.ExtractRequiredFile("some_fieLd")
		assertNoError(t, err)
		assertEqual(t, v, sampleFile)
	})
	t.Run("When calling extractRequiredFile on a field that is not a string, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field1", 4.0), "").ExtractRequiredFile("some_field1")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "some_field1", "string", "number"))
	})
	t.Run("When calling extractRequiredFile on a field that is a path that does not exist, then error", func(t *testing.T) {
		_, err := NewConfigValueExtractor(ObjectOf("some_field1", "does.not.exist"), "", dir).ExtractRequiredFile("some_field1")
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "some_field1", filepath.Join(dir, "does.not.exist")))
		_, err = extractor(ObjectOf("some_field2", "does.not.exist"), "engines.dummy").ExtractRequiredFile("some_field2")
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "engines.dummy.some_field2", filepath.Join(dir, "does.not.exist")))
	})
	t.Run("When calling extractFile on a field that does not exist, then return the default", func(t *testing.T) {
		e := extractor(NewConfigObject(), "")
		v, err := e.ExtractFile("some_field", "")
		assertNoError(t, err)
		assertEqual(t, v, "")
		v, err = e.ExtractFile("some_field", "someDefault")
		assertNoError(t, err)
		assertEqual(t, v, "someDefault")
	})
	t.Run("When calling extractFile on valid file, then return it as absolute", func(t *testing.T) {
		e := NewConfigValueExtractor(ObjectOf("some_field", `testdata\sampleWorkspace\someFile.cls`), "engines.dummy", dir)
		v, err := e.ExtractFile("some_field", "")
		assertNoError(t, err)
		assertEqual(t, v, sampleFile)
		v, err = e.ExtractFile("some_field", "someDefault")
		assertNoError(t, err)
		assertEqual(t, v, sampleFile)
	})
	t.Run("When calling extractFile on a field that is not a string, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field1", 4.0), "").ExtractFile("some_field1", "")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "some_field1", "string", "number"))
		_, err = extractor(ObjectOf("some_field2", []any{"a", 3.0}), "engines.dummy").ExtractFile("some_field2", "")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field2", "string", "array"))
	})
	t.Run("When calling extractFile on a field that is a path that does not exist, then error", func(t *testing.T) {
		_, err := NewConfigValueExtractor(ObjectOf("some_field1", "does.not.exist"), "", dir).ExtractFile("some_field1", "")
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "some_field1", filepath.Join(dir, "does.not.exist")))
		_, err = extractor(ObjectOf("some_field2", "does.not.exist"), "engines.dummy").ExtractFile("some_field2", "")
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "engines.dummy.some_field2", filepath.Join(dir, "does.not.exist")))
	})
	t.Run("When calling extractFile on a field that is a folder, then error", func(t *testing.T) {
		_, err := NewConfigValueExtractor(ObjectOf("some_field", "testdata"), "engines.dummy", dir).ExtractFile("some_field", "")
		assertError(t, err, sharedMessage("ConfigFileValueMustNotBeFolder", "engines.dummy.some_field", testData))
	})

	t.Run("When calling extractRequiredFolder on a field that does not exist, then error", func(t *testing.T) {
		_, err := extractor(NewConfigObject(), "engines.dummy").ExtractRequiredFolder("some_field")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "string", "null"))
	})
	t.Run("When calling extractRequiredFolder on valid relative folder, then return it as absolute", func(t *testing.T) {
		v, err := NewConfigValueExtractor(ObjectOf("some_field", "testdata/sampleWorkspace"), "engines.dummy", dir).ExtractRequiredFolder("some_field")
		assertNoError(t, err)
		assertEqual(t, v, sampleWorkspace)
	})
	t.Run("When calling extractRequiredFolder on valid absolute folder, then return it as absolute", func(t *testing.T) {
		v, err := NewConfigValueExtractor(ObjectOf("some_field", testData), "engines.dummy", dir).ExtractRequiredFolder("some_field")
		assertNoError(t, err)
		assertEqual(t, v, testData)
	})
	t.Run("When calling extractRequiredFolder on a field that is not a string, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field1", 4.0), "").ExtractRequiredFolder("some_field1")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "some_field1", "string", "number"))
		_, err = extractor(ObjectOf("some_field2", []any{"a", 3.0}), "engines.dummy").ExtractRequiredFolder("some_field2")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field2", "string", "array"))
	})
	t.Run("When calling extractRequiredFolder on a field that is a path that does not exist, then error", func(t *testing.T) {
		_, err := NewConfigValueExtractor(ObjectOf("some_field1", "doesNotExist"), "", dir).ExtractRequiredFolder("some_field1")
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "some_field1", filepath.Join(dir, "doesNotExist")))
		_, err = extractor(ObjectOf("some_field2", "doesNotExist"), "engines.dummy").ExtractRequiredFolder("some_field2")
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "engines.dummy.some_field2", filepath.Join(dir, "doesNotExist")))
	})
	t.Run("When calling extractRequiredFolder on a field that is a file, then error", func(t *testing.T) {
		_, err := NewConfigValueExtractor(ObjectOf("some_field", "testdata/sampleWorkspace/someFile.cls"), "engines.dummy", dir).ExtractRequiredFolder("some_field")
		assertError(t, err, sharedMessage("ConfigFolderValueMustNotBeFile", "engines.dummy.some_field", sampleFile))
	})
	t.Run("When calling extractFolder on a field that does not exist, then return the default", func(t *testing.T) {
		e := extractor(NewConfigObject(), "")
		v, err := e.ExtractFolder("some_field", "")
		assertNoError(t, err)
		assertEqual(t, v, "")
		v, err = e.ExtractFolder("some_field", "someDefault")
		assertNoError(t, err)
		assertEqual(t, v, "someDefault")
	})
	t.Run("When calling extractFolder on valid relative folder, then return it as absolute", func(t *testing.T) {
		e := NewConfigValueExtractor(ObjectOf("some_field", "testdata/sampleWorkspace"), "engines.dummy", dir)
		v, err := e.ExtractFolder("some_field", "")
		assertNoError(t, err)
		assertEqual(t, v, sampleWorkspace)
		v, err = e.ExtractFolder("some_fiEld", "someDefault")
		assertNoError(t, err)
		assertEqual(t, v, sampleWorkspace)
	})
	t.Run("When calling extractFolder on valid absolute folder, then return it as absolute", func(t *testing.T) {
		e := NewConfigValueExtractor(ObjectOf("some_field", testData), "engines.dummy", dir)
		v, err := e.ExtractFolder("some_field", "")
		assertNoError(t, err)
		assertEqual(t, v, testData)
		v, err = e.ExtractFolder("some_field", "someDefault")
		assertNoError(t, err)
		assertEqual(t, v, testData)
	})
	t.Run("When calling extractFolder on a field that is not a string, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field1", 4.0), "").ExtractFolder("some_field1", "")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "some_field1", "string", "number"))
		_, err = extractor(ObjectOf("some_field2", []any{"a", 3.0}), "engines.dummy").ExtractFolder("some_field2", "")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field2", "string", "array"))
	})
	t.Run("When calling extractFolder on a field that is a path that does not exist, then error", func(t *testing.T) {
		_, err := NewConfigValueExtractor(ObjectOf("some_field1", "doesNotExist"), "", dir).ExtractFolder("some_field1", "")
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "some_field1", filepath.Join(dir, "doesNotExist")))
		_, err = extractor(ObjectOf("some_field2", "doesNotExist"), "engines.dummy").ExtractFolder("some_field2", "")
		assertError(t, err, sharedMessage("ConfigPathValueDoesNotExist", "engines.dummy.some_field2", filepath.Join(dir, "doesNotExist")))
	})
	t.Run("When calling extractFolder on a field that is a file, then error", func(t *testing.T) {
		_, err := NewConfigValueExtractor(ObjectOf("some_field", "testdata/sampleWorkspace/someFile.cls"), "engines.dummy", dir).ExtractFolder("some_field", "")
		assertError(t, err, sharedMessage("ConfigFolderValueMustNotBeFile", "engines.dummy.some_field", sampleFile))
	})

	t.Run("When calling extractRequiredObjectAsExtractor on a field that does not exist, then error", func(t *testing.T) {
		_, err := extractor(NewConfigObject(), "engines.dummy").ExtractRequiredObjectAsExtractor("some_field")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "object", "null"))
	})
	t.Run("When calling extractRequiredObjectAsExtractor on a field that is not an object, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field", 3.0), "engines.dummy").ExtractRequiredObjectAsExtractor("some_field")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "object", "number"))
	})
	t.Run("When calling extractRequiredObjectAsExtractor on a field that is an object, then return the extractor for it", func(t *testing.T) {
		sub, err := extractor(ObjectOf("some_field", ObjectOf("another_field", 3.0)), "engines.dummy").ExtractRequiredObjectAsExtractor("some_field")
		assertNoError(t, err)
		assertEqual(t, sub.FieldPath(""), "engines.dummy.some_field")
		assertJSON(t, sub.Object(), `{"another_field":3}`)
		v, err := sub.ExtractNumber("another_field", 0)
		assertNoError(t, err)
		assertEqual(t, v, 3.0)
	})
	t.Run("When calling extractObjectAsExtractor on a field that does not exist, then return extractor for default object", func(t *testing.T) {
		e := extractor(NewConfigObject(), "engines.dummy")
		sub1, err := e.ExtractObjectAsExtractor("some_field", nil)
		assertNoError(t, err)
		assertEqual(t, sub1.FieldPath(""), "engines.dummy.some_field")
		assertJSON(t, sub1.Object(), `{}`)
		sub2, err := e.ExtractObjectAsExtractor("some_field", ObjectOf("abc", 1.0))
		assertNoError(t, err)
		assertEqual(t, sub2.FieldPath(""), "engines.dummy.some_field")
		assertJSON(t, sub2.Object(), `{"abc":1}`)
	})
	t.Run("When calling extractObjectAsExtractor on a field that is not an object, then error", func(t *testing.T) {
		e := extractor(ObjectOf("some_field", 3.0), "engines.dummy")
		_, err := e.ExtractObjectAsExtractor("some_field", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "object", "number"))
		_, err = e.ExtractObjectAsExtractor("some_field", ObjectOf("abc", 1.0))
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "object", "number"))
	})
	t.Run("When calling extractObjectAsExtractor on a field that is an object, then return the extractor for it", func(t *testing.T) {
		sub, err := extractor(ObjectOf("some_field", ObjectOf("another_fielD", 3.0)), "engines.dummy").ExtractObjectAsExtractor("some_field", NewConfigObject())
		assertNoError(t, err)
		assertEqual(t, sub.FieldPath(""), "engines.dummy.some_field")
		assertJSON(t, sub.Object(), `{"another_fielD":3}`)
	})

	t.Run("When calling extractRequiredObjectArrayAsExtractorArray on a field that does not exist, then error", func(t *testing.T) {
		_, err := extractor(NewConfigObject(), "engines.dummy").ExtractRequiredObjectArrayAsExtractorArray("some_field")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "array", "null"))
	})
	t.Run("When calling extractRequiredObjectArrayAsExtractorArray on a field that is not an array, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field", ObjectOf("oops", 3.0)), "engines.dummy").ExtractRequiredObjectArrayAsExtractorArray("some_field")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "array", "object"))
	})
	t.Run("When calling extractRequiredObjectArrayAsExtractorArray on an array that has a non-object element, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field", []any{ObjectOf("oops", 3.0), 2.0}), "engines.dummy").ExtractRequiredObjectArrayAsExtractorArray("some_field")
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field[1]", "object", "number"))
	})
	t.Run("When calling extractRequiredObjectArrayAsExtractorArray on a field that is an array of objects, then return the extractor for it", func(t *testing.T) {
		subs, err := extractor(ObjectOf("some_field", []any{ObjectOf("a", 1.0), ObjectOf("a", 2.0)}), "engines.dummy").ExtractRequiredObjectArrayAsExtractorArray("some_field")
		assertNoError(t, err)
		assertEqual(t, len(subs), 2)
		assertEqual(t, subs[0].FieldPath(""), "engines.dummy.some_field[0]")
		assertJSON(t, subs[0].Object(), `{"a":1}`)
		assertEqual(t, subs[1].FieldPath(""), "engines.dummy.some_field[1]")
		assertJSON(t, subs[1].Object(), `{"a":2}`)
	})
	t.Run("When calling extractObjectArrayAsExtractorArray on a field that does not exist, then return extractor for default value", func(t *testing.T) {
		e := extractor(NewConfigObject(), "engines.dummy")
		subs1, err := e.ExtractObjectArrayAsExtractorArray("some_field", nil)
		assertNoError(t, err)
		assertEqual(t, len(subs1), 0)
		subs2, err := e.ExtractObjectArrayAsExtractorArray("some_field", []*ConfigObject{ObjectOf("a", 1.0), ObjectOf("b", 2.0)})
		assertNoError(t, err)
		assertEqual(t, len(subs2), 2)
		assertEqual(t, subs2[0].FieldPath(""), "engines.dummy.some_field[0]")
		assertJSON(t, subs2[0].Object(), `{"a":1}`)
		assertEqual(t, subs2[1].FieldPath(""), "engines.dummy.some_field[1]")
		assertJSON(t, subs2[1].Object(), `{"b":2}`)
	})
	t.Run("When calling extractObjectArrayAsExtractorArray on a field that is not an array, then error", func(t *testing.T) {
		_, err := extractor(ObjectOf("some_field", ObjectOf("oops", 3.0)), "engines.dummy").ExtractObjectArrayAsExtractorArray("some_field", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field", "array", "object"))
	})
	t.Run("When calling extractObjectArrayAsExtractorArray on an array that has a non-object element, then error", func(t *testing.T) {
		e := extractor(ObjectOf("some_field", []any{ObjectOf("oops", 3.0), 2.0}), "engines.dummy")
		_, err := e.ExtractObjectArrayAsExtractorArray("some_field", nil)
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field[1]", "object", "number"))
		_, err = e.ExtractObjectArrayAsExtractorArray("some_field", []*ConfigObject{ObjectOf("a", 3.0)})
		assertError(t, err, sharedMessage("ConfigValueMustBeOfType", "engines.dummy.some_field[1]", "object", "number"))
	})
	t.Run("When calling extractObjectArrayAsExtractorArray on a field that is an array of objects, then return the extractor for it", func(t *testing.T) {
		e := extractor(ObjectOf("somE_field", []any{ObjectOf("a", 1.0), ObjectOf("b", 2.0), ObjectOf("c", 3.0)}), "engines.dummy1.dummy2[5]")
		subs, err := e.ExtractObjectArrayAsExtractorArray("some_field", nil)
		assertNoError(t, err)
		assertEqual(t, len(subs), 3)
		assertEqual(t, subs[0].FieldPath(""), "engines.dummy1.dummy2[5].some_field[0]")
		assertJSON(t, subs[0].Object(), `{"a":1}`)
		assertEqual(t, subs[1].FieldPath(""), "engines.dummy1.dummy2[5].some_field[1]")
		assertJSON(t, subs[1].Object(), `{"b":2}`)
		assertEqual(t, subs[2].FieldPath(""), "engines.dummy1.dummy2[5].some_field[2]")
		assertJSON(t, subs[2].Object(), `{"c":3}`)
	})
	t.Run("The hasValueDefinedFor method returns true when a field is defined and not null and false otherwise", func(t *testing.T) {
		e := extractor(ObjectOf("a", 3.0, "b", nil, "c", false, "d", 0.0, "e", ""), "")
		assertEqual(t, e.HasValueDefinedFor("a"), true)
		assertEqual(t, e.HasValueDefinedFor("b"), false)
		assertEqual(t, e.HasValueDefinedFor("c"), true)
		assertEqual(t, e.HasValueDefinedFor("D"), true)
		assertEqual(t, e.HasValueDefinedFor("e"), true)
		assertEqual(t, e.HasValueDefinedFor("f"), false)
	})
}

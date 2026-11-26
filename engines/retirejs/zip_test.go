package retirejs

import (
	"reflect"
	"strings"
	"testing"
)

func TestZipEntriesOfAValidZip(t *testing.T) {
	archive, err := openZip(testDataPath(t, "scenarios", "7_hasZipFolderWithVulnFileInChildFolders", "ZipWithDirectories.zip"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range archive.entries {
		names = append(names, e.name)
	}
	expected := []string{
		"FilledParentFolder/",
		"FilledParentFolder/ChildFolderWithoutText/",
		"FilledParentFolder/ChildFolderWithoutText/ImageFile.png",
		"__MACOSX/",
		"__MACOSX/FilledParentFolder/",
		"__MACOSX/FilledParentFolder/ChildFolderWithoutText/",
		"__MACOSX/FilledParentFolder/ChildFolderWithoutText/._ImageFile.png",
		"FilledParentFolder/ChildFolderWithoutText/ImageFileWithoutExt",
		"__MACOSX/FilledParentFolder/ChildFolderWithoutText/._ImageFileWithoutExt",
		"FilledParentFolder/ChildFolderWithoutText/ImageFileWithWeirdExt.foo",
		"__MACOSX/FilledParentFolder/ChildFolderWithoutText/._ImageFileWithWeirdExt.foo",
		"FilledParentFolder/EmptyChildFolder/",
		"FilledParentFolder/ChildFolderWithText/",
		"FilledParentFolder/ChildFolderWithText/JsFileWithOddExt.foo",
		"FilledParentFolder/ChildFolderWithText/JsFileWithoutExt",
		"FilledParentFolder/ChildFolderWithText/JsFile.js",
		"EmptyParentFolder/",
	}
	if !reflect.DeepEqual(names, expected) {
		t.Errorf("entries = %v", names)
	}
}

func TestZipEntriesOfAnInvalidZip(t *testing.T) {
	zipFile := testDataPath(t, "scenarios", "10_hasUnreadableZip", "ZipInInvalidFormat.zip")
	_, err := NewAdvancedExecutor(nil).processZipFile(zipFile, t.TempDir(), map[string]string{})
	if err == nil || !strings.Contains(err.Error(), "Failed to get entries from ZIP file") || !strings.Contains(err.Error(), "Reason: Invalid entry header") {
		t.Errorf("error = %v", err)
	}
}

func TestZipEntryDataOfACorruptedEntry(t *testing.T) {
	zipFile := testDataPath(t, "scenarios", "11_hasZipWithCorruptedEntry", "corrupt_entry.zip")
	_, err := NewAdvancedExecutor(nil).processZipFile(zipFile, t.TempDir(), map[string]string{})
	// Under Jest the upstream reason reads "Error: invalid distance too far
	// back"; in production it has no "Error: " prefix.
	if err == nil || !strings.Contains(err.Error(), "Failed to read entry doc/api_assets/logo.svg") || !strings.Contains(err.Error(), "Reason: invalid distance too far back") {
		t.Errorf("error = %v", err)
	}
}

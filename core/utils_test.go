package core

import (
	"os"
	"path/filepath"
	"testing"
)

// Ported from upstream test/utils.test.ts.
//
// Not ported: the 28 "deepEquals function tests".  The Go port has no
// deepEquals function; CodeAnalyzerConfig.ConfigDescription compares the
// typed configuration fields with the defaults directly.

func caExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestUtilsFileSystemAndTempFolder(t *testing.T) {
	t.Run("RealFileSystem.rmSync removes a directory recursively (covers rmSync)", func(t *testing.T) {
		realFs := RealFileSystem{}
		dir, err := os.MkdirTemp(t.TempDir(), "ca-core-rmSync-")
		mustNoErr(t, err)
		nested := filepath.Join(dir, "nested")
		mustNoErr(t, os.Mkdir(nested, 0o777))
		mustNoErr(t, os.WriteFile(filepath.Join(nested, "file.txt"), []byte("x"), 0o666))
		if !caExists(dir) {
			t.Fatalf("%s does not exist", dir)
		}

		mustNoErr(t, realFs.RemoveAll(dir))
		if caExists(dir) {
			t.Fatalf("%s still exists", dir)
		}
	})

	t.Run("TempFolder.removeSyncIfNotKept removes root when not marked to keep (covers removeSyncIfNotKept)", func(t *testing.T) {
		temp := newTempFolder(RealFileSystem{}, t.TempDir())
		subPath, err := temp.getPath("sub")
		mustNoErr(t, err)
		root := filepath.Dir(subPath)
		mustNoErr(t, os.MkdirAll(subPath, 0o777))
		mustNoErr(t, os.WriteFile(filepath.Join(subPath, "a.txt"), []byte("content"), 0o666))
		if !caExists(root) {
			t.Fatalf("%s does not exist", root)
		}

		mustNoErr(t, temp.removeRootIfNotKept())
		if caExists(root) {
			t.Fatalf("%s still exists", root)
		}
	})
}

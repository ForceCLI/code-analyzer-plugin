package engineapi

import "os"

// IsSymbolicLink is Java's Files.isSymbolicLink: the last element of the
// path is a symbolic link. A path that cannot be read is not one.
func IsSymbolicLink(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

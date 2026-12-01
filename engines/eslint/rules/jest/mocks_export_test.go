package jest

// SetModuleLookupPaths replaces the node_modules folders that
// valid-mock-module-path searches for a bare module name and returns a
// function that restores them.
func SetModuleLookupPaths(paths []string) (restore func()) {
	saved := mocksModuleLookupPaths
	mocksModuleLookupPaths = func() []string { return paths }
	return func() { mocksModuleLookupPaths = saved }
}

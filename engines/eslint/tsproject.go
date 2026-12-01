package eslint

// projectServiceNotFound is the parsing error that typescript-eslint's
// project service gives a TypeScript file that has no default configured
// project (typeinfo.ProjectLookup). Upstream's TypeScript base
// configuration sets projectService without allowDefaultProject, so such
// files are not analyzed.
func projectServiceNotFound(file string) string {
	return file + " was not found by the project service. Consider either including it in the tsconfig.json or including it in allowDefaultProject."
}

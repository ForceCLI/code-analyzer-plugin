package jest

// SetJestVersionDetector replaces the detection of the installed jest
// version and returns a function that restores it.
func SetJestVersionDetector(detect func() (float64, error)) (restore func()) {
	saved := detectJestVersion
	detectJestVersion = detect
	return func() { detectJestVersion = saved }
}

// DetectInstalledJestVersion is detectInstalledJestVersion without the
// cached version.
func DetectInstalledJestVersion() (float64, error) {
	cachedJestVersionMu.Lock()
	cachedJestVersion = 0
	cachedJestVersionMu.Unlock()
	return detectInstalledJestVersion()
}

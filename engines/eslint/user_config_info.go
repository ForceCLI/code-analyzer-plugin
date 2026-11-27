package eslint

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// UserConfigState says which kind of user ESLint configuration applies.
type UserConfigState string

const (
	NoUserConfig     UserConfigState = "NO_USER_CONFIG"
	LegacyUserConfig UserConfigState = "LEGACY_USER_CONFIG"
	FlatUserConfig   UserConfigState = "FLAT_USER_CONFIG"
)

// userConfigInfo decides which user ESLint configuration and ignore files
// apply, as upstream's UserConfigInfo does: an explicit eslint_config_file
// or eslint_ignore_file, or with auto_discover_eslint_config a file found
// in the workspace root, the config root or the current folder.  An
// executable configuration file that auto-discovery finds is not applied.
type userConfigInfo struct {
	config       Config
	workspace    *engineapi.Workspace
	emitLogEvent func(engineapi.LogLevel, string)

	once                 sync.Once
	state                UserConfigState
	userConfigFile       string
	userIgnoreFile       string
	discoveredConfigFile string
	discoveredIgnoreFile string
}

func newUserConfigInfo(config Config, workspace *engineapi.Workspace, emitLogEvent func(engineapi.LogLevel, string)) *userConfigInfo {
	if emitLogEvent == nil {
		emitLogEvent = func(engineapi.LogLevel, string) {}
	}
	return &userConfigInfo{config: config, workspace: workspace, emitLogEvent: emitLogEvent}
}

func (u *userConfigInfo) State() UserConfigState {
	u.once.Do(u.init)
	return u.state
}

// ChosenUserConfigFile returns the configuration file that applies; empty
// when none does.
func (u *userConfigInfo) ChosenUserConfigFile() string {
	u.once.Do(u.init)
	return u.userConfigFile
}

// ChosenUserIgnoreFile returns the legacy ignore file that applies; empty
// when none does.
func (u *userConfigInfo) ChosenUserIgnoreFile() string {
	u.once.Do(u.init)
	return u.userIgnoreFile
}

// DiscoveredConfigFile returns the configuration file found in the
// searched folders whether or not it applies; empty when the
// configuration names one or none was found.
func (u *userConfigInfo) DiscoveredConfigFile() string {
	u.once.Do(u.init)
	return u.discoveredConfigFile
}

// String returns the state as JSON, as upstream's toString does.
func (u *userConfigInfo) String() string {
	u.once.Do(u.init)
	object := engineapi.ObjectOf("state", string(u.state), "userConfigFile", nullIfEmpty(u.userConfigFile), "userIgnoreFile", nullIfEmpty(u.userIgnoreFile))
	encoded, _ := engineapi.MarshalJSONNoEscape(object)
	return string(encoded)
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (u *userConfigInfo) init() {
	u.state = NoUserConfig
	if u.config.ESLintConfigFile != "" {
		// Upstream warns here, with ExplicitExecutableConfigFileWillExecute,
		// that an executable file's top-level code will run.  This port does
		// not run configuration files, so it does not give that warning.
		u.userConfigFile = u.config.ESLintConfigFile
	} else {
		u.discoveredConfigFile = u.discoverFile(slices.Concat(DiscoverableFlatConfigFiles, LegacyConfigFiles))
		if u.config.AutoDiscoverESLintConfig && u.discoveredConfigFile != "" {
			if IsExecutableConfigFile(u.discoveredConfigFile) {
				u.emitLogEvent(engineapi.LogLevelWarn, getMessage("SkippedAutoDiscoveredExecutableConfigFile", u.discoveredConfigFile))
			} else {
				u.userConfigFile = u.discoveredConfigFile
			}
		}
	}
	if u.userConfigFile != "" {
		if isLegacyConfigFile(u.userConfigFile) {
			u.state = LegacyUserConfig
		} else {
			u.state = FlatUserConfig
		}
	}

	if u.config.ESLintIgnoreFile != "" {
		u.userIgnoreFile = u.config.ESLintIgnoreFile
	} else {
		u.discoveredIgnoreFile = u.discoverFile([]string{LegacyIgnoreFile})
		if u.config.AutoDiscoverESLintConfig {
			u.userIgnoreFile = u.discoveredIgnoreFile
		}
	}
	if u.userIgnoreFile != "" && u.state != FlatUserConfig {
		u.state = LegacyUserConfig
	}
}

// discoverFile returns the first of the names that exists in the
// workspace root, the config root or the current folder, checking the
// folders in that order.
func (u *userConfigInfo) discoverFile(names []string) string {
	var folders []string
	if u.workspace != nil {
		if root, ok := u.workspace.Root(); ok && root != "" {
			folders = append(folders, root)
		}
	}
	folders = append(folders, u.config.ConfigRoot)
	if cwd, err := os.Getwd(); err == nil {
		folders = append(folders, cwd)
	}
	seen := map[string]bool{}
	for _, folder := range folders {
		if seen[folder] {
			continue
		}
		seen[folder] = true
		for _, name := range names {
			file := filepath.Join(folder, name)
			if _, err := os.Stat(file); err == nil {
				return file
			}
		}
	}
	return ""
}

func isLegacyConfigFile(file string) bool {
	return slices.Contains(LegacyConfigFiles, strings.ToLower(filepath.Base(file))) ||
		slices.Contains([]string{".json", ".yaml", ".yml"}, nodeExtname(file))
}

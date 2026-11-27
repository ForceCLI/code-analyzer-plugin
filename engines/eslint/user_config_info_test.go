package eslint

// Tests transcribed from test/user-config-info.test.ts of the upstream
// engine, as a table.  Each case starts from the default configuration
// with the package folder as the config root and the current folder.

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

type userConfigCase struct {
	name         string
	autoDiscover bool
	configFile   string
	ignoreFile   string
	workspace    string
	configRoot   string
	cwd          string
	wantState    UserConfigState
	wantConfig   string
	wantIgnore   string
	// wantSkipped is the auto-discovered executable configuration file the
	// SkippedAutoDiscoveredExecutableConfigFile warning names.
	wantSkipped string
	// wantNoEvents asks that no log event is emitted.
	wantNoEvents bool
}

type loggedEvent struct {
	level   engineapi.LogLevel
	message string
}

func TestUserConfigInfo(t *testing.T) {
	var (
		legacyJSON  = testDataPath(t, "workspaceWithLegacyConfigJson")
		legacyYML   = testDataPath(t, "workspaceWithLegacyConfigYml")
		legacyCJS   = testDataPath(t, "workspaceWithLegacyConfigCjs")
		legacyIgn   = testDataPath(t, "workspaceWithLegacyIgnoreFile")
		flatJS      = testDataPath(t, "workspaceWithFlatConfigJs")
		flatCJS     = testDataPath(t, "workspaceWithFlatConfigCjs")
		flatMJS     = testDataPath(t, "workspaceWithFlatConfigMjs")
		ignoreFile  = filepath.Join(legacyIgn, ".eslintignore")
		legacyFiles = []string{filepath.Join(legacyJSON, ".eslintrc.json"), filepath.Join(legacyYML, ".eslintrc.yml"), filepath.Join(legacyCJS, ".eslintrc.cjs")}
		// Upstream gives folders as flat configuration files here; the
		// state only depends on their names.
		flatFiles = []string{flatJS, flatCJS, flatMJS}
	)
	var cases []userConfigCase

	// auto_discover_eslint_config is false.
	cases = append(cases,
		userConfigCase{name: "nothing found", wantState: NoUserConfig},
		userConfigCase{name: "workspace root has a legacy config", workspace: legacyJSON, wantState: NoUserConfig},
		userConfigCase{name: "workspace root has an ignore file", workspace: legacyIgn, wantState: NoUserConfig},
		userConfigCase{name: "config root has a legacy config", configRoot: legacyYML, wantState: NoUserConfig},
		userConfigCase{name: "config root has an ignore file", configRoot: legacyIgn, wantState: NoUserConfig},
		userConfigCase{name: "cwd has a legacy config", cwd: legacyCJS, wantState: NoUserConfig},
		userConfigCase{name: "cwd has an ignore file", cwd: legacyIgn, wantState: NoUserConfig},
	)
	for _, location := range []userConfigCase{{}, {workspace: flatJS}, {configRoot: flatJS}, {cwd: flatJS}} {
		c := location
		c.name, c.ignoreFile, c.wantState, c.wantIgnore = "ignore file given", ignoreFile, LegacyUserConfig, ignoreFile
		cases = append(cases, c)
	}
	for _, autoDiscover := range []bool{false, true} {
		for _, legacy := range legacyFiles {
			// Without an ignore file, auto-discovery finds the one of the
			// workspace root.
			discoveredIgnore := ""
			if autoDiscover {
				discoveredIgnore = filepath.Join(legacyIgn, ".eslintignore")
			}
			cases = append(cases,
				userConfigCase{name: "legacy config given", autoDiscover: autoDiscover, configFile: legacy, wantState: LegacyUserConfig, wantConfig: legacy},
				userConfigCase{name: "legacy config given, workspace root has an ignore file", autoDiscover: autoDiscover, configFile: legacy, workspace: legacyIgn, wantState: LegacyUserConfig, wantConfig: legacy, wantIgnore: discoveredIgnore},
				userConfigCase{name: "legacy config given, config root has a flat config", autoDiscover: autoDiscover, configFile: legacy, configRoot: flatJS, wantState: LegacyUserConfig, wantConfig: legacy},
				userConfigCase{name: "legacy config given, cwd has a flat config", autoDiscover: autoDiscover, configFile: legacy, cwd: flatCJS, wantState: LegacyUserConfig, wantConfig: legacy},
			)
			for _, location := range []userConfigCase{{}, {workspace: legacyCJS}, {configRoot: flatJS}, {cwd: legacyCJS}} {
				c := location
				c.name, c.autoDiscover, c.configFile, c.ignoreFile = "legacy config and ignore file given", autoDiscover, legacy, ignoreFile
				c.wantState, c.wantConfig, c.wantIgnore = LegacyUserConfig, legacy, ignoreFile
				cases = append(cases, c)
			}
		}
		for _, flat := range flatFiles {
			ignoreInWorkspace, ignoreInCwd := "", ""
			if autoDiscover {
				ignoreInWorkspace, ignoreInCwd = filepath.Join(legacyIgn, ".eslintignore"), filepath.Join(legacyCJS, ".eslintignore")
			}
			cases = append(cases,
				userConfigCase{name: "flat config given", autoDiscover: autoDiscover, configFile: flat, wantState: FlatUserConfig, wantConfig: flat},
				userConfigCase{name: "flat config given, workspace root has an ignore file", autoDiscover: autoDiscover, configFile: flat, workspace: legacyIgn, wantState: FlatUserConfig, wantConfig: flat, wantIgnore: ignoreInWorkspace},
				userConfigCase{name: "flat config given, config root has a legacy config", autoDiscover: autoDiscover, configFile: flat, configRoot: legacyYML, wantState: FlatUserConfig, wantConfig: flat},
				userConfigCase{name: "flat config given, cwd has a legacy config and ignore file", autoDiscover: autoDiscover, configFile: flat, cwd: legacyCJS, wantState: FlatUserConfig, wantConfig: flat, wantIgnore: ignoreInCwd},
			)
			for _, location := range []userConfigCase{{}, {workspace: legacyIgn}, {configRoot: legacyYML}, {cwd: legacyCJS}} {
				c := location
				c.name, c.autoDiscover, c.configFile, c.ignoreFile = "flat config and ignore file given", autoDiscover, flat, ignoreFile
				c.wantState, c.wantConfig, c.wantIgnore = FlatUserConfig, flat, ignoreFile
				cases = append(cases, c)
			}
		}
	}

	// auto_discover_eslint_config is true and no configuration file is
	// given.
	cases = append(cases,
		userConfigCase{name: "auto: nothing found", autoDiscover: true, wantState: NoUserConfig},
		userConfigCase{name: "auto: workspace root has a legacy config", autoDiscover: true, workspace: legacyJSON, wantState: LegacyUserConfig, wantConfig: filepath.Join(legacyJSON, ".eslintrc.json")},
		userConfigCase{name: "auto: workspace root has an ignore file", autoDiscover: true, workspace: legacyIgn, wantState: LegacyUserConfig, wantIgnore: filepath.Join(legacyIgn, ".eslintignore")},
		userConfigCase{name: "auto: workspace root has an executable flat config", autoDiscover: true, workspace: flatJS, configRoot: legacyYML, wantState: NoUserConfig, wantSkipped: filepath.Join(flatJS, "eslint.config.js")},
		userConfigCase{name: "auto: config root has an executable legacy config and an ignore file", autoDiscover: true, configRoot: legacyCJS, cwd: legacyYML, wantState: LegacyUserConfig, wantIgnore: filepath.Join(legacyCJS, ".eslintignore"), wantSkipped: filepath.Join(legacyCJS, ".eslintrc.cjs")},
		userConfigCase{name: "auto: config root has an executable flat config and an ignore file", autoDiscover: true, configRoot: flatMJS, wantState: LegacyUserConfig, wantIgnore: filepath.Join(flatMJS, ".eslintignore"), wantSkipped: filepath.Join(flatMJS, "eslint.config.mjs")},
		userConfigCase{name: "auto: cwd has an ignore file", autoDiscover: true, cwd: legacyIgn, wantState: LegacyUserConfig, wantIgnore: filepath.Join(legacyIgn, ".eslintignore")},
		userConfigCase{name: "auto: cwd has an executable flat config", autoDiscover: true, cwd: flatCJS, wantState: NoUserConfig, wantSkipped: filepath.Join(flatCJS, "eslint.config.cjs")},
		userConfigCase{name: "auto: workspace root has a declarative legacy config", autoDiscover: true, workspace: legacyYML, wantState: LegacyUserConfig, wantConfig: filepath.Join(legacyYML, ".eslintrc.yml"), wantNoEvents: true},
		userConfigCase{name: "auto: workspace has a legacy config and cwd a flat config", autoDiscover: true, workspace: legacyJSON, cwd: flatCJS, wantState: LegacyUserConfig, wantConfig: filepath.Join(legacyJSON, ".eslintrc.json")},

		userConfigCase{name: "auto, ignore file given: nothing found", autoDiscover: true, ignoreFile: ignoreFile, wantState: LegacyUserConfig, wantIgnore: ignoreFile},
		userConfigCase{name: "auto, ignore file given: workspace root has an executable legacy config", autoDiscover: true, ignoreFile: ignoreFile, workspace: legacyCJS, wantState: LegacyUserConfig, wantIgnore: ignoreFile, wantSkipped: filepath.Join(legacyCJS, ".eslintrc.cjs")},
		userConfigCase{name: "auto, ignore file given: workspace root has an executable flat config", autoDiscover: true, ignoreFile: ignoreFile, workspace: flatJS, configRoot: legacyYML, wantState: LegacyUserConfig, wantIgnore: ignoreFile, wantSkipped: filepath.Join(flatJS, "eslint.config.js")},
		userConfigCase{name: "auto, ignore file given: config root has an executable flat config", autoDiscover: true, ignoreFile: ignoreFile, configRoot: flatMJS, wantState: LegacyUserConfig, wantIgnore: ignoreFile, wantSkipped: filepath.Join(flatMJS, "eslint.config.mjs")},
		userConfigCase{name: "auto, ignore file given: cwd has an ignore file", autoDiscover: true, ignoreFile: ignoreFile, cwd: legacyIgn, wantState: LegacyUserConfig, wantIgnore: ignoreFile},
		userConfigCase{name: "auto, ignore file given: cwd has an executable flat config", autoDiscover: true, ignoreFile: ignoreFile, cwd: flatCJS, wantState: LegacyUserConfig, wantIgnore: ignoreFile, wantSkipped: filepath.Join(flatCJS, "eslint.config.cjs")},
		userConfigCase{name: "auto, ignore file given: workspace has a legacy config and cwd a flat config", autoDiscover: true, ignoreFile: ignoreFile, workspace: legacyJSON, cwd: flatCJS, wantState: LegacyUserConfig, wantConfig: filepath.Join(legacyJSON, ".eslintrc.json"), wantIgnore: ignoreFile},
	)

	for i, c := range cases {
		t.Run(fmt.Sprintf("%d %s", i, c.name), func(t *testing.T) {
			runUserConfigCase(t, c)
		})
	}
}

func runUserConfigCase(t *testing.T, c userConfigCase) {
	t.Chdir(packageFolder)
	if c.cwd != "" {
		t.Chdir(c.cwd)
	}
	config := DefaultConfig()
	config.ConfigRoot = packageFolder
	if c.configRoot != "" {
		config.ConfigRoot = c.configRoot
	}
	config.AutoDiscoverESLintConfig = c.autoDiscover
	config.ESLintConfigFile = c.configFile
	config.ESLintIgnoreFile = c.ignoreFile
	var workspace *engineapi.Workspace
	if c.workspace != "" {
		workspace = newWorkspace(c.workspace)
	}
	var events []loggedEvent
	info := newUserConfigInfo(config, workspace, func(level engineapi.LogLevel, message string) {
		events = append(events, loggedEvent{level, message})
	})
	if got := info.State(); got != c.wantState {
		t.Errorf("state = %s, want %s", got, c.wantState)
	}
	if got := info.ChosenUserConfigFile(); got != c.wantConfig {
		t.Errorf("config file = %q, want %q", got, c.wantConfig)
	}
	if got := info.ChosenUserIgnoreFile(); got != c.wantIgnore {
		t.Errorf("ignore file = %q, want %q", got, c.wantIgnore)
	}
	if c.wantSkipped != "" {
		want := loggedEvent{engineapi.LogLevelWarn, getMessage("SkippedAutoDiscoveredExecutableConfigFile", c.wantSkipped)}
		found := false
		for _, event := range events {
			found = found || event == want
		}
		if !found {
			t.Errorf("events %v do not contain %v", events, want)
		}
	}
	if c.wantNoEvents && len(events) != 0 {
		t.Errorf("events %v", events)
	}
}

// Upstream warns with ExplicitExecutableConfigFileWillExecute that an
// explicitly configured executable file will run.  This port never runs
// configuration files, so it does not warn, for executable and
// declarative files alike.
func TestUserConfigInfo_an_explicit_config_file_is_chosen_without_a_warning(t *testing.T) {
	for _, file := range []string{
		testDataPath(t, "workspaceWithFlatConfigJs", "eslint.config.js"),
		testDataPath(t, "workspaceWithFlatConfigCjs", "eslint.config.cjs"),
		testDataPath(t, "workspaceWithFlatConfigMjs", "eslint.config.mjs"),
		testDataPath(t, "workspaceWithLegacyConfigCjs", ".eslintrc.cjs"),
		testDataPath(t, "workspaceWithLegacyConfigJson", ".eslintrc.json"),
		testDataPath(t, "workspaceWithLegacyConfigYml", ".eslintrc.yml"),
	} {
		config := DefaultConfig()
		config.ConfigRoot = packageFolder
		config.ESLintConfigFile = file
		var events []loggedEvent
		info := newUserConfigInfo(config, nil, func(level engineapi.LogLevel, message string) {
			events = append(events, loggedEvent{level, message})
		})
		if got := info.ChosenUserConfigFile(); got != file {
			t.Errorf("config file = %q, want %q", got, file)
		}
		if len(events) != 0 {
			t.Errorf("%s: events %v", file, events)
		}
	}
}

func TestUserConfigInfo_String_returns_the_state_as_JSON(t *testing.T) {
	config := DefaultConfig()
	config.ConfigRoot = packageFolder
	t.Chdir(packageFolder)
	if got := newUserConfigInfo(config, nil, nil).String(); got != `{"state":"NO_USER_CONFIG","userConfigFile":null,"userIgnoreFile":null}` {
		t.Errorf("String() = %s", got)
	}
	config.ESLintConfigFile = "/a/eslint.config.js"
	if got := newUserConfigInfo(config, nil, nil).String(); got != `{"state":"FLAT_USER_CONFIG","userConfigFile":"/a/eslint.config.js","userIgnoreFile":null}` {
		t.Errorf("String() = %s", got)
	}
}

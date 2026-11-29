package eslint

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// eslintWorkspace ports upstream's ESLintWorkspace: the files ESLint
// analyzes and the folder that ESLint resolves file patterns against.
type eslintWorkspace interface {
	BaseDirectory() (string, error)
	preIgnoredFilesToScan() ([]string, error)
}

func newESLintWorkspace(workspace *engineapi.Workspace, configRoot string, exts FileExtensions, eslintConfigFile string) eslintWorkspace {
	if workspace != nil {
		return &specifiedWorkspace{workspace: workspace, configRoot: configRoot, exts: exts, eslintConfigFile: eslintConfigFile}
	}
	return &unspecifiedWorkspace{configRoot: configRoot, exts: exts, eslintConfigFile: eslintConfigFile}
}

type specifiedWorkspace struct {
	workspace        *engineapi.Workspace
	configRoot       string
	exts             FileExtensions
	eslintConfigFile string

	baseDirectory string
	files         []string
	filesLoaded   bool
}

// BaseDirectory chooses the folder ESLint resolves file patterns against,
// as upstream does: the folder of the ESLint configuration file, then the
// config root, then the current folder, when it contains every relevant
// file, and otherwise the longest common parent folder of the relevant
// files.  With no relevant files it is the current folder.
func (w *specifiedWorkspace) BaseDirectory() (string, error) {
	if w.baseDirectory != "" {
		return w.baseDirectory, nil
	}
	relevantFiles, err := w.preIgnoredFilesToScan()
	if err != nil {
		return "", err
	}
	cwd, _ := os.Getwd()
	if len(relevantFiles) == 0 {
		return cwd, nil
	}
	root, ok := engineapi.LongestCommonParentFolder(relevantFiles)
	switch {
	case !ok:
		return "", errors.New(getMessage("UnableToCalculateBaseDirectory", engineapi.Indent(jsonStringifyIndented(relevantFiles), "    ")))
	case w.eslintConfigFile != "" && folderContainsFolder(filepath.Dir(w.eslintConfigFile), root):
		w.baseDirectory = filepath.Dir(w.eslintConfigFile)
	case folderContainsFolder(w.configRoot, root):
		w.baseDirectory = w.configRoot
	case folderContainsFolder(cwd, root):
		w.baseDirectory = cwd
	default:
		w.baseDirectory = root
	}
	return w.baseDirectory, nil
}

func (w *specifiedWorkspace) preIgnoredFilesToScan() ([]string, error) {
	if w.filesLoaded {
		return w.files, nil
	}
	targeted, err := w.workspace.TargetedFiles()
	if err != nil {
		return nil, err
	}
	relevant := w.exts.All()
	w.files = nil
	for _, file := range targeted {
		if slices.Contains(relevant, strings.ToLower(nodeExtname(file))) {
			w.files = append(w.files, file)
		}
	}
	w.filesLoaded = true
	return w.files, nil
}

// unspecifiedWorkspace stands for a workspace that is not known, as when
// rules are listed without one.  It has one placeholder file for each
// relevant extension, so that every rule that could apply is described.
type unspecifiedWorkspace struct {
	configRoot       string
	exts             FileExtensions
	eslintConfigFile string
}

func (w *unspecifiedWorkspace) BaseDirectory() (string, error) {
	if w.eslintConfigFile != "" {
		return filepath.Dir(w.eslintConfigFile), nil
	}
	return w.configRoot, nil
}

func (w *unspecifiedWorkspace) preIgnoredFilesToScan() ([]string, error) {
	baseDirectory, _ := w.BaseDirectory()
	var files []string
	for _, ext := range w.exts.All() {
		files = append(files, baseDirectory+string(filepath.Separator)+"placeholderCandidateFile"+ext)
	}
	return files, nil
}

func folderContainsFolder(outer, inner string) bool {
	return outer == inner || strings.HasPrefix(inner, outer+string(filepath.Separator))
}

// jsonStringifyIndented formats a list of strings as JSON.stringify(value,
// null, 2) does.
func jsonStringifyIndented(values []string) string {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(values)
	return strings.TrimSuffix(buffer.String(), "\n")
}

package retirejs

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/isbinaryfile"
)

// ZippedFileMarker separates a zip archive from the path of a file inside
// it in the File of a Finding: <zip_file>::[ZIPPED_FILE]::<embedded_file>.
const ZippedFileMarker = "::[ZIPPED_FILE]::"

// JSExtensions are the extensions of the files retire scans.
var JSExtensions = []string{".js", ".mjs", ".cjs"}

// Executor finds vulnerable libraries in files.
type Executor interface {
	Execute(ctx context.Context, targetFiles []string, workingFolder string) ([]Finding, error)
}

// AdvancedExecutor scans every text file as JavaScript, whatever its
// extension, and every text file inside zip archives.
//
// Upstream copies (symlinks) the text files into a temporary folder with a
// .js extension, extracts the zip archives there, and runs the retire
// command on that folder.  This port scans the files in place but gives
// retire's file name and URI extractors the same temporary paths, built
// from the same counters, so that detection is the same.
type AdvancedExecutor struct {
	emitLog func(engineapi.LogLevel, string)
	counter int
}

// NewAdvancedExecutor creates the executor.  emitLog may be nil.
func NewAdvancedExecutor(emitLog func(engineapi.LogLevel, string)) *AdvancedExecutor {
	if emitLog == nil {
		emitLog = func(engineapi.LogLevel, string) {}
	}
	return &AdvancedExecutor{emitLog: emitLog}
}

type scanItem struct {
	tempFile string
	original string
	read     func() ([]byte, error)
}

// Execute scans the target files, which must be files, not folders.  The
// findings are in the order of the text files, then of the zip archives
// and their entries.  The File of a finding is the original file, or the
// archive and entry joined by ZippedFileMarker.
func (x *AdvancedExecutor) Execute(ctx context.Context, targetFiles []string, workingFolder string) ([]Finding, error) {
	textFiles, zipFiles, err := separateTextAndZipFiles(targetFiles)
	if err != nil {
		return nil, err
	}
	if len(textFiles)+len(zipFiles) == 0 {
		return []Finding{}, nil
	}
	parentFolder := x.makeUniqueTempDirName(workingFolder)
	x.counter = 0
	origToTempDir := map[string]string{}
	for _, file := range textFiles {
		folder := filepath.Dir(file)
		if _, ok := origToTempDir[folder]; !ok {
			origToTempDir[folder] = x.makeUniqueTempDirName(parentFolder)
		}
	}
	x.emitLog(engineapi.LogLevelFine, "Created a temporary directory where relevant files will be copied to for scanning: "+parentFolder)

	var items []scanItem
	for _, file := range textFiles {
		tempDir := origToTempDir[filepath.Dir(file)]
		original := file
		items = append(items, scanItem{
			tempFile: tempDir + string(filepath.Separator) + x.makeUniqueJsFileNameFor(filepath.Base(file)),
			original: original,
			read:     func() ([]byte, error) { return os.ReadFile(original) },
		})
	}
	for _, zipFile := range zipFiles {
		zipItems, err := x.processZipFile(zipFile, parentFolder, origToTempDir)
		if err != nil {
			return nil, err
		}
		items = append(items, zipItems...)
	}
	x.emitLog(engineapi.LogLevelFine, "Finished copying relevant files to temporary directory: '"+parentFolder+"'")

	repo, err := BundledRepository()
	if err != nil {
		return nil, err
	}
	perItem := make([][]Component, len(items))
	err = forEachConcurrently(ctx, len(items), func(i int) error {
		results, err := repo.ScanJsFile(filepath.Clean(items[i].tempFile), items[i].read)
		perItem[i] = results
		return err
	})
	if err != nil {
		return nil, err
	}
	findings := []Finding{}
	for i, results := range perItem {
		if len(results) > 0 {
			findings = append(findings, Finding{File: items[i].original, Results: results})
		}
	}
	return findings, nil
}

// forEachConcurrently calls f for each index from 0 to n-1 on a limited
// number of goroutines and returns the error of the lowest index that
// failed.
func forEachConcurrently(ctx context.Context, n int, f func(i int) error) error {
	errs := make([]error, n)
	next := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < min(runtime.GOMAXPROCS(0), n); w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				if err := ctx.Err(); err != nil {
					errs[i] = err
					continue
				}
				errs[i] = f(i)
			}
		}()
	}
	for i := 0; i < n; i++ {
		next <- i
	}
	close(next)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func (x *AdvancedExecutor) processZipFile(zipFile, parentFolder string, origToTempDir map[string]string) ([]scanItem, error) {
	archive, err := openZip(zipFile)
	if err != nil {
		return nil, &engineError{getMessage("CouldNotGetZipEntries", zipFile, err.Error())}
	}
	var items []scanItem
	for _, entry := range archive.entries {
		if entry.isDirectory {
			continue
		}
		data, err := archive.entryData(entry)
		if err != nil {
			return nil, &engineError{getMessage("CouldNotReadZipEntry", entry.name, zipFile, err.Error())}
		}
		if isbinaryfile.Bytes(data) {
			continue
		}
		folderInZip := zipFile + ZippedFileMarker + posixDir(entry.name)
		if _, ok := origToTempDir[folderInZip]; !ok {
			origToTempDir[folderInZip] = x.makeUniqueTempDirName(parentFolder)
		}
		tempDir := origToTempDir[folderInZip]
		contents := data
		items = append(items, scanItem{
			tempFile: tempDir + string(filepath.Separator) + x.makeUniqueJsFileNameFor(posixBase(entry.name)),
			original: zipFile + ZippedFileMarker + entry.name,
			read:     func() ([]byte, error) { return contents, nil },
		})
	}
	return items, nil
}

type engineError struct{ message string }

func (e *engineError) Error() string { return e.message }

// makeUniqueJsFileNameFor keeps the name of a JavaScript file, so that
// retire can detect a library from it, and otherwise returns a new name
// with a .js extension.
func (x *AdvancedExecutor) makeUniqueJsFileNameFor(base string) string {
	ext := nodeExtname(base)
	for _, e := range JSExtensions {
		if ext == e {
			return base
		}
	}
	name := "TMPFILE_" + strconv.Itoa(x.counter) + ".js"
	x.counter++
	return name
}

func (x *AdvancedExecutor) makeUniqueTempDirName(parentFolder string) string {
	name := parentFolder + string(filepath.Separator) + "TMPDIR_" + strconv.Itoa(x.counter)
	x.counter++
	return name
}

func separateTextAndZipFiles(files []string) ([]string, []string, error) {
	var textFiles, zipFiles []string
	for _, file := range files {
		if strings.HasSuffix(strings.ToLower(file), ".js") {
			textFiles = append(textFiles, file)
			continue
		}
		binary, err := isbinaryfile.File(file)
		if err != nil {
			return nil, nil, err
		}
		if !binary {
			textFiles = append(textFiles, file)
			continue
		}
		isZip, err := isZipFile(file)
		if err != nil {
			return nil, nil, err
		}
		if isZip {
			zipFiles = append(zipFiles, file)
		}
	}
	return textFiles, zipFiles, nil
}

// isZipFile checks the signature of a zip archive, as the is-zip package
// does.
func isZipFile(file string) (bool, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return false, err
	}
	if len(data) < 4 {
		return false, nil
	}
	return data[0] == 80 && data[1] == 75 && (data[2] == 3 || data[2] == 5 || data[2] == 7) &&
		(data[3] == 4 || data[3] == 6 || data[3] == 8), nil
}

// nodeExtname returns the extension of a file name as Node's path.extname
// does: from the last '.', or "" when the name has no '.' other than a
// leading one.
func nodeExtname(base string) string {
	i := strings.LastIndex(base, ".")
	if i <= 0 || base == ".." {
		return ""
	}
	return base[i:]
}

// posixDir and posixBase split a zip entry name as Node's path.parse does
// on POSIX systems.
func posixDir(name string) string {
	trimmed := strings.TrimRight(name, "/")
	i := strings.LastIndex(trimmed, "/")
	switch {
	case i < 0:
		return ""
	case i == 0:
		return "/"
	}
	return trimmed[:i]
}

func posixBase(name string) string {
	trimmed := strings.TrimRight(name, "/")
	return trimmed[strings.LastIndex(trimmed, "/")+1:]
}

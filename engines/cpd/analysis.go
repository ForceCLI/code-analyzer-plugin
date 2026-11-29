package cpd

import (
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd"
)

// lexer is CpdLexer: it reads the tokens of a document and records them
// with the factory.  A file that cannot be tokenized gives an error, which
// becomes a processing error of the file.
type lexer interface {
	tokenize(doc *document, tokens *tokenFactory) error
}

// lexError is PMD's LexException: Lexical error in file ... at line L,
// column C: message.
type lexError struct {
	line, column int
	message      string
}

func (e *lexError) Error() string { return e.message }

// blockLocation is CodeLocation of the CPD wrapper: a block of a match.
type blockLocation struct {
	file                                 string
	startLine, startCol, endLine, endCol int
}

// cpdMatch is CpdLanguageRunResults.Match.
type cpdMatch struct {
	numTokensInBlock        int
	numNonemptyLinesInBlock int
	numBlocks               int
	blockLocations          []blockLocation
}

// processingError is the wrapper's ProcessingError.
type processingError struct {
	file    string
	message string
}

// languageRunResults is CpdLanguageRunResults.
type languageRunResults struct {
	matches          []cpdMatch
	processingErrors []processingError
}

// languageRun is the run data of one language (LanguageSpecificRunData).
type languageRun struct {
	cpdLanguage   string
	files         []string
	minimumTokens int
	lexer         lexer
}

// runLanguage is CpdRunner.runLanguage with CpdAnalysis.performAnalysis:
// it collects the files (skipping duplicates when asked), tokenizes them
// in the order of their absolute paths and finds the matches.
// listener receives CPDListener's events.  The files are read and
// tokenized in parallel; their tokens are added in order.
func runLanguage(run languageRun, skipDuplicateFiles bool, listener cpdListener) languageRunResults {
	files := collectFiles(run.files, skipDuplicateFiles)
	var results languageRunResults
	tokens := newTokenSet()
	for i, r := range tokenizeFiles(files, run.lexer) {
		if r.err == nil {
			tokens.addFile(int32(i), r.factory)
			listener.addedFile(1)
			continue
		}
		results.processingErrors = append(results.processingErrors, processingError{file: files[i], message: processingErrorMessage(files[i], r.err)})
	}
	matches := findMatches(tokens, run.minimumTokens, listener.phaseUpdate)
	for _, m := range matches {
		results.matches = append(results.matches, toCpdMatch(m, tokens.entries, files))
	}
	return results
}

// fileResult is the outcome of tokenizing one file.
type fileResult struct {
	factory *tokenFactory
	err     error
}

// tokenizeFiles tokenizes the files with one worker for each processor
// and yields the results in the order of the files.  Two limits bound the
// memory: at most a fixed number of results wait to be consumed, and the
// files being read hold at most readBudget bytes of source together (a
// larger file is read alone), since the syntax tree of a large JavaScript
// file takes many times its size.
func tokenizeFiles(files []string, l lexer) iter.Seq2[int, fileResult] {
	return func(yield func(int, fileResult) bool) {
		workers := runtime.GOMAXPROCS(0)
		results := make([]chan fileResult, len(files))
		for i := range results {
			results[i] = make(chan fileResult, 1)
		}
		window := make(chan struct{}, 8*workers)
		budget := newByteBudget(readBudget)
		next := make(chan int)
		done := make(chan struct{})
		defer close(done)
		go func() {
			defer close(next)
			for i := range files {
				select {
				case window <- struct{}{}:
				case <-done:
					return
				}
				select {
				case next <- i:
				case <-done:
					return
				}
			}
		}()
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := range next {
					size := int64(0)
					if info, err := os.Stat(files[i]); err == nil {
						size = info.Size()
					}
					budget.acquire(size)
					factory := &tokenFactory{}
					err := tokenizeFile(files[i], l, factory)
					budget.release(size)
					results[i] <- fileResult{factory: factory, err: err}
				}
			}()
		}
		defer wg.Wait()
		for i := range files {
			r := <-results[i]
			<-window
			if !yield(i, r) {
				return
			}
		}
	}
}

// readBudget is the number of bytes of source that the workers of
// tokenizeFiles read at the same time.
const readBudget = 16 << 20

// byteBudget is a weighted semaphore of bytes.  A request larger than the
// budget waits until nothing else is held.
type byteBudget struct {
	mu    sync.Mutex
	cond  *sync.Cond
	limit int64
	held  int64
}

func newByteBudget(limit int64) *byteBudget {
	b := &byteBudget{limit: limit}
	b.cond = sync.NewCond(&b.mu)
	return b
}

func (b *byteBudget) acquire(n int64) {
	b.mu.Lock()
	for b.held > 0 && b.held+n > b.limit {
		b.cond.Wait()
	}
	b.held += n
	b.mu.Unlock()
}

func (b *byteBudget) release(n int64) {
	b.mu.Lock()
	b.held -= n
	b.mu.Unlock()
	b.cond.Broadcast()
}

// collectFiles is FileCollector: the files sorted by absolute path as
// Java compares strings.  With skipDuplicateFiles, a file whose name and
// size equal those of a file collected before it is left out, as
// FileCollectionUtil's filter does in the order of the input paths.
func collectFiles(files []string, skipDuplicateFiles bool) []string {
	var collected []string
	seen := map[string]bool{}
	signatures := map[string]bool{}
	for _, f := range files {
		if seen[f] {
			continue
		}
		if skipDuplicateFiles {
			if info, err := os.Stat(f); err == nil && info.Mode().IsRegular() {
				signature := filepath.Base(f) + "_" + strconv.FormatInt(info.Size(), 10)
				if signatures[signature] {
					continue
				}
				signatures[signature] = true
			}
		}
		seen[f] = true
		collected = append(collected, f)
	}
	engineapi.SortStrings(collected)
	return collected
}

func tokenizeFile(file string, lexer lexer, factory *tokenFactory) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	return lexer.tokenize(newDocument(file, pmd.DecodeUTF8(data)), factory)
}

// processingErrorMessage is Report.ProcessingError.getMsg: the simple
// name of the exception's class and its message.
func processingErrorMessage(file string, err error) string {
	switch e := err.(type) {
	case *lexError:
		return fmt.Sprintf("LexException: Lexical error in file '%s' at line %d, column %d: %s", file, e.line, e.column, e.message)
	case *os.PathError:
		return "IOException: " + e.Error()
	case interface{ ProcessingError(file string) string }:
		return e.ProcessingError(file)
	}
	return "Exception: " + err.Error()
}

func toCpdMatch(m *match, code []tokenEntry, files []string) cpdMatch {
	result := cpdMatch{numTokensInBlock: m.tokenCount, numBlocks: len(m.marks)}
	for i, mark := range m.marks {
		begin := code[mark]
		end := code[mark+m.tokenCount-1]
		if i == 0 {
			result.numNonemptyLinesInBlock = int(end.endLine-begin.beginLine) + 1
		}
		result.blockLocations = append(result.blockLocations, blockLocation{
			file:      files[begin.file],
			startLine: int(begin.beginLine),
			startCol:  int(begin.beginColumn),
			endLine:   int(end.endLine),
			endCol:    int(end.endColumn),
		})
	}
	return result
}

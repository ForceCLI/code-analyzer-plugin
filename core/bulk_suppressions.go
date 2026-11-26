package core

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// BulkSuppressionQuotas counts the violations each bulk suppression rule has
// suppressed.  It is shared by all engines of a run so that a rule's limit
// applies across them.  It is safe for concurrent use.
type BulkSuppressionQuotas struct {
	mu     sync.Mutex
	counts map[string]int
}

// NewBulkSuppressionQuotas returns empty quotas.
func NewBulkSuppressionQuotas() *BulkSuppressionQuotas {
	return &BulkSuppressionQuotas{counts: map[string]int{}}
}

// Get returns the count of a quota key, which has the form
// "configPath|ruleIndex|ruleSelector".
func (q *BulkSuppressionQuotas) Get(key string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.counts[key]
}

func (q *BulkSuppressionQuotas) clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.counts = map[string]int{}
}

// BulkSuppressionResult is the outcome of ApplyBulkSuppressions.
type BulkSuppressionResult struct {
	UnsuppressedViolations []*Violation
	SuppressedCount        int
}

var (
	localeCollatorMu sync.Mutex
	localeCollator   = collate.New(language.English)
)

// localeCompare compares strings as JavaScript's String.prototype.localeCompare
// does with the default English locale.
func localeCompare(a, b string) int {
	localeCollatorMu.Lock()
	defer localeCollatorMu.Unlock()
	return localeCollator.CompareString(a, b)
}

// ApplyBulkSuppressions suppresses the violations that the bulk suppression
// rules of their files select, counting each suppression against the rule's
// limit in quotas.  The violations are processed, and the unsuppressed ones
// returned, sorted by file and then start line.  Relative paths in the rules
// are resolved against workspaceRoot.
func ApplyBulkSuppressions(violations []*Violation, bulkConfig []BulkSuppressionEntry, quotas *BulkSuppressionQuotas, workspaceRoot string) BulkSuppressionResult {
	if len(bulkConfig) == 0 {
		return BulkSuppressionResult{UnsuppressedViolations: violations}
	}
	sorted := append([]*Violation{}, violations...)
	sort.SliceStable(sorted, func(i, j int) bool {
		fileA, fileB := sorted[i].PrimaryLocation().File(), sorted[j].PrimaryLocation().File()
		if fileA != fileB {
			return localeCompare(fileA, fileB) < 0
		}
		return lineOrZero(sorted[i].PrimaryLocation().StartLine()) < lineOrZero(sorted[j].PrimaryLocation().StartLine())
	})

	quotas.mu.Lock()
	defer quotas.mu.Unlock()
	unsuppressed := []*Violation{}
	suppressedCount := 0
	for _, violation := range sorted {
		file := violation.PrimaryLocation().File()
		if file == "" {
			unsuppressed = append(unsuppressed, violation)
			continue
		}
		suppressed := false
		for _, entry := range bulkConfig {
			if !doesFileMatchConfigPath(file, entry.Path, workspaceRoot) {
				continue
			}
			for ruleIndex, rule := range entry.Rules {
				if shouldBulkSuppress(violation, rule, quotas.counts, entry.Path, ruleIndex) {
					suppressed = true
					break
				}
			}
			if suppressed {
				break
			}
		}
		if suppressed {
			suppressedCount++
		} else {
			unsuppressed = append(unsuppressed, violation)
		}
	}
	return BulkSuppressionResult{UnsuppressedViolations: unsuppressed, SuppressedCount: suppressedCount}
}

func lineOrZero(line *int) int {
	if line == nil {
		return 0
	}
	return *line
}

// doesFileMatchConfigPath reports whether a file is the configured path or
// lies in the configured folder.
func doesFileMatchConfigPath(violationFile, configPath, workspaceRoot string) bool {
	absoluteConfigPath := configPath
	if !filepath.IsAbs(configPath) {
		absoluteConfigPath = filepath.Join(workspaceRoot, configPath)
	}
	file := filepath.ToSlash(filepath.Clean(violationFile))
	config := filepath.ToSlash(filepath.Clean(absoluteConfigPath))
	file = strings.ReplaceAll(file, `\`, "/")
	config = strings.ReplaceAll(config, `\`, "/")
	if file == config {
		return true
	}
	if !strings.HasSuffix(config, "/") {
		config += "/"
	}
	return strings.HasPrefix(file, config)
}

func shouldBulkSuppress(violation *Violation, rule BulkSuppressionRule, counts map[string]int, configPath string, ruleIndex int) bool {
	if !bulkRuleMatches(violation, rule.RuleSelector) {
		return false
	}
	quotaKey := fmt.Sprintf("%s|%d|%s", configPath, ruleIndex, rule.RuleSelector)
	currentCount := counts[quotaKey]
	if rule.MaxSuppressedViolations == nil || float64(currentCount) < *rule.MaxSuppressedViolations {
		counts[quotaKey] = currentCount + 1
		return true
	}
	return false
}

func bulkRuleMatches(violation *Violation, ruleSelector string) bool {
	selector, err := ToSelector(ruleSelector)
	if err != nil {
		return false
	}
	return violationMatchesSelector(selector, violation)
}

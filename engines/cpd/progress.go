package cpd

import (
	"slices"
	"strconv"
)

// cpdListener is CPDListener.
type cpdListener interface {
	addedFile(fileCount int)
	phaseUpdate(phase int)
}

// progressReporter is the wrapper's ProgressReporter: the progress of the
// run over all languages, each weighted by its number of files, in Java's
// float arithmetic.  report receives each value the wrapper prints after
// "[Progress]", as JavaScript's parseFloat reads it.
type progressReporter struct {
	// languages are the keys of the wrapper's HashMap in its iteration
	// order, which decides the order of the float additions.
	languages    []string
	weight       map[string]float32
	progress     map[string]float32
	lastReported float32
	report       func(percent float64)
}

// newProgressReporter is ProgressReporter.initialize.  languages and
// fileCounts are in the order of the run data.
func newProgressReporter(languages []string, fileCounts []int, report func(float64)) *progressReporter {
	r := &progressReporter{languages: javaHashMapOrder(languages), weight: map[string]float32{},
		progress: map[string]float32{}, report: report}
	total := 0
	for _, n := range fileCounts {
		total += n
	}
	for i, language := range languages {
		r.weight[language] = float32(fileCounts[i]) / float32(total)
		r.progress[language] = 0
	}
	return r
}

func (r *progressReporter) updateProgressForLanguage(language string, percent float32) {
	r.progress[language] = percent
}

func (r *progressReporter) reportOverallProgress() {
	var current float32
	for _, language := range r.languages {
		current += r.progress[language] * r.weight[language]
	}
	if current >= r.lastReported+1 {
		r.report(javaFloatAsJSNumber(current))
		r.lastReported = current
	}
}

// languageListener is CpdLanguageRunListener.
type languageListener struct {
	reporter      *progressReporter
	language      string
	totalNumFiles int
	numFilesAdded int
	currentPhase  int
}

func (l *languageListener) addedFile(fileCount int) {
	l.numFilesAdded += fileCount
	l.update()
}

func (l *languageListener) phaseUpdate(phase int) {
	l.currentPhase = phase
	l.update()
}

func (l *languageListener) update() {
	var percent float32
	if l.currentPhase == phaseInit {
		percent = 25 * min(float32(l.numFilesAdded)/float32(l.totalNumFiles), 1)
	} else {
		percent = 100 * (float32(l.currentPhase) / phaseDone)
	}
	l.reporter.updateProgressForLanguage(l.language, percent)
	l.reporter.reportOverallProgress()
}

// javaFloatAsJSNumber is the number that parseFloat gives for Java's
// Float.toString of f.
func javaFloatAsJSNumber(f float32) float64 {
	v, _ := strconv.ParseFloat(strconv.FormatFloat(float64(f), 'g', -1, 32), 64)
	return v
}

// javaStringHash is String.hashCode.
func javaStringHash(s string) int32 {
	var h int32
	for _, r := range s {
		if r >= 0x10000 {
			r -= 0x10000
			h = 31*h + int32(0xD800+(r>>10))
			h = 31*h + int32(0xDC00+(r&0x3FF))
			continue
		}
		h = 31*h + int32(r)
	}
	return h
}

// javaHashMapOrder returns the keys in the iteration order of a Java
// HashMap of the default capacity (16) into which they were put in the
// given order.  The maps of the wrapper hold at most six languages, so
// the table is never resized.
func javaHashMapOrder(keys []string) []string {
	bucket := func(k string) int {
		h := uint32(javaStringHash(k))
		return int((h ^ (h >> 16)) & 15)
	}
	ordered := append([]string{}, keys...)
	slices.SortStableFunc(ordered, func(a, b string) int { return bucket(a) - bucket(b) })
	return ordered
}

package engineapi

import "fmt"

// SeverityLevel is the severity of a rule: 1 is the most severe.
type SeverityLevel int

const (
	SeverityCritical SeverityLevel = 1
	SeverityHigh     SeverityLevel = 2
	SeverityModerate SeverityLevel = 3
	SeverityLow      SeverityLevel = 4
	SeverityInfo     SeverityLevel = 5
)

var severityNames = []string{"", "Critical", "High", "Moderate", "Low", "Info"}

// String returns the name of the level, such as "Moderate".
func (s SeverityLevel) String() string {
	if s >= 1 && int(s) < len(severityNames) {
		return severityNames[s]
	}
	return fmt.Sprintf("%d", int(s))
}

// SeverityLevelNamed returns the level with the given name, such as
// "High".  The name is matched exactly.
func SeverityLevelNamed(name string) (SeverityLevel, bool) {
	for i, n := range severityNames {
		if i > 0 && n == name {
			return SeverityLevel(i), true
		}
	}
	return 0, false
}

// RuleDescription describes one rule of an engine.
type RuleDescription struct {
	Name          string
	SeverityLevel SeverityLevel
	// Tags are used in rule selection.  See the Tag constants.
	Tags         []string
	Description  string
	ResourceURLs []string
}

// Common tags.
const (
	TagRecommended = "Recommended"
	TagCustom      = "Custom"

	TagBestPractices = "BestPractices"
	TagCodeStyle     = "CodeStyle"
	TagDesign        = "Design"
	TagDocumentation = "Documentation"
	TagErrorProne    = "ErrorProne"
	TagSecurity      = "Security"
	TagPerformance   = "Performance"

	TagApex        = "Apex"
	TagCSS         = "CSS"
	TagHTML        = "HTML"
	TagJavaScript  = "JavaScript"
	TagTypeScript  = "TypeScript"
	TagVisualforce = "Visualforce"
	TagXML         = "XML"
)

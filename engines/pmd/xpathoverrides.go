package pmd

import "strings"

// xpathOverride replaces the expression of a vendored XPath rule where the
// expression has an upstream bug (PORT_NOTES.md, "Upstream bugs not
// reproduced"). The vendored rulesets stay as generate/vendor-rulesets.sh
// copies them; the replacement applies only while the vendored expression
// is still Original, so a refreshed ruleset with another expression is
// run as it is (and TestXPathOverrides_apply_to_the_vendored_rules fails).
type xpathOverride struct {
	Language, Rule string
	Original       string
	Replacement    string
}

// xpathOverrides are the replaced expressions, all of them.
var xpathOverrides = []xpathOverride{
	{
		// Bug 36: HTML attribute names do not depend on case; PMD keeps
		// them as written, so @style misses STYLE="...".
		Language:    "html",
		Rule:        "AvoidInlineStyles",
		Original:    `//*[@style]`,
		Replacement: `//*[@*[lower-case(local-name()) = 'style']]`,
	},
	{
		// Bug 28: the expression selects an assignment with a global
		// name on either side; the rule is about the assigned name.
		Language:    "ecmascript",
		Rule:        "GlobalVariable",
		Original:    `//Assignment[Name/@GlobalName = true()]`,
		Replacement: `//Assignment[*[1][self::Name]/@GlobalName = true()]`,
	},
	{
		// Bug 29: comments are nodes of PMD's JavaScript tree; a
		// comment after a return is not unreachable code.
		Language: "ecmascript",
		Rule:     "UnreachableCode",
		Original: `//ReturnStatement[following-sibling::node()]
|
    //ContinueStatement[following-sibling::node()]
|
    //BreakStatement[following-sibling::node()]
|
    //ThrowStatement[following-sibling::node()]`,
		Replacement: `//ReturnStatement[following-sibling::*[not(self::Comment)]]
|
    //ContinueStatement[following-sibling::*[not(self::Comment)]]
|
    //BreakStatement[following-sibling::*[not(self::Comment)]]
|
    //ThrowStatement[following-sibling::*[not(self::Comment)]]`,
	},
}

// ruleXPath returns the expression the port evaluates for an XPath rule:
// the vendored expression, or its replacement from xpathOverrides.
func ruleXPath(def *ruleDef) string {
	for _, o := range xpathOverrides {
		if o.Language == def.Language && o.Rule == def.Name && strings.TrimSpace(def.XPath) == strings.TrimSpace(o.Original) {
			return o.Replacement
		}
	}
	return def.XPath
}

// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// This file is a port of the parts of axe-core 4.12.1 that
// jsx-a11y/autocomplete-valid runs (the autocomplete data, sanitize,
// isValidAutocomplete and the autocomplete-valid check), so it is under
// axe-core's license, the Mozilla Public License 2.0
// (licenses/LICENSE-axe-core), unlike the rest of this repository.

package jsxa11y

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
)

// The autocomplete data and check of axe-core 4.12.1 (isValidAutocomplete
// with the options of its autocomplete-valid check), which
// autocomplete-valid runs through axe-core's runVirtualRule.
var (
	autocompleteStateTerms      = []string{"none", "false", "true", "disabled", "enabled", "undefined", "null", "xoff", "xon", "on", "off"}
	autocompleteIgnoredValues   = []string{"text", "pronouns", "gender", "message", "content"}
	autocompleteStandaloneTerms = []string{"name", "honorific-prefix", "given-name", "additional-name", "family-name", "honorific-suffix", "nickname", "username", "new-password", "current-password", "organization-title", "organization", "street-address", "address-line1", "address-line2", "address-line3", "address-level4", "address-level3", "address-level2", "address-level1", "country", "country-name", "postal-code", "cc-name", "cc-given-name", "cc-additional-name", "cc-family-name", "cc-number", "cc-exp", "cc-exp-month", "cc-exp-year", "cc-csc", "cc-type", "transaction-currency", "transaction-amount", "language", "bday", "bday-day", "bday-month", "bday-year", "sex", "url", "photo", "one-time-code"}
	autocompleteQualifiers      = []string{"home", "work", "mobile", "fax", "pager"}
	autocompleteQualifiedTerms  = []string{"tel", "tel-country-code", "tel-national", "tel-area-code", "tel-local", "tel-local-prefix", "tel-local-suffix", "tel-extension", "email", "impp"}
	autocompleteLocations       = []string{"billing", "shipping"}
	axeValidInputTypes          = []string{"hidden", "text", "search", "tel", "url", "email", "password", "date", "month", "week", "time", "datetime-local", "number", "range", "color", "checkbox", "radio", "file", "submit", "image", "reset", "button"}
	axeSpaces                   = regexp.MustCompile(`[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]{2,}`)
)

// isValidAutocomplete ports axe-core's isValidAutocomplete; the second
// result is false where it returns undefined (an ignored value).
func isValidAutocomplete(value string) (bool, bool) {
	value = jsvalue.Trim(strings.ToLower(value))
	if value == "" || contains(autocompleteStateTerms, value) {
		return true, true
	}
	terms := jsSpacePattern.Split(value, -1)
	if terms[len(terms)-1] == "webauthn" {
		terms = terms[:len(terms)-1]
		if len(terms) == 0 {
			return false, true
		}
	}
	standalone := autocompleteStandaloneTerms
	if len(terms[0]) > 8 && strings.HasPrefix(terms[0], "section-") {
		terms = terms[1:]
	}
	if len(terms) > 0 && contains(autocompleteLocations, terms[0]) {
		terms = terms[1:]
	}
	if len(terms) > 0 && contains(autocompleteQualifiers, terms[0]) {
		terms = terms[1:]
		standalone = nil
	}
	if len(terms) != 1 {
		return false, true
	}
	purpose := terms[0]
	if contains(autocompleteIgnoredValues, purpose) {
		return false, false
	}
	return contains(standalone, purpose) || contains(autocompleteQualifiedTerms, purpose), true
}

// axeSanitize is axe-core's sanitize.
func axeSanitize(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, " ", " ")
	return jsvalue.Trim(axeSpaces.ReplaceAllString(s, " "))
}

// autocompleteViolates reports whether axe-core's autocomplete-valid rule
// reports an <input> with the autocomplete and type attributes.
func autocompleteViolates(autocomplete string, typ any) bool {
	if axeSanitize(autocomplete) == "" {
		return false
	}
	inputType := ""
	if jsxastutils.Truthy(typ) {
		// axe-core calls toLowerCase on the type, which throws for values
		// that are not strings (type="true" or a number); this port
		// converts them to strings.
		inputType = strings.ToLower(jsxastutils.ToString(typ))
	}
	if !contains(axeValidInputTypes, inputType) {
		inputType = "text"
	}
	switch inputType {
	case "submit", "reset", "button", "hidden":
		return false
	}
	valid, defined := isValidAutocomplete(autocomplete)
	return defined && !valid
}

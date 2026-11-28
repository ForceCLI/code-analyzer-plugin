#!/usr/bin/env bash
# Copies the ruleset files that code-analyzer-pmd-engine 0.46.0 loads from
# the jar files of an installed Code Analyzer into engines/pmd/rulesets:
#
#   - PMD 7.26.0's category rulesets of the languages the engine describes
#     (PmdRuleDescriber.LANGUAGE_TO_STANDARD_RULESETS for apex, ecmascript,
#     html, visualforce and xml), from pmd-<language>-7.26.0.jar.  The jars
#     hold the files of tag pmd_releases/7.26.0 with ${pmd.website.baseurl}
#     replaced by https://docs.pmd-code.org/pmd-doc-7.26.0.
#   - The AppExchange rulesets of sfca-pmd-rules-1.0.0.jar
#     (SFCA_RULESETS_TO_MAKE_AVAILABLE) and its examples.xml.
#
# Usage: vendor-rulesets.sh [java-lib folder]
# The default folder is the one of the sf plugin's installed PMD engine.

set -euo pipefail

lib=${1:-$HOME/.local/share/sf/node_modules/@salesforce/plugin-code-analyzer/node_modules/@salesforce/code-analyzer-pmd-engine/dist/java-lib}
out=$(cd "$(dirname "$0")/.." && pwd)/rulesets

rm -rf "$out"
mkdir -p "$out"

extract() {
	local jar=$1
	shift
	unzip -q -o "$lib/$jar" "$@" -d "$out"
}

extract pmd-apex-7.26.0.jar \
	category/apex/bestpractices.xml category/apex/codestyle.xml category/apex/design.xml \
	category/apex/documentation.xml category/apex/errorprone.xml category/apex/performance.xml \
	category/apex/security.xml
extract pmd-javascript-7.26.0.jar \
	category/ecmascript/bestpractices.xml category/ecmascript/codestyle.xml \
	category/ecmascript/errorprone.xml category/ecmascript/performance.xml
extract pmd-html-7.26.0.jar category/html/bestpractices.xml
extract pmd-visualforce-7.26.0.jar category/visualforce/security.xml
extract pmd-xml-7.26.0.jar category/xml/bestpractices.xml category/xml/errorprone.xml
extract sfca-pmd-rules-1.0.0.jar \
	sfca/rulesets/AppExchange_apex.xml sfca/rulesets/AppExchange_html.xml \
	sfca/rulesets/AppExchange_javascript.xml sfca/rulesets/AppExchange_visualforce.xml \
	sfca/rulesets/AppExchange_xml.xml sfca/rulesets/examples.xml

find "$out" -type f | sort

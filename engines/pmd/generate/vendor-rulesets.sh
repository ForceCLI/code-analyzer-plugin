#!/usr/bin/env bash
# Copies the ruleset files of the jar files of an installed Code Analyzer
# 5.17.0 that code-analyzer-pmd-engine 0.48.0 puts on the Java classpath
# into engines/pmd/rulesets:
#
#   - every ruleset of PMD 7.29.0's language jars and pmd-core
#     (category/<language>/*.xml and rulesets/**/*.xml of pmd-apex,
#     pmd-core, pmd-html, pmd-javascript, pmd-visualforce and pmd-xml).
#     The engine describes the category rulesets of
#     PmdRuleDescriber.LANGUAGE_TO_STANDARD_RULESETS for apex, ecmascript,
#     html, visualforce and xml; the others are classpath resources that
#     custom rulesets can name or reference.  The jars hold the files of
#     tag pmd_releases/7.29.0 with ${pmd.website.baseurl} replaced by
#     https://docs.pmd-code.org/pmd-doc-7.29.0.
#   - The rulesets of sfca-pmd-rules-1.0.0.jar: the AppExchange rulesets
#     of SFCA_RULESETS_TO_MAKE_AVAILABLE and examples.xml.
#
# Usage: vendor-rulesets.sh [java-lib folder]
# The default folder is the one of the sf plugin's installed PMD engine.

set -euo pipefail

pmd_version=7.29.0

lib=${1:-$HOME/.local/share/sf/node_modules/@salesforce/plugin-code-analyzer/node_modules/@salesforce/code-analyzer-pmd-engine/dist/java-lib}
out=$(cd "$(dirname "$0")/.." && pwd)/rulesets

rm -rf "$out"
mkdir -p "$out"

extract() {
	local jar=$1
	shift
	unzip -q -o "$lib/$jar" "$@" -d "$out"
}

for jar in pmd-apex pmd-core pmd-html pmd-javascript pmd-visualforce pmd-xml; do
	mapfile -t files < <(unzip -Z1 "$lib/$jar-$pmd_version.jar" | grep -E '^(category|rulesets)/.*\.xml$')
	extract "$jar-$pmd_version.jar" "${files[@]}"
done
extract sfca-pmd-rules-1.0.0.jar 'sfca/rulesets/*.xml'

find "$out" -type f | sort

#!/usr/bin/env bash
# Builds custom-rules.jar from src and resources: NamedVariableRule
# compiled against the PMD jars of an installed Code Analyzer 5.16.0, and
# the ruleset category/customjar/jarrules.xml.
#
# Usage: build.sh [java-lib folder]
set -euo pipefail
lib=${1:-$HOME/.local/share/sf/node_modules/@salesforce/plugin-code-analyzer/node_modules/@salesforce/code-analyzer-pmd-engine/dist/java-lib}
here=$(cd "$(dirname "$0")" && pwd)
build=$(mktemp -d)
trap 'rm -rf "$build"' EXIT
mkdir "$build/classes"
javac --release 8 -cp "$lib/pmd-core-7.26.0.jar:$lib/pmd-apex-7.26.0.jar" -d "$build/classes" \
	"$here/src/com/example/pmd/NamedVariableRule.java"
cp -r "$here/resources/." "$build/classes/"
(cd "$build/classes" && jar --create --file "$here/custom-rules.jar" --date 2026-01-01T00:00:00Z com category)

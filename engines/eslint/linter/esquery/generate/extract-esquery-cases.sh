#!/usr/bin/env bash
# Extracts the cases of esquery 1.7.0's tests (tests/*.js of
# https://github.com/estools/esquery at tag v1.7.0) for the Go port's
# table tests: every esquery(ast, selector) and esquery.match call with the
# paths of the nodes it returns, and every esquery.parse call with the
# selector tree or error. The tests' fixtures parse their code with
# esprima; the harness parses it with espree instead, and the Go test
# parses the same code with skyfire.
#
# Usage: extract-esquery-cases.sh <esquery source checkout> <node_modules folder>
# The node_modules folder must hold esquery 1.7.0 and espree.
set -eu
src=$(cd "$1" && pwd)
export NM=$(cd "$2" && pwd)
here=$(cd "$(dirname "$0")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/tests" "$work/node_modules/esprima"
cp -r "$src"/tests/* "$work/tests/"
echo '{"type":"module"}' > "$work/package.json"
echo '{"name":"esprima","main":"index.cjs"}' > "$work/node_modules/esprima/package.json"
cp "$here/harness/esprima.cjs" "$work/node_modules/esprima/index.cjs"
cp "$here/harness/esquery.js" "$work/esquery.js"
cp "$here/harness/run.mjs" "$work/run.mjs"
cd "$work"
node run.mjs "$here/../testdata/esquery_cases.json"

#!/bin/sh
# Builds babel-plugin-react-compiler from facebook/react at the commit that
# eslint-plugin-react-hooks 7.1.1 was built from (its npm gitHead), for use
# as a recording tool by record-compiler-ir.js and
# extract-react-compiler-cases.js. The build is not part of the port and is
# not committed.
#
# The script exports the commit from an existing clone of facebook/react
# with git archive into <work folder>, so the clone is only read: nothing is
# installed or built inside it. It then installs the compiler workspace's
# dependencies with yarn 1.22.17 (--frozen-lockfile, --ignore-scripts) and
# builds the package with its own build script (tsup), which writes
# <work folder>/compiler/packages/babel-plugin-react-compiler/dist/index.js.
# The install needs network access and about 500 MB of disk.
#
# dist/index.js exports the Babel plugin (default), parsePluginOptions,
# validateEnvironmentConfig, parseConfigPragmaForTests, LintRules,
# printFunctionWithOutlined, printReactiveFunctionWithOutlined and the error
# classes. It keeps @babel/types external; the recording scripts make it
# load the @babel/types of code analyzer's node_modules folder (7.29.7), the
# version next to the @babel/core that the installed plugin uses.
#
# The compiler fixtures that the recorders read are in
# <work folder>/compiler/packages/babel-plugin-react-compiler/src/__tests__/fixtures/compiler,
# and the plugin's own tests in <work folder>/packages/eslint-plugin-react-hooks/__tests__
# and <work folder>/compiler/packages/eslint-plugin-react-compiler/__tests__.
#
# Usage:
#   sh build-react-compiler.sh <facebook/react clone> <work folder>
#
# <work folder> must not exist or be empty. When yarn is managed by asdf,
# ASDF_YARN_VERSION selects yarn 1.22.17.

set -eu

COMMIT=1ddff43c41147b880c22eb363e07aade5a71c5d9

if [ $# -ne 2 ]; then
	echo "usage: sh build-react-compiler.sh <facebook/react clone> <work folder>" >&2
	exit 2
fi
REACT=$1
WORK=$2

if [ -d "$WORK" ] && [ -n "$(ls -A "$WORK")" ]; then
	echo "$WORK is not empty" >&2
	exit 1
fi
mkdir -p "$WORK"

git -C "$REACT" archive "$COMMIT" \
	compiler packages/eslint-plugin-react-hooks package.json yarn.lock |
	tar -x -C "$WORK"

cd "$WORK/compiler"
ASDF_YARN_VERSION=1.22.17 yarn install --frozen-lockfile --ignore-scripts
cd packages/babel-plugin-react-compiler
ASDF_YARN_VERSION=1.22.17 yarn build
ls -l "$WORK/compiler/packages/babel-plugin-react-compiler/dist/index.js"

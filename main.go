// code-analyzer is a plugin for the sf-compatible mode of the force CLI.
// It provides the "code-analyzer" commands, which analyze source code with
// a selection of rules from several engines.
package main

import (
	"os"

	"github.com/ForceCLI/force/sfplugin"

	"github.com/ForceCLI/code-analyzer-plugin/cmd"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/apexguru"
	"github.com/ForceCLI/code-analyzer-plugin/engines/cpd"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint"
	"github.com/ForceCLI/code-analyzer-plugin/engines/flow"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex"
	"github.com/ForceCLI/code-analyzer-plugin/engines/retirejs"
	"github.com/ForceCLI/code-analyzer-plugin/engines/sfge"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle"
)

// enginePlugins returns the engine plugins in the order code analyzer 5.16
// reports its engines.  Upstream adds the plugins concurrently and records
// each engine when its asynchronous setup finishes, so engines that check
// for Java or Python (flow, sfge) come after the others:
// retire-js, regex, uibundle, eslint, apexguru, flow, pmd, cpd, sfge.  The
// core of this port adds plugins one at a time in the order given here.
// The ESLint, PMD and CPD engines run only the rules that have a Go
// implementation.
func enginePlugins(orgs apexguru.OrgProvider) []engineapi.EnginePlugin {
	return []engineapi.EnginePlugin{
		retirejs.NewPlugin(),
		regex.NewPlugin(),
		uibundle.NewPlugin(),
		eslint.NewPlugin(),
		apexguru.NewPlugin(orgs),
		flow.NewPlugin(),
		pmd.NewPlugin(),
		cpd.NewPlugin(),
		sfge.NewPlugin(),
	}
}

func main() {
	cmd.EnginePlugins = enginePlugins
	sfplugin.Main(cmd.Manifest(), func(args []string) int {
		return cmd.Run(args, os.Stdout, os.Stderr)
	})
}

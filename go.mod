module github.com/ForceCLI/code-analyzer-plugin

go 1.26.2

require (
	github.com/ForceCLI/force v1.19.0
	github.com/antlr4-go/antlr/v4 v4.13.1
	github.com/bmatcuk/doublestar/v4 v4.10.7
	github.com/dlclark/regexp2 v1.11.5
	github.com/knroy/go-xml/v2 v2.3.1
	github.com/octoberswimmer/apexfmt v0.71.0
	github.com/octoberswimmer/skyfire v0.7.0
	github.com/rivo/uniseg v0.4.7
	golang.org/x/term v0.48.0
	golang.org/x/text v0.44.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/inconshreveable/mousetrap v1.1.0 // indirect
	github.com/sirupsen/logrus v1.9.3 // indirect
	github.com/spf13/cobra v1.8.1 // indirect
	github.com/spf13/pflag v1.0.5 // indirect
	golang.org/x/exp v0.0.0-20250103183323-7d7fa50e5329 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

replace github.com/knroy/go-xml/v2 => github.com/cwarden/go-xml/v2 v2.3.1-typedvalue.1

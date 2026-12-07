module github.com/ForceCLI/code-analyzer-plugin

go 1.26.2

require (
	github.com/ForceCLI/force v1.19.0
	github.com/antlr4-go/antlr/v4 v4.13.1
	github.com/bmatcuk/doublestar/v4 v4.10.7
	github.com/dlclark/regexp2 v1.11.5
	github.com/knroy/go-xml/v2 v2.3.1
	github.com/microsoft/typescript-go v0.7.0-tsapi.1
	github.com/octoberswimmer/apexfmt v0.72.0
	github.com/octoberswimmer/skyfire v0.10.0
	github.com/rivo/uniseg v0.4.7
	golang.org/x/term v0.48.0
	golang.org/x/text v0.44.0
	gopkg.in/yaml.v3 v3.0.1
)

require (
	github.com/go-json-experiment/json v0.0.0-20260623181947-01eb4420fa68 // indirect
	github.com/klauspost/cpuid/v2 v2.2.10 // indirect
	github.com/zeebo/xxh3 v1.1.0 // indirect
	golang.org/x/exp v0.0.0-20250103183323-7d7fa50e5329 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

replace github.com/knroy/go-xml/v2 => github.com/cwarden/go-xml/v2 v2.3.1-typedvalue.2

replace github.com/microsoft/typescript-go => github.com/cwarden/TypeScript/tsc v0.7.0-tsapi.4

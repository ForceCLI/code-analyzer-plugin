# Third-Party Notices

This plugin is a Go port of the following projects. The ported code keeps
the license of the project it was ported from.

| Project | Version | License | Copyright | Ported into |
|---|---|---|---|---|
| [code-analyzer](https://github.com/forcedotcom/code-analyzer) (`@salesforce/plugin-code-analyzer`) | 5.16.0 | BSD-3-Clause ([text](licenses/LICENSE-code-analyzer)) | Salesforce.com, Inc. | `cmd/` |
| [code-analyzer-core](https://github.com/forcedotcom/code-analyzer-core): core, engine-api, regex, retire-js, ApexGuru, Flow (including Flow Scanner), uibundle and SFGE engine adapters | commit `e2ac4f9` | BSD-3-Clause ([text](licenses/LICENSE-code-analyzer-core)) | Salesforce.com, Inc. | `core/`, `engineapi/`, `engines/` |
| [retire.js](https://github.com/RetireJS/retire.js) (`retire`), matching logic and the vulnerability repository bundled with the retire-js engine | 5.4.3 | Apache-2.0 ([text](licenses/LICENSE-retire.md)) | Erlend Oftedal and contributors | `engines/retirejs/` |
| [isbinaryfile](https://github.com/gjtorikian/isBinaryFile) | 5.0.7 | MIT | Garen J. Torikian | `engines/regex/isbinaryfile/`, `core/` |
| [js-yaml](https://github.com/nodeca/js-yaml) (dump) | 4.1 | MIT | Vitaly Puzrin | `cmd/internal/jsyaml/` |
| [@oclif/table](https://github.com/oclif/table) | 0.5.8 | MIT | Salesforce.com | `cmd/` |
| [@oclif/core](https://github.com/oclif/core) (flag parsing, help, spinner) | 4 | MIT | Salesforce.com | `cmd/` |
| [wrap-ansi](https://github.com/chalk/wrap-ansi), [string-width](https://github.com/sindresorhus/string-width), [strip-ansi](https://github.com/chalk/strip-ansi), [indent-string](https://github.com/sindresorhus/indent-string) | versions used by @oclif/core 4 and @oclif/table 0.5.8 | MIT | Sindre Sorhus | `cmd/internal/termtext/` |
| [ansis](https://github.com/webdiscus/ansis) (color detection and escape codes) | 4 | ISC | webdiscus | `cmd/` |
| [csv-stringify](https://github.com/adaltas/node-csv) (quoting rules) | 6 | MIT | Adaltas | `core/` |
| [xmlbuilder](https://github.com/oozcitak/xmlbuilder-js) (output format) | 15 | MIT | Ozgur Ozcitak | `core/` |
| [minimatch](https://github.com/isaacs/minimatch) (glob semantics) | 10 | ISC | Isaac Z. Schlueter and Contributors | `engineapi/` |
| [@jridgewell/sourcemap-codec](https://github.com/jridgewell/sourcemaps), [@jridgewell/trace-mapping](https://github.com/jridgewell/sourcemaps) | 1.5, 0.3 | MIT | Justin Ridgewell | `engines/uibundle/` |

The MIT and ISC licenses require that the copyright notice above and the
permission notice of the license accompany copies of the software. The MIT
permission notice:

> Permission is hereby granted, free of charge, to any person obtaining a copy
> of this software and associated documentation files (the "Software"), to deal
> in the Software without restriction, including without limitation the rights
> to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
> copies of the Software, and to permit persons to whom the Software is
> furnished to do so, subject to the following conditions:
>
> The above copyright notice and this permission notice shall be included in
> all copies or substantial portions of the Software.
>
> THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
> IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
> FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
> AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
> LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
> OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
> SOFTWARE.

The ISC permission notice:

> Permission to use, copy, modify, and/or distribute this software for any
> purpose with or without fee is hereby granted, provided that the above
> copyright notice and this permission notice appear in all copies.
>
> THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
> WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
> MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
> ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
> WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
> ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
> OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.

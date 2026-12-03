# CPD Engine Port Notes

Port of the `cpd` engine of code-analyzer-pmd-engine 0.48.0
(code-analyzer-core `d8ede21`, `packages/code-analyzer-pmd-engine`):
the TypeScript adapter (`src/cpd-engine.ts`, `src/cpd-wrapper.ts`, the
CPD parts of `src/config.ts`, `src/messages.ts`, `src/utils.ts`), the Java
wrapper (`pmd-cpd-wrappers/src/main/java/com/salesforce/sfca/cpdwrapper`,
`ProgressReporter`, `CodeLocation`, `ProcessingError`) and the parts of PMD
7.29.0 that the wrapper runs (`pmd_releases/7.29.0`): `CpdAnalysis`,
`Tokens`, `TokenEntry`, `MatchAlgorithm`, `MatchCollector`, `Match`, `Mark`,
`BaseTokenFilter`, `FileCollector`'s order and duplicate filter, and the
CPD lexers of Apex, ECMAScript, TypeScript, HTML, XML and Visualforce. No
Java runs.

## Checklist

- [x] Configuration (`config.go`): `java_command` (validated as upstream
      validates it before running it, not used), hidden `rule_languages`,
      `file_extensions`, `minimum_tokens`, `skip_duplicate_files`, with
      upstream's defaults, validation order and messages
- [x] Rules (`engine.go`): one `DetectCopyPasteFor<Language>` rule per
      selected language with files, severity Info, tags `Recommended` (Apex,
      JavaScript, TypeScript, Visualforce), `Design` and the language
- [x] Runs: files of each language by extension, CPD per language with its
      minimum, the languages of the results in the order of the wrapper's
      `HashMap`, one violation per match with a location per block,
      processing errors as Error log events, progress events with the
      values upstream emits
- [x] CPD (`cpd.go`, `analysis.go`): token ids, the rolling hash and its
      groups, `MatchCollector`'s pair checks, containment and grouping,
      the order of matches, end tokens, line counts; files sorted by
      absolute path; `skip_duplicate_files`; a file that fails leaves no
      tokens or image ids
- [x] Apex lexer (`lexer_apex.go`): apexfmt's ANTLR lexer, corrected to
      apex-parser 5.3.0's tokens
- [x] HTML lexer (`lexer_html.go`): the pmd engine's HTML tree
- [x] XML lexer (`lexer_xml.go`): a port of the rules and modes of
      `XMLLexer.g4` and of the ANTLR runtime's matching and error message
- [x] JavaScript lexer (`lexer_ecmascript.go`) and TypeScript lexer
      (`lexer_typescript.go`): skyfire's tokens adapted to the token
      boundaries of Ecmascript5.jj and TypeScriptLexer.g4
- [x] Visualforce lexer (`lexer_visualforce.go`): the pmd engine's port of
      the Visualforce token manager (`engines/pmd/vf`) and of
      `JavaEscapeTranslator`
- [x] Tests: upstream's `cpd-engine.test.ts` and the CPD tests of
      `plugin.test.ts`; PMD's CPD lexer tests; the lexer rules and the
      upstream bugs; a workspace compared with sf's results
- [x] Parity with sf on ten projects and the test workspaces (see
      "Parity")

## Structure

| Upstream | Go |
|---|---|
| `PmdCpdEnginesPlugin` (the cpd half) | `plugin.go` |
| `CpdEngine`, `WorkspaceLiaison`, `createRuleForLanguage`, `toViolation` | `engine.go` |
| `CpdEngineConfig`, `CpdConfigValueExtractor`, `CPD_ENGINE_CONFIG_DESCRIPTION` | `config.go` (the shared fields through `engines/pmd/exports.go`) |
| `CpdRunner`, `CpdLanguageRunListener`, `ProgressReporter` | `engine.go` (`runCPD`), `progress.go` |
| `CpdAnalysis`, `SourceManager`, `FileCollector`, `FileCollectionUtil` | `analysis.go` |
| `Tokens`, `TokenEntry`, `TokenFactory`, `MatchAlgorithm`, `MatchCollector`, `Match`, `Mark` | `cpd.go` |
| `TextDocument`, `SourceCodePositioner`, `TextFileContent` | `document.go` |
| `BaseTokenFilter` (CPD-OFF and CPD-ON) | `filter.go` |
| `ApexCpdLexer`, `AntlrApexCpdLexer` | `lexer_apex.go` |
| `HtmlCpdLexer` | `lexer_html.go` |
| `XmlCpdLexer` (`XMLLexer.g4`) | `lexer_xml.go` |
| `EcmascriptCpdLexer` (`Ecmascript5.jj`) | `lexer_ecmascript.go` |
| `TypeScriptCpdLexer` (`TypeScriptLexer.g4`, `TypeScriptLexerBase`) | `lexer_typescript.go` |
| `VfCpdLexer` (`Vf.jjt`), `JavaEscapeTranslator` | `lexer_visualforce.go`, `engines/pmd/vf` (`lexer.go`, `text.go`) |

Upstream's plugin creates both the pmd and the cpd engine; here each has
its own plugin, registered in `main.go` after the pmd plugin, which gives
the engine order of code-analyzer 5.16.0 and 5.17.0.

## The run

`CpdEngine.runRules` passes the files of each language (in the order of the
workspace) and its minimum to the Java wrapper, which runs `CpdAnalysis`
for each language in the order of the selected rules. The port does the
same in-process:

- Files: `FileCollector` sorts the files by absolute path with Java's
  `String.compareTo`. With `skip_duplicate_files`, a file whose base name
  and size in bytes equal those of a file added before it (in the order of
  the input) is left out.
- Text: the bytes are decoded as UTF-8 (malformed sequences become U+FFFD
  as Java's decoder makes them), a byte order mark is removed and `\r\n`
  and `\r` become `\n`. Line and column numbers are those of
  `SourceCodePositioner`: columns count UTF-16 code units, and the end of a
  region that ends at the start of a line is the end of the line before.
- Tokens: `Tokens` gives each image an id in the order in which the images
  first occur. A file that fails to tokenize is a processing error; PMD
  removes its tokens and the ids they created (`Tokens.State`), which the
  port does by adding a file's tokens only when the file succeeds. Files
  are tokenized in parallel and added in order.
- Matches: `MatchAlgorithm.hash` computes a rolling hash (int32, factor 37)
  for every window of `minimum_tokens` tokens that does not cross the end
  of a file; windows with equal hashes form a group (PMD's `HashMap` treats
  tokens with equal hashes as equal keys, so a group can join windows whose
  tokens differ). `MatchCollector.collect` checks the pairs of each group,
  skipping overlapping windows, pairs whose previous tokens also match and
  pairs that match fewer tokens than the minimum, and reports a match,
  which can absorb a third block or replace a match it contains. Each token
  belongs to one group and the collector's state is kept per token, so the
  order in which groups are collected does not change the matches. The
  port finds the groups by sorting the windows by hash (a radix sort)
  instead of a hash map, and keeps each group's `tokenMatchSets` as bit sets
  over the group's members. Matches are sorted by decreasing token count
  and then by the index of their first block; ties keep the order of
  `matchTree`'s keys.
- Results: the wrapper returns a `HashMap` of languages, which Gson writes
  and the adapter reads in its iteration order: by bucket of the
  language id's `String.hashCode` in a table of 16 (visualforce, xml, html,
  typescript, then apex and ecmascript in the order of the run).
- Violations: message `Duplicate code detected for language '<language>'.
  Found <blocks> code locations containing the same block of code consisting
  of <tokens> tokens across <lines> lines.`; the line count is that of the
  first block. Each block is a location from its first token's start to its
  last token's end; the primary location is the first.
- Processing errors: Error log events `CPD issued a processing error for
  file '<file>':` with the message indented, as `ProcessingError.getMsg`
  gives it (`LexException: Lexical error in file '<file>' at line L, column
  C: <reason>`).
- Progress: the events upstream emits (2, 5, then 5 to 98 percent from the
  wrapper's `[Progress]` lines, computed in Java's float arithmetic and in
  the iteration order of its maps, then 100). The test of the sample
  workspace checks the 22 values of upstream's test.
- Fine log events: `Running CPD for language '<id>' with <n> file(s) to scan
  using minimumTokens=<n> and skipDuplicateFiles=<bool>.`, which upstream
  logs with the prefix `[JAVA StdOut]: `. The wrapper's start and end lines
  with times are not logged.

## Lexers

### Apex

`AntlrApexCpdLexer` reads apex-parser 5.3.0's `ApexLexer` through a
case-insensitive input stream, keeps the tokens of the default channel, and
lower-cases their images (`Locale.ROOT`). The port runs apexfmt's lexer
(`github.com/octoberswimmer/apexfmt/parser`, generated from a grammar
derived from apex-parser's) and corrects the four places where its tokens
differ (compared rule by rule with `antlr/BaseApexLexer.g4` at v5.3.0):

| apexfmt | apex-parser | Port |
|---|---|---|
| `%` and `%=` are tokens | no rule matches `%` | error `token recognition error at: '%'` at the `%` |
| `'''` and a line break start a text block, which accepts a backslash before any character | `MultilineStringLiteral` accepts only the escape sequences of string literals; with another escape, `''` is a string and the third quote starts another | the text block, or with another escape `''` and lexing restarts after it |
| `\s` is an escape in strings | not an escape | error with the text of the string up to the `s` |
| NUL is white space | no rule matches NUL | error at the NUL |

Lexer errors end the file as `LexException`s with ANTLR's message (the text
from the start of the token to the character where matching failed, with
line breaks and tabs escaped as ANTLR's Java runtime escapes them; the Go
runtime does not) and the token start's line and column (ANTLR's column
counts code points). Comments are on a hidden channel; `// CPD-OFF` and
`// CPD-ON` work as in `BaseTokenFilter`. `javaLowerCase` lower-cases as
Java does for the dotted capital I and the final sigma.

With PMD 7.29.0's jars, on the 1,693 Apex files of the ten projects the
tokens (images and coordinates) equal PMD's for every file, and the 8 files
that PMD fails on fail with the same message (with quirks, for bugs 1 and
8). apex-parser 5.3.0 added keyword tokens (`OPTIONS`, `DATASPACE`,
`HONOR_EMPTY_STRINGS`, `FORMULA`, `HIGHLIGHT`, `SPELL_CORRECTION`), whose
images are the same as when they were identifiers, and
`MultilineStringLiteral`, which apexfmt's `TextBlockLiteral` reads.

### HTML

`HtmlCpdLexer` records, for each node of PMD's HTML tree in document order,
its XPath name (`#document`, `#text`, `#comment`, the tag name, ...) or, for
a text node, its whole text. An element's token has the region of its start
tag (`ASTHtmlElement.getOpeningTagRegion`, the start source range that
jsoup tracks since PMD 7.29.0 sets `trackPosition`); the other nodes' tokens
have the node's report location. After an element's children it records
`/<name>` at the region of the end tag that closed the element
(`getClosingTagRegion`), when jsoup's end source range is not implicit
(PMD 7.29.0, pmd/pmd#5313 and #7050). jsoup's range is that of the token
that popped the element from the stack, and implicit when the element was
closed at the end of the text or by a token other than an end tag whose
lower case name is the element's; void and self-closing elements and
elements closed by the end tag of an enclosing element get none, apart from
those whose name differs from the end tag's only in case
(`<a><A>x</a>` gives `/A` and `/a`, both at `</a>`). It applies no CPD-OFF
handling.

The port uses the tree of the pmd engine (`engines/pmd/html`, a port of
jsoup 1.23.2's XML parser and PMD 7.29.0's `LineNumbers`), which records the
same start and end ranges, without the upstream bugs that package does not
reproduce (script and style content read as markup, void elements holding
the nodes that follow them, wrong regions; bugs 30 to 34 and 37 of
engines/pmd/PORT_NOTES.md). With quirks the tree is PMD's, and with PMD
7.29.0's jars the tokens of 5,203 HTML files under `~/git` (the corpus of
the pmd engine's tree comparison, 473,150 tokens) equal PMD's for every
file. The cases of PMD 7.29.0's `HtmlCpdLexerTest`
(`recordsClosingTagsAtTheirSourceRanges`, `doesNotInventClosingTags`,
`recordsClosingTagsAfterCharacterReferences`) are in
`lexer_rules_test.go`; its `UnescapedTagInScript` table runs with quirks
(bug 3).

### XML

`XmlCpdLexer` is an `AntlrCpdLexer` over PMD's ANTLR grammar `XMLLexer.g4`
(pmd-xml 7.26.0, unchanged in 7.29.0, derived from the XML lexer of the
ANTLR 4 reference; its BSD license is in `licenses/LICENSE-xmllexer`).
All of its tokens are on the default channel, so `BaseTokenFilter` finds no
comments and CPD-OFF does nothing. The port (`lexer_xml.go`) implements the
grammar's rules by hand, without an ANTLR runtime:

| Mode | Rules, in the grammar's order |
|---|---|
| default | `COMMENT` `'<!--' .*? '-->'`, `CDATA` `'<![CDATA[' .*? ']]>'`, `DTD` `'<!' .*? '>'` (skipped), `EntityRef` `'&' Name ';'`, `CharRef` `'&#' DIGIT+ ';'` or `'&#x' HEXDIGIT+ ';'`, `SEA_WS`, `OPEN` `'<'` (enters INSIDE), `XMLDeclOpen` `'<?xml' S` (enters INSIDE), `SPECIAL_OPEN` `'<?' Name` (`more`, enters PROC_INSTR), `TEXT` `~[<&]+` |
| INSIDE | `CLOSE` `'>'`, `SPECIAL_CLOSE` `'?>'`, `SLASH_CLOSE` `'/>'` (each returns to the default mode), `SLASH`, `EQUALS`, `STRING` `'"' ~[<"]* '"'` or the same with `'`, `Name`, `S` `[ \t\r\n]` (skipped) |
| PROC_INSTR | `PI` `'?>'` (returns to the default mode), `IGNORE` `.` (`more`) |

The behavior of ANTLR's Java runtime (4.13.2, `Lexer.nextToken`,
`LexerATNSimulator`) that the port reproduces:

- A token is the longest match among the rules of the current mode; of
  matches of equal length, the rule that comes first wins (`<![CDATA[x]]>`
  is CDATA, not DTD). A rule with `.*?` ends at the first text that
  completes it, but a longer match of another rule still wins: a comment
  or CDATA section with `>` inside is longer than the DTD that ends at
  that `>`. A comment that is not closed falls back to the DTD up to its
  first `>`, or without one to `OPEN`, after which INSIDE fails on `!`.
- A run of characters other than `<` and `&` is one token (`TEXT`, or
  `SEA_WS` when it holds only white space; the image is the same).
- `SPECIAL_OPEN` and `IGNORE` add to the token that `PI` ends, so a
  processing instruction is one token from `<?` to `?>`. `<?xml` followed
  by a white space character is `XMLDeclOpen`, and the pseudo attributes
  and `?>` that follow are INSIDE tokens; `<?xml?>` is a processing
  instruction; `<?` followed by a character that does not start a name is
  `OPEN` and then INSIDE tokens. A processing instruction that is not
  closed before the end of the file becomes the EOF token (the runtime
  emits the pending text with the EOF type), which `BaseTokenFilter` does
  not pass on; the tokens before it are kept.
- A document type declaration is skipped up to its first `>`: with an
  internal subset, the rest of the declaration (`]>`) is text.
- When no rule matches, the runtime reports `token recognition error at:
  '<text>'`, where the text runs from the token's start to the character
  at which the last rule that could still match failed, included, or to
  the end of the file (`&#12a`, `"x<` for a string that reaches a `<`,
  `?b` for a `?` in a tag, `&amp` at the end of the file), with line breaks
  and tabs escaped. PMD's error listener throws it as a `LexException` at
  the line of the token's start and its column in the line plus one; ANTLR
  counts that column in code points, from 0. Errors arise only at `&` and
  in tags: in the default mode `OPEN` and `TEXT` match everything else,
  and in PROC_INSTR `IGNORE` does.
- The input is the document's text (no byte order mark, line breaks
  normalized to `\n`), read as code points: characters that XML does not
  allow are text, and a name is a `NameStartChar` followed by any number of
  `NameChar`s (the characters outside the Basic Multilingual Plane from
  U+10000 to U+EFFFF are both). Token locations are converted from code
  points as for the other ANTLR lexers (bug 1).

The tokens equal PMD's (images and locations, compared with
`internal/tokdump/CpdTokDump.java`) for every file of the following sets,
with the `cpdquirks` build (bug 1); without it, the files that differ are
the files with characters outside the Basic Multilingual Plane, where the
port's locations are those of the source:

| Files | PMD reads | PMD fails on, same message | Differ without quirks |
|---|---|---|---|
| the 12,825 `.xml` files of the ten projects, `node_modules` included | 12,754 | 71 (templates with `<%= ... %>`) | 4 (emoji in text) |
| of these, the 12,322 files outside `node_modules` | 12,304 | 18 | 4 |
| 77 hand-made files: document type declarations, invalid names, characters XML does not allow, CDATA, comments, processing instructions, CRLF and CR, characters outside the BMP, constructs left open at the end of the file, byte order marks, invalid UTF-8 | 47 | 30 | 4 |
| 20,000 random strings of grammar fragments (`<!--`, `]]>`, `&#x`, `?>`, quotes, emoji, ...) | 5,870 | 14,130 | 1,514 |
| 20,000 random documents of tags, attributes, references, comments, CDATA sections, processing instructions and declarations, with characters that end them early | 18,256 | 1,744 | 9,467 |

The previous port read the markup with encoding/xml and split its tokens;
it gave encoding/xml's message for files that XMLLexer reads (invalid
names, characters XML does not allow) and skipped a document type
declaration with an internal subset to its end. Both now behave as
XMLLexer.

### JavaScript

`EcmascriptCpdLexer` uses the token manager of PMD's JavaCC grammar
`Ecmascript5.jj` and removes line continuations from string literals.
The port parses the file with skyfire (Babel's flavor, which reads the
decorators of Lightning web components, as a module and then as a script)
and turns skyfire's tokens into the grammar's:

- A template literal, with its substitutions, is one string literal token
  (the grammar's backquote string).
- Punctuators are those of ECMAScript 5 and `@`: adjacent punctuators are
  joined and split by the longest match among them, so `=>` is `=` and `>`,
  `?.` is `?` and `.`, `...` is three `.`, `**=` is `*` and `*=`.
- A number is split into the longest decimal, hexadecimal, octal or
  floating point literal and an identifier for the rest: `10n` is `10`
  and `n`, `1_000` is `1` and `_000`, `0b11` is `0` and `b11`.
- After `break`, `continue`, `return`, `throw` and `let` the grammar is in
  its NOEOL state, where each line terminator up to the next token is a
  token (`NO_SKIP_EOL`), unless a comment takes the line terminators that
  directly follow it or a block comment returns the lexer to its default
  state. A regular expression literal keeps the state.
- `++` and `--` directly after a line terminator start with it (`NL_INCR`,
  `NL_DECR`): `a\n++b` gives `a`, `\n++` (from the line terminator), `b`.
- String literals and template literals lose their line continuations
  (a backslash not preceded by a backslash, and the line break after it).
- Comments are special tokens; `CPD-OFF` and `CPD-ON` work as in
  `BaseTokenFilter`.

Which `/` starts a regular expression is skyfire's decision, from the
syntax; the grammar decides from the previous token, which upstream gets
wrong (see the bugs below). JSX text is one token. A file that is not a
program but one expression, as Aura's library files are
(`function() { ... }` at the top level), is parsed in parentheses. A private name `#x` is
one token (the grammar fails on `#`). A file that skyfire cannot parse is a
processing error with skyfire's message (`LexException: Lexical error in
file '<file>' at line L, column C: <message>`); PMD's token manager reads
any text made of its tokens, valid JavaScript or not.

On the 12,821 JavaScript files of the ten projects, with the quirks that
reproduce the failures on `#` (bug 4), the tokens equal PMD's for 12,622 of
the 12,674 files that PMD reads; 35 differ by bugs 5 and 6 (32 nested
template literals in salesforcedx-vscode and lwc, two copies of
moment.min.js and ckeditor.js), and 17 are files skyfire does not parse (6
LWC templates of salesforcedx-vscode with `<%= ... %>` placeholders and 11
test files of aura that are not JavaScript on purpose). Of the 147 files
PMD fails on, 135 fail on `#` in both; the other 12 are bugs 4 to 6
(characters PMD's tables do not have, a backslash reached inside a
regular expression read as a division, a template literal that a nested
one leaves open to the end of the file).

### TypeScript

`TypeScriptCpdLexer` keeps the tokens of the default channel of PMD's ANTLR
`TypeScriptLexer.g4`. The port parses the file with skyfire's TypeScript
parser and turns its tokens into the grammar's:

- A template literal is a backquote token, one token for each character of
  its text (a backslash and the character after it are one token), `${` and
  `}` around each substitution, with the substitution's tokens, and a
  closing backquote token.
- Punctuators are those of the grammar (`?.` is `?` and `.`, `**` two `*`,
  `>>` one token also where skyfire gives two `>` for type arguments).
- A number is split into the longest literal of the grammar and an
  identifier for the rest (`1_000n` is `1` and `_000n`). Legacy octal
  literals are read as outside strict mode, which the grammar decides from
  `'use strict'`.
- The `#` of a private name is not a token: the grammar reads it as
  `UnexpectedCharacter` on its ERROR channel.

Which `/` starts a regular expression is skyfire's decision, as for
JavaScript. A file that skyfire cannot parse is a processing error, where
PMD's lexer reads any text (it has a rule for every other character).

On the 4,258 TypeScript files of the ten projects the tokens equal PMD's for
4,253 files: three differ by upstream bug 7 below, and two are templates of
salesforcedx-vscode with `<%= ... %>` placeholders, which skyfire does not
parse.

### Visualforce

`VfCpdLexer` reads the file with the token manager of PMD's JavaCC grammar
`Vf.jjt`, without its parser, after `JavaEscapeTranslator` has replaced
Java's unicode escapes (`\u0041`) with their chars, and records every token
other than special tokens (white space) with its image and its location
in the file. The port uses the pmd engine's port of the token manager
(`engines/pmd/vf/lexer.go`, see "Visualforce tree" in
engines/pmd/PORT_NOTES.md) and of the escape translation, whose fragments
map offsets of the translated text to the file (`FragmentedTextDocument`;
a token that ends with an escape ends one char after its backslash, as in
PMD). Lexical errors and invalid escapes are processing errors with PMD's
messages (`LexException: Lexical error in file ...`,
`MalformedSourceException: Source format error in file ... Invalid
unicode escape \u...`). `BaseTokenFilter`'s CPD-OFF and CPD-ON look at
special tokens, which are white space here, so they do nothing.

Without the parser, the token manager does not switch to the state of
script content after the `>` of a `<script` tag (the parser does that,
`token_source.SwitchTo(HtmlScriptContentState)`), so PMD reads script
content as markup, and a `<` in JavaScript that does not start a tag
(`i < n`) is a lexical error. The port switches the state as the parser
does (upstream bug 9 below); in script content each char is a token.

On the 669 Visualforce files of `~/git`, with `pmdQuirks` (the `cpdquirks`
build) the tokens equal PMD's for the 629 files PMD reads and the 40 files
PMD fails on (all with bug 9) fail with the same message; without quirks,
the tokens of the 450 files whose scripts have no content equal PMD's.

## Upstream bugs not reproduced

Each has a test (named in parentheses). The quirks of a build with the
`cpdquirks` tag (`quirks.go`) reproduce bugs 1, 2, 3, 9, 10 and the `#`
failures of bug 4, to compare results with sf; the engine never sets them.

1. Locations after characters outside the Basic Multilingual Plane (Apex,
   TypeScript and XML). `AntlrCpdLexer` reads the file with
   `CharStreams.fromReader`, whose offsets count code points, and
   `AntlrToken.getReportLocation` uses them as offsets of the
   `TextDocument`, which count UTF-16 code units. Each emoji before a token
   moves its location one column to the left (or to the line before). The
   port gives the location of the source. (`TestApexLexer_locates_tokens_after_characters_outside_the_BMP_in_UTF16_units`,
   `TestRunRules_matches_code_analyzer_on_the_cpd_workspace`)
2. An HTML file for which PMD's `LineNumbers` computes a region that
   `FileLocation` rejects ends the whole CPD run. `HtmlCpdLexer` catches
   the `IndexOutOfBoundsException` of `getReportLocation` and throws a
   `RuntimeException`, which `CpdAnalysis.tokenizeFiles` does not catch (it
   catches `IOException` and `FileAnalysisException`); the wrapper exits
   and the engine reports `UnexpectedEngineError` without any violation of
   any language. With PMD 7.26.0 (code-analyzer 5.16.0) an empty file did
   this (Nonprofit-Success-Pack: one file; lwc: 45 files, most of them
   empty). PMD 7.29.0 gives an empty file an empty region, and no file of
   the ten projects fails; text after a comment ended by `--!>` still
   does, because `LineNumbers` looks for `-->` and continues at the end of
   the text (bug 34 of engines/pmd/PORT_NOTES.md).
   (`TestHtmlLexer_reads_an_empty_file`,
   `TestHtmlLexer_reads_text_after_a_comment_ended_by_bang`,
   `TestCpdEngine_runRules_with_an_html_file_that_pmd_cannot_locate_reports_the_other_languages`)
3. The HTML tree's bugs change the tokens: the content of `script` and
   `style` elements is read as markup (more tokens), and the regions of
   void elements, of nodes after character references, `>` in attribute
   values, bogus comments and end tags written over two lines are wrong
   (other locations) (engines/pmd/PORT_NOTES.md, bugs 30 to 34 and 37).
   (`TestHtmlLexer_reads_script_content_as_text`; PMD's lexer tests
   `MetaTag.html` and `UnescapedTagInScript.html` run with quirks)
4. PMD's ECMAScript 5 lexer fails on current JavaScript, which leaves the
   file out of the run with a processing error: `#` of private names and of
   `#!` lines (89 + 2 files of the projects), characters outside its
   Unicode tables (`×`, `…`), and backslashes it reaches after the
   mistakes of bugs 5 and 6. The port reads the file.
   (`TestEcmascriptLexer_reads_private_names_and_hashbang_lines`)
5. PMD's ECMAScript 5 lexer decides from the previous token whether `/`
   starts a regular expression: after `this`, `true`, `false`, `null`,
   `get`, `set` and `}` it reads a division as a regular expression up to
   the next `/` of the line (moment.min.js: `+this/1e3)}function ...` is
   one token), and after `)` and `]` a regular expression as a division and
   its content as tokens. The port uses skyfire's reading.
   (`TestEcmascriptLexer_reads_a_division_after_this_as_a_division`)
6. PMD's ECMAScript 5 lexer ends a template literal at the first backquote,
   so a template literal nested in a substitution splits the outer one:
   `` `a ${f(`b`)} c` `` is `` `a ${f(` ``, `b`, `` `)} c` ``. The port reads
   the outer literal as one token.
   (`TestEcmascriptLexer_reads_a_template_literal_as_one_token`)
7. `TypeScriptLexerBase.StartTemplateString` sets the brace depth to 0 for
   a nested template literal and does not restore the outer depth, so in a
   substitution that contains a block or object after a nested template
   (`` `${xs.map(x => { return `${x}`; })}` ``), the `}` that closes the
   block ends the substitution and the code after it is read as characters
   of the template. (`TestTypescriptLexer_keeps_the_braces_of_a_substitution_after_a_nested_template`)
8. apex-parser's `DOC_COMMENT` rule (`'/**' .*? '*/'`) reads `/**/`
   followed by code and another comment as one comment up to that
   comment's end, which hides the code. The port reads `/**/` as an empty
   comment. (`TestApexLexer_reads_an_empty_block_comment_before_another_comment_as_a_comment`)
9. `VfCpdLexer` reads the content of a Visualforce script as markup. It
   runs the token manager of `Vf.jjt` without the parser, and only the
   parser switches the token manager to `HtmlScriptContentState` after
   the `>` of a `<script` tag (`HtmlScript` in `Vf.jjt`). The content is
   then read in `AfterTagState`, as text and tags: a comparison such as
   `i < items.length` is a tag start followed by an error token, and the
   next char a lexical error that leaves the file out of the run (40 of
   the 669 Visualforce files of `~/git`); in the other files the script's
   text is few long tokens. The port switches the state after the `>` of
   a script tag, as the parser does, so script content has the tokens of
   the parse. (`TestVisualforceLexer_reads_script_content_as_the_parser_reads_it`,
   `TestRunRules_matches_code_analyzer_on_the_cpd_workspace`)
10. `JavaEscapeTranslator` replaces the backslashes before a unicode
    escape along with it. For `\\\u0041` (two escaped backslashes and
    an escape) it records the escape from the first backslash of the run
    (`handleBackslash` passes `firstBackslashOff` to `recordEscape`), so
    the text becomes `A` where Java's rule (a backslash preceded by an
    even number of backslashes starts an escape) gives `\\A`; an invalid
    escape after such a run is located at the first backslash. The port
    replaces the escape only. (`TestVisualforceLexer_keeps_the_backslashes_before_a_unicode_escape`)

## Other differences

- JavaScript and TypeScript files that skyfire cannot parse are processing
  errors with skyfire's message; PMD's lexers read them. Examples: the
  TypeScript templates of salesforcedx-vscode with `<%= ... %>`
  placeholders, files with syntax errors, JavaScript with Flow types.
- Configured file extensions match without regard to case, as in the pmd
  engine; upstream keys its map with the extensions as written and looks up
  the lower case extension of each file, so an extension written with an
  upper case letter matches no file.
- The description of `java_command` says that the engine runs no Java.
  `java_command` is validated as upstream validates it before running it;
  without it, upstream looks for Java and fails when it finds none, the
  port does not. The resolved configuration has `java_command: null` when
  none is given, where upstream has the command it found.
- Fine log events do not have the `[JAVA StdOut]: ` prefix, and the
  wrapper's start and end lines are not logged.

## Tests

- `plugin_test.go`, `engine_test.go`: `test/plugin.test.ts` (the cpd
  tests) and `test/cpd-engine.test.ts`, with upstream's
  `test-data/sampleCpdWorkspace` and `test-data/cpdGoldfiles` in
  `testdata` (code-analyzer-core `d8ede21`, BSD-3-Clause). The run tests
  also check the order of the violations, which upstream does not.
- `lexer_test.go`: PMD's CPD lexer tests (`src/test/resources/.../cpd/testdata`
  of pmd-apex, pmd-html, pmd-javascript, pmd-visualforce and pmd-xml at
  7.29.0, BSD-style, in `testdata/lexers`), compared with
  `CpdTextComparisonTest`'s format.
  All pass except three that skyfire does not parse (`templateStrings.js`
  and `SampleTypeScript.ts` are TypeScript read by the ECMAScript lexer,
  `APISample_Watch.ts` holds several files of a compiler test), and
  `MetaTag.html` and `UnescapedTagInScript.html` pass with quirks
  (bug 3).
- `lexer_rules_test.go`: the rules of each lexer above and the upstream
  bugs.
- `workspace_test.go`: `testdata/cpdWorkspace` (self-written) compared with
  sf's results (`testdata/sf_run_cpdWorkspace.json`, captured with
  code-analyzer 5.17.0, with the processing errors of its log): equal
  apart from bugs 1, 3, 4, 6 and 9, and with quirks apart from bug 6. Its
  `vf` folder has Visualforce pages and components that share markup
  and scripts, unicode escapes, a lexical error and an invalid escape.
- `tokdump_test.go` and `internal/tokdump/CpdTokDump.java` print the tokens
  of a list of files, the first with the port, the second with PMD's jars
  that code-analyzer bundles, in the same format, for comparing token
  streams file by file.

## Parity

`sf code-analyzer run -w . -r cpd` with code-analyzer 5.17.0 (the plugin
run with Node outside the sf CLI, Java 11) and the port on nine projects,
comparing the JSON results (rules, messages, every location, in order).
"quirks" is a build with the `cpdquirks` tag.

| Project | sf | Port | Same as sf | Port with quirks | Cause of the differences |
|---|---|---|---|---|---|
| sf-plugin-use-example | 6 | 6 | all | all | |
| declarative-lookup-rollup-summaries | 459 | 459 | all | all | |
| lwc-recipes | 33 | 34 | all | all | bug 9 (1 Visualforce match in script content) |
| dreamhouse-lwc | 18 | 18 | all | all | |
| ebikes-lwc | 16 | 16 | all | all | |
| NebulaLogger | 879 | 880 | 508 | all | bug 1 (emoji in Apex tests: 371 matches move by columns), bug 4 (8 files with `#`) |
| aura | 905 | 905 | 891 | all | bug 3 (14 HTML matches: regions and script content) |
| Nonprofit-Success-Pack | 1,212 | 1,229 | 1,208 | 1,211 | bug 9 (17 Visualforce matches), bug 1 (2 Apex matches), bug 3 (1 HTML match); bug 5 (moment.min.js: 18,576 tokens, sf 17,991) |
| lwc | 228 | 228 | all | all | |

With code-analyzer 5.16.0 (sf 2.138.6, before the Visualforce lexer was
ported) the runs of Nonprofit-Success-Pack and lwc failed with
`UnexpectedEngineError` (bug 2: 1 and 45 empty HTML files), and
salesforcedx-vscode, which was not run again with 5.17.0, gave:

| Project | sf | Port | Same as sf | Port with quirks | Cause of the differences |
|---|---|---|---|---|---|
| salesforcedx-vscode | 2,471 | 13,569 | — | 3,118 | bugs 4 to 6: sf leaves out 92 JavaScript files |
| salesforcedx-vscode, 10 files ignored | 2,471 | 12,387 | — | 2,468 | with quirks: 3 matches of LWC templates that skyfire does not parse, 1 match of 107 tokens (sf 108, bug 6) |

In the 5.16.0 runs the processing errors that both reported had the same
messages (Apex `%` templates, XML `<%= %>` templates, and with quirks the
`#` failures).

`run -w . -r cpd:Visualforce` (the rule DetectCopyPasteForVisualforce) on
twelve projects with Visualforce files, with code-analyzer 5.16.0:

| Project | sf | Port | Same as sf | Port with quirks | sf's processing errors (bug 9) |
|---|---|---|---|---|---|
| sf-plugin-use-example | 0 | 0 | all | all | 0 |
| declarative-lookup-rollup-summaries | 15 | 15 | all | all | 1 |
| dlrs-2.24 | 15 | 15 | all | all | 1 |
| NebulaLogger | 0 | 0 | all | all | 0 |
| Nonprofit-Success-Pack | 10 | 27 | 10 | all | 10 |
| nppatch | 6 | 14 | 6 | all | 6 |
| aer-AcctSeed-mock | 373 | 470 | 332 | all | 0 |
| aer-AcctSeedERP-mock | 29 | 38 | 25 | all | 0 |
| aer-box-mock | 2 | 7 | 1 | all | 0 |
| Portwood | 1 | 39 | 1 | all | 3 |
| apex-mdapi | 3 | 3 | all | all | 1 |
| MobileComponents | 0 | 0 | all | all | 0 |

With quirks the violations and the processing errors are identical to
sf's; without them, the differences are the matches of script content
(bug 9): the port reads the files sf leaves out and tokenizes script
content as the parser does. sf took 6 s to 8 s, the port 1.1 s to 1.2 s.

`run -w . -r cpd:DetectCopyPasteForXml` on the ten projects, after the XML
lexer was replaced by the port of `XMLLexer.g4`, with code-analyzer 5.16.0:

| Project | sf | Port | Same as sf, with and without quirks | Processing errors (sf, port) |
|---|---|---|---|---|
| sf-plugin-use-example | 6 | 6 | all | 0 |
| declarative-lookup-rollup-summaries | 87 | 87 | all | 0 |
| Nonprofit-Success-Pack | 494 | 494 | all | 0 |
| lwc-recipes | 5 | 5 | all | 0 |
| dreamhouse-lwc | 8 | 8 | all | 0 |
| ebikes-lwc | 15 | 15 | all | 0 |
| NebulaLogger | 215 | 215 (+1) | all | 0 |
| salesforcedx-vscode | 6 | 6 | all | 18, same messages |
| aura | 33 | 33 | all | 0 |
| lwc | 0 | 0 | all | 0 |

The violations are equal in order, with every location, and the terminal
outputs differ only in the times of log lines. On NebulaLogger the port
also reports `UninstantiableEngineError` for the eslint engine, which cannot
load the project's `eslint.config.mjs` (the eslint engine's difference, not
CPD's). sf took 6 s to 8 s (58 s on salesforcedx-vscode), the port 0.6 s to
1.8 s.

The token streams were compared file by file with
`internal/tokdump/CpdTokDump.java` (see "Lexers" for the numbers per
language).

`rules -r cpd` (table and detail) gives sf's output on every project. The
outputs of `run -r cpd` (table, detail, `--severity-threshold`, and JSON,
CSV, SARIF, HTML and XML files) are equal to sf's on the projects whose
violations are equal, apart from the timestamps of log lines, the
warning about the Visualforce rule that the port gave then (and the empty
line before the table that came with it) and the paths of the output
files; `config` differs in the description of `java_command`.

### Run times

Wall time of `run -r cpd` with code-analyzer 5.16.0 on the same machine
(28 processors). With 5.17.0, Nonprofit-Success-Pack (no file ignored)
took 15.6 s with sf and 3.8 s with the port, lwc (no file ignored) 21.1 s
and 1.1 s.

| Project | sf | Port |
|---|---|---|
| sf-plugin-use-example | 6.2 s | 1.2 s |
| declarative-lookup-rollup-summaries | 7.2 s | 1.4 s |
| Nonprofit-Success-Pack (1 file ignored) | 11.2 s | 2.4 s |
| lwc-recipes | 9.5 s | 1.7 s |
| NebulaLogger | 9.1 s | 1.9 s |
| aura | 11.5 s | 1.8 s |
| lwc (45 files ignored) | 13.4 s | 0.9 s |
| salesforcedx-vscode | 121 s, 9.4 GB | 22 to 31 s, 4.4 GB |

salesforcedx-vscode has 1,865 JavaScript files with 33.4 million tokens,
most of them in minified bundles of up to 8 MB. Most of the port's time is
skyfire's parse of these bundles; the files are parsed in parallel, with at
most 16 MB of source being parsed at a time.

# PMD Engine Port Notes

## Apex syntax tree (`engines/pmd/apex`)

The package builds the tree PMD 7.26.0 builds for Apex: the same node kinds,
XPath attributes and coordinates. It is the base for porting PMD's Apex rules.

### Checklist

- [x] Port Summit AST 2.4.0 node classes (`apex/summit/ast.go`)
- [x] Port Summit's `Translate.kt` to apexfmt's parse tree (`apex/summit/translate.go`)
- [x] Port `ApexTreeBuilder.kt` (`apex/treebuilder.go`)
- [x] Port the XPath attributes of the `AST*.java` classes (`apex/attributes.go`)
- [x] Port text regions and coordinates (`apex/document.go`, `calculateTextRegion`)
- [x] Port `ApexCommentBuilder`: formal comments, `ContainsComment`, NOPMD (`apex/comments.go`)
- [x] XML dump in PMD's format and JSON dump in code-analyzer's format (`apex/dump.go`)
- [x] XPath 3.1 over the tree with `github.com/knroy/go-xml/v2` (`xpath/`, `apex/xpath.go`)
- [x] Parity runs against PMD on the corpora
- [x] Testdata with reference dumps
- [ ] Port the rules (next step)

### API

```go
root, err := apex.Parse(source, fileName)          // *apex.Node (kind "ApexFile")
root, err := apex.ParseWithOptions(source, fileName, apex.ParseOptions{SuppressMarker: "NOPMD"})
n.Kind, n.Parent, n.Children
n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn  // PMD's coordinates
n.Attributes() []apex.Attribute                     // Name, Value (PMD's string value), Type, List
n.Attribute("Image")
n.RealLoc()
root.SuppressionComments()                          // NOPMD line comments: Line, Column, Message
apex.DumpXML(w, root, apex.DumpOptions{})           // = PMD XmlTreeRenderer output
apex.DumpXML(w, root, apex.DumpOptions{TrailingNewline: true}) // = sf code-analyzer ast-dump --format xml
apex.DumpXML(w, root, apex.DumpOptions{CommonAttributes: true}) // adds BeginLine etc.
apex.DumpJSON(w, root, file)                        // = sf code-analyzer ast-dump --format json
apex.NewXPathDocument(root, fileName)               // tree for package xpath
q, err := xpath.Compile(expr, props)                // rule properties become $variables
apex.Select(root, q, fileName)                      // nodes selected, in document order
```

### How the port is structured

PMD parses Apex in three steps, and the Go code keeps them apart so that a
difference can be traced to one step:

1. apex-parser 5.0.0 (ANTLR, Java) parses the source. Here apexfmt's ANTLR
   Go parser (`github.com/octoberswimmer/apexfmt/parser`) does, with the
   same two-stage SLL/LL prediction apexfmt uses (`summit/parse.go`). The
   port needs the apexfmt grammar after v0.70.0 (signed long `when`
   literals, `merge as user|system`, more fields after a SOSL field
   function);
   `go.work` points at a local checkout until a release includes it.
2. Summit's `Translate` turns the parse tree into the Summit AST. The Go port
   (`summit/translate.go`) has one method per Kotlin `visitX` method, with
   the Kotlin name; the AST types in `summit/ast.go` mirror the Kotlin
   classes, including the order of `getChildren()`, which decides the order
   of PMD's children. Where apexfmt's grammar differs, the method says how
   (see below).
3. PMD's `ApexTreeBuilder.kt` builds the PMD nodes. `treebuilder.go` keeps the
   Kotlin function names (`buildTypeDeclaration`, `flattenExpression`,
   `generateAdditional`, `sortUserClassChildren`, ...). The node classes'
   getters are in `attributes.go`; `AbstractApexNode.calculateTextRegion`
   and its overrides are `calculateTextRegion`; `ApexCommentBuilder` is
   `comments.go`; `SourceCodePositioner` and `RootTextDocument.toLocation`
   are in `document.go`.

Behavior of PMD that is reproduced on purpose:

- Summit 2.4.0 is compiled against apex-parser 4.4.0, where `whenLiteral`
  has `(SUB|ADD)* IntegerLiteral`, so `ctx.SUB()` is a list that is never
  null and every integer `when` value becomes a negation: `when 1` gives
  `LiteralCase/PrefixExpression[@Op='-']/LiteralExpression[@Image='1']`.
- `MapEntryNode/@Image` is `Object.toString()` of two Summit expressions, so
  it contains JVM identity hash codes that change between runs. The port
  writes the class names with `@0`.
- `LiteralExpression/@Name` is `''` when the assignment target in
  `new X(a.b = 1)` is not a plain name (PMD's getter throws, and PMD turns
  the exception into null).
- PMD's XML escaping replaces `<` before `&`, so `<` is written `&amp;lt;`.
- Line endings are normalized to `\n` and a byte order mark is removed
  before parsing, as PMD's `TextFileContent` does. Columns from the lexer
  count code points while PMD's offsets count UTF-16 units; the mix is kept.
- A top-level local variable declaration in a trigger body is a field
  declaration in PMD (apex-parser tries `triggerMemberDeclaration` before
  `statement`); apexfmt parses it as a statement, and `visitTriggerBlock`
  converts it.
- Doc comments attach to the nearest following `UserClass`, `UserInterface`,
  `Property`, `FieldDeclaration` or `Method`, inserted as first child, in
  PMD's post-order.
- Numbers: `Double` literals are printed as `Double.toString` does
  (`1.23456785E7`), `Decimal` literals as `BigDecimal.toString` does (`1E-7`).
  The Go code uses the shortest round-trip digits (JDK 19+); code-analyzer
  here runs PMD on Java 11, whose `Double.toString` prints more digits for a
  few values. No such value occurred in the corpora.

Adaptations to the Go ANTLR runtime and apexfmt's lexer:

- The Go runtime sets the stop token of a rule ending in `EOF` to the token
  before `EOF`; the Java runtime sets it to `EOF`. This changes the end of
  `UserTrigger` (the trigger rule includes `EOF`); `sourceInterval` corrects
  it.
- apexfmt's comment tokens include the whitespace around them; the comment
  builder trims it to get apex-parser's token start, text and position.
- apexfmt's `DOC_COMMENT` requires a line break after `/**`; a one-line
  `/** x */` is a `COMMENT` token there and is recognized by its text.
- apex-parser lexes `/**/` followed by another comment as one doc comment
  reaching to the next `*/`. The port merges the tokens when only whitespace
  and comments lie in between (if code lies in between, apex-parser would
  lex the code as comment; that is not reproduced).

### apexfmt grammar vs. apex-parser 5.0.0

Compared: apexfmt `grammar/ApexParser.g4`, `ApexLexer.g4` at v0.70.0 plus
the changes listed in step 1 above, with apex-parser
`antlr/BaseApexParser.g4`, `BaseApexLexer.g4` at tag v5.0.0.

| Difference | Effect | Handling |
|---|---|---|
| apexfmt lexer is case-insensitive through fragments; apex-parser lowercases its input stream | none | — |
| Comment tokens include surrounding whitespace; `DOC_COMMENT` needs a newline after `/**` | comment positions and doc detection | trimmed and reclassified in `comments.go` |
| `compilationUnit` also accepts `triggerUnit` | none | — |
| Trigger body: `triggerStatement: statement \| blockMemberDeclaration` vs `triggerBlockMember: modifier* triggerMemberDeclaration \| statement` (member first, no constructors) | local declarations become fields in PMD | converted in `visitTriggerBlock`; constructor rejected |
| `methodId` accepts `delete`, `insert`, `merge`, `undelete`, `update`, `upsert` | PMD fails | rejected |
| `id`/`anyId` accept `void`; apex-parser has `VOID DOT CLASS # voidPrimary` | `void foo()` may come as a typeRef; `void.class` fails in Summit | void type refs mapped to `void`; `void` identifiers and `void.class` rejected |
| `%` and `%=` (`MOD`, `MOD_ASSIGN`), `'''` text blocks | PMD fails to lex | rejected |
| `instanceOfTypeRef` rule | none | translated like `typeRef` |
| `arrayCreatorRest: (LBRACK RBRACK)+` | PMD fails for more than one pair | rejected |
| `DO statement WHILE` vs `DO block WHILE` | PMD fails without a block | rejected |
| `whenValue` has an `id id` alternative | none | translated like `typeRef id` |
| `whenLiteral`: both have `(SUB\|ADD)* IntegerLiteral \| (SUB\|ADD)* LongLiteral` | Summit parses a long's text with its signs, so `when - -5L` and `when +-5L` fail in PMD | same failure (`longLiteral`) |
| DML: `accessLevel` rule vs inline `AS (SYSTEM\|USER)`, on all six statements including `merge` | none | `SYSTEM()`/`USER()` read in `dml` |
| `expression` alternatives: apexfmt lists `methodCall` before `primary` | `merge a(b) b;` is a call `a(b)` and `b` in apexfmt, `a` and a cast `(b) b` in PMD | not handled (see below) |
| SOQL: `SET OPTIONS`, `WITH RecordVisibilityContext(...)`, `HAVING` after `ROLLUP`/`CUBE`, `FORMULA(...)`, `void` as alias | PMD fails | rejected (`queryBindings`, `checkQuerySyntax`) |
| SOQL alias: apexfmt's `soqlSelectAlias` allows the keywords Salesforce accepts as aliases; apex-parser allows any `id` (`SELECT`, `FROM`, `LIMIT`, ...) | PMD accepts aliases that apexfmt and Salesforce reject | — |
| SOQL `ALL ROWS`: apex-parser reads it before the `FOR` clauses and `UPDATE`, apexfmt after them, as Salesforce does | PMD fails on `FOR VIEW ALL ROWS`; apexfmt fails on `ALL ROWS FOR UPDATE` | first rejected (`checkQuerySyntax`) |
| `WITH DATA CATEGORY`: apex-parser joins selections with `&&` and ends a category list with `(`; apexfmt uses `AND` and `)` | PMD fails on `AND` and on `(a, b)` | rejected (`checkQuerySyntax`) |
| SOSL: `WITH HIGHLIGHT`, `WITH SPELL_CORRECTION`; with-clauses in fixed order instead of `soslWithClause*` | PMD fails on the first two; order not checked | first two rejected |
| SOSL `fieldList`: apex-parser allows an alias after `TOLABEL(x)`, `CONVERTCURRENCY(x)`, `FORMAT(x)`; Salesforce rejects it ("Expecting ')' but was: '<alias>'", checked by deploying to an org) and apexfmt does too | PMD accepts aliases Salesforce rejects | not reproduced: such a file cannot be deployed (`testdata/rejected`) |
| SOSL `fieldList`: apexfmt allows more fields after a function field that comes first (`Account(toLabel(Name), Id)`), apex-parser only after a plain field | PMD fails when the field list starts with a function and has more fields | rejected (`checkQuerySyntax`) |
| SOQL date literal names (`LAST_N_DAYS` vs `LAST_N_DAYS_N`), `value` alternatives labeled | none | — |

Summit only collects SOQL/SOSL bind expressions from the clauses it visits
(select list subqueries, `WHERE`, `WITH`, `GROUP BY ... HAVING`, `LIMIT`,
`OFFSET`, SOSL `RETURNING` specs and `LIMIT`, then the `FIND :x` binding);
binds elsewhere (for example inside `DISTANCE(...)`) produce no
`BindExpressions` node. The port visits the same clauses.

### Parity

Reference: PMD 7.26.0 from code-analyzer 5.16.0, run through
`internal/astdump/RefDump.java` (same renderer as `sf code-analyzer ast-dump`;
the CLI adds one newline, checked on samples) with and without the
coordinate attributes. A file matches when both dumps are byte-identical.

| Corpus | Files | Match | Match except MapEntryNode hash codes | Both fail | Only Go fails | Only PMD fails | Differ |
|---|---|---|---|---|---|---|---|
| PMD test sources (`pmd-apex/src/test/resources/**/*.cls`) | 60 | 58 | 1 | 0 | 1 | 0 | 0 |
| PMD rule test code samples (all `rule/**/xml/*.xml`) | 799 | 799 | 0 | 0 | 0 | 0 | 0 |
| apexfmt formatter test inputs (string literals that start a type) | 132 | 94 | 0 | 36 | 0 | 0 | 2 |
| `sf-plugin-use-example/force-app` | 5 | 5 | 0 | 0 | 0 | 0 | 0 |
| client project sample (every 10th file) | 391 | 346 | 45 | 0 | 0 | 0 | 0 |
| client project, all classes and triggers (local only) | 3909 | 3419 | 489 | 1 | 0 | 0 | 0 |
| self-written edge cases (CRLF, BOM, emoji, comments, literals, triggers) | 6 | 5 | 1 | 0 | 0 | 0 | 0 |
| grammar-difference cases | 24 | 8 | 0 | 16 | 0 | 0 | 0 |
| grammar-difference cases for signs, `merge` access, SOSL and SOQL clauses | 18 | 6 | 0 | 10 | 2 | 0 | 0 |

Remaining differences:

- PMD test `ConvertCurrencyInSoqlAndSosl.cls` puts an alias after
  `TOLABEL(...)`, `CONVERTCURRENCY(...)` and `FORMAT(...)` in SOSL field
  lists. PMD accepts it; Salesforce and apexfmt reject it (only Go fails).
  The two grammar-difference cases that only Go rejects are aliases of
  the same kind.

- apexfmt tests 124 and 125 (`merge a(b) b;`): alternative order in
  `expression` (tree differs). Both readings are valid parses. apex-parser
  takes `a` and a cast because ANTLR resolves an ambiguity to the first
  listed alternative, `primary`; apexfmt lists `methodCall` first so that
  SLL prediction accepts unqualified calls such as `return calc(s);` (with
  `primary` first, SLL fails on every such call and each file is parsed a
  second time with LL prediction). A parser that reads a call's argument
  list whenever `(` follows a name, as Java-style parsers do, gives
  apexfmt's reading. The port does not convert one tree into the other.
- The 36 apexfmt inputs that both reject are fragments or invalid on purpose;
  the client file both reject uses `void.class`.

### XPath

PMD 7.26.0 evaluates XPath 3.1 with Saxon-HE 12.9 over a view of its tree
(`pmd-core/.../rule/xpath/internal`). The package `engines/pmd/xpath`
builds the same view as an XDM tree of `github.com/knroy/go-xml/v2`
(MIT, pure Go, one dependency: `golang.org/x/text`) and evaluates XPath 3.1
with it. The package is not specific to Apex: a language supplies
an `xpath.Tree` (the children of a node, and for each node its kind, name,
attributes and coordinates).

```go
q, err := xpath.Compile(expr, map[string]any{"strictMode": false}) // rule properties
doc := apex.NewXPathDocument(root, "Foo.cls")                       // xpath.Build over the Apex tree
nodes, err := xpath.Select(q, doc)                                  // []*apex.Node, as PMD reports them
values, err := xpath.Strings(q, doc)                                // string value of each result item
```

What is reproduced from PMD:

- The document node's only child is the root node (`ApexFile`). Elements
  are named by `getXPathNodeName`, without namespace. Nodes implementing
  PMD's `TextNode` or `CommentNode` can be exposed as text and comment
  nodes (`xpath.Text`, `xpath.Comment`; HTML needs them).
- Attribute typed values follow `DomainConversion`: boolean is
  `xs:boolean`, int and long are `xs:integer`, double is `xs:double`,
  String, enum, Character and Pattern are `xs:string`, null is
  `xs:untypedAtomic ""`, and a `List` is a sequence of `xs:string`. So
  `@CurlyBrace = false()` compares booleans, `@Usages = 'AFTER_UPDATE'`
  compares with each element, and `@CurlyBrace = 'false'` is the type
  error XPTY0004, as in Saxon. A `List` attribute keeps PMD's string value
  (`string(@Usages)` is `[AFTER_UPDATE, BEFORE_INSERT]`) and its items are
  given to go-xml as the attribute's typed value (`xdm.Typing.TypedValue`),
  so an item containing a space, such as the `TypeArguments` item
  `Map<String, Integer>` of `Map<String, Map<String, Integer>>`, is one
  item.
- The context item is the root node (`ApexFile`), as for PMD's fallback
  expression; `/` is the document node.
- Each rule property is bound to the variable of its name, converted as
  `DomainConversion.convert` does (Boolean, Integer/Long, Double, String,
  Regex as its pattern string, List as a sequence). An undeclared
  variable is XPST0008.
- PMD's functions in namespace `http://pmd.sourceforge.net/pmd-core`
  (prefix `pmd`): `pmd:fileName()`, `pmd:startLine(node)`,
  `pmd:endLine(node)`, `pmd:startColumn(node)`, `pmd:endColumn(node)`.
  These are all the functions PMD registers for Apex, HTML, JavaScript and
  XML (the `pmd-java:` functions are Java-only). Prefixes `fn`, `xs`, `xsi`,
  `xml`, `math`, `map`, `array` and `err` are declared.
- `Select` returns the result nodes without duplicates in document order
  (the document node stands for the root node) and fails when a result
  item is not a node of the tree (an attribute or an atomic value), as
  `SaxonXPathRuleQuery.evaluate` does.
- Regular expressions in `matches`, `replace`, `tokenize` and
  `analyze-string` use the XPath/XSD regular expression syntax, as Saxon's
  default engine does. PMD does not use `java.util.regex` there: a Regex
  property becomes an `xs:string` and Saxon compiles it as an XPath regular
  expression. Java-only syntax (`(?i)`, `\Q...\E`, possessive quantifiers,
  POSIX classes, named groups) is FORX0002 in both, and `\w` does not match
  `_` in both. `dlclark/regexp2` is therefore not used for XPath. The
  package turns on go-xml's backtracking matcher
  (`xpath.SetBacktrackingRegex(true)`, process-wide), so a backreference
  to a group of variable width (`(a*)\1`) is evaluated as in Saxon; a match
  that exceeds the matcher's step budget fails with XPDY0130.

Tests (`apex/xpath_test.go`, `xpath/xpath_test.go`):

- The 17 XPath rules of PMD's Apex rulesets, read unchanged from
  `apex/testdata/xpath/rulesets/*.xml`, run on their PMD rule tests
  (100 test cases): expected counts, suppressed counts and line numbers
  match for all.
- Typed values, `List` attributes (string value, items containing
  spaces), properties, XPath 3.1 expressions, backreferences, result order
  and duplicates, non-node results, and concurrent evaluation (run with
  `-race`).

The other XPath rules code-analyzer runs were checked with a probe outside
the repository. All 57 XPath rules of PMD 7.26.0 (Apex 17, ECMAScript 18,
XML/POM/XSL 6, HTML 1) and `sfca-pmd-rules` 1.0.0 (XML 12, Visualforce 2,
JavaScript 1, the Apex example 1) compile. The 18 XML-family rules pass all
50 cases of their rule tests on a PMD-shaped XML tree built with
`encoding/xml` (`document` root with `XmlEncoding`, elements, `text` and
`cdata-section` elements with `@Text`, `comment` elements). The ECMAScript,
HTML and Visualforce rules return the expected counts on hand-built trees
with PMD's node names, and the Apex example rule passes its test.

Known differences from Saxon:

- The Apex tree does not record which string attributes are null, so they
  are `xs:string ""` instead of `xs:untypedAtomic ""`; this changes only
  comparisons with numbers or booleans.
- PMD's rule chain (evaluating `//X` subexpressions once per `X` node) is
  an optimization and is not reproduced.
- Saxon extensions (the `saxon:` namespace, regex flag `j`) are not
  available.

`Typing.TypedValue` is not in a go-xml release: it is a change in the local
checkout `../go-xml` (main after v2.3.1), which the uncommitted `go.work`
uses. go.mod still names v2.3.1, so building without that `go.work` fails
until the change is released or the module is replaced with a fork.

Cost: over 139 classes (17,470 lines) of apex-recipes, building the views
takes 105 ms and running the 17 Apex rules on them 65 ms (i7-14700HX, one
goroutine).

Files copied from PMD (BSD-style license) for these tests:
`apex/testdata/xpath/rulesets/{bestpractices,codestyle,errorprone,performance}.xml`
from `pmd-apex/src/main/resources/category/apex/`, and the 17 rule test
files in `apex/testdata/xpath/` from
`pmd-apex/src/test/resources/net/sourceforge/pmd/lang/apex/rule/*/xml/`.

### Files copied from PMD (BSD-style license)

- `apex/testdata/ast/pmd_*.cls` and `apex/testdata/rejected/pmd_*.cls`: 19
  test sources from
  `pmd-apex/src/test/resources/net/sourceforge/pmd/lang/apex/ast/` and
  `.../cpd/testdata/` at `pmd_releases/7.26.0` (InheritedSharing,
  UserEnumType, CastExpressionTypeInfo, NestedSubqueries,
  NullCoalescingOperator, TimeLiteralsInSoql, AccountTrigger,
  TriggerWithMethod, InnerClassLocations, ToLabelInSosl, SoslWithUsermode,
  GroupingInSoql, SafeNavigationOperator, TypeofTest, SwitchStatements,
  specialComments, comments, StringLiterals5053,
  ConvertCurrencyInSoqlAndSosl).
- `apex/testdata/xpath/*.xml`: the 17 rule test files of the Apex XPath rules from
  `pmd-apex/src/test/resources/net/sourceforge/pmd/lang/apex/rule/*/xml/`,
  and in `apex/testdata/xpath/rulesets/` the 4 Apex category ruleset files
  that define them.
- The `.xml` and `.pos.xml` files in `apex/testdata/ast/` are PMD 7.26.0's
  output for each source (MapEntryNode hash codes replaced by `0`); the
  `.json` files are code-analyzer 5.16.0's output with the path replaced by
  `FILE`.
- The other sources in `apex/testdata/ast/` are self-written.
- `apex/internal/astdump/RefDump.java` is self-written; it calls PMD.

## AST dump (`astdump.go`)

`GenerateAST(language, file)` is `PmdEngine.generateAst` of
code-analyzer-pmd-engine 0.46.0, which `sf code-analyzer ast-dump` calls.
Upstream runs the `ast-dump` command of the PMD wrapper jar
(`PmdAstDumper.java`): it looks the language up in PMD's registry and runs
PMD's `TreeExporter` with the XML renderer. The port builds PMD's tree for
Apex only:

| Language | Upstream 5.16.0 | Port |
|---|---|---|
| `apex` | the tree | `*apex.Node`; `apex.DumpXML` writes PMD's text |
| `visualforce` | the tree | `*UnsupportedLanguageError`: the port has no parser that builds PMD's Visualforce tree |
| `html` | always fails (bug 2 below) | `*UnsupportedLanguageError`: the port does not build PMD's HTML tree yet |
| `xml` | always fails (bug 3 below) | `*UnsupportedLanguageError`: the port does not build PMD's XML tree yet |
| `javascript` | always fails (bug 4 below) | `*UnsupportedLanguageError`: the port does not build PMD's JavaScript tree yet |

The command reports an `*UnsupportedLanguageError` with its message alone,
for example "This port of Code Analyzer cannot dump the AST of XML files:
it does not build PMD's XML tree yet.", and exit status 1.

The file is read as Java's UTF-8 decoder reads it (`decodeUTF8`): each
ill-formed byte sequence becomes one U+FFFD, where Go's conversion to runes
gives one U+FFFD for each byte. An encoded surrogate (`ED A0 80`) is one
sequence of three bytes for Java. The cases were checked against
`sf code-analyzer ast-dump`. The engine's run, once ported, needs the
same decoding.

For an Apex file that does not parse, the error is PMD's
`Parse exception: com.google.summit.SummitAST$ParseException: Failed to
parse <file>:` followed by one `Syntax error at <line>:<column>: ...` line
for each syntax error. The line, column and offending token match PMD;
the lists of expected tokens come from apexfmt's grammar, whose token
names and token order differ from apex-parser's.

### Upstream bugs

The port does not reproduce these failures of `sf code-analyzer ast-dump`
5.16.0. The captures of sf in `cmd/testdata/astdump` (`html`,
`xml-language`, `javascript`, `javascript-json-flag`) record upstream's
output; the `.port.*` files next to them hold the port's.

1. **The json format fails for deeply nested trees.** Upstream prints
   "Maximum nested tags exceeded" (exit 1) when PMD's XML has an element
   with children more than 100 elements deep, for example an Apex method
   with 96 nested blocks; the xml format of the same file works. Cause:
   `AstDumpAction.parseAstXmlToNodes` (code-analyzer
   `src/lib/actions/AstDumpAction.ts`, the `new XMLParser({...})` call)
   reads PMD's XML with fast-xml-parser 5.10.1 without setting
   `maxNestedTags`, whose default is 100
   (`src/xmlparser/OptionsBuilder.js`; the check is in
   `src/xmlparser/OrderedObjParser.js`). Two NPSP test classes,
   `ADDR_Cicero_TEST.cls` and `ADDR_MockGoogleGeoAPIResponse_TEST.cls`,
   hit it. The port writes the JSON at any depth.
2. **HTML always fails.** Upstream prints "Failed to parse AST: #document
   is not a valid XML name" for every HTML file. Cause: the root node of
   PMD's HTML tree is named after jsoup's node name, `#document`
   (`pmd-html/.../ast/AbstractHtmlNode.java`, `getXPathNodeName`), and
   PMD's `XmlTreeRenderer` (`pmd-core/.../util/treeexport/XmlTreeRenderer.java`,
   `checkValidName`) rejects names that are not valid XML names. The
   wrapper always selects that renderer (`PmdAstDumper.java`,
   `config.setFormat("xml")`). The port reports that it cannot dump HTML
   files yet.
3. **XML always fails.** Upstream prints "Failed to parse AST: XmlEncoding
   is not a valid XML name" for every well-formed XML file, and the JDK
   parser's `SAXParseException` for the others. Cause: the root node of
   PMD's XML tree has the attributes `XmlEncoding`, `XmlStandalone` and
   `XmlVersion` (`pmd-xml/.../ast/internal/XmlParserImpl.java`, the
   getters of the root node), and `XmlTreeRenderer.checkValidName` also
   rejects names that start with `xml` in any case (`isReservedXmlName`).
   The port reports that it cannot dump XML files yet, for well-formed and
   malformed files alike.
4. **JavaScript always fails.** Upstream prints "Failed to parse AST:
   Language not supported: javascript". Cause: the command offers
   `javascript` (`src/commands/code-analyzer/ast-dump.ts`, the `language`
   flag's options) and `AstDumpAction` passes it to `generateAst`
   unchanged; `PmdEngine.generateAst` (`src/pmd-engine.ts`) hands it to
   the wrapper without the conversion `toPmdLanguageId` makes for rule
   runs, and `PmdAstDumper.java` calls
   `LanguageRegistry.PMD.getLanguageById("javascript")`, which returns
   null because PMD's id is `ecmascript`
   (`pmd-javascript/.../ecmascript/EcmascriptLanguageModule.java`). The
   port reports that it cannot dump JavaScript files yet.

The code-analyzer files are at tag v5.16.0 of forcedotcom/code-analyzer,
the engine files at the 0.46.0 release of forcedotcom/code-analyzer-core,
and the PMD files at `pmd_releases/7.26.0`.

### Parity

`sf code-analyzer ast-dump --file <file> --format xml|json` (sf 2.138.6,
code-analyzer 5.16.0, Java 11) and the port's command were run on every
`.cls` and `.trigger` file of three corpora; stdout, stderr and the exit
status were compared. A file counts once for each format; counts are
xml / json.

| Corpus | Files | Identical | Identical except MapEntryNode hash codes | Both fail, same message | Both fail, expected tokens differ | Only the port fails | Only sf fails |
|---|---|---|---|---|---|---|---|
| this repository's testdata (all but `engines/eslint`) | 228 | 203 / 203 | 2 / 2 | 2 / 2 | 20 / 20 | 1 / 1 | 0 / 0 |
| declarative-lookup-rollup-summaries (all but `.sfdx`) | 156 | 140 / 140 | 16 / 16 | 0 / 0 | 0 / 0 | 0 / 0 | 0 / 0 |
| Nonprofit-Success-Pack | 1102 | 980 / 978 | 118 / 118 | 3 / 3 | 1 / 1 | 0 / 0 | 0 / 2 |

The files both reject are not Apex (sample workspace files and anonymous
Apex scripts). The file only the port rejects is
`apex/testdata/rejected/pmd_ConvertCurrencyInSoqlAndSosl.cls` (see
"Remaining differences" above). The two files only sf rejects in the json
format are those of bug 1; their xml dumps are identical.

`--output-file` (xml and json) and `--json` were compared on 25 of these
files: the written files, stdout, stderr and exit status are identical,
except for MapEntryNode hash codes in two files.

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
- [x] Run the 17 Apex XPath rules in the engine (see "Engine" below)
- [x] Port the Java rules of Apex and the AppExchange rules of Apex (see
      "Apex Java rules")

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

- The 17 XPath rules of PMD's Apex rulesets, read unchanged from the
  vendored `rulesets/category/apex/*.xml`, run on their PMD rule tests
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
`cdata-section` elements with `@Text`, `comment` elements); the 14 XML
rules the engine runs now run on `engines/pmd/xml` (see "XML tree"). The ECMAScript,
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

Files copied from PMD (BSD-style license) for these tests: the 17 rule
test files in `apex/testdata/xpath/` from
`pmd-apex/src/test/resources/net/sourceforge/pmd/lang/apex/rule/*/xml/`.
The rules themselves are read from the rulesets the engine uses
(`rulesets/category/apex/`, see "Engine").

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
  `pmd-apex/src/test/resources/net/sourceforge/pmd/lang/apex/rule/*/xml/`.
- The `.xml` and `.pos.xml` files in `apex/testdata/ast/` are PMD 7.26.0's
  output for each source (MapEntryNode hash codes replaced by `0`); the
  `.json` files are code-analyzer 5.16.0's output with the path replaced by
  `FILE`.
- The other sources in `apex/testdata/ast/` are self-written.
- `apex/internal/astdump/RefDump.java` is self-written; it calls PMD.

## XML tree (`engines/pmd/xml`)

The package builds the tree PMD 7.26.0 builds for XML files
(`pmd-xml/.../lang/xml/ast/internal`): `XmlParserImpl` parses the file with
the JDK's Xerces into a DOM, `XmlNodeWrapper` wraps each DOM node as a PMD
node, and `DOMLineNumbers` gives each node its text region. The XML rules
of the engine run on this tree.

```go
root, err := pmdxml.Parse(text)                 // *xml.Node of type DocumentNode; err is a *xml.ParseError
n.Type, n.Name, n.Value, n.Attrs, n.Children     // the DOM node
n.XPathName(), n.XPathAttributes()               // what XPath sees
n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn
pmdxml.NewXPathDocument(root, "Foo.xml")         // tree for package xpath
pmdxml.ParseWithOptions(text, pmdxml.ParseOptions{NamespaceUnaware: true})
```

### Parsing

PMD parses the text of its `TextDocument` (decoded as UTF-8, byte order
mark removed, line endings normalized to `\n`) with a namespace aware,
non-validating `DocumentBuilder` that keeps comments and white space,
expands entity references, does not coalesce CDATA sections and reads no
external entity. The port reads the file as the Apex rules do
(`decodeUTF8`), normalizes it as PMD does, and tokenizes it with Go's
`encoding/xml` (`Decoder.RawToken`, strict). Xerces checks more than
`encoding/xml` does, so `parse.go` adds the checks and Xerces's messages:

- The XML declaration is scanned as `scanXMLDeclOrTextDecl` scans it
  (pseudo-attribute names and order, version `1.0` or `1.1`, `standalone`
  `yes` or `no`, `?>`) and then replaced by spaces of the same length,
  since `encoding/xml` accepts only version 1.0 and decodes the declared
  encoding. The declared encoding is not used for decoding, as in PMD,
  which hands Xerces a string.
- Start tags are scanned again to get the attributes with their values
  normalized (references replaced, each white space character a space),
  and to report what `encoding/xml` accepts: a missing space between
  attributes, an attribute without `=`.
- The prefixes of elements and attributes are bound after each start tag
  as `XMLNSDocumentScannerImpl` binds them; an unbound prefix, the
  `xmlns` prefix on an element, an empty prefixed namespace binding, a
  namespace declared twice and two attributes with the same local name
  and namespace are errors.
- One root element; only white space, comments and processing
  instructions outside it; one document type declaration before it; end
  tags that match; no processing instruction named `xml` in any case
  after the start; the characters of comments and processing instructions
  and the code points of character references are checked (`encoding/xml`
  checks neither).
- When `encoding/xml` fails, the token where it failed is scanned again
  as Xerces scans it, which gives Xerces's message and position (column in
  UTF-16 code units, the place where Xerces's scanner is when it detects
  the error). For an end of file in a comment, CDATA section or
  processing instruction, Xerces counts a final line break as a column of
  the last line; for an end of file in the document type declaration it
  gives no position.

The processing error is `ParseException: Parse exception: ` followed by the
`SAXParseException`'s `toString`, as upstream logs it. Of 89 malformed
documents for which sf reports a `SAXParseException`, the port reports
the same message and position for 86; the other three are `<?xml?>` (see
"Differences") and upstream bug 5 under "Engine".

The DOM, as Xerces builds it:

- The document's children are the document type, comments, processing
  instructions and the root element. White space outside the root element
  is not kept. The XML declaration is not a node; the document has
  `XmlEncoding` (null without an encoding), `XmlStandalone` and
  `XmlVersion` (`1.0` without a declaration).
- Elements are named by their qualified name as written (`p:url`).
  Attributes include namespace declarations and are sorted by name
  (Xerces's `AttributeMap`). Adjacent character data is one text node;
  CDATA sections, comments and processing instructions are separate
  nodes. A processing instruction's data starts after the white space
  that follows its target.
- Internal general entities of the internal subset are expanded;
  external entities are declared with an empty replacement text, as PMD's
  parser reads none.

### Tree and XPath

`XmlNodeWrapper` names each node by its DOM node name without `#`:
`document`, `text`, `cdata-section`, `comment`, the target of a processing
instruction, the name of a document type, the qualified name of an
element. Every node is an XPath element (the wrapper implements neither
`TextNode` nor `CommentNode`), so elements have an empty string value and
`text()` selects nothing; rules use `text` elements and `@Text`. The
XPath attributes are:

- `document`: the getters `AttributeAxisIterator` finds on `RootXmlNode`:
  `XmlEncoding` (`xs:untypedAtomic ""` when null, so `@XmlEncoding = ""`
  holds without an encoding), `XmlStandalone` (boolean), `XmlVersion`,
  `Image` (null), `BeginLine`, `BeginColumn`, `EndLine`, `EndColumn`;
- `text` and `cdata-section`: `Text`;
- elements: their DOM attributes, as strings;
- other nodes: none.

`DOMLineNumbers` is ported in `linenumbers.go`: in document order, each
node's start is the next occurrence of its markup in the text (`<name`,
`<!--`, `<![CDATA[`, `<?target`, `<!DOCTYPE`, or a text node's value
written with `&`, `<`, `>` and the quotes escaped, then without the quotes
escaped), and its end is computed from the lengths of the markup and the
values. The region is converted to coordinates as for Apex. The results
are PMD's also where they are not the place of the node in the source,
for example the end of `<a ></a >` or of a processing instruction with
several spaces after its target; the one exception is a text node that is
not found (upstream bug 3 under "Engine").

PMD records no suppression comments for XML, so `NOPMD` does not suppress
violations of XML rules (checked with sf).

### Differences

- Documents of XML 1.1 are checked with the characters of XML 1.0: a
  character reference to a control character (`&#1;`), which XML 1.1
  allows, is an error.
- An entity whose replacement text contains markup is an error of the
  port ("... has markup in its replacement text, which this port of PMD's
  XML parser does not parse."). `encoding/xml` would insert the text as
  character data. PMD fails on such a document too, with a
  `NullPointerException` in `DOMLineNumbers.unexpandEntities`.
- `<?xml?>` is an error at column 6 of line 1; Xerces reports column 11.
- Default attribute values declared in the internal subset (`<!ATTLIST>`)
  are not added to the elements; Xerces adds them.
- Parameter entities and other declarations of the internal subset are
  not read.
- Errors `encoding/xml` reports that none of the scans above recognizes
  are reported with `encoding/xml`'s message at the place where it
  stopped. None occurred in the corpora.

### Tests

- `tree_test.go`: PMD's `XmlParserTest` and `XmlCoordinatesTest` with their
  expected dumps (`testdata/ast`, from
  `pmd-xml/src/test/resources/net/sourceforge/pmd/lang/xml/ast/testdata`);
  105 documents in `testdata/trees` (well-formed and malformed) compared
  with PMD's trees and errors, written by `internal/refdump/XmlRefDump.java`
  with code-analyzer's PMD jars (`<name>.pmd.txt`; the 9 documents where
  the port differs on purpose have the port's output in `<name>.port.txt`
  and are listed with the reason in `portDifferences`); declarations,
  attributes, line endings, the located texts of bug 3.
- `rules_test.go`: the 14 XPath rules of XML, read unchanged from the
  vendored rulesets, on their 39 rule test cases: PMD's tests of
  `MissingEncoding` and `MistypedCDATASection` and the tests of the 12
  AppExchange XPath rules from
  `pmd-rules/src/test/resources/sfca/rulesets/appexchange_xml/xml`
  (`testdata/rules`); the XPath view.

### Parity

Trees: `XmlRefDump` and the port dumped every node (name, coordinates,
attributes) of each file, or the error.

| Corpus | Files | Identical | Differ |
|---|---|---|---|
| Nonprofit-Success-Pack (all `.xml`) | 9766 | 9765 | 1: a text PMD does not locate (bug 3) |
| declarative-lookup-rollup-summaries and sf-plugin-use-example (all `.xml`) | 430 | 428 | 2: texts PMD does not locate (bug 3) |
| `xml/testdata/trees`, `testdata/xmlWorkspace` and PMD's XML test resources | 212 | 201 | 11: the 9 files of `portDifferences`, and 2 texts of bug 3 in `testdata/xmlWorkspace` |

## Apex Java rules (`engines/pmd/apex/rules`)

The package ports the 54 Java rules of PMD 7.26.0's Apex category
rulesets and the 13 Java rules of `AppExchange_apex.xml` of
`sfca-pmd-rules` 1.0.0 (code-analyzer-core `e2ac4f9`,
`packages/code-analyzer-pmd-engine/pmd-rules/src/main/java/com/salesforce/security/pmd/apex`).
Each rule class is one Go file named after the rule
(`apexcrudviolation.go`); the shared Java classes are ported once:

| Java | Go |
|---|---|
| `RuleContext.addViolation`, `addViolationWithMessage`, `addViolationWithPosition`; `MessageFormat`'s argument formatting | `rules.go` (`Context`, `FormatArg`) |
| `ApexAnnotationSuppressor`, `NOPMD_COMMENT_SUPPRESSOR` | `suppress.go`, also used by the XPath rules |
| `rule/internal/Helper` | `helper.go` |
| `AbstractNamingConventionsRule` | `naming.go` |
| `AbstractApexUnitTestRule` | `unittest.go` |
| `AbstractAvoidNodeInLoopsRule` | `avoidnodeinloops.go` |
| `metrics/**` (`ApexMetrics`, `StandardCycloVisitor`, `CognitiveComplexityVisitor`, `NcssVisitor`, `ApexMetricsHelper`), `AbstractCounterCheckRule`, `AbstractNcssCountRule` | `metrics.go`, `complexityvisit.go` |
| `PMDApexUtils`, `DetectHardcodedCredentialsBase`, the parts of `SecretsInPackageUtils` the Apex rules use | `appexchange.go` |
| the getters of PMD's node classes and `Node`'s navigation | `apex/ruleapi.go` |

```go
def := rules.Lookup(class)                         // nil when the class is not ported
props, strs, err := def.ResolveProperties(values)  // class defaults, then ruleset values
r, err := def.New(props)
ctx := rules.NewContext(file, ruleName)
r.Apply(root, ctx)                                 // once per file, on the ApexFile node
ctx.Violations()                                   // node, message pattern ("" = rule's), arguments, location
rules.Suppressed(v.Node, v.BeginLine, rules.NOPMDLines(root), ruleName)
```

What is reproduced from PMD:

- The properties each class declares, with their defaults, overridden by
  the ruleset (only ApexCRUDViolation's ruleset sets properties) and by
  rule tests. Regex properties are compiled with regexp2, whose syntax
  agrees with `java.util.regex` for the patterns used; `Matches` is
  `Matcher.matches`, `Find` is `Matcher.find`.
- The traversal of each class: a rule without a target selector walks the
  tree from the root and stops where a visit method does not visit the
  children; `RuleTargetSelector.forTypes` visits every node of the types,
  nested classes included; `descendants()` does not enter a nested class,
  interface, enum or trigger (`isFindBoundary`) unless the Java calls
  `crossFindBoundaries()`.
- Message arguments have the Java types: an `Integer` is formatted with
  grouping separators ("a NCSS line count of 9,209"), a `String` as it is.
- Violations are suppressed as those of the XPath rules: a `NOPMD`
  comment on the begin line of the reported location, or
  `@SuppressWarnings` on the reported node or an enclosing declaration.
- The patterns the rules compile with `java.util.regex` are written for
  Go's `regexp` or regexp2 with Java's meaning (`javaregex.go`): `\s` is
  `[ \t\n\x0B\f\r]`, `CASE_INSENSITIVE` without `UNICODE_CASE` folds ASCII
  letters only, `.` does not match a line terminator, `$` also matches
  before a final line terminator, `\b` counts non-ASCII letters as word
  characters.

Differences from PMD:

- Rules keep no state between files. PMD gives each thread one instance
  of each rule for all its files; two rules keep variables across files
  there (upstream bug 6 under "Engine").
- A property value that does not convert, such as an invalid pattern in
  ApexCRUDViolation's `*AuthMethodPattern` or ApexUnitTestClassShouldHaveAsserts's
  `additionalAssertMethodPattern`, fails the run when the rule is
  created. PMD compiles these patterns when a rule first needs them and
  reports an exception for each file then. The vendored rulesets set
  valid values; only custom rulesets, which the port cannot load yet,
  could set others.
- regexp2 folds non-ASCII letters for `(?i)`, where Java folds ASCII
  letters only, in the two configurable patterns above.
- FieldNamingConventions skips a field without a field declaration,
  where PMD throws a `NullPointerException`; valid Apex always has one.
- Go's `strings.ToUpper`, which the AppExchange credential rules use,
  does not expand `ß` to `SS` as Java's `toUpperCase` does.
- The upstream bugs 6 to 16 under "Engine" are not reproduced.

Rules whose behavior needs a note:

- **UnusedMethod** and **AvoidInterfaceAsMapKey** take their violations
  from ApexLink (`ApexMultifileAnalysis`), which PMD starts only when the
  Apex language property `rootDirectory` (environment variable
  `PMD_APEX_ROOT_DIRECTORY`) names an SFDX project. Code Analyzer does
  not set it. sf reported nothing for an unused private method and for an
  interface implemented by an abstract class with `equals` and
  `hashCode` used as a Map key, without and with the variable set
  (checked on a small SFDX project). The port has no ApexLink, and both
  rules report nothing.
- **TypeShadowsBuiltInNamespace** compares a type's defining type, in lower
  case, with the 177 class names of `com.nawforce.runforce.System` and the
  23 of `com.nawforce.runforce.Schema`. PMD lists these from its class
  path at run time; the port embeds the names listed in code-analyzer
  5.16.0's `standard-types-65.0.0.jar` (the jar's file listing). A nested
  type's defining type is `Outer.Inner`, so only top-level types are
  reported, as in PMD.
- **AvoidSecurityEnforcedOldApiVersion** reads `<file>-meta.xml` with the
  port's XML parser (`engines/pmd/xml`, without namespaces) and reports
  when exactly one `/ApexClass/apiVersion` has a `Double.valueOf` value
  below 48 after truncation to an int. Unreadable or malformed files,
  values that are not numbers and trigger metadata give no violation, as
  upstream. The file is read once per Apex file; upstream reads it for
  each match. It does not look into a query's bind expressions, as
  upstream.
- **CyclomaticComplexity** and **CognitiveComplexity** name a method in a
  trigger "trigger", a method whose image equals the innermost class name
  "constructor" and others "method". **StdCyclomaticComplexity** does not
  visit interfaces, enums or boolean expressions and counts a ternary in
  a field initializer for the class. **ApexDoc** does not report a class
  or interface with an `@IsTest` member, since PMD searches all
  annotations below the node. These are PMD's behaviors.
- The deprecated **NcssConstructorCount**, **NcssMethodCount** and
  **NcssTypeCount** count with the visitor nested in
  `AbstractNcssCountRule`; **NcssCount** with `metrics.internal.NcssVisitor`.
- **ApexAssertionsShouldIncludeMessage** does not visit the arguments of a
  method call, and the unit test rules do not enter classes that are not
  tests, including a nested class of a test class, as in PMD.
- **ApexDangerousMethods** reports a `System.debug` call once for each
  variable with a secret-looking name in it; **InaccessibleAuraEnabledGetter**
  reports a property once for each private or protected getter, as PMD.
- ApexCRUDViolation keeps the calls and methods it collects in insertion
  order where PMD uses a `HashSet` or `HashMap`; the result is the same
  except for upstream bug 10.

### Tests

- `rules_test.go` runs every ported rule on its rule tests
  (`testdata/<rule>.xml`): PMD 7.26.0's for the 54 PMD rules (UnusedMethod
  has none), `pmd-rules`'s for 12 AppExchange rules. 718 test cases (one
  disabled case of ApexCRUDViolation is skipped); counts, lines (`begin`
  or `begin-end`) and messages are compared. All pass; `knownDifferences`
  is empty.
- `design_test.go` runs PMD's metric tests (`testdata/metrics`, the XML
  files of `AllMetricsTest`: cyclomatic, cognitive, NCSS and WMC; 39
  cases) on the ported metrics.
- `security_test.go` ports `ApexSharingViolationsNestedClassTest` (400
  combinations); `appexchange_test.go` tests AvoidSecurityEnforcedOldApiVersion,
  which has no upstream test, with 15 metadata files.
- Each upstream bug has a test (see "Upstream bugs not reproduced"), and
  each group of rules has tests of edge cases (`*_test.go`).
- `engines/pmd/apexjava_test.go` runs all 84 Apex rules on
  `testdata/apexJavaRulesWorkspace` and compares with sf's results
  (`testdata/sf_run_apexJavaRulesWorkspace.json`, see "Parity" under
  "Engine").

Files copied: `testdata/*.xml` from PMD 7.26.0
`pmd-apex/src/test/resources/net/sourceforge/pmd/lang/apex/rule/*/xml/`
(BSD-style) and from `pmd-rules/src/test/resources/sfca/rulesets/appexchange_apex/xml`
of code-analyzer-core `e2ac4f9` (BSD-3-Clause); `testdata/metrics/*.xml`
from PMD's `pmd-apex/src/test/resources/net/sourceforge/pmd/lang/apex/metrics/internal/xml/`.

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
| `xml` | always fails (bug 3 below) | `*UnsupportedLanguageError`: the port builds PMD's XML tree for the rules (`engines/pmd/xml`) but does not render it yet |
| `javascript` | always fails (bug 4 below) | `*UnsupportedLanguageError`: the port does not build PMD's JavaScript tree yet |

The command reports an `*UnsupportedLanguageError` with its message alone,
for example "This port of Code Analyzer cannot dump the AST of XML files:
it does not render PMD's XML tree yet.", and exit status 1.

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

## Engine

The engine ports `PmdEngine` of code-analyzer-pmd-engine 0.46.0 and the
parts of its Java wrapper and of PMD 7.26.0 that decide what the engine
reports. No Java runs: the rules are read from vendored ruleset files, and
the rules that run are evaluated in Go.

### Checklist

- [x] Plugin (`plugin.go`): the `pmd` engine, registered in `main.go`
      after `flow`, as upstream orders its engines; `cpd` is not offered
- [x] Configuration (`config.go`): upstream's fields, defaults, validation
      and messages; `rule_languages` hidden
- [x] Rule definitions: PMD's category rulesets and the AppExchange
      rulesets vendored in `rulesets/`; severities and tags of
      `RULE_MAPPINGS` generated into `rule_mappings.go`
- [x] `describeRules`: the 134 rules of `sf code-analyzer rules -r pmd`,
      by workspace languages and `rule_languages`, cached per workspace
- [x] `runRules`: the 84 Apex rules (17 XPath, 54 PMD Java, 13
      AppExchange Java) on the Apex tree and the 15 XML rules on the XML
      tree; the other selected rules are not run and a warning gives their
      number
- [x] Violations: rule names, PMD's message formatting with rule
      properties, locations, PMD's order
- [x] Suppression: `NOPMD` comments and `@SuppressWarnings` annotations
- [x] Processing errors, progress and log events
- [x] Tests transcribed from `test/` and port tests
- [x] Parity with sf on three projects
- [x] XML rules (2 PMD XPath, 12 AppExchange XPath, 1 AppExchange Java):
      XPath over PMD's XML tree (`engines/pmd/xml`), ProtectSensitiveData
      in Go (`secrets.go`); processing errors with Xerces's messages
- [x] Java rules of Apex (54 PMD rules) and the 13 AppExchange Apex rules
      (Java), in Go in `apex/rules`
- [ ] JavaScript rules (17 PMD XPath, 1 PMD Java, 1 AppExchange XPath):
      skyfire's tree mapped to PMD's Rhino node names
- [ ] HTML rules (1 PMD XPath, 2 PMD Java, 2 AppExchange Java); the
      Visualforce rules (3 PMD Java, 6 AppExchange Java, 2 AppExchange
      XPath) need a Visualforce parser
- [ ] Custom rulesets: XPath rules from user ruleset files, rule
      references with overridden properties and priorities; Java rule
      classes reported
- [ ] `violationSuppressRegex` and `violationSuppressXPath` (no vendored
      rule sets them; custom rulesets can)
- [ ] CPD engine

### Files

| Upstream | Port |
|---|---|
| `src/plugin.ts` | `plugin.go` |
| `src/config.ts` (PMD parts) | `config.go` |
| `src/messages.ts` | `messages.go` (the messages the pmd engine uses, and the port's own) |
| `src/constants.ts` | `catalog.go` (languages, standard and AppExchange rulesets, shared rule names), `config.go` (default file extensions) |
| `src/pmd-rule-mappings.ts` | `rule_mappings.go`, generated by `generate/rule-mappings.js` |
| `src/pmd-engine.ts` | `engine.go`, `catalog.go` (`toRuleDescription`, `toUniqueRuleName`, `fetchRuleInfoByRuleName`) |
| `src/utils.ts` | `engine.go` (`workspaceLiaison`), `config.go` (`extensionToLanguage`) |
| `src/pmd-wrapper.ts`, `src/JavaVersionIdentifier.ts` | not ported: no Java |
| `pmd-cpd-wrappers/.../PmdRuleDescriber.java` | `catalog.go` (`describeRulesFor`, `limitedDescription`) |
| `pmd-cpd-wrappers/.../PmdRunner.java`, `ProgressReporter.java` | `engine.go` (`RunRules`, `runLanguage`, `progressReporter`) |
| PMD ruleset loading (`RuleSetFactory`, `RuleFactory`) | `ruleset.go` |
| PMD `XPathRule.apply`, `RuleContext.makeMessage`, `ApexAnnotationSuppressor`, `AbstractAnnotationSuppressor`, `ViolationSuppressor.NOPMD_COMMENT_SUPPRESSOR`, `RuleViolation.DEFAULT_COMPARATOR` | `apexrules.go`, `xmlrules.go`, `messageformat.go`, `engine.go` (`sortPMDViolations`) |
| PMD `pmd-xml` (`XmlParserImpl`, `XmlNodeWrapper`, `DOMLineNumbers`) | `xml/` (see "XML tree") |
| `pmd-rules/.../xml/DetectSecretsInCustomObjects.java`, `.../utils/SecretsInPackageUtils.java` | `secrets.go` |
| PMD `pmd-apex/.../rule/**/*Rule.java`, `rule/internal/Helper.java`, `AbstractCounterCheckRule`, `metrics/**` | `apex/rules/` (see "Apex Java rules") |
| `pmd-rules/.../apex/*.java`, `.../apex/utils/PMDApexUtils.java` | `apex/rules/` (see "Apex Java rules") |

### Rule definitions

`generate/vendor-rulesets.sh` copies the ruleset files the engine loads
from the jar files of an installed code-analyzer 5.16.0 into `rulesets/`:
PMD's category rulesets of the five languages the wrapper describes
(`PmdRuleDescriber.LANGUAGE_TO_STANDARD_RULESETS` for `apex`,
`ecmascript`, `html`, `visualforce` and `xml`; 15 files) and the rulesets
of `sfca-pmd-rules-1.0.0.jar` (the five AppExchange rulesets of
`SFCA_RULESETS_TO_MAKE_AVAILABLE`, and `examples.xml`). The PMD files in
the jars equal the files of tag `pmd_releases/7.26.0` with
`${pmd.website.baseurl}` replaced by
`https://docs.pmd-code.org/pmd-doc-7.26.0` (checked for all 15). The
AppExchange files equal `packages/code-analyzer-pmd-engine/pmd-rules/src/main/resources/sfca/rulesets`
of code-analyzer-core at `e2ac4f9` (BSD-3-Clause, Salesforce). The files
are embedded in the binary and read when the engine first describes
rules.

`ruleset.go` reads what PMD reads for the describe and the run: the
ruleset name, and for each rule its name, language, class, message,
external URL, description, priority (5, "Low", when missing) and
properties (`value` attribute or `<value>` element, with the type). PMD
leaves out deprecated rule references when it loads a whole ruleset
(`InnaccurateNumericLiteral` in `ecmascript/errorprone.xml`), and so does
the port; deprecated rule definitions such as `ExcessiveClassLength` are
kept, as in PMD.

`RULE_MAPPINGS` gives `NcssCount` the tags `Recommended`, `Apex` and
`Custom` although it is one of PMD's rules (commit `d1313d7` of
code-analyzer-core added it so). The port keeps the mapping, since sf
shows these tags.

### describeRules

As upstream: the relevant languages are the `rule_languages` that have
targeted files in the workspace (all `rule_languages` without a
workspace), sorted. With none, no rules. Otherwise the rules of the
AppExchange rulesets and then of the standard rulesets of these languages
are listed; a rule whose language and name were seen before only adds its
ruleset name (`PmdRuleDescriber`). Each description is the rule's
description trimmed as `String.trim` trims, with white space (`\s` of
Java: space, tab, line feed, vertical tab, form feed, carriage return)
collapsed to one space and markdown links replaced by their text, clipped
to 500 UTF-16 units with "... Learn more: <url>" at a nearby space.
Severities and tags come from `RULE_MAPPINGS`; rule names shared by Apex
and JavaScript get "-javascript" for JavaScript. Rules are sorted by name
with an English collator, as `localeCompare` sorts. The rules are
computed once per workspace (or current folder). Progress events are 5,
14, 77, 86, 95 and 100 (5 and 100 without relevant languages), as the
wrapper's steps give upstream.

### runRules

1. The targeted files of each rule language are found by their lower case
   extension (see bug 2 below).
2. Each rule name is resolved as `fetchRuleInfoByRuleName` does; the
   languages run in the order of their first selected rule, and only those
   with files.
3. The rules of Apex (17 XPath rules and the 67 Java rules of package
   `apex/rules`) and the rules of XML (14 XPath rules and
   ProtectSensitiveData) run; every other selected rule of a language
   with files is not run. When there are any, a warning
   "N of the M selected pmd rules are not ported to this version of the
   pmd engine and were not run, so their violations are not reported." is
   logged (M counts every selected rule) and a Debug log lists them.
4. Each rule's XPath expression is compiled once per run with the rule's
   properties as variables (see "XPath" above).
5. Each Apex file is read as Java's UTF-8 decoder reads it and parsed with
   the suppression marker `NOPMD`; the files are analyzed in parallel. A
   file that does not parse is a processing error with PMD's message,
   `ParseException: Parse exception: com.google.summit.SummitAST$ParseException: Failed to parse <file>:`
   and the syntax errors. Each XML file is read the same way and parsed
   as described under "XML tree"; a file that is not well-formed is a
   processing error with the message
   `ParseException: Parse exception: org.xml.sax.SAXParseException; lineNumber: <line>; columnNumber: <column>; <Xerces's message>`.
   ProtectSensitiveData runs once per XML file on the root node, as PMD
   applies a rule that does not use the rule chain:
   for a file named `*.field-meta.xml`, a field name (the file name
   without that suffix) containing an authentication word (`KEY`,
   `TOKEN`, `SECRET`, ... in `SecretsInPackageUtils`, compared in upper
   case) is reported in a custom object (`__c`) and, when the object's
   `<object>.object-meta.xml` in the folder above `fields` is parsed
   without namespaces and has `/CustomObject/visibility` `Public`, in a
   custom metadata type (`__mdt`) or custom setting
   (`/CustomObject/customSettingsType`); a field name containing a word
   for personal data (`SSN`, `PASSPORT`, ...) is reported unless
   `/CustomField/type` is `EncryptedText` (see bug 4 below). XPath's text
   nodes join adjacent text and CDATA nodes, as in `javax.xml.xpath`.
6. A Java rule of Apex runs once per file on the root node, as described
   under "Apex Java rules", and reports its violations with its message
   pattern and arguments.
   For each node an expression selects, `XPathRule.apply` passes the
   node's image (or else its `Name`, `SimpleName`, `MethodName` or `Value`
   attribute) as argument 0 of the rule's message, and
   `RuleContext.makeMessage` formats the message (see `messageformat.go`
   and bug 1 below) and replaces `${name}` with the value of the rule
   property `name`.
7. A violation of an Apex rule is suppressed, as PMD suppresses it, when
   - its begin line has a `NOPMD` comment: a line comment whose text after
     `//` and white space starts with `NOPMD`, case-sensitive (`//NOPMD`
     counts, `// nopmd` and block comments do not), or
   - the node or an enclosing node (for the root node, also its children)
     has a `@SuppressWarnings` annotation (any case) whose value, split at
     commas and trimmed, has `PMD`, `PMD.<rule name>` or `all`
     (case-sensitive).

   PMD suppresses no violation of an XML rule: its XML parser records no
   `NOPMD` comments.
8. Violations are sorted per language as PMD's report keeps them
   (`RuleViolation.DEFAULT_COMPARATOR`): by absolute path, begin line,
   begin column, message, end line, end column and rule name, strings by
   UTF-16 code units.
9. Each processing error is logged at level Error as upstream logs it:
   "PMD issued a processing error for file '<file>':" and the message
   indented by four spaces.

Progress events are 2, then 2.3, 4.4, 4.7 and 5 when the rules were not
described for the workspace yet, then 6.86, 10.58 and 14.3, one event
whenever the share of started files grew by at least one percent
(computed with `float32` as `ProgressReporter` does and mapped as
upstream maps the wrapper's `[Progress]` lines), and 93.35, 98 and 100.

### Upstream bugs not reproduced

1. **Single quotes in rule messages are removed.** sf reports "Avoid empty
   if statements" for EmptyIfStmt, whose message is "Avoid empty 'if'
   statements"; likewise EmptyWhileStmt, ForLoopsMustUseBraces,
   IfElseStmtsMustUseBraces and WhileLoopsMustUseBraces among the ported
   rules, and among the others "This Queueable doesnt attach a Finalizer"
   (QueueableWithoutFinalizer), "Hardcoding Ids is bound to break"
   (AvoidHardcodingId), "Avoid using with - its bad news"
   (AvoidWithStatement) and the quotes of ConsistentReturn,
   EqualComparison and ScopeForInVariable. Cause: `RuleContext.makeMessage`
   (`pmd-core/src/main/java/net/sourceforge/pmd/reporting/RuleContext.java`)
   formats every message with `java.text.MessageFormat`, where a single
   quote starts a quoted section and is removed, and these messages in
   `category/apex/errorprone.xml`, `category/apex/codestyle.xml` and the
   other category files write single quotes that are not doubled. Other
   messages of the same files double them where they mean a quote
   (`''{0}''` in FieldDeclarationsShouldBeAtStart, `doesn''t` in
   FieldNamingConventions), so the quotes are meant to be printed. The
   port formats messages as `MessageFormat` does, except that a single
   quote is kept as written when the section it would quote contains no
   brace (quoting is needed only for braces). Since PMD sorts violations
   by message, two violations at one location can come in the other order
   than in sf ("Avoid using 'if...else' ..." sorts before "Avoid using if
   ..."). Tests: `TestFormatMessage_keeps_single_quotes_that_quote_no_brace`,
   `TestRunRules_reports_the_quotes_of_rule_messages`,
   `TestRunRules_matches_code_analyzer_on_the_run_workspace`.
2. **A file extension configured with an upper case letter matches no
   file.** With `file_extensions: {apex: [".CLS", ".trigger"]}`, sf finds
   no `.cls` (or `.CLS`) file. Cause: `extractFileExtensions`
   (`src/config.ts`) keeps each extension as written,
   `toExtensionsToLanguageMap` (`src/utils.ts`) uses them as map keys, and
   `WorkspaceLiaison.getRelevantLanguageToFilesMap` (`src/utils.ts`) and
   `PmdEngine.toViolation` (`src/pmd-engine.ts`) look up
   `path.extname(file).toLowerCase()`. The configuration's own validation
   treats extensions without regard to case (it removes duplicates that
   differ in case and rejects an extension listed under two languages in
   any case). The port keeps the configured extensions in the resolved
   configuration and matches them in lower case. Test:
   `TestRunRules_matches_file_extensions_configured_in_upper_case`.

3. **PMD does not locate some texts of XML files, and then loses
   violations or reports wrong end positions.** For a text written with a
   literal `>` (`a > b`), a character reference (`&#104;ttp://...`), a
   reference to an external entity, or both escaped and literal quotes,
   sf reports the text's violation as the processing error
   "ContextedRuntimeException: java.lang.IllegalArgumentException:
   endColumn must be >= beginColumn (= 10), got 9" and drops it, and
   reports the text's element with an end before the end of the text
   (`<url>plain > text javascript:y</url>` at 7:3-7:13 instead of
   7:3-7:38). Cause: `DOMLineNumbers.determineLocation`
   (`pmd-xml/src/main/java/net/sourceforge/pmd/lang/xml/ast/internal/DOMLineNumbers.java`)
   looks for the text's value as `unexpandEntities` writes it (with `&`,
   `<` and `>`, then the quotes, as entity references); when the source
   writes it otherwise, it is not found, `textLength` stays 0, and the node
   gets the region from `nextIndex` to `nextIndex - 1`, which
   `FileLocation` rejects when a rule reports the node; the following end
   offsets are computed from that `nextIndex`. Seven of the XPath rules
   report text nodes. The port gives such a text the place of its source
   text, which the tokenizer gives, and computes the following offsets
   from there (`linenumbers.go`). The corpora have three such texts (one
   in Nonprofit-Success-Pack, two in declarative-lookup-rollup-summaries),
   none of them reported by a rule. Tests:
   `TestParse_locates_texts_that_pmd_does_not_find`,
   `TestParse_builds_the_trees_of_pmd` (`charRefText`, `gtInText`,
   `quotesMixed`, `externalEntity`),
   `TestRunRules_matches_code_analyzer_on_the_xml_workspace`.
4. **ProtectSensitiveData never reports a personal data field whose file
   declares the metadata namespace.** sf reports `DriversLicense__c is a
   potential privacy field and is not an EncryptedText` for a field file
   without `xmlns`, and nothing for the same file with
   `xmlns="http://soap.sforce.com/2006/04/metadata"`, which every field
   file of a Salesforce project has. Cause:
   `DetectSecretsInCustomObjects.checkFieldType`
   (`pmd-rules/src/main/java/com/salesforce/security/pmd/xml/DetectSecretsInCustomObjects.java`)
   evaluates `/CustomField/type[text()!="EncryptedText"]` with
   `javax.xml.xpath` on PMD's DOM, which `XmlParserImpl` parses with
   `setNamespaceAware(true)`; an unprefixed name in XPath 1.0 matches only
   elements without a namespace. The rule's checks of the object file
   (`isCustomSettingsObject`, `isObjectVisibilityPublic`) parse it with
   `parseDocument`, whose `DocumentBuilderFactory` is not namespace aware,
   and there the same kind of expression matches the namespaced
   elements (sf reports `... with public visibility` for namespaced
   object files). The port compares the field file's element names as in
   the object file, by qualified name. Tests:
   `TestProtectSensitiveData_reports_personal_data_fields_that_are_not_encrypted`,
   `TestRunRules_matches_code_analyzer_on_the_xml_workspace`.
5. **Two errors of the JDK's XML parser have wrong messages.** For a
   document type declaration inside an element (`<a><!DOCTYPE a></a>`),
   sf reports "org.xml.sax.SAXException: Scanner State 24 not Recognized "
   without a position, the message of the default case of the scanner
   state switch of the JDK's Xerces (`XMLDocumentFragmentScannerImpl`);
   the port reports "The content of elements must consist of well-formed
   character data or markup." at the `<!`. For an empty prefixed
   namespace binding (`xmlns:p=""`), sf's message names the attribute
   `"prefix="xmlns",localpart="p",rawname="xmlns:p""`: the JDK's
   `XMLNSDocumentScannerImpl.scanAttribute` passes the attribute's `QName`
   object, whose `toString` is that text, to the message
   `EmptyPrefixedAttName`; the port names it `"xmlns:p"`. Both causes are
   read from the messages; the JDK's sources were not at hand. Test:
   `TestParse_builds_the_trees_of_pmd` (`doctypeInContent`,
   `emptyPrefixedNs`).

6. **ApexInsecureEndpoint and ApexXSSFromURLParam keep variables from
   earlier files.** A variable assigned an `http://` literal or a URL
   parameter in one file counts in later files analyzed on the same
   thread when the defining type and the variable name are the same (two
   files that both declare `class Leak`). With 2 such files that assign
   and 399 that only use the variable, sf reported 23 false violations of
   each rule in one run and 21 in another; the number depends on the
   scheduling of PMD's threads. Cause:
   `ApexInsecureEndpointRule.httpEndpointStrings` and
   `ApexXSSFromURLParamRule.urlParameterStrings`
   (`pmd-apex/.../rule/security/`) are instance fields that are never
   cleared; the rules have no target selector, and
   `MultiThreadProcessor.processFiles` gives each thread one copy of the
   rules for all its files. The port keeps the variables of one file.
   Tests: `TestApexInsecureEndpoint_does_not_carry_variables_to_the_next_file`,
   `TestApexXSSFromURLParam_does_not_carry_variables_to_the_next_file`.
7. **ApexCSRF reports a constructor with DML twice when the class is named
   `Init`.** Cause: `ApexCSRFRule.checkForCSRF`
   (`pmd-apex/.../rule/errorprone/ApexCSRFRule.java`) adds a violation
   because the method is a constructor and another because its image, the
   class name, equals "init" in any case. The port reports it once. Test:
   `TestApexCSRF_reports_the_constructor_of_a_class_named_init_once`.
8. **AvoidNonRestrictiveQueries reads `SeeAllData` from the class's first
   annotation, whatever its name.** For `@SuppressWarnings('x') @IsTest(SeeAllData=true)`
   on a class, sf reports the class's queries as if SeeAllData were
   false. Cause: `AvoidNonRestrictiveQueriesRule.visitSoqlOrSosl`
   (`pmd-apex/.../rule/performance/AvoidNonRestrictiveQueriesRule.java`)
   takes the class's annotations with `NodeStream::first` without the
   `isTest` filter it applies to the method's annotations. The port reads
   the class's `@IsTest` annotation. Whether this is a bug is a judgment
   call: the method-level lookup filters, PMD has no test for the class
   case. Test:
   `TestAvoidNonRestrictiveQueries_reads_see_all_data_from_the_isTest_annotation_of_the_class`.
9. **ApexCRUDViolation fails on a call on `Schema.sObjectType` without an
   object name** (`Schema.sObjectType.isAccessible()`): sf logs the
   processing error `ContextedRuntimeException: java.lang.IndexOutOfBoundsException: Index 2 out of bounds for length 2`
   and reports no ApexCRUDViolation for the file. Cause:
   `ApexCRUDViolationRule.extractObjectAndFields` reads
   `listIdentifiers.get(flsIndex + RESERVED_KEYS_FLS.length)` without
   checking the size. The port treats the call as naming no object.
   Test: `TestApexCRUDViolation_goes_on_after_a_call_on_schema_sobjecttype_without_an_object`.
10. **ApexCRUDViolation gives different results from run to run for a
    `Database` DML call in a constructor or static initializer.** sf
    reported the call of `crud/CrudConstructorDml.cls` in 6 of 8 runs.
    Cause: `ApexCRUDViolationRule.getPreviousMethodCalls` passes a
    `HashSet` of nodes, ordered by identity hash code, to
    `mapCallToMethodDecl`, which stops (`break`) at the DML call itself,
    so which of the other calls are resolved depends on that order. The
    port resolves every call but the DML call; a check in a method
    called from another constructor then counts. A judgment call: the
    result PMD gives most often is the other one. Test:
    `TestApexCRUDViolation_maps_every_constructor_call_for_a_dml_call_in_a_constructor`.
    (The rule also keeps the methods of a class in a `WeakHashMap` whose
    keys nothing else references, so the JVM may drop them during a
    garbage collection; this was not observed. The port uses a map.)
11. **CognitiveComplexity and NcssCount report "highest -2147483648"** for
    a class without methods of its own (members only in nested classes or
    properties): "The class 'MetadataService' has a NCSS line count of
    9,209 (limit: 500, highest: -2147483648)." Cause:
    `CognitiveComplexityRule.visit(ASTUserClass)`,
    `CyclomaticComplexityRule.visit(ASTUserClass)` and
    `NcssCountRule.visitTypeDecl` cast
    `MetricsUtil.computeStatistics(...).getMax()`, negative infinity for no
    methods, to `int`. The port reports 0 ("highest 0", "highest: 0").
    CyclomaticComplexity cannot reach it, since its class value is 0
    without methods. A judgment call on the wording. Test:
    `TestComplexityRules_report_highest_0_for_a_class_without_methods`.
12. **CyclomaticComplexity counts the wrong condition for a `for` loop.**
    `StandardCycloVisitor.visit(ASTForLoopStatement)` passes
    `node.descendants(ASTStandardCondition.class).first()` to
    `ApexMetricsHelper.booleanExpressionComplexity`: a ternary expression
    in the initializer is counted for the loop and again for itself; a
    loop without a condition gets the condition of a statement in its
    body; a loop and body without any condition throw a
    `NullPointerException`, which sf reports as the processing error
    `ContextedRuntimeException: java.lang.NullPointerException`, losing
    the file's CyclomaticComplexity violations. The port counts the
    loop's own condition, or nothing. The double counting is a judgment
    call. Test: `TestCyclomaticComplexity_counts_the_condition_of_the_for_loop_itself`.
13. **Several AppExchange rules do not check calls and assignments nested
    in another call or assignment.** `foo(UserInfo.getSessionId())`,
    `req.setHeader('Authorization', 'Bearer ' + UserInfo.getSessionId())`
    (Nonprofit-Success-Pack's `CMT_MetadataAPI.cls`, line 140) and `a = secretToken = 'x'` are not
    reported. Cause: the `visit(ASTMethodCallExpression)` methods of
    `UnauthorizedUseOfGetSessionId`, `DetectInvalidCRUDContentDistribution`,
    `CustomSettingsGetInstanceMisuse` and `DetectHardcodedCredentialsInHttpRequests`
    and `DetectHardcodedCredentialsInVarAssign.visit(ASTAssignmentExpression)`
    (`pmd-rules/.../security/pmd/apex/`) return without visiting the
    node's children, in rules that walk the tree from the root. The port
    checks every call and assignment. A judgment call: the rules may mean
    to look at outer calls only, but their messages are about any use.
    Tests: `TestAppExchange_checks_calls_inside_other_calls`,
    `TestAvoidHardcodedCredentialsInVarAssign_checks_nested_assignments`.
14. **AvoidChangeProtectionUnprotected and AvoidUnsafePasswordManagementUse
    report a call in a nested class once per enclosing class.** Cause:
    `DangerousChangeProtectionMethods` and `DangerousPasswordMethods` visit
    every class (`RuleTargetSelector.forTypes(ASTUserClass.class)`) and
    their visit calls `super.visit`, which visits the nested classes
    again. The port reports each call once. Test:
    `TestAppExchange_reports_calls_in_nested_classes_once`.
15. **AvoidUnsafePasswordManagementUse fails on `System.setPassword` with
    no variable among its arguments** (`System.setPassword('005...', 'x')`):
    sf logs `ContextedRuntimeException: java.lang.NullPointerException` and
    loses the rule's violations in the class. Cause:
    `DangerousPasswordMethods.handleSetPassword` dereferences
    `node.descendants(ASTVariableExpression.class).first()`, which is null.
    The port reports nothing for the call, since no argument can be
    tainted, and keeps the other violations. Test:
    `TestAvoidUnsafePasswordManagementUse_handles_set_password_without_variables`.
16. **AppExchange rules fail on trigger code in a file whose name does not
    end in `.trigger`** (`T.TRIGGER`). Cause: `PMDApexUtils.isTestBlock`
    calls `getInterfaceNames()` on the enclosing class, which is null for
    trigger code. The port treats the code as not test code. Test:
    `TestIsTestBlock_follows_pmd_apex_utils`.

### Other differences

- Java is not run. `java_command` must be a command name or an absolute
  path, as upstream checks before it runs the command; the command is not
  run, so a missing command or an old Java is not reported, and the
  resolved `java_command` is the configured value or null where upstream
  gives the command it found. `java_classpath_entries` is validated as
  upstream validates it and not used. The descriptions of both fields say
  so (`code-analyzer config` shows them).
- `custom_rulesets` is validated and resolved as upstream does, but a
  describe or run of a workspace with files of a rule language fails with
  "This version of the pmd engine cannot load custom rulesets yet ...",
  so that the user's rules are not left out without notice.
- The Fine logs of upstream's java commands (command line, arguments,
  durations, `[JAVA StdOut]` lines) are not emitted; a Fine log names the
  number of files of each language run.
- Processing errors come in the order of the files; upstream's order is
  the order in which PMD's threads finish. The lists of expected tokens in
  syntax errors come from apexfmt's grammar (see "Apex syntax tree").
- Languages whose selected rules are all not ported do not count in the
  progress of a run.
- The XML parser differs from Xerces for documents of XML 1.1, entities
  whose replacement text has markup, `<?xml?>` and attribute defaults of
  the internal subset (see "XML tree").
- `MessageFormat` arguments are strings; a format type such as
  `{0,number}` is ignored. The image of a node is taken as missing when it
  is empty (PMD distinguishes an empty image from none).

### Tests

- `plugin_test.go`: `plugin.test.ts` for the pmd engine, without the Java
  discovery and version tests.
- `engine_test.go`: `pmd-engine.test.ts` and `pmd-rule-mappings.test.ts`.
  The describe tests compare with upstream's goldfiles
  (`testdata/pmdGoldfiles`). Run tests that select rules that are not
  ported select ported Apex rules instead and check the warning; the
  custom ruleset and classpath tests check the error the port reports.
- `run_test.go`: a run of eight rules on `testdata/runWorkspace` compared
  with sf's results (`testdata/sf_run_runWorkspace.json`, captured with
  code-analyzer 5.16.0): `NOPMD` comments in several forms,
  `@SuppressWarnings` on methods and classes with several values, a byte
  order mark with CRLF line endings and characters outside the BMP,
  triggers, an upper case extension; the two upstream bugs; processing
  errors; rule properties; ordering; description clipping; progress with
  cached rules.
- `messageformat_test.go`: `MessageFormat` cases and `${name}`.
- `apex/xpath_test.go`: the 17 rules on their 100 PMD rule tests, read from
  `rulesets/category/apex`.
- `xml_test.go`: a run of the 15 XML rules on `testdata/xmlWorkspace`
  compared with sf's violations and processing errors
  (`testdata/sf_run_xmlWorkspace.json`, captured with code-analyzer
  5.16.0); the workspace has a file for each rule, Salesforce metadata
  with and without the metadata namespace, custom objects, custom
  metadata types and custom settings for ProtectSensitiveData, comments,
  processing instructions, CDATA sections, a document type with an
  entity, a byte order mark with CRLF line endings, and 22 malformed
  files; bugs 3 and 4. ProtectSensitiveData's cases (upstream has no test
  for it: its `ProtectSensitiveDataTest` is empty) and a malformed field
  file.
- `xml/tree_test.go`, `xml/rules_test.go`: see "XML tree".
- `apexjava_test.go`: a run of all 84 Apex rules on
  `testdata/apexJavaRulesWorkspace` compared with sf's violations
  (`testdata/sf_run_apexJavaRulesWorkspace.json`, captured with
  code-analyzer 5.16.0 by `sf code-analyzer run -w apexJavaRulesWorkspace -r pmd:Apex`):
  self-written files for each Java rule of Apex and its edge cases, in
  the folders `bestpractices_codestyle`, `design`, `errorprone_performance`,
  `crud`, `security` and `appexchange`, with the differences of the
  upstream bugs listed in the test. `engine_test.go` runs
  OperationWithLimitsInLoop as upstream's test does.
- `apex/rules/*_test.go`: see "Apex Java rules".

`testdata/samplePmdWorkspace`, `samplePmdWorkspaceFor_W-18808343`,
`pmdGoldfiles` and `custom rules` are copied from
`packages/code-analyzer-pmd-engine/test/test-data` of code-analyzer-core
at `e2ac4f9` (BSD-3-Clause). `xml/testdata/rules` holds PMD's rule tests
of `MissingEncoding` and `MistypedCDATASection` (BSD-style) and the 12
XML rule tests of `pmd-rules` at `e2ac4f9` (BSD-3-Clause);
`xml/testdata/ast` holds PMD's XML parser test files. The files of
`testdata/xmlWorkspace` and `xml/testdata/trees` are self-written; the
`.pmd.txt` files are PMD's output for them.

### Parity

`sf code-analyzer` 5.16.0 (sf 2.138.6, Java 11) and the port under
`force --sf`:

| Comparison | Result |
|---|---|
| `rules -r pmd` without a workspace (`--view detail` and JSON) | identical, 134 rules |
| `rules -r pmd -w .` on declarative-lookup-rollup-summaries and Nonprofit-Success-Pack (JSON) | identical, 134 rules each |
| `compare.sh` of sf-plugin-use-example with the 17 rules: `rules`, `rules --view detail`, `run` (table, detail, threshold), JSON, CSV and SARIF results | identical, 5 violations; `config` differs in the descriptions of `java_command` and `java_classpath_entries` |
| `run` of the 17 rules on declarative-lookup-rollup-summaries | 1142 violations; every field equal except the messages of bug 1; locations in the same order |
| `run` of the 17 rules on Nonprofit-Success-Pack | 3492 violations, as above; 4 processing errors for the same files, with the token lists of apexfmt's grammar |
| configuration errors (unknown key, bad `rule_languages`, duplicate or malformed extensions, bad classpath entries, relative `java_command`) | identical messages |
| `compare.sh` with `-r pmd:XML` (the 15 XML rules) on sf-plugin-use-example (`--workspace force-app`): `rules`, `rules --view detail`, `config`, `run` (table, detail, threshold), JSON, CSV and SARIF results | identical, 7 violations; `config` differs as above, and the output of `run` with result files names each tool's own output folder |
| as above on declarative-lookup-rollup-summaries (`--workspace .`) | identical, 3 violations; sf's standard error also has Node.js's `ESLintIgnoreWarning` for the project's `.eslintignore` |
| as above on Nonprofit-Success-Pack (`--workspace .`, 9766 XML files) | identical, 37 violations |
| as above on `testdata/xmlWorkspace` | 37 violations where sf reports 33 and 23 processing errors where sf reports 22: bug 3 (one violation instead of a processing error, two end columns) and bug 4 (three violations); every other field and the order identical. The processing errors are the same 22 messages; their order on standard error differs (see "Other differences") |
| `run -r pmd:XML` on 95 of the documents of `xml/testdata/trees` | violations identical except for bug 3 (4 files) and `version11ctrl.xml` (XML 1.1, see "XML tree"); processing errors as described under "XML tree" |
| `compare_all.sh` with `-r pmd:Apex` (all 84 Apex rules) on sf-plugin-use-example (`--workspace force-app`): `rules`, `rules --view detail`, `config`, `run` (table, detail, threshold), JSON, CSV and SARIF results | 39 violations; identical except the message of AvoidHardcodingId (bug 1); `config` and the result folder names differ as above |
| as above on declarative-lookup-rollup-summaries (`--workspace .`) | 13,729 violations; every field equal and in sf's order, except bug 1 (messages, and the order of violations at one location, also in the SARIF rule list) and bug 11 (two messages: "highest 0" for "highest -2147483648"); sf's standard error also has Node.js's `ESLintIgnoreWarning` |
| as above on Nonprofit-Success-Pack (`--workspace .`) | 30,735 violations in sf, 30,736 in the port: bug 13 (one call nested in another, `CMT_MetadataAPI.cls` line 140), bug 11 (one message), bug 1; everything else equal and in order. sf 8.4 s, port 3.9 s |
| as above on `testdata/apexJavaRulesWorkspace` (the files the projects do not cover, one folder per category) | 2,133 violations in sf, 2,139 in the port; the 6 violations only sf reports and the 12 only the port reports are bugs 7, 8, 9, 10, 11, 12, 13, 14 and 15 (listed in `apexjava_test.go`); the 2,125 others are equal and in sf's order. sf also reports three processing errors (bugs 9, 12, 15); the port reports none |

The runs took 8.2 s and 10.1 s with sf and 3.3 s and 3.6 s with the port
(i7-14700HX). The run of the XML rules on Nonprofit-Success-Pack took
14.3 s with sf and 2.5 s with the port.

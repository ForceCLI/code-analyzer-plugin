# PMD Engine Port Notes

## Apex syntax tree (`engines/pmd/apex`)

The package builds the tree PMD 7.29.0 builds for Apex: the same node kinds,
XPath attributes and coordinates. It is the base for porting PMD's Apex rules.

### Checklist

- [x] Port Summit AST 3.1.0 node classes (`apex/summit/ast.go`)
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

1. apex-parser 5.3.0 (ANTLR, Java) parses the source. Here apexfmt's ANTLR
   Go parser (`github.com/octoberswimmer/apexfmt/parser`) does, with the
   same two-stage SLL/LL prediction apexfmt uses (`summit/parse.go`). The
   port needs apexfmt v0.72.0 or later, whose grammar has the
   `anonymousUnit` rule, qualified enum values in `when`, multiline strings
   in SOQL and SOSL values, and binds in SOSL `WITH DIVISION` and
   `WITH SPELL_CORRECTION`.
   Before parsing, `determineCompilationType` chooses the entry rule as
   Summit does: `compilationUnit` when a `class`, `enum`, `interface` or
   `trigger` keyword comes before the first `{` (apexfmt's
   `compilationUnit` also accepts a trigger), `anonymousUnit` otherwise.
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

- In apex-parser `whenLiteral` has `(SUB|ADD)* IntegerLiteral`, so
  `ctx.SUB()` is a list that is never null and Summit makes every integer
  `when` value a negation: `when 1` gives
  `LiteralCase/PrefixExpression[@Op='-']/LiteralExpression[@Image='1']`.
  A parenthesized `when` value is the value inside the parentheses.
- Summit takes the value of a multiline string literal with
  `removeSurrounding("'''\n", "'''")`, which removes nothing unless both
  are present: when the opening `'''` is followed by CRLF, `@Image` keeps
  the quotes. Escape sequences are not processed in either kind of string.
- Anonymous Apex (a `.cls` or `.trigger` file without a type declaration,
  including an empty or comment-only file) is an `AnonymousBlock` under
  `ApexFile`, with the statements and members of the file. A top-level
  local variable declaration is a field declaration, whose `Field` nodes
  are added to the `AnonymousBlock`.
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
- A top-level local variable declaration in a trigger body or in anonymous
  Apex is a field declaration in PMD (apex-parser tries
  `triggerMemberDeclaration` or `anonymousMemberDeclaration` before
  `statement`); apexfmt parses it as a statement, and `visitBlockMembers`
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
  it. When `EOF` is the only token of the rule (an empty anonymous unit),
  the Go runtime gives no interval and the Java runtime's starts at `EOF`.
- apexfmt's `anonymousUnit` has no `anonymousBlock` rule; the location of
  the `AnonymousBlock` is computed from its first and last members, or is
  that of `EOF` when there are none, as the Java runtime gives an empty
  rule.
- apexfmt's comment tokens include the whitespace around them; the comment
  builder trims it to get apex-parser's token start, text and position.
- apexfmt's `DOC_COMMENT` requires a line break after `/**`; a one-line
  `/** x */` is a `COMMENT` token there and is recognized by its text.
- apex-parser lexes `/**/` followed by another comment as one doc comment
  reaching to the next `*/`. The port merges the tokens when only whitespace
  and comments lie in between (if code lies in between, apex-parser would
  lex the code as comment; that is not reproduced).

### apexfmt grammar vs. apex-parser 5.3.0

Compared: apexfmt `grammar/ApexParser.g4`, `ApexLexer.g4` at v0.72.0, with
apex-parser `antlr/BaseApexParser.g4`, `BaseApexLexer.g4` at tag v5.3.0.

| Difference | Effect | Handling |
|---|---|---|
| apexfmt lexer is case-insensitive through fragments; apex-parser lowercases its input stream | none | — |
| Comment tokens include surrounding whitespace; `DOC_COMMENT` needs a newline after `/**` | comment positions and doc detection | trimmed and reclassified in `comments.go` |
| `compilationUnit` also accepts `triggerUnit` | none | — |
| Trigger body: `triggerStatement: statement \| blockMemberDeclaration` vs `triggerBlockMember: modifier* triggerMemberDeclaration \| statement` (member first, no constructors) | local declarations become fields in PMD | converted in `visitBlockMembers`; constructor rejected |
| Anonymous Apex: apexfmt's `anonymousBlockMember: statement \| modifier* anonymousMemberDeclaration` tries the statement first; apex-parser's tries the member first (both without constructors) | local declarations become fields in PMD | converted in `visitAnonymousBlockMembers` |
| Compilation type: Summit 3.1.0 is compiled against apex-parser 5.2.0, and the token type it compares with `LBRACE` (207) is `NullLiteral` in 5.3.0, a token the lexer never produces | PMD reads `class`, `enum`, `interface` and `trigger` keywords anywhere in the file, not only before the first `{`, so anonymous Apex that declares a class or uses `Foo.class` after its first `{` fails to parse | not reproduced: the port stops at the first `{` (`determineCompilationType`) |
| Annotations: apexfmt's name is a `qualifiedName` and a value is an `expression`, an annotation or an array; apex-parser's name is an `id` and a value is a `literal` | PMD fails on `@Schema.AuraEnabled`, `@Foo(x=bar)`, `@Foo(x=-1)`, `@Foo(x={'a'})` | rejected (`visitAnnotation`, `visitElementValue`) |
| `methodId` accepts `delete`, `insert`, `merge`, `undelete`, `update`, `upsert` | PMD fails | rejected |
| `id`/`anyId` accept `void`; apex-parser has `VOID DOT CLASS # voidPrimary` | `void foo()` may come as a typeRef; `void.class` fails in Summit | void type refs mapped to `void`; `void` identifiers and `void.class` rejected |
| `%` and `%=` (`MOD`, `MOD_ASSIGN`) | PMD fails to lex | rejected |
| Multiline strings: apexfmt's `TextBlockLiteral` accepts a backslash before any character, including a line break; apex-parser's `MultilineStringLiteral` accepts only its escape sequences (no `\s`), and also a bare CR after the opening `'''` | PMD fails to lex the other escapes; apexfmt fails on a bare CR | other escapes rejected (`checkApexParserTokens`) |
| `instanceOfTypeRef` rule | none | translated like `typeRef` |
| `arrayCreatorRest: (LBRACK RBRACK)+` | PMD fails for more than one pair | rejected |
| `DO statement WHILE` vs `DO block WHILE` | PMD fails without a block | rejected |
| `whenValue` has an `id id` alternative | none | translated like `typeRef id` |
| `whenLiteral`: both have `(SUB\|ADD)* IntegerLiteral \| (SUB\|ADD)* LongLiteral` | Summit parses a long's text with its signs, so `when - -5L` and `when +-5L` fail in PMD | same failure (`longLiteral`) |
| DML: `accessLevel` rule vs inline `AS (SYSTEM\|USER)`, on all six statements including `merge` | none | `SYSTEM()`/`USER()` read in `dml` |
| `expression` alternatives: apexfmt lists `methodCall` before `primary` | `merge a(b) b;` is a call `a(b)` and `b` in apexfmt, `a` and a cast `(b) b` in PMD | not handled (see below) |
| SOQL: `WITH RecordVisibilityContext(...)`, `void` as alias, `FORMULA(...)` anywhere but on the left of a comparison in `WHERE` (apex-parser's `whereFieldExpression`) | PMD fails | rejected (`withClauseBindings`, `checkQuerySyntax`) |
| SOQL `GROUP BY`: apexfmt reads a `selectList` (aliases, subqueries, `TYPEOF`); apex-parser reads field names and functions | PMD fails on the others | rejected (`checkQuerySyntax`) |
| SOQL alias: apexfmt's `soqlSelectAlias` allows the keywords Salesforce accepts as aliases; apex-parser allows any `id` (`SELECT`, `FROM`, `LIMIT`, ...) | PMD accepts aliases that apexfmt and Salesforce reject | — |
| SOQL `ALL ROWS`: apex-parser reads it before the `FOR` clauses, `UPDATE` and `SET OPTIONS`, apexfmt after them, as Salesforce does | PMD fails on `FOR VIEW ALL ROWS`; apexfmt fails on `ALL ROWS FOR UPDATE` and on `ALL ROWS SET OPTIONS`, which Salesforce rejects ("unexpected token: 'SET'") | first rejected (`checkQuerySyntax`); second not reproduced (`testdata/rejected`) |
| SOSL `WITH SPELL_CORRECTION`: apexfmt accepts it without a value | PMD fails | rejected (`soslClausesBindings`) |
| SOSL with-clauses: apexfmt accepts them once each in a fixed order, apex-parser in any order (`soslWithClause*`) | apexfmt fails on other orders | not handled |
| SOSL `fieldList`: apex-parser allows an alias after `TOLABEL(x)`, `CONVERTCURRENCY(x)`, `FORMAT(x)`; Salesforce rejects it ("Expecting ')' but was: '<alias>'", checked by deploying to an org) and apexfmt does too | PMD accepts aliases Salesforce rejects | not reproduced: such a file cannot be deployed (`testdata/rejected`) |
| SOSL `fieldList`: apexfmt allows more fields after a function field that comes first (`Account(toLabel(Name), Id)`), apex-parser only after a plain field | PMD fails when the field list starts with a function and has more fields | rejected (`checkQuerySyntax`) |
| SOQL date literal names (`LAST_N_DAYS` vs `LAST_N_DAYS_N`), `value` alternatives labeled | none | — |

Summit only collects SOQL/SOSL bind expressions from the clauses it visits
(select list subqueries, `WHERE`, `WITH`, `HAVING`, `LIMIT`, `OFFSET`,
SOSL `RETURNING` specs, the binds of `WITH DIVISION` and
`WITH SPELL_CORRECTION`, SOSL `LIMIT`, then the `FIND :x` binding); binds
elsewhere (inside `DISTANCE(...)`, in `SET OPTIONS :x`, and the value
compared with a `FORMULA(...)` in `WHERE`) produce no `BindExpressions`
node. The port visits the same clauses.

### Parity

Reference: PMD 7.29.0 from code-analyzer 5.17.0, run through
`internal/astdump/RefDump.java` (same renderer as `sf code-analyzer ast-dump`;
the CLI adds one newline, checked on samples) with and without the
coordinate attributes. A file matches when both dumps are byte-identical.

| Corpus | Files | Match | Match except MapEntryNode hash codes | Both fail | Only Go fails | Only PMD fails | Differ |
|---|---|---|---|---|---|---|---|
| PMD 7.29.0 test sources (`pmd-apex/src/test/resources/**/*.cls`, `*.trigger`) | 65 | 63 | 1 | 0 | 1 | 0 | 0 |
| PMD 7.29.0 rule test code samples (unique `code` and `code-fragment` texts of `rule/**/xml/*.xml`) | 732 | 732 | 0 | 0 | 0 | 0 | 0 |
| Apex classes and triggers of 12 local projects (open-source and Salesforce samples, `.sfdx` standard library stubs included) | 7089 | 6981 | 95 | 13 | 0 | 0 | 0 |
| `testdata/ast` (self-written and PMD sources, including the 5.17.0 grammar cases) | 45 | 45 | 0 | 0 | 0 | 0 | 0 |
| grammar-difference cases for apex-parser 5.1–5.3 (anonymous Apex, multiline strings, annotations, `when`, SOQL and SOSL clauses) | 90 | 69 | 0 | 17 | 0 | 4 | 0 |

The 13 files of the local projects that both reject are standard library
stubs that use `delete` as a method name, `void` as an identifier or a
qualified class name; for 6 of them the first error message differs (the
port reports a translation error, or apexfmt's token names). The 4 grammar
cases that only PMD rejects are anonymous Apex with a class or enum
declaration after the first `{` (see the compilation type row above).

Measured with PMD 7.26.0 (code-analyzer 5.16.0) and not repeated for 7.29.0:

| Corpus | Files | Match | Match except MapEntryNode hash codes | Both fail | Only Go fails | Only PMD fails | Differ |
|---|---|---|---|---|---|---|---|
| apexfmt formatter test inputs (string literals that start a type) | 132 | 94 | 0 | 36 | 0 | 0 | 2 |
| `sf-plugin-use-example/force-app` | 5 | 5 | 0 | 0 | 0 | 0 | 0 |
| client project sample (every 10th file) | 391 | 346 | 45 | 0 | 0 | 0 | 0 |
| client project, all classes and triggers (local only) | 3909 | 3419 | 489 | 1 | 0 | 0 | 0 |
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

PMD 7.29.0 evaluates XPath 3.1 with Saxon-HE 12.10 over a view of its tree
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
rules the engine runs now run on `engines/pmd/xml` (see "XML tree"), and the
18 ECMAScript and AppExchange JavaScript XPath rules on `engines/pmd/js`
(see "JavaScript rules"). The HTML and Visualforce rules returned the
expected counts on hand-built trees with PMD's node names, and the Apex
example rule passes its test; the HTML and Visualforce XPath rules now run
on `engines/pmd/html` and `engines/pmd/vf` (see "HTML rules" and
"Visualforce rules").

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
- The `.xml` and `.pos.xml` files in `apex/testdata/ast/` are PMD 7.29.0's
  output for each source (MapEntryNode hash codes replaced by `0`); the
  `.json` files are code-analyzer 5.17.0's output with the path replaced by
  `FILE`.
- The other sources in `apex/testdata/ast/` and
  `apex/testdata/rejected/AllRowsBeforeSetOptions.cls` are self-written.
- `apex/internal/astdump/RefDump.java` is self-written; it calls PMD.

## XML tree (`engines/pmd/xml`)

The package builds the tree PMD 7.29.0 builds for XML files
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

The package ports the 55 Java rules of PMD 7.29.0's Apex category
rulesets and the 13 Java rules of `AppExchange_apex.xml` of
`sfca-pmd-rules` 1.0.0 (code-analyzer-core `e2ac4f9`, unchanged at `d8ede21`,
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
  case, with the 180 class names of `io.github.apexdevtools.standardtypes.System`
  and the 23 of `io.github.apexdevtools.standardtypes.Schema`. PMD lists
  these from its class path at run time; the port embeds the names listed
  in code-analyzer 5.17.0's `standard-types-68.0.0.jar` (the jar's file
  listing; 65.0.0 in 5.16.0 lacked `FormulaEvaluationException`,
  `FormulaValidationException` and `IntegrationTest`). A nested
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
  (`testdata/<rule>.xml`): PMD 7.29.0's for the 55 PMD rules (UnusedMethod
  has none), `pmd-rules`'s for 12 AppExchange rules. 727 test cases (one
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
- `engines/pmd/apexjava_test.go` runs all 85 Apex rules on
  `testdata/apexJavaRulesWorkspace` and compares with sf's results
  (`testdata/sf_run_apexJavaRulesWorkspace.json`, see "Parity" under
  "Engine").

Files copied: `testdata/*.xml` from PMD 7.26.0
`pmd-apex/src/test/resources/net/sourceforge/pmd/lang/apex/rule/*/xml/`
(BSD-style) and from `pmd-rules/src/test/resources/sfca/rulesets/appexchange_apex/xml`
of code-analyzer-core `e2ac4f9` (BSD-3-Clause); `testdata/metrics/*.xml`
from PMD's `pmd-apex/src/test/resources/net/sourceforge/pmd/lang/apex/metrics/internal/xml/`.

## JavaScript tree (`engines/pmd/js`)

PMD 7.29.0 parses JavaScript with Mozilla Rhino 1.7.15.1
(`EcmascriptParser.parseEcmascript`): language version `VERSION_ES6`
(code-analyzer's wrapper forces PMD's default version "9", ES2018, which
`determineRhinoLanguageVersion` maps to ES6), IDE mode, comments and
JSDoc comments recorded, trailing comma warnings, reserved words allowed as
identifiers. `EcmascriptTreeBuilder` wraps each Rhino `AstNode` in a PMD
node named by Rhino's `shortName` (`AstRoot`, `FunctionNode`, `Name`, ...),
with the children in the order of Rhino's `visit` methods. The package
builds that tree without Rhino: it parses the file with skyfire's ESTree
parser and translates the ESTree into Rhino's nodes, regions and comment
nodes.

```go
tree, err := js.Parse(text, js.Options{})  // err is a *js.ParseError
tree.Root                                  // *js.Node of kind AstRoot
tree.Comments                              // every comment, with its line and text (for NOPMD)
n.Kind, n.Children, n.XPathAttributes()    // what XPath sees
n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn
js.NewXPathDocument(tree.Root, "Foo.js")   // tree for package xpath
js.ConsistentReturn(tree.Root)             // the functions ConsistentReturnRule reports
js.Options{RhinoQuirks: true}              // Rhino's regions and scopes, for comparing trees
```

### What Rhino parses

Rhino 1.7.15 does not parse much of current JavaScript. With PMD's
settings it reports syntax errors for classes, `import` and `export`
declarations, `async` functions and `await`, spread elements, object rest
and spread, default parameter values, optional chaining (`?.`), `??`,
private class members (`#x`), decorators, computed property keys, getters
and methods in classes, `for (const x of y)` and a comment between `for (`
and the loop's first token. Measured on every `.js`, `.cjs` and `.mjs` file
of seven projects (lwc-recipes, dreamhouse-lwc, ebikes-lwc, NebulaLogger,
Nonprofit-Success-Pack, declarative-lookup-rollup-summaries,
sf-plugin-use-example):

| Project | JavaScript files | Files with Rhino errors |
|---|---|---|
| lwc-recipes | 287 | 281 |
| dreamhouse-lwc | 46 | 45 |
| ebikes-lwc | 45 | 42 |
| NebulaLogger | 54 | 50 |
| Nonprofit-Success-Pack | 378 | 221 |
| declarative-lookup-rollup-summaries | 62 | 15 |
| sf-plugin-use-example | 9 | 4 |
| total | 881 | 658 |

The first error of 578 files is an `import` declaration and of 57 an
`export` declaration; the other first errors are spread or rest (15),
`class` (3), `async` (2), `??` (1), a comment in a `for` header (1) and a
JSON file (1). The files have 22,173 errors in all, mostly "syntax error",
"missing ; before statement" and "identifier is a reserved word: import"
or "await". PMD does not report them: see upstream bug 17 under "Engine".
Rhino also reports "TypeError: redeclaration of const x" for a `const`
declared again in a sibling block, because it defines `const` names in the
enclosing function (`Parser.defineSymbol`); it still builds the whole tree,
so this error does not change PMD's results.

### Parsing

The file is read as for the other languages (`decodeUTF8`) and normalized
as PMD's `TextDocument` normalizes it (byte order mark removed, line
endings `\n`), so that offsets in UTF-16 code units are PMD's offsets.
skyfire parses it with `estree.FlavorBabel`, JSX and `SourceType:
"module"`, the options of Code Analyzer's ESLint engine for JavaScript
(`@babel/eslint-parser`), so that decorators parse. A file that is not a
valid module is parsed again as a script, so that scripts using what
modules forbid (`with`, legacy octal literals, reserved words of strict
mode) are analyzed; when both fail, the error of the parse that read
further is reported. A file is a module, for the scopes below, when it has
an `import` or `export` declaration.

### Translation

Each ESTree node that Rhino also parses becomes the node Rhino's `Parser`
creates, with Rhino's children and region. The regions follow the
`Parser` methods: a statement starts at its first token and includes its
semicolon (`autoInsertSemicolon`); a `FunctionNode` starts at `function`,
an arrow function at its parameters, a method of an object literal at its
`(` and a getter or setter at its property name; a `Name` is measured by
its identifier; a number keeps its source text with the radix prefix in
lower case (`0x1F`); `a || b || c` and `a && b && c` are right associative
(`orExpr`, `andExpr`); each pair of parentheses is a
`ParenthesizedExpression` except those of an `if`, `while`, `do`,
`switch` or `with` condition, those around the only argument of a call
and those of a parameter list (also around a destructured parameter, which
`arrowFunction` unwraps); an array hole is an `EmptyExpression` at the comma after it, and a missing
part of a `for` header an `EmptyExpression` at its semicolon; `case`
statements are children of their `SwitchCase`; a `catch` block is a
`Scope`; a concise arrow function's body is a `Block` holding a
`ReturnStatement`.

Comments: Rhino's parser makes some comments statements of a statement
list (`Parser.parse`, `parseFunctionBody`, `statements()` through
`statement()`, and a switch case's loop) and skips the others. The port
adds, to the root, a function body, a block or a case, each comment between
its statements, except those that the parse of the preceding statement
takes:

- all comments after a statement that ends without a semicolon in an
  expression (the expression's parse skips comments while it looks for an
  operator), after an `if` without `else` (`matchToken(ELSE, true)`),
  after a `do` loop without a semicolon and after a `try` without
  `finally`;
- one comment for each `statement()` call that ends at the statement, when
  the comment starts on the line Rhino records for that statement (its
  inline comment): the line of the statement's keyword or first token, of
  the `(` of a `switch`, of the `.`, `[`, `(` or `?` of an expression
  statement that starts with a name, and so on (`lineno` in `build.go`).
  Function declarations directly in the root or a function body get no
  inline comment.

In a case, the first remaining comment on the line of `case` is the case's
inline comment. Comments between `switch (...) {` and the first case are
not in the tree. This reproduces, among others, that a comment after a
`return` on a line of its own is a sibling of the `return` (UnreachableCode
leaves such comments out, bug 29).

Scopes (`Name.isLocalName`, the attributes `LocalName` and `GlobalName`):
the scope nodes are `AstRoot`, `FunctionNode`, `Scope`, the loops and
`LetNode`. `var`, `const`, function declarations, parameters and the names
of destructured parameters are defined in the enclosing function or root,
`let` in the enclosing scope node, as `Parser.defineSymbol` does. A name
is local when the scope that defines it is not the root, or, in a module,
when it is the root. Every `Name` is looked up, including property names.

Attributes: those of PMD's node classes (`AttributeAxisIterator`), with
`Image` null on every node (PMD 7 gives ECMAScript nodes no image).
`SideEffects` is Rhino's `hasSideEffects` (by node type and operator; an
expression statement outside a function has `Result` and side effects).
`NumberLiteral` has `NormalizedImage` and `Inaccurate` as
`ASTNumberLiteral` computes them (`Inaccurate` compares the literal's
exact value with the decimal of the nearest double). `NumComments` is the
number of comments in the file.
`TrailingComma` is set on an array or object literal whose last token
before the closing bracket is a comma.

`JsDoc` (`jsdoc.go`): Rhino's parser keeps the last JSDoc comment (a block
comment that starts with `/**`, `/**/` included) that its token stream has
scanned (`Parser.recordComment`) and hands it to the node it creates at
some points of the parse (`getAndResetJsDoc`), which also forget it. A
comment is scanned when the parser peeks the token after it, so the node
that gets a comment depends on how far the parser has read. The builder
takes the pending comment at the same points, in the same order, with the
position up to which Rhino has scanned:

| Rhino | Node | Scanned up to |
|---|---|---|
| `function()` | `FunctionNode` | the `(` of the parameters |
| `parseFunctionParams` | each parameter `Name` | the name |
| `parseFunctionBody` | none (the comment is dropped) | the `}` of the body, or the token after an expression body |
| `arrowFunction` | `FunctionNode` | `=>` |
| `variables` | `VariableDeclaration`; each `VariableInitializer` | `var` or `const` (the token or comment after `let`); the name or pattern |
| `assignExpr` | `Assignment`; or, before `;`, the expression | the operator; the `;` |
| `parenExpr` | `ParenthesizedExpression` (also the dropped parentheses of arrow parameters) | `(`, or else `)` |
| `objectLiteral` | `ObjectLiteral`; each property name; none after each property | `{`; the first token or comment after `{` or `,`; the token after the property |
| `tryStatement`, catch, `withStatement` | `TryStatement`, the catch `Name`, `WithStatement` | `try`, the name, `with` |

`assignExpr` takes the comment for the expression before `;` only when
one is pending, and parses each operand of a comma expression, so of
`a, b;` the operand `b` gets it. The same points apply to the syntax Rhino
does not parse: a class method is a `FunctionNode` with the comment
pending at its `(`.

### Modern syntax

Syntax Rhino does not parse is mapped to the nearest Rhino node, so that
each rule finds what its documentation describes in it:

| ESTree | PMD node | Notes |
|---|---|---|
| `ClassDeclaration`, `ClassExpression` | `FunctionNode` named by the class | children: the `Name`, the superclass expression, a `Block` holding the members; `NumParams` 0. A class declaration defines its name in the enclosing scope, as `let` does |
| `MethodDefinition` (method, constructor, `get`, `set`) | `FunctionNode` named by its key | `Getter` or `Setter` set for accessors; region from the key, or from `static`, `async`, `get` or `set`, to `}` |
| `PropertyDefinition`, `AccessorProperty` (field) | `ObjectProperty` of its key and value | `Operator` `=`; not an `Assignment`, so GlobalVariable does not report fields |
| `StaticBlock` | `FunctionNode` without a name | its statements in a `Block` |
| a comment between class members | `Comment` in the class's `Block` | every such comment; Rhino's inline comments do not apply |
| `Decorator` | `ExpressionStatement` of its expression | placed before the member or class it decorates, in the class's `Block` |
| `PrivateIdentifier` | `Name` | identifier with `#` |
| `ImportDeclaration` | `VariableDeclaration` with `Const` | one `VariableInitializer` per imported name, without an initializer; the names are defined in the root |
| `ExportNamedDeclaration`, `ExportDefaultDeclaration` with a declaration | the declaration | |
| `ExportDefaultDeclaration` with an expression | `ExpressionStatement` | region of the whole statement |
| `ExportNamedDeclaration` without a declaration, `ExportAllDeclaration` | no node | |
| `async` functions and methods | `FunctionNode` | |
| `AwaitExpression` | `UnaryExpression` with `Operator` `await` | |
| `SpreadElement`, `RestElement` in a literal or pattern | `UnaryExpression` with `Operator` `...` | in an object literal wrapped in an `ObjectProperty` with `Operator` `...` |
| `RestElement` parameter | `Name` | as Rhino represents a rest parameter |
| `AssignmentPattern` (default value) | `Assignment` with `Operator` `=` | its left side is defined as a parameter or binding |
| `ChainExpression` (`a?.b`, `a?.()`) | the `PropertyGet`, `ElementGet` or `FunctionCall` | |
| `??`, `??=`, `&&=`, `\|\|=` | `InfixExpression`, `Assignment` with that operator | |
| computed property key | the key expression as the property's left child | |
| `ImportExpression` | `FunctionCall` of a `Name` `import` | |
| `MetaProperty` (`new.target`, `import.meta`) | `PropertyGet` of two `Name`s | |
| `Super` | `KeywordLiteral` with `Literal` `super` | |
| `for (const x of y)`, `for await` | `ForInLoop` with `ForOf` | |
| optional `catch` binding | `CatchClause` without a `Name` | |
| `JSXElement`, `JSXFragment` | `XmlLiteral` | `XmlString` for the source text between expressions in braces, an `XmlExpression` for each (with `XmlAttribute` in an attribute), as Rhino represents an E4X literal |

### `RhinoQuirks`

With `Options{RhinoQuirks: true}` the tree reproduces the Rhino behaviour
that "Upstream bugs not reproduced" lists as bugs 22, 23 and 24: the regions of
unary expressions, concise arrow functions, `throw` without a semicolon,
`do` loops without a semicolon, switch cases without statements, catch
blocks, tagged templates, generator declarations, a line comment that ends
the file and a variable after a comment, and the scopes of arrow
functions, catch parameters and destructured variables. It exists to
compare the tree with PMD's; the engine does not use it.

### Differences

- `NumComments` counts every comment; Rhino's count can be lower (bug 21).
- A file skyfire cannot parse is a processing error (bug 17); one that
  Rhino rejects is analyzed.
- Labeled loops, a `catch` without a parameter and characters outside the
  Basic Multilingual Plane: see bugs 20, 25 and 26.

### Tests

- `tree_test.go`: the trees of `testdata/trees` (self-written sources for
  comments, statements, expressions, functions and scopes, and five files
  of PMD's `pmd-javascript/src/test/resources/.../ecmascript/ast/testdata`)
  built with `RhinoQuirks` are compared with PMD's
  (`<name>.pmd.txt`, written by `internal/refdump/JsRefDump.java`, `JsDoc`
  included; `jsdoc.js` has a JSDoc comment at each point of the table
  above); the five files listed in `portDifferences` have the
  port's tree in `<name>.port.txt` (labeled loops, and three PMD files
  Rhino does not parse or that are not JavaScript). Tests of the regions
  and scopes of the upstream bugs with and without `RhinoQuirks`, of the
  modern syntax mapping, of module scopes, of the syntax error, of number
  attributes, of the JSDoc comments of class methods, of a destructured
  parameter (whose parentheses are those of the parameter list, as for a
  name) and of ConsistentReturn. `TestTreeDump_writes_pmds_xml_dump`
  compares the XML dump of `testdata/ast/Literals.js` with PMD's
  (`Literals.pmd.xml`).
- `internal/jsdump` writes the port's trees in JsRefDump's format, or with
  `-xml` in the format of `ast-dump`, for comparing corpora.

### Parity

`JsRefDump` and `jsdump -quirks` dumped every node (name, coordinates,
attributes except `JsDoc` and `NumComments`) of the 223 files of the seven
projects that Rhino parses without errors: 214 are identical. The other 9
are 8 files with labeled loops (bug 20) and `prism.min.js` of
NebulaLogger, for which PMD fails (bug 25). The 114 code snippets of the rule
tests: identical except 9 that are not JavaScript (see "JavaScript rules")
and those with syntax Rhino does not parse.

The XML dumps of `ast-dump` (names and attributes, `JsDoc` included, no
coordinates) were compared for the 15,451 `.js` files of ten projects
(the seven above, salesforcedx-vscode, aura and lwc; see "AST dump"). Of
the 8,104 files Rhino parses without errors, `jsdump -quirks -xml` gives
PMD's dump for 7,977; 19 differ only in `NumComments` (bug 21), 8 in the
regions of comments after a character outside the Basic Multilingual
Plane (bug 26) and 3 in the attributes of hexadecimal literals above
2^31-1 (bug 27); PMD fails on 62 (bug 25) and skyfire on 35 (Aura
library files that are a function expression without a name).

## JavaScript rules

code-analyzer maps 19 JavaScript rules: 17 XPath rules of PMD's
`category/ecmascript` rulesets, PMD's Java rule ConsistentReturn and the
AppExchange XPath rule AvoidLwcBubblesComposedTrue. The XPath rules run on
the tree of `engines/pmd/js` (`jsrules.go`), unchanged except
GlobalVariable and UnreachableCode, whose expressions `xpathOverrides`
(`xpathoverrides.go`) replaces because of upstream bugs 28 and 29. The
vendored rulesets keep PMD's expressions, so that
`generate/vendor-rulesets.sh` can refresh them; an override applies only
while the vendored expression is the one it replaces, which
`TestXPathOverrides_apply_to_the_vendored_rules` checks.
ConsistentReturnRule is ported in `js/rules.go`: a function is reported
when its own `return` statements, those whose nearest enclosing function
is it, include one with a result and one without.

As for the other languages, `XPathRule` gives the rule's message the
node's image or else its `Name`, `SimpleName`, `MethodName` or `Value`
attribute; ECMAScript nodes have no image, so InaccurateNumericLiteral
gets the literal's `Value`. For a `Name` the port gives its identifier
(bug 18).

A violation is suppressed when a comment on its begin line contains
`NOPMD` anywhere in its text (`EcmascriptParser.parse`); the line of a
block comment is the line it starts on. JavaScript has no
`@SuppressWarnings`.

### Tests

`engines/pmd/jsrules_test.go` runs the 19 rules, read from the vendored
rulesets, on their rule tests (`js/testdata/rules`, with the
`rule-property` values of each test): PMD 7.29.0's tests of the 18 PMD
rules and `pmd-rules`'s test of AvoidLwcBubblesComposedTrue, 114 cases.
105 pass (counts, lines and messages); 9 are not run because their code is
not JavaScript, which Rhino parses and skyfire rejects
(`jsTestsNotApplicable`): six declare a function without a name
(GlobalVariable, ScopeForInVariable), two declare `const` or `let` names
twice in one scope (UnnecessaryBlock #2305), one declares a name twice
with `const` (UnnecessaryBlock #4129), and one writes `{,}`
(AvoidTrailingComma).

`engines/pmd/jsworkspace_test.go` compares a run of the 19 rules on
`testdata/jsWorkspace` with sf's (`testdata/sf_run_jsWorkspace.json`); see
"Tests" and "Parity" under "Engine".

Files copied: `js/testdata/rules/*.xml` from PMD 7.26.0
`pmd-javascript/src/test/resources/net/sourceforge/pmd/lang/ecmascript/rule/*/xml/`
(BSD-style) and `AvoidLwcBubblesComposedTrue.xml` from
`pmd-rules/src/test/resources/sfca/rulesets/appexchange_javascript/xml` of
code-analyzer-core `e2ac4f9` (BSD-3-Clause); `js/testdata/trees/pmd_*.js`
from PMD's `pmd-javascript/src/test/resources/net/sourceforge/pmd/lang/ecmascript/ast/testdata`.
The `.pmd.txt` files are PMD's output for the sources. Rhino's source was
read to write the translation; no Rhino code is copied.

## HTML tree (`engines/pmd/html`)

PMD 7.29.0 parses HTML with jsoup 1.23.2's XML parser
(`pmd-html/.../ast/HtmlParser.java`: `Parser.xmlParser().setTrackPosition(true).parseInput`;
the positions jsoup records are used only by the CPD lexer),
not with jsoup's HTML5 tree builder. `HtmlTreeBuilder` wraps each jsoup
node in a PMD node (`ASTHtmlDocument`, `ASTHtmlElement`, `ASTHtmlTextNode`,
`ASTHtmlComment`, `ASTHtmlCDataNode`, `ASTHtmlDocumentType`,
`ASTHtmlXmlDeclaration`) and `LineNumbers` gives each node its text
region. The package ports the parts of jsoup that this uses and builds
the same tree.

```go
root := html.Parse(text)                    // *html.Node of type DocumentNode; reading HTML does not fail
n.Type, n.Name, n.Attrs, n.Text, n.Children // jsoup's node
n.Attribute("rel"), n.HasAttribute("alt")   // ASTHtmlElement.getAttribute, hasAttribute (names ignoring case)
n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn
html.NewXPathDocument(root, "Foo.html")     // tree for package xpath
html.ParseWithOptions(text, html.Options{Quirks: true}) // PMD's tree and regions, for comparing trees
html.Dump(root)                             // the format of internal/refdump/HtmlRefDump.java
```

### What jsoup's XML parser does

`XmlTreeBuilder` keeps the case of names (`ParseSettings.preserveCase`)
and has an empty `TagSet`, so jsoup knows no HTML element: there are no
implied `html`, `head` or `body` elements, no foster parenting and no
adoption agency, no void elements and no elements whose content is text.
Its tree construction is four rules: a start tag's element is appended to
the current element and opened unless the tag ends in `/>`, after the
most recently opened elements are closed while 512 are open
(`TreeBuilder.enforceStackDepthLimit`; jsoup 1.22.2 had no limit for
XML); an end tag closes the nearest open element of the same name
(case-sensitive; 1.22.2 looked only among the 256 most recently opened)
and the elements opened after it; an end tag without such an element is
ignored; the elements still open at the end of the text stay open.

The tokenizer is jsoup's HTML5 tokenizer with its XML syntax:
`<?name ...>` and `<!NAME ...>` are XML declarations (`#declaration`);
`<![CDATA[...]]>` is a CDATA section (`#cdata`); a document type may have
an internal subset in brackets; character references are decoded in text
and attribute values; `<` followed by anything but a letter, `/`, `!` or
`?` is text; `</>` is ignored and `</` followed by anything but a letter
starts a bogus comment, as does `<?` followed by anything but a letter;
an end of the text inside a tag drops the tag. Attribute names may
contain `"`, `'` and `<`; an unquoted value ends only at white space or
`>`, so `src={x}/>` has the value `{x}/` and does not close the element.
Duplicate attributes are removed, keeping the first (case-sensitive).

### Port

- `scan.go` and `tokenizer.go` port the states of jsoup's
  `TokeniserState` that the XML parser reaches (Data, TagOpen,
  EndTagOpen, MarkupDeclarationOpen, MarkupProcessingOpen, TagName, the
  attribute states, SelfClosingStartTag, BogusComment, the comment
  states, the document type states with DoctypeInternalSubset, and
  CdataSection), `Tokeniser.consumeCharacterReference` (numeric references
  with the Windows-1252 table, named references, jsoup's prefix matching
  of the 106 base entities in text, the attribute rules) and the parts of
  `CharacterReader` and `Token.Tag` they use. The names of jsoup's base
  entities are copied from `EntitiesData`; the other named references come
  from the table of Go's `html` package (HTML5's table, as jsoup's
  extended entities).
- `tree.go` ports `XmlTreeBuilder` (insertElementFor, popStackToClose and
  the insert methods) and the node classes PMD wraps.
- `linenumbers.go` ports `LineNumbers.determineLocation` and PMD's
  conversion of offsets to lines and columns (UTF-16 code units, as for the
  other languages).
- The file is read as Java's UTF-8 decoder reads it (`decodeUTF8`) and
  normalized as PMD's `TextDocument` normalizes it (byte order mark
  removed, line endings `\n`). PMD's HTML parser never fails, and neither
  does the port.

Without `Options.Quirks` the port does not reproduce upstream bugs 30 to
34 and 37 (see "Upstream bugs not reproduced" under "Engine"):

- the content of `script` and `style` elements (any case) is one text
  node up to the element's end tag (`</script` in any case followed by
  white space, `/` or `>`), as HTML reads it, and that end tag closes the
  element; `<script/>` is an empty element;
- the void elements of HTML (`area`, `base`, `br`, `col`, `embed`, `hr`,
  `img`, `input`, `keygen`, `link`, `meta`, `param`, `source`, `track`,
  `wbr`, any case) have no content; an end tag of the same name right
  after the start tag (`<img ...></img>`) is the element's end tag;
- each node has the region of its source: an element from its `<` to the
  `>` of its start tag, or to the end of the end tag that closed it,
  written in any form (`</p >`, `</p` and `>` on the next line); an
  element closed by the end tag of an enclosing element, or by none, ends
  where its last child ends, as in PMD; text nodes, comments, CDATA
  sections, document types and declarations cover their source. A region
  ends after its last character, so an element ends after its last `>`,
  as in PMD 7.29.0 (7.26.0 ended regions one character earlier; PMD
  #7166).

`Options.Quirks` reproduces PMD: content of `script` and `style` read as
markup, void elements holding the nodes that follow them, and
`LineNumbers`' regions (searches for `<name`, `<!--`, `<![CDATA[` and
`<?` with PMD's `Chars.indexOf`, which finds nothing from a negative
offset, a start tag ending at its first `>`, a comment ending at the next
`-->` or `>`, texts measured by their decoded length, an element's end tag
recognized only as `</name>` at the place LineNumbers reached, regions
PMD rejects reported as LOCERR). The engine does not use it.

### Tree and XPath

Each node is named by jsoup's node name: the tag name as written,
`#document`, `#text`, `#comment`, `#cdata`, `#doctype` and
`#declaration`. Text nodes and comments are XPath text and comment nodes
(`ASTHtmlTextNode` and `ASTHtmlComment` implement PMD's `TextNode` and
`CommentNode`); the string value of a text node is its normalized text
(`TextNode.text`: each run of white space and no-break spaces one space,
zero-width spaces and soft hyphens removed). The other nodes are elements
whose XPath attributes are the getters `AttributeAxisIterator` finds
(`BeginLine`, `BeginColumn`, `EndLine`, `EndColumn`, `Image` (null),
`NodeName`; `Text` and `WholeText` of a text node, `Data` of a comment,
`Text` of a CDATA section, `Name`, `PublicId` and `SystemId` of a document
type, `Name` of a declaration) followed, for an element, by its attributes
as strings (`ASTHtmlElement.getXPathAttributesIterator`).

PMD records no suppression comments for HTML (`HtmlParser` passes an
empty suppression map), so `NOPMD` does not suppress violations of HTML
rules (checked with sf).

### Differences

- jsoup's `AfterDoctypeSystemKeyword` emits the document type and stays
  in that state for a character other than white space, a quote or `>`
  after `SYSTEM`; the port reads the rest as a bogus document type.
- A numeric reference to a surrogate gives U+FFFD, since a Go string
  cannot hold a lone surrogate; jsoup keeps the code unit.

### Tests

- `html/tree_test.go`: the trees of `html/testdata/trees` built with
  `Options.Quirks` are compared with PMD's (`<name>.pmd.txt`, written by
  `html/internal/refdump/HtmlRefDump.java` with code-analyzer 5.17.0's PMD
  jars): 17 self-written files for the tokenizer's states, one for the
  limit of 512 open elements (`depth.html`), and the four files of
  PMD's `pmd-html/src/test/resources/.../html/ast/testdata`
  (`pmd_*.html`), all identical. PMD's `HtmlTreeDumpTest` and
  `PositionTest` with their expected dumps (`html/testdata/ast`, printed
  as PMD's `RelevantAttributePrinter` and `CoordinatesPrinter` print them),
  with and without quirks; PMD's `HtmlXPathRuleTest` and
  `HtmlJavaRuleTest`; the regions without and with quirks; character
  references.
- `html/internal/htmldump` writes the port's trees in HtmlRefDump's
  format, for comparing corpora.

### Parity

`HtmlRefDump` with PMD 7.29.0 (code-analyzer 5.17.0) and `htmldump -quirks`
dumped every node (name, coordinates, getters and attributes) of every
file with an extension of
the HTML language (`.html`, `.htm`, `.xhtml`, `.xht`, `.shtml`, `.cmp`)
outside `node_modules` and `.git` of these corpora:

| Corpus | Files | Identical |
|---|---|---|
| lwc-recipes, dreamhouse-lwc, ebikes-lwc, NebulaLogger, Nonprofit-Success-Pack, declarative-lookup-rollup-summaries, sf-plugin-use-example | 350 | 350 |
| aura (Aura components and the CKEditor samples) | 970 | 970 |
| lwc (LWC's templates and test fixtures) | 2,885 | 2,885 |
| nppatch, salesforcedx-vscode | 437 | 437 |
| flyingsaucer (XHTML), hugo (templates) | 561 | 561 |
| total | 5,203 | 5,203 |

The files include 30 whose PMD tree has elements in `script` or `style`
content (bug 30), and flyingsaucer's `tests/regress/xhtml/support/index.html`,
whose `</table>` closes an element opened more than 256 elements before
it. With PMD 7.26.0 the 45 empty files of lwc had document regions PMD
rejected, and Nonprofit-Success-Pack's `NPSP_Robot_Library.html` had four
comments that LineNumbers did not find (bug 34); with 7.29.0 no node of
the corpora is LOCERR.

## HTML rules

code-analyzer maps 5 HTML rules: PMD's XPath rule AvoidInlineStyles, PMD's
Java rules UnnecessaryTypeAttribute and UseAltAttributeForImages
(`category/html/bestpractices.xml`), and the AppExchange Java rules
AvoidHardCodedCredentialsInAura and AvoidUnescapedHtmlInAura
(`sfca/rulesets/AppExchange_html.xml`). They run on the tree of
`engines/pmd/html` (`htmlrules.go`).

- AvoidInlineStyles: `//*[@style]`, replaced by
  `//*[@*[lower-case(local-name()) = 'style']]` in `xpathOverrides`
  (bug 36).
- UnnecessaryTypeAttribute (`html/rules.go`, from
  `UnnecessaryTypeAttributeRule.java`): a `script` element with a `type`
  attribute, and a `link` element with a `type` attribute and `rel`
  `stylesheet`, names and `rel` compared ignoring case, as upstream does.
- UseAltAttributeForImages (`html/rules.go`, from
  `UseAltAttributeForImagesRule.java`): an `img` element without an `alt`
  attribute; `img` in any case where upstream selects only `img` (bug 36).
- AvoidHardCodedCredentialsInAura (`htmlrules.go`, from
  `DetectHardCodedCredentialsInAura.java`): an `aura:attribute` (any case)
  whose `type` is absent, String or List (ignoring case), whose `default`
  is not empty and whose `name` contains one of
  `SecretsInPackageUtils.POTENTIAL_SECRET_VARS_LIST` (compared in upper
  case), and each attribute of an element whose name starts with `c:` (any
  case) whose name contains one of them. The message is
  `Detected a potential hard coded secret in aura:attribute "<name>"`,
  also for the attributes of a `c:` component, as upstream writes it; it
  goes through MessageFormat as `addViolationWithMessage` does (bug 1). An
  `aura:attribute` without a name is not a secret (bug 35).
- AvoidUnescapedHtmlInAura (`htmlrules.go`, from
  `DetectUnescapedHtmlInAura.java`): each `aura:unescapedHtml` element (any
  case), with the rule's message.

The fifth rule of `AppExchange_html.xml`, DetectUseLwcDomManual, is
commented out upstream and not described. The Java rules visit every
element once, as upstream's visitors do; the violations are sorted as for
the other languages. No violation is suppressed (see "HTML tree").

### Tests

`engines/pmd/htmlrules_test.go` runs the 5 rules, read from the vendored
rulesets, on their rule tests (`html/testdata/rules`): PMD 7.29.0's tests
of the 3 PMD rules (5 cases, among them the one that expects the begin and
end line of an image's violation) and `pmd-rules`'s tests of the 2
AppExchange rules (5 cases; its file for DetectUseLwcDomManual has none);
all 10 cases pass. It also tests bugs 30 to 33, 35, 36 and 37 and that
`NOPMD` does not suppress.

`engines/pmd/htmlworkspace_test.go` compares a run of the 5 rules on
`testdata/htmlWorkspace` with sf's (`testdata/sf_run_htmlWorkspace.json`,
captured with code-analyzer 5.17.0 by `sf code-analyzer run -w . -r pmd:HTML`
in the workspace, with the processing errors of its log): an LWC template
for each rule, with upper case names, an expression with `>`, an end tag
broken over two lines, a text with character references and images with
and without `/>` (`lwc/rules`); void elements and `<img></img>`
(`lwc/voids`); Aura components with every kind of `aura:attribute`, `c:`
components (one with a quote in an attribute name) and
`aura:unescapedHtml` (`aura/creds`); an `aura:attribute` without a name
(`aura/noName`); an HTML page with an XML declaration, a document type,
links, scripts and styles with markup in their content, a bogus comment, a
`--!>` comment, a CDATA section and a character outside the BMP, written
with CRLF line endings, once with a byte order mark (`static/page.html`,
`static/bom.html`); an unclosed script and misnested elements
(`static/malformed.html`); a declaration `<!x>` that makes LineNumbers
lose an element (`static/declaration.html`); and a file of each other HTML
extension, one in upper case (`ext`). Each difference from sf is listed
with its bug in `htmlWorkspaceDifferences`; the other violations are equal
and in sf's order.

Files copied: `html/testdata/rules/AvoidInlineStyles.xml`,
`UnnecessaryTypeAttribute.xml` and `UseAltAttributeForImages.xml` from PMD
7.29.0 `pmd-html/src/test/resources/net/sourceforge/pmd/lang/html/rule/bestpractices/xml/`
and `html/testdata/ast/*` from `pmd-html/src/test/resources/net/sourceforge/pmd/lang/html/ast/testdata/`
(BSD-style); `html/testdata/rules/AvoidHardCodedCredentialsInAura.xml` and
`AvoidUnescapedHtmlInAura.xml` from
`pmd-rules/src/test/resources/sfca/rulesets/appexchange_html/xml` of
code-analyzer-core `d8ede21` (BSD-3-Clause). The files of
`html/testdata/trees` other than `pmd_*.html`, and of
`testdata/htmlWorkspace`, are self-written; the `.pmd.txt` files are PMD's
output for them.

## Visualforce tree (`engines/pmd/vf`)

PMD 7.29.0 parses Visualforce pages and components (`.page`,
`.component`) with a parser that JavaCC 5.0 and JJTree generate from
`pmd-visualforce/src/main/javacc/Vf.jjt` (`VfParserImpl`,
`VfParserImplTokenManager`, with PMD's changes to the generated code in
`javacc-wrapper.xml`). After the parse, `VfExpressionTypeVisitor` gives
identifiers and literals of EL expressions a data type from the page's
Apex controller and extensions and from the metadata of the standard
controller's object. The package ports both and builds the same tree.

```go
root, err := vf.Parse(vf.NormalizeText(text))     // *vf.Node of kind CompilationUnit; err is a *vf.LexError or *vf.ParseError
err = vf.ResolveTypes(root, file, vf.TypeOptions{}) // data types; err is a *vf.ResolutionError
n.Kind, n.Name, n.Image, n.Children, n.DataType     // the AST node's fields
n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn
n.Getters(), n.XPathAttributes()                    // what XPath sees
vf.NewXPathDocument(root, "Foo.page")               // tree for package xpath
vf.CPDTokens(text, record, pmdQuirks)               // the tokens of VfCpdLexer (engines/cpd)
err.(vf.FileError).ProcessingError(file)            // PMD's processing error
```

### Lexer

`lexer.go` ports the token manager. Each of the 21 lexical states has a
set of regular expression productions (`tokenDefs`, in the order of the
grammar, which gives each token kind its ordinal); the port compiles the
expressions of each state into one nondeterministic automaton over UTF-16
code units (Java chars) and runs it from each token start. As in JavaCC,
the longest match wins, and of matches of the same length the one defined
first; a skipped token (white space in `DEFAULT`) is dropped, a special
token (white space in the other states that define it) is kept before the
next token. `IGNORE_CASE` makes each ASCII letter of a string literal
match in either case (`<SCRIPT`, `NOT`, `Null`); the letter ranges of
`ALPHA_CHAR` (`$`, `A`-`Z`, `_`, `a`-`z`, `À`-`Ö`, `Ø`-`ö`, `ø`-`ÿ`) are
closed under case, so it adds nothing to them (checked for every char).
The lexical action of `NO_QUOTE_NO_WHITESPACE` backs up one char, so the
next token reads that char again. A position where no expression matches
is a lexical error with JavaCC's message: the position of the last char
read, the char, the chars read before it and the lexical state; when the
last char read is the last char of the text, the message names the end of
the text instead, one column further.

Behavior of the grammar that the port reproduces because it is how PMD
reads Visualforce:

- Text before the first tag is a lexical error (`DEFAULT` has no text
  token); white space between tags is a special token, so it makes no
  `Text` node.
- An unquoted attribute value reads every char except `{` and space, `>`
  and line breaks included (`<a b=c>d</a >` has the value `c>d</a`), up to
  a space.
- In script content (after the `>` of a `<script` tag, where the parser
  switches the lexer to `HtmlScriptContentState`), each char is a token
  and white space is a special token, so the image of the script's `Text`
  is its content without white space (`var x = 1;` gives `varx=1;`). The
  end tag must be written `</script>` (any case), without white space.
- `{` followed by any char other than `!` is text, so `{{!x}` is text and
  `x{<b/>` takes the `<` into the text.

### Parser

`productions.go` has the productions of the grammar as the generated
`VfParserImpl` has them, with the indices of its `jj_la1` table;
`lookahead.go` is the syntactic lookahead (`jj_3R_*` methods), transliterated
from the generated code by a script, with JavaCC's names; `la1.go` holds
the generated `jj_la1_0` to `jj_la1_3` tables. With these, a parse error
lists the expected tokens that PMD lists (`generateParseException`,
`jj_rescan_token` and `jj_add_error_token`, including its behavior of
adding a sequence only when it equals one listed before), and PMD's
`ParseException.makeMessage` formats it. JJTree's node stack
(`JjtreeBuilder`) gives each node the next token as its first token when
it opens and the current token as its last token when it closes; a node
that consumed no token gets an implicit token of length zero before the
next token (an empty `Content` is at the start of the token that follows
it). `OpenTagRegister` marks elements `Empty` and `Unclosed` as end tags
are read, by name and case-sensitively; an end tag ends the innermost open
element of the tree whatever its name. The text is normalized as for the
other languages (`NormalizeText`: byte order mark removed, line endings
`\n`), and coordinates are those of `SourceCodePositioner`, in UTF-16 code
units.

The XPath name of a node is its class name without `AST`
(`CompilationUnit`, `Content`, `Element`, `Attribute`, `AttributeValue`,
`Text`, `ElExpression`, `Expression`, `Identifier`, `Literal`,
`DotExpression`, `Arguments`, `NegationExpression`, `CData`,
`HtmlScript`, `Declaration`, `DoctypeDeclaration`, `DoctypeExternalId`).
No Visualforce node is an XPath text or comment node. The attributes are
the getters `AttributeAxisIterator` finds: the coordinates and `Image`
(null except for `Text`, `CData`, `Literal` and `Identifier`) of every
node; `Name`, `Empty`, `Unclosed`, `HasNamespacePrefix`,
`NamespacePrefix` and `LocalName` of an `Element`; `Name`,
`HasNamespacePrefix`, `NamespacePrefix` and `LocalName` of an
`Attribute`; `Name` of a `Declaration` and a `DoctypeDeclaration`;
`HasPublicId`, `PublicId` and `Uri` of a `DoctypeExternalId`; and
`DataType` (the enum's name, such as `TEXT` or `DATE_TIME`, or null) of an
`Identifier` and a `Literal`.

PMD records no suppression comments for Visualforce (the parser passes
none to its `AstInfo`), so `NOPMD` suppresses nothing (checked with sf).

### Data types

`types.go` ports `VfExpressionTypeVisitor`, `ApexClassPropertyTypes`,
`ApexClassPropertyTypesVisitor`, `ObjectFieldTypes` and
`SalesforceFieldTypes`; `datatype.go` ports `DataType`.

- The directories are the language properties `apexDirectories` and
  `objectsDirectories`, `../classes` and `../objects` by default, relative
  to the folder of the page unless absolute. Code Analyzer's wrapper sets
  no language property, so PMD takes them from the environment variables
  `PMD_VISUALFORCE_APEX_DIRECTORIES` and `PMD_VISUALFORCE_OBJECTS_DIRECTORIES`
  when they are set (`LanguageProcessorRegistry.readLanguagePropertiesFromEnv`;
  PMD's documentation names them `PMD_VF_...`, which PMD does not read),
  as comma separated lists. The engine reads the same variables. With both
  lists empty, no types are resolved.
- Each `apex:page` element (any case) adds the classes of its
  `extensions` attribute (split at commas, trimmed) and of its
  `controller` attribute (first, and the search of the element's
  attributes stops there), and its `standardController` attribute names
  the object.
- For each identifier of an expression of an EL expression, with the
  `DotExpression`s that follow it (`ASTExpression.getDataNodes`: an
  expression with array notation gives none), the name `a.b.c` is looked
  up in each class in turn: the class `<dir>/<class>.cls` is parsed with
  the port's Apex parser (`engines/pmd/apex`), and each method without
  parameters that is public or global, does not return `void` and is in
  the source or is a property's accessor gives the name of its enclosing
  classes and its name without `get` and `__sfdc_`, with
  `DataType.fromTypeName` of its return type; a name with two types is
  `UNKNOWN`. Otherwise, for `<object>.<field>` of the standard controller,
  the object's system fields (`Id`, `Name`, `CreatedDate`, ...) and the
  field's file of the source format
  (`<dir>/<object>/fields/<field>.field-meta.xml`, its `type`, or for a
  file without a type the type of the field in Salesforce's definition of
  the object) or the `__c` fields of the object's file of the metadata
  API format (`<dir>/<object>.object`) give the type. Names are compared
  ignoring case; each name is looked up once per file.
- The definitions of Salesforce's objects come, in PMD, from the classes
  of `sobject-types` 68.0.0 on the class path (`ClassPath` and reflection
  on their fields; 7.26.0 used 65.0.0, with 4,542 objects that have typed
  fields, where 68.0.0 has 5,258). `sobjects.txt.gz` holds the data types
  of their fields, written by `internal/sobjects/SObjectFields.java` with
  that jar.
- Metadata files are read with the port's XML parser (`engines/pmd/xml`)
  without namespaces and, as PMD 7.29.0's `XmlUtil.newDocumentBuilderFactory`
  sets `disallow-doctype-decl`, with a document type declaration as an
  error ("DOCTYPE is disallowed when the feature ..."; 7.26.0 read such
  files). A file that is not well-formed is PMD's
  `ContextedRuntimeException` with the `SAXParseException` (system id the
  file's URI) and the context; an Apex class that does not parse is PMD's
  `ParseException` with the context of the expression; a field of a
  metadata API object without `fullName`, or a `__c` field without
  `type`, and a field with two types are PMD's `RuntimeException`s. Each
  makes the page a processing error, as in PMD. An Apex class is parsed
  once per run (PMD parses it again for each name it does not have; the
  result is the same).

### Differences

- Upstream bugs 45 and 46 (below) are not reproduced: a controller,
  extensions or standard controller attribute without text names nothing,
  and a field file without `fullName` stands for the field its file name
  names.

### Tests

- `tree_test.go`: the tree, with data types, or the error of each `.page`
  and `.component` of `testdata` compared with PMD's (`<file>.pmd.txt`,
  written by `internal/refdump/VfRefDump.java` with the PMD jars of
  code-analyzer 5.16.0, and compared again with those of 5.17.0: only the
  expected tokens of the Apex syntax error of `metadata/Resolution/c3`
  changed): 46 sources of PMD's parser tests
  (`VfDocStyleTest`, `VfPageStyleTest`, `VfParserTest`; `trees/pmd_*`),
  40 self-written sources for the lexical states, the parser's choices,
  the tag register, parse and lexical errors, a byte order mark with CRLF
  line endings and characters outside the BMP (`trees`), the pages of
  PMD's type resolution tests with their classes and objects
  (`metadata/ApexClassPropertyTypes`, `ObjectFieldTypes`,
  `VfExpressionTypeVisitor`, `VfUnescapeEl`) and self-written projects
  for the type resolution and its errors (`metadata/Resolution`). The
  four files listed in `portDifferences` have the port's output in
  `<file>.port.txt` (bugs 45 and 46, and the expected tokens of an Apex
  syntax error, which come from apexfmt's grammar).
- `types_test.go`: PMD's `DataTypeTest`, `ASTExpressionTest`,
  `ApexClassPropertyTypesVisitorTest` and
  `VfHtmlXssStyleTagUrlPatternMatchingTest`; `tagregister_test.go`:
  PMD's `OpenTagRegisterTest`.
- `internal/vfdump` writes the port's trees and tokens in VfRefDump's
  formats, for comparing corpora and random sources (VfRefDump's `-lines`
  modes read one escaped source per line).

### Parity

`VfRefDump` and `vfdump` dumped the tree with data types, the tokens of
the parse, the tokens of the token manager and the tokens of `VfCpdLexer`
of every `.page` and `.component` file of `~/git` outside `node_modules`
and `.git`: 669 files of 44 projects (Nonprofit-Success-Pack, nppatch,
declarative-lookup-rollup-summaries, NebulaLogger, managed package mocks,
gists and others). All four dumps are identical for all 669 files; PMD
parses all of them and resolves 2,944 data types in them (1,130 TEXT, 946
UNKNOWN, 377 CHECKBOX, 173 LOOKUP, ...).

Random sources, compared the same way (`-lines` modes):

| Sources | Dump | Identical |
|---|---|---|
| each char of the BMP except surrogates and CR in 17 contexts, one for each lexical state (1,079,279) | token manager | all |
| random sequences of grammar fragments (100,000) | token manager | all |
| random sequences of grammar fragments (100,000) | `VfCpdLexer` (with unicode escapes) | all, with `pmdQuirks` (upstream bug 10 of engines/cpd) |
| random sequences of grammar fragments (200,000) | tree or error | all |
| documents generated from the grammar, half of them with one or two edits (50,000) | tree or error | all but 295, which PMD fails on with bug 45 |
| the same kind of documents (30,000) | tokens of the parse | all but 169 of bug 45 |

## Visualforce rules

code-analyzer maps 11 Visualforce rules: PMD's Java rules VfCsrf,
VfHtmlStyleTagXss and VfUnescapeEl (`category/visualforce/security.xml`),
and the rules of `sfca/rulesets/AppExchange_visualforce.xml`: the XPath
rules AvoidUnauthorizedApiSessionIdInVisualforce and
AvoidUnauthorizedGetSessionIdInVisualforce, and the Java rules
AvoidCreateElementScriptLinkTag, AvoidHardcodedSecretsInVFAttrs,
LoadCSSApexStylesheet, LoadCSSLinkHref, LoadJavaScriptHtmlScript and
LoadJavaScriptIncludeScript. They run on the tree of `engines/pmd/vf`
(`vfrules.go`).

- VfCsrf (`vf/rules.go`, from `VfCsrfRule.java`): an `apex:page` (any
  case) with a `controller` attribute whose `action` attribute holds an EL
  expression with an identifier; the first EL expression of the last such
  `action` is reported.
- VfHtmlStyleTagXss (`vf/rules.go`, from `VfHtmlStyleTagXssRule.java`): an
  EL expression in the content of an element whose local name is `style`
  (any case) and whose prefix is not `apex`, that does not start with a
  safe resource and has an identifier that is not escaped: after an open
  `url(` (`URL_METHOD_PATTERN`, ASCII letters in any case) only URLENCODE
  and JSINHTMLENCODE escape, elsewhere any escaping function.
- VfUnescapeEl (`vf/rules.go`, from `VfUnescapeElRule.java`, and
  `vf/escape.go`, from `ElEscapeDetector.java`): the EL expressions of
  script content that are not escaped with JSENCODE or JSINHTMLENCODE
  (recursively, with the arguments of `CASE`, `IF`, `LEFT`, `LPAD` and the
  other functions ElEscapeDetector knows); in `apex:outputText`,
  `apex:pageMessage`, `apex:pageMessages` and `apex:selectOption` with
  `escape` or `itemEscaped` `false`, the unescaped EL expressions of
  `value` and `itemValue`, and with a placeholder value (`{0}`) those of
  the `apex:param` children; the unescaped EL expressions of `href` and
  `src` of `a`, `iframe` and `apex:iframe` that do not start a URL; and of
  the `on*` attributes of the other elements. Data types of safe types
  (numbers, dates, checkboxes, ids, ...) need no escaping.
- AvoidCreateElementScriptLinkTag (`vfrules.go`, from
  `DetectCreateElementScriptTag.java`): a script whose source text, from
  `<script` to its end tag, has `createElement` followed by `'script`,
  `"script`, `'link` or `"link` (ASCII letters in any case), once per
  script.
- AvoidHardcodedSecretsInVFAttrs (from
  `DetectHardcodedSecretsInAttributes.java`): each attribute of an element
  whose name starts with `c:` (any case) whose name is a potential secret
  (`SecretsInPackageUtils`, see `secrets.go`), and the `default` attribute
  of an `apex:attribute` without a `type` or with `type="String"` (double
  quotes, any case) whose `name` is a potential secret.
- LoadCSSApexStylesheet, LoadCSSLinkHref, LoadJavaScriptHtmlScript and
  LoadJavaScriptIncludeScript (`staticResourceRule`, from
  `CSSNotInStaticResourcesApexStylesheet.java`,
  `CSSNotInStaticResourcesUsingLinkRel.java`,
  `JsNotInStaticResourceHtmlScript.java` and
  `JsNotInStaticResourceIncludeScript.java`): the `value` of
  `apex:stylesheet`, the `href` of a `link` with `rel` `stylesheet`, the
  `src` of a script and the `value` of `apex:includeScript` (attribute
  names case-sensitive, element names in any case) are reported when they
  are a text other than a path of the same host (`/` but not `//`, or
  `../`) or, for scripts, a Google Maps URL, or start with an EL
  expression whose first expression starts with an identifier other than
  `URLFOR` or `$Resource`.
- AvoidUnauthorizedApiSessionIdInVisualforce and
  AvoidUnauthorizedGetSessionIdInVisualforce: XPath, unchanged.

As for the other languages, a violation's message goes through
`MessageFormat`, an XPath rule's message argument is the node's image (or
`Name`), and the suppression properties apply; `NOPMD` suppresses nothing.
A file that does not parse, or whose type resolution fails, is a
processing error with PMD's message (`LexException`, `ParseException`,
`ContextedRuntimeException`, `RuntimeException`), and no rule runs on it.
XPath rules of custom rulesets for the language `visualforce` run on the
same tree, with the data types.

### Tests

`engines/pmd/vfrules_test.go` runs the 11 rules, read from the vendored
rulesets, on their rule tests (`vf/testdata/rules`): PMD 7.29.0's tests of
the 3 PMD rules (67 cases) and `pmd-rules`' tests of the 8 AppExchange
rules (8 cases); all 75 cases pass. It also ports PMD's `VfUnescapeElTest`
(pages with Apex controllers, extensions and objects of both metadata
formats), and tests the environment variables of the directories, a
custom XPath rule of Visualforce with properties, a message argument and
`violationSuppressXPath`, `NOPMD`, and bugs 47 to 49.

`engines/pmd/vfworkspace_test.go` compares a run of the 11 rules on
`testdata/vfWorkspace` with sf's (`testdata/sf_run_vfWorkspace.json`,
captured with code-analyzer 5.17.0 by `sf code-analyzer run -w . -r pmd:Visualforce`
in the workspace, with the processing errors of its log; 5.16.0 reported
the same violations): data types
from an extension with properties, getters and an inner class, from
standard fields without a type and from custom objects; the processing
errors of malformed metadata, an Apex class that does not parse, a
metadata API field without a full name or a type, a field with two types,
a parse error and a lexical error; and each rule with its edge cases. The
differences, all from bugs 45 to 49, are listed in
`vfWorkspaceDifferences` and `vfWorkspaceErrorsNotReported`.

Files copied: `vf/testdata/rules/VfCsrf.xml`, `VfHtmlStyleTagXss.xml` and
`VfUnescapeEl.xml` from PMD 7.26.0
`pmd-visualforce/src/test/resources/net/sourceforge/pmd/lang/visualforce/rule/security/xml/`,
the pages, classes and objects of `vf/testdata/metadata/ApexClassPropertyTypes`,
`ApexClassPropertyTypesVisitor`, `ObjectFieldTypes`, `VfExpressionTypeVisitor`
and `VfUnescapeEl` from `pmd-visualforce/src/test/resources/.../ast/` and
`.../rule/security/`, and the sources `vf/testdata/trees/pmd_*.page`
taken from the strings of PMD's `VfDocStyleTest`, `VfPageStyleTest` and
`VfParserTest` (BSD-style); the 8 other files of `vf/testdata/rules` from
`pmd-rules/src/test/resources/sfca/rulesets/appexchange_visualforce/xml`
of code-analyzer-core `e2ac4f9` (BSD-3-Clause). The other files of
`vf/testdata` and `testdata/vfWorkspace` are self-written; the `.pmd.txt`
files are PMD's output for them. `vf/sobjects.txt.gz` is derived from
`sobject-types` 65.0.0 (BSD-3-Clause). PMD's grammar and generated parser
were read to write the lexer and the parser; the expected-token tables
(`la1.go`), the token names (`tokens.go`) and the lookahead methods
(`lookahead.go`) are taken from the parser JavaCC 5.0 generates from
`Vf.jjt`.

## AST dump (`astdump.go`)

`GenerateAST(language, file)` is `PmdEngine.generateAst` of
code-analyzer-pmd-engine 0.46.0 (unchanged in 0.48.0), which `sf code-analyzer ast-dump` calls.
Upstream runs the `ast-dump` command of the PMD wrapper jar
(`PmdAstDumper.java`): it looks the language up in PMD's registry and runs
PMD's `TreeExporter` with the XML renderer. The port builds PMD's tree for
every language of the command; `GenerateAST` returns an `AST`, whose
`DumpXML` and `DumpJSON` write the two formats (`engines/pmd/treedump`,
PMD's `XmlTreeRenderer` and code-analyzer's conversion of its XML):

| Language | Upstream 5.16.0 | Port |
|---|---|---|
| `apex` | the tree | the tree of `engines/pmd/apex` |
| `visualforce` | the tree, with the data types of the page's controllers (`TreeExporter` resolves them as a run does) | the tree of `engines/pmd/vf`, with the data types |
| `html` | always fails (bug 2 below) | the tree of `engines/pmd/html`, as the rules see it, with the names below |
| `xml` | always fails (bug 3 below), or the XML parser's error | the tree of `engines/pmd/xml`, with the names below; the XML parser's error |
| `javascript` | always fails (bug 4 below) | the tree of `engines/pmd/js`, as the rules see it, rendered as PMD renders its ECMAScript tree |

Names (bugs 2 and 3; the naming is a decision, as PMD has no fix): PMD
7.26.0's `XmlTreeRenderer.checkValidName` rejects a node or attribute name
that does not match XML's Name production or that starts with `xml` in any
case. `treedump.XMLName` and `XMLAttributeName`:

- write names that start with `xml` as they are (`XmlEncoding`, `xmlns`,
  `xml:lang`, the JavaScript nodes `XmlLiteral`, `XmlPropRef`, ...): XML
  reserves them for its own use, but they are well-formed and XML parsers,
  fast-xml-parser included, read them;
- remove `#` from node names, as PMD's XML module names DOM nodes
  (`XmlNodeWrapper.getXPathNodeName`: `getNodeName().replace("#", "")`):
  the HTML tree's `#document`, `#text`, `#comment`, `#cdata`, `#doctype`
  and `#declaration` become `document`, `text`, ... (a text node and an
  element named `text`, such as SVG's, then have the same name, as in
  PMD's XML trees);
- encode what is still not a name, in node names (rare: element names
  jsoup reads from script code outside a script element) and in attribute
  names (template syntax such as `(click)`, `[value]`, `*ngIf`, `#ref`):
  each character that a name cannot have at its place becomes `_xHHHH_`,
  its code point in upper case hexadecimal, and so does an underscore
  followed by `x`, so that the encoding can be reversed (the convention of
  .NET's `XmlConvert.EncodeName`): `(click)` is written
  `_x0028_click_x0029_`. The attributes stay in the order of their names
  before the encoding, as the renderer sorts them in a `TreeMap`.

The `NodeName` attribute of HTML nodes keeps the name with `#`. The HTML
tree is the one the rules see (`html.Options{}`), without the upstream
bugs of "HTML tree" (bugs 30 to 37). A malformed XML file fails with PMD's
message, which upstream prints too: "Failed to parse AST: Parse
exception: org.xml.sax.SAXParseException; lineNumber: 1; columnNumber: 9;
The element type \"b\" must be terminated by the matching end-tag
\"</b>\"." HTML files always parse.

For a JavaScript file, the dump is what upstream would print if the
wrapper got PMD's language id `ecmascript` (bug 4): the reference is PMD's
renderer called through the wrapper's own `PmdAstDumper` with that id.
The tree is the one the engine's rules see (`js.Options{}`): it does not
reproduce the regions and scopes of upstream bugs 21 to 27, and for a file
that Rhino reports syntax errors for, PMD dumps the tree Rhino builds
after the errors (bug 17), where the port dumps skyfire's tree with the
mapping of "Modern syntax". A file that skyfire cannot parse fails with
the message a run of the rules gives, after "Failed to parse AST: ", for
example "Failed to parse AST: Parse exception: SyntaxError at line 1,
column 9: Unexpected \";\"" (judgment call: upstream with the right
language id never fails on a syntax error, because PMD does not throw for
Rhino's errors, so there is no upstream message to follow; the wording
follows the Apex parse error, "Parse exception: " and the parser's
message).

The JSON format of every language normalizes the line endings of
attribute values as code-analyzer's XML parser does: fast-xml-parser
5.10.1 replaces each `\r\n` and `\r` of PMD's XML by `\n` before it
parses it (`OrderedObjParser.js`, `parseXml`), which shows in JavaScript
string literals with `\r` escapes.

The file is read as Java's UTF-8 decoder reads it (`decodeUTF8`): each
ill-formed byte sequence becomes one U+FFFD, where Go's conversion to runes
gives one U+FFFD for each byte. An encoded surrogate (`ED A0 80`) is one
sequence of three bytes for Java. The cases were checked against
`sf code-analyzer ast-dump`. The engine's run, once ported, needs the
same decoding.

For a Visualforce file that does not parse, or whose type resolution
fails, the error is "Failed to parse AST: " and the message of PMD's
exception (`PmdAstDumper` writes `getMessage`), for example
"Failed to parse AST: Parse exception in file '<file>' at line 2, column
19: Encountered <TAG_SLASHEND: "/>">." followed by the expected tokens.
Upstream's NullPointerException of bug 45 below ("Failed to parse AST:
NullPointerException") is not reproduced.

For an Apex file that does not parse, the error is PMD's
`Parse exception: com.google.summit.SummitAST$ParseException: Failed to
parse <file>:` followed by one `Syntax error at <line>:<column>: ...` line
for each syntax error. The line, column and offending token match PMD;
the lists of expected tokens come from apexfmt's grammar, whose token
names and token order differ from apex-parser's.

### Upstream bugs

The port does not reproduce these failures of `sf code-analyzer ast-dump`
5.16.0. The captures of sf in `cmd/testdata/astdump` (the `html`, `xml`
and `javascript` cases) record upstream's output; the `.port.*` files next
to them hold the port's.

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
   `config.setFormat("xml")`). The renderer also rejects attribute names
   such as `[value]` and `(click)` (193 of the 3,504 HTML files of the
   parity run) and `xmlns` (bug 3). PMD's main branch (November 2026) has
   not changed the renderer, and no PMD issue reports it. The port dumps
   the tree with the names described above.
3. **XML always fails.** Upstream prints "Failed to parse AST: XmlEncoding
   is not a valid XML name" for every well-formed XML file, and the JDK
   parser's `SAXParseException` for the others. Cause: the root node of
   PMD's XML tree has the attributes `XmlEncoding`, `XmlStandalone` and
   `XmlVersion` (`pmd-xml/.../ast/internal/XmlParserImpl.java`, the
   getters of the root node), and `XmlTreeRenderer.checkValidName` also
   rejects names that start with `xml` in any case (`isReservedXmlName`),
   as it does `xmlns` (12,264 of the 12,335 well-formed XML files of the
   parity run) and the JavaScript nodes Rhino creates for E4X. The port
   writes such names as they are.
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
   port dumps the file's JavaScript tree. With the id `ecmascript`,
   upstream still fails for a file whose tree has a node that Rhino
   creates for E4X (XML literals in JavaScript): `XmlTreeRenderer` rejects
   names that start with `xml` (bug 3), and Rhino parses LWC decorators
   such as `@api` as E4X attribute references (`XmlPropRef`), so 301 of
   the 15,451 files of the parity run below fail with "XmlPropRef is not a
   valid XML name". The port's tree has such nodes for JSX
   (`XmlLiteral`, `XmlString`, `XmlExpression`); it writes their names
   as they are (bug 3).
5. **The json format leaves out nodes without attributes and children.**
   An XML comment, a processing instruction or an empty element such as
   `<members/>` has no XPath attributes, and PMD writes it as
   `<comment />`; such a node is missing from code-analyzer's JSON list
   and from `totalNodes` (1,179 of the 12,335 XML files of the parity run
   lose nodes). Cause: fast-xml-parser gives an element without
   attributes and children as an empty string, and
   `AstDumpAction.walkNode` (code-analyzer `src/lib/actions/AstDumpAction.ts`)
   only walks children that are objects. The port lists the node, with
   `"attributes": {}`, where the grouping by name puts it. No Apex,
   Visualforce or JavaScript node lacks attributes (none of the 1,486 Apex
   dumps captured from sf, nor of the 14,947 JavaScript dumps of PMD, has
   one), so their JSON is the same either way. Test:
   `TestWriteJSON_lists_nodes_without_attributes`.

The code-analyzer files are at tag v5.16.0 of forcedotcom/code-analyzer,
the engine files at the 0.46.0 release of forcedotcom/code-analyzer-core,
and the PMD files at `pmd_releases/7.26.0`. PMD's test files copied
from `pmd_releases/7.26.0` (200 files under the `testdata` folders of
`engines/pmd`) are unchanged at `pmd_releases/7.29.0`; those that changed
were copied again from 7.29.0 and say so.

### Parity

JavaScript: PMD's dumps were written by the wrapper's `PmdAstDumper` with
the language id `ecmascript` (`RefAst.java` in the session's scratch
folder), for the 15,451 `.js` files under 1,000 kB of ten projects
(sf-plugin-use-example, declarative-lookup-rollup-summaries,
Nonprofit-Success-Pack, lwc-recipes, dreamhouse-lwc, ebikes-lwc,
NebulaLogger, salesforcedx-vscode, aura and lwc; `node_modules` and `.git`
left out), and compared with `js/internal/jsdump -xml`:

| Files | Count | With `RhinoQuirks` | Without (the command's output) |
|---|---|---|---|
| Rhino parses without errors | 8,104 | 7,977 identical, 19 differ in `NumComments` (bug 21), 8 in comments after a character outside the Basic Multilingual Plane (bug 26), 3 in hexadecimal literals above 2^31-1 (bug 27) | 6,810 identical, the others differ by bugs 21 to 27 |
| PMD fails (`catch` without a parameter, bug 25) | 62 | | |
| skyfire fails (Aura library files that are an unnamed function expression) | 35 | | |
| Rhino reports syntax errors (bug 17) | 7,347 | 6,881 differ (PMD dumps Rhino's recovered tree), 301 fail in PMD with "XmlPropRef is not a valid XML name", 141 with bug 25, 24 fail in skyfire | |

The JSON format was compared on 3,000 randomly chosen files of the same
set: the port's JSON equals code-analyzer's own conversion
(`AstDumpAction.parseAstXmlToNodes`, run with Node.js on the port's XML)
for 2,982; 6 are deeper than fast-xml-parser's limit (bug 1) and 12 fail
in skyfire. `cmd/testdata/astdump` holds sf's captures of the JavaScript
cases (all "Language not supported: javascript") and the port's output in
`.port.*` files, checked against `PmdAstDumper` with `ecmascript`.

HTML and XML: upstream has no output to compare with (bugs 2 and 3). The
reference is `AltAst.java` (in the session's scratch folder): PMD's own
parsers and a copy of `XmlTreeRenderer` with the xml descriptor's
settings in which only the name check is replaced by the naming above,
converted to JSON by code-analyzer's `AstDumpAction` with `walkNode`
changed to list nodes without attributes (bug 5). The files are the
`.html`/`.htm` and `.xml` files under 1,000 kB of the ten projects of the
JavaScript run:

| Files | Count | Result |
|---|---|---|
| HTML | 3,504 | `htmldump -quirks -xml` (the tree with the HTML tree's upstream bugs 30 to 37): 3,504 identical. The command's output (without them): 3,278 identical; the 226 others differ by those bugs (void elements that hold the nodes after them, script and style content read as markup). The command's JSON equals the converter's JSON of its XML for 3,504 |
| XML, well-formed | 12,335 | the command's XML and JSON identical to the reference for 12,335 |
| XML, malformed | 55 | the command fails with PMD's message for 55 |

The HTML and XML files have 80,432 `#text`, 3,504 `#document`, 1,623
`#comment`, 117 `#doctype` and 10 `#declaration` nodes, 1,595 attribute
names that are not XML names in 193 files, and 38 such element names; the
XML files have `xmlns` in 12,264 files. `cmd/testdata/astdump` holds sf's
captures of HTML and XML cases (each fails as bugs 2 and 3 describe) with
the port's output from the reference in `.port.*` files, and sf's
captures of a malformed XML file in both formats, which the port's output
equals.

Apex: `sf code-analyzer ast-dump --file <file> --format xml|json` (sf 2.138.6,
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

`sf code-analyzer ast-dump -l visualforce --file <file> --format xml|json`
and the port's command were run on the Visualforce files of
sf-plugin-use-example, declarative-lookup-rollup-summaries, NebulaLogger
and the first of Nonprofit-Success-Pack (the run was stopped after 106
files for xml and 105 for json, of 150, because each sf call takes about 5
seconds): stdout, stderr and the exit status are identical for all of
them. `cmd/testdata/astdump` holds sf's captures of a Visualforce page in
both formats, with `--output-file` and `--json`, and of a parse error and
a lexical error, which the port's output equals.

## Engine

The engine ports `PmdEngine` of code-analyzer-pmd-engine 0.48.0 and the
parts of its Java wrapper and of PMD 7.29.0 that decide what the engine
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
- [x] `describeRules`: the 135 rules of `sf code-analyzer rules -r pmd`,
      by workspace languages and `rule_languages`, cached per workspace
- [x] `runRules`: the 85 Apex rules (17 XPath, 55 PMD Java, 13
      AppExchange Java) on the Apex tree, the 15 XML rules on the XML
      tree, the 19 JavaScript rules on the JavaScript tree, the 5 HTML
      rules on the HTML tree and the 11 Visualforce rules on the
      Visualforce tree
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
- [x] JavaScript rules (17 PMD XPath, 1 PMD Java, 1 AppExchange XPath):
      skyfire's ESTree translated to PMD's Rhino tree (`engines/pmd/js`),
      ConsistentReturn in Go; files skyfire cannot parse are processing
      errors
- [x] HTML rules (1 PMD XPath, 2 PMD Java, 2 AppExchange Java): PMD's
      HTML tree (`engines/pmd/html`, a port of jsoup's tokenizer, of
      `XmlTreeBuilder` and of `LineNumbers`), the Java rules in Go
- [x] Visualforce rules (3 PMD Java, 6 AppExchange Java, 2 AppExchange
      XPath): PMD's Visualforce tree (`engines/pmd/vf`, a port of the
      parser JavaCC generates from `Vf.jjt` and of the type resolution
      from Apex classes and object metadata), the Java rules in Go
- [x] Custom rulesets (see "Custom rulesets"): files, http and https
      URLs and resources of the class path (the engine's jars and the jars
      of `java_classpath_entries`); rule definitions, references with
      overrides, references to whole rulesets with excludes, include and
      exclude patterns, typed properties, language versions; PMD's checks
      and messages for invalid rulesets; rules with Java classes from jars
      listed and, when selected, reported with a warning
- [x] `violationSuppressRegex` and `violationSuppressXPath`
- [x] ExampleJavaBasedRule of `sfca/rulesets/examples.xml` (in
      `apex/rules`)
- [x] CPD engine: a separate engine in `engines/cpd`; see
      [engines/cpd/PORT_NOTES.md](../cpd/PORT_NOTES.md)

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
| PMD ruleset loading (`RuleSetLoader`, `RuleSetFactory`, `RuleFactory`, `RuleSetReferenceId`, `RuleSet`, `RuleReference`) | `ruleset.go` (the model), `rulesetloader.go` |
| PMD `ResourceLoader` and the class path of the wrapper | `resources.go` |
| PMD `PropertyTypeId`, `PropertyParsingUtil`, `NumericConstraints`, the language modules' versions | `properties.go` |
| nice-xml-messages 3.1 (`NewOffsetScanner`, `TextDoc`, `ContextLines`, `MessageUtil`) | `rulesetxml.go` |
| `pmd-cpd-wrappers/.../PmdRuleDescriber.java` (`PmdErrorListener`) | `catalog.go` (`describeError`), `rulesetloader.go` (`xmlReporter`) |
| PMD `ViolationSuppressor.REGEX_SUPPRESSOR`, `XPATH_SUPPRESSOR` | `apexrules.go` (`suppressedByProperties`), `xpath.Matches` |
| `pmd-rules/.../examples/ExampleJavaBasedRule.java` | `apex/rules/examplejavabasedrule.go` |
| PMD `XPathRule.apply`, `RuleContext.makeMessage`, `ApexAnnotationSuppressor`, `AbstractAnnotationSuppressor`, `ViolationSuppressor.NOPMD_COMMENT_SUPPRESSOR`, `RuleViolation.DEFAULT_COMPARATOR` | `apexrules.go`, `xmlrules.go`, `messageformat.go`, `engine.go` (`sortPMDViolations`) |
| The expressions of GlobalVariable and UnreachableCode in `category/ecmascript/*.xml` (bugs 28 and 29) | `xpathoverrides.go` |
| PMD `pmd-xml` (`XmlParserImpl`, `XmlNodeWrapper`, `DOMLineNumbers`) | `xml/` (see "XML tree") |
| PMD `pmd-html` (`HtmlParser`, `HtmlTreeBuilder`, `LineNumbers`, the `AST*` classes), jsoup 1.23.2 (`TokeniserState`, `Tokeniser`, `CharacterReader`, `Token`, `TreeBuilder`, `XmlTreeBuilder`, `EntitiesData`) | `html/` (see "HTML tree") |
| PMD `pmd-html/.../rule/bestpractices/*Rule.java` | `html/rules.go` |
| PMD `pmd-visualforce` (`Vf.jjt` and the parser JavaCC 5.0 generates from it, the `AST*` node classes, `OpenTagRegister`, `VfExpressionTypeVisitor`, `ApexClassPropertyTypes`, `ApexClassPropertyTypesVisitor`, `ObjectFieldTypes`, `SalesforceFieldTypes`, `DataType`, `VfCpdLexer`, `JavaEscapeTranslator` of pmd-core) | `vf/` (see "Visualforce tree") |
| PMD `pmd-visualforce/.../rule/security/*Rule.java`, `ElEscapeDetector` | `vf/rules.go`, `vf/escape.go` |
| `pmd-rules/.../visualforce/*.java` | `vfrules.go` |
| PMD `XmlTreeRenderer` (attributes, escaping) | `treedump/` |
| `pmd-rules/.../html/DetectHardCodedCredentialsInAura.java`, `DetectUnescapedHtmlInAura.java`, `.../utils/SecretsInPackageUtils.isAPotentialSecret` | `htmlrules.go`, `secrets.go` |
| The expression of AvoidInlineStyles in `category/html/bestpractices.xml` (bug 36) | `xpathoverrides.go` |
| `pmd-rules/.../xml/DetectSecretsInCustomObjects.java`, `.../utils/SecretsInPackageUtils.java` | `secrets.go` |
| PMD `pmd-apex/.../rule/**/*Rule.java`, `rule/internal/Helper.java`, `AbstractCounterCheckRule`, `metrics/**` | `apex/rules/` (see "Apex Java rules") |
| `pmd-rules/.../apex/*.java`, `.../apex/utils/PMDApexUtils.java` | `apex/rules/` (see "Apex Java rules") |

### Rule definitions

`generate/vendor-rulesets.sh` copies the ruleset files of the jar files of
an installed code-analyzer 5.17.0 that the wrapper puts on the class path
into `rulesets/`: every `category/**/*.xml` and `rulesets/**/*.xml` of
`pmd-apex`, `pmd-core`, `pmd-html`, `pmd-javascript`, `pmd-visualforce`
and `pmd-xml` 7.29.0 (73 files, of which the engine describes the
category rulesets of the five languages of
`PmdRuleDescriber.LANGUAGE_TO_STANDARD_RULESETS`: `apex`, `ecmascript`,
`html`, `visualforce` and `xml`, 15 files; the others are resources that
custom rulesets can name or reference, such as
`rulesets/apex/quickstart.xml` and the empty categories), and the rulesets
of `sfca-pmd-rules-1.0.0.jar` (the five AppExchange rulesets of
`SFCA_RULESETS_TO_MAKE_AVAILABLE`, and `examples.xml`). The PMD files in
the jars equal the files of tag `pmd_releases/7.29.0` with
`${pmd.website.baseurl}` replaced by
`https://docs.pmd-code.org/pmd-doc-7.29.0` (checked for the 15 described
files). The
AppExchange files equal `packages/code-analyzer-pmd-engine/pmd-rules/src/main/resources/sfca/rulesets`
of code-analyzer-core at `d8ede21` (BSD-3-Clause, Salesforce). The files
are embedded in the binary and read when the engine first describes
rules.

The vendored rulesets and the custom rulesets are loaded by the same
port of PMD's ruleset loading (`rulesetloader.go`, described under
"Custom rulesets"). PMD leaves out deprecated rule references when it
loads a whole ruleset (`InnaccurateNumericLiteral` in
`ecmascript/errorprone.xml`), and so does the port; deprecated rule
definitions such as `ExcessiveClassLength` are kept, as in PMD. The
results of loading a vendored ruleset are cached.

`RULE_MAPPINGS` gives `NcssCount` the tags `Recommended`, `Apex` and
`Custom` although it is one of PMD's rules (commit `d1313d7` of
code-analyzer-core added it so). The port keeps the mapping, since sf
shows these tags.

### describeRules

As upstream: the relevant languages are the `rule_languages` that have
targeted files in the workspace (all `rule_languages` without a
workspace), sorted. With none, no rules (and the custom rulesets are not
loaded). Otherwise the rules of the AppExchange rulesets, then of the
custom rulesets in the order of `custom_rulesets`, then of the standard
rulesets of these languages are listed; a rule whose language and name
were seen before only adds its ruleset name (`PmdRuleDescriber`), and a
Fine log gives the wrapper's message "Skipping rule ... because we
already added a rule with the same name and language from ruleset ...". Each description is the rule's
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
   `apex/rules`), the rules of XML (14 XPath rules and
   ProtectSensitiveData), the rules of JavaScript (18 XPath rules and
   ConsistentReturn), the rules of HTML (AvoidInlineStyles and the four
   Java rules) and the rules of Visualforce (2 XPath rules and 9 Java
   rules) run, as do the XPath rules and the ported Java classes of custom
   rulesets. Every other selected rule of a language with files is not
   run:
   - the PMD classes that are not ported (`DomXPathRule`,
     `UnnecessaryPmdSuppressionRule`, which only custom rulesets can
     name): when there are any,
     a warning "N of the M selected pmd rules are not ported to this
     version of the pmd engine and were not run, so their violations are
     not reported." is logged (M counts every selected rule) and a Debug
     log lists them;
   - a rule whose class comes from a jar of `java_classpath_entries`: a
     warning "The pmd rule '<name>' was not run: its class <class> comes
     from the jar files of 'engines.pmd.java_classpath_entries', and this
     version of the pmd engine does not run Java. Its violations are not
     reported.";
   - an XPath rule without an expression, or whose expression (or
     `violationSuppressXPath`) does not compile: a warning "The pmd rule
     '<name>' was not run: it has no XPath expression." or "... its XPath
     expression is invalid: <error>" (bug 44).

   A rule whose `minimumLanguageVersion` or `maximumLanguageVersion`
   excludes the default version of its language, which code-analyzer gives
   PMD for every file (Apex and Visualforce 67 in PMD 7.29.0, 60 in 7.26.0;
   ecmascript 9, HTML 5, XML 1.1), is not applied, as PMD does not apply it (`RuleSet.applies`).
4. Each rule's XPath expression is compiled once per run with the rule's
   properties as variables (see "XPath" above). A file to which no
   selected rule applies by the include and exclude patterns of the
   rule's ruleset is not read.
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
   Each JavaScript file is read the same way and parsed as described under
   "JavaScript tree"; a file that skyfire cannot parse is a processing
   error with the message
   `ParseException: Parse exception: SyntaxError at line <line>, column <column>: <skyfire's message>`
   (bug 17). ConsistentReturn runs once per file on the root node.
   Each HTML file (`.html`, `.htm`, `.xhtml`, `.xht`, `.shtml`, `.cmp`) is
   read the same way and parsed as described under "HTML tree", which
   does not fail; its Java rules run once per file on the root node and
   visit every element. Each Visualforce file (`.page`, `.component`) is
   read the same way, parsed and given its data types as described under
   "Visualforce tree"; a file that does not parse or whose type resolution
   fails is a processing error with PMD's message (`LexException`,
   `ParseException`, `ContextedRuntimeException`, `RuntimeException`).
   Its Java rules run once per file on the root node. The Apex classes
   the type resolution parses are kept for the files of the run.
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

   PMD suppresses no violation of an XML, HTML or Visualforce rule: its
   parsers of these languages record no `NOPMD` comments. A violation of a JavaScript rule is suppressed when a
   comment that starts on its begin line contains `NOPMD` anywhere
   (`EcmascriptParser.parse`).

   Then, for a rule of any language, a violation is suppressed when the
   rule's `violationSuppressRegex` matches its whole message, or when its
   `violationSuppressXPath` selects anything with the violation's node as
   context item (`ViolationSuppressor.REGEX_SUPPRESSOR` and
   `XPATH_SUPPRESSOR`).
8. Violations are sorted per language as PMD's report keeps them
   (`RuleViolation.DEFAULT_COMPARATOR`): by absolute path, begin line,
   begin column, message, end line, end column and rule name, strings by
   UTF-16 code units.
9. Each processing error is logged at level Error as upstream logs it:
   "PMD issued a processing error for file '<file>':" and the message
   indented by four spaces. A file that does not parse gives one; a rule
   that fails on a file gives one and loses its violations in that file,
   while the other rules keep theirs (`RuleApplicator.applyOnIndex`). A
   rule without a message fails on its first violation with
   `ContextedRuntimeException: java.lang.NullPointerException: Message was
   null`, the exception context `[1:Rule applied on node=<node>]` and a
   line of dashes; the node is the one PMD's rule chain applies an XPath
   rule to (the name after `//` when every branch of the expression starts
   with `//` and the same name, else the root node) or, for a Java rule,
   the node of the violation.

Progress events are 2, then 2.3, 4.4, 4.7 and 5 when the rules were not
described for the workspace yet, then 6.86, 10.58 and 14.3, one event
whenever the share of started files grew by at least one percent
(computed with `float32` as `ProgressReporter` does and mapped as
upstream maps the wrapper's `[Progress]` lines), and 93.35, 98 and 100.

### Memory

`run -r pmd:Javascript` on salesforcedx-vscode (1,865 JavaScript files,
109 MB, with 35 minified bundles of 0.5 to 8.2 MB) was ended by the
kernel's out-of-memory killer at 77 GB of resident memory, at 88.58%
progress. Three causes, each fixed:

1. The files ran on one worker per processor (28) without a bound on
   their size, and the files are in path order, so the bundles of the
   `dist` folders ran at the same time. The syntax tree of
   `packages/salesforcedx-vscode-services/dist/index.mjs` (8.2 MB) took
   489 MB and its XPath document 3.7 GB more. `runLanguage` now holds at
   most `sourceBudget` (16 MB) of source at a time, and runs a larger
   file alone, as the CPD engine does (`engineapi.ByteBudget`, shared with
   it).
2. `xpath.Document` kept the syntax tree node and `Info` (104 bytes) for
   every XDM index, attribute nodes included, of which a JavaScript
   element has 7 to 15. It now keeps them only for the document, element,
   text and comment nodes, sorted by XDM index and found by binary search.
   The document of `index.mjs` takes 1.5 GB instead of 3.7 GB.
3. go-xml caches, on each function call of a compiled expression, the
   function library it was first resolved with (`FuncCall.resolve`), for
   the life of the expression. The library's PMD functions referred to
   their document, so each rule kept the first document it ran on, syntax
   tree included, until the end of the run. They now refer to it through
   a weak pointer, and `Select`, `Matches` and `Strings` keep the document
   alive while they evaluate.

The run now takes 3 min 11 s with a maximum resident set of 9.7 GB; sf
takes 2 min 0 s and 4.3 GB, because Rhino builds a tree for a small part
of most bundles (bug 17). The results on lwc-recipes, dreamhouse-lwc,
ebikes-lwc, aura, lwc, NebulaLogger and Nonprofit-Success-Pack, with
`-r pmd:Javascript` and with `-r pmd`, are those of the build before the
change; the maximum resident set fell, for example from 2.9 GB to 1.2 GB
on Nonprofit-Success-Pack.

sf reports 15,356 violations on salesforcedx-vscode, the port 325,001:

| Files | Count | sf | Port | Cause |
|---|---|---|---|---|
| sf fails with `NullPointerException` | 137 | 0 | 200,327 | bug 25 |
| other files Rhino rejects, bundles of 0.5 MB or more | 13 | 2,349 | 110,274 | bug 17 |
| other files Rhino rejects | 1,180 | 9,408 | 11,256 | bug 17 |
| files Rhino parses | 535 | 3,599 | 3,144 | see below |

Of the 535 files Rhino parses, 336 have the same violations. sf also
reports 439 GlobalVariable violations (bugs 23 and 28) and 16
UnreachableCode violations (bug 29), and reports the 21
AvoidConsoleStatements violations of `scripts/prepend-release-changelog.js`
one column to the left after an emoji (bug 26). The port reports 6
processing errors for template files of
`salesforcedx-vscode-services/dist/templates` that are not JavaScript
(`<%= ... %>` placeholders), which skyfire does not parse (bug 17).

Tests: `TestRunLanguage_analyzes_at_most_the_source_budget_at_a_time`,
`TestBuild_keeps_one_entry_per_node_and_none_per_attribute`,
`TestDocument_is_released_after_a_query_with_function_calls_ran_on_it`,
`TestMatches_evaluates_with_the_node_as_context_item`,
`TestByteBudget_holds_at_most_its_limit_unless_one_request_exceeds_it`.

### Custom rulesets

`custom_rulesets` is resolved as upstream resolves it (`config.go`): an
entry found on disk under the config root or a folder of
`java_classpath_entries` becomes an absolute path; the others are kept as
written. When the workspace has files of a rule language, the describe
loads the AppExchange rulesets, then each custom ruleset, then the
standard rulesets, with a port of PMD 7.29.0's `RuleSetLoader`,
`RuleSetFactory`, `RuleFactory` and `RuleSetReferenceId`
(`rulesetloader.go`):

- A reference such as `category/apex/design.xml/NcssCount` is split as
  `RuleSetReferenceId` splits it: the part after the last `/` or `\` is a
  rule name when the rest ends with `.xml` (in any case).
- A ruleset is found as PMD's `ResourceLoader` finds it with the class path
  of the wrapper (`resources.go`): a file by an absolute path, else an
  `http` or `https` URL (5 s timeouts), else a resource of the class path:
  the vendored rulesets (the jars of the engine), then the entries of the
  jars of `java_classpath_entries` in order, where a folder entry adds the
  jars in the folder, sorted by name (the class path entry `<folder>/*`),
  then the staged rulesets (below). A relative path is not looked up on
  disk: code-analyzer-engine-api runs Java in the folder of its
  installation (`JavaCommandExecutor`), so upstream finds no file of the
  user by a relative path either.
- A reference to a ruleset file by a relative path is first resolved
  against the folder of the referencing ruleset, if that folder is an
  absolute path and the file exists there (`resolveSibling`, PMD 7.28.0's
  `RuleSetReferenceId.resolveSibling`; `testdata/customRulesetErrors/relative-reference`).
- code-analyzer-pmd-engine 0.48.0 stages the `.xml` rulesets that the
  custom rulesets reference by a path relative to the folder Code Analyzer
  runs from, and those that staged rulesets reference in turn: each
  `ref` attribute of a `rule` element found in the text of a ruleset on
  disk, when the path names a regular file inside that folder after
  resolving symbolic links (`ruleset-staging.ts`). It copies them into a
  folder that it puts last on the class path. The port maps the class
  path names to the files instead of copying them (`rulesetstaging.go`);
  a name is looked up with its `.` and `..` segments resolved, as the
  class loader of a folder does.
- A rule element is a definition (`class`, `name`, `language`,
  `minimumLanguageVersion`, `maximumLanguageVersion`, `message`,
  `externalInfoUrl`, `deprecated`, and the elements `description`,
  `example`, `priority` and `properties`), a reference to a rule
  (`ref="<ruleset>/<rule>"`, or a rule name of the same ruleset, with
  `name`, `message`, `externalInfoUrl`, `deprecated`, `description`,
  `priority` and `properties` overriding the rule's), or a reference to a
  whole ruleset (`ref="<ruleset>"`, with `exclude` and `priority`
  children; the deprecated rules of the ruleset are left out unless all
  are). A reference loads only the rule elements of its rule's name from
  the referenced ruleset. The `include-pattern` and `exclude-pattern`
  elements of a ruleset are regular expressions (compiled with regexp2)
  that must match the whole path of a file, with `/` as separator; an
  include pattern wins over an exclude pattern.
- A class must be `XPathRule`, a rule class of the engine's jars (the
  classes the vendored rulesets name, `DomXPathRule` and
  `UnnecessaryPmdSuppressionRule`), or a class of a jar of
  `java_classpath_entries` (a `<package path>/<name>.class` entry).
  Otherwise the load fails with the `ClassNotFoundException` PMD gets,
  whose message is the class name. `language` must be one of the languages
  of the wrapper's jars (`apex`, `ecmascript`, `html`, `pom`,
  `visualforce`, `wsdl`, `xml`, `xsl`); the versions are those of PMD's
  language modules (`properties.go`).
- A property element with a `type` defines a property (`Boolean`,
  `String`, `Character`, `Regex`, `Integer`, `Long`, `Double` and the
  `List[...]` types of `PropertyTypeId`, with `min` and `max` for numbers);
  without one it sets a property the rule defines or its class declares:
  `xpath` of `XPathRule` and `DomXPathRule`, `defaultNsUri` of
  `DomXPathRule`, the properties of the ported Apex Java classes, and
  `violationSuppressRegex` and `violationSuppressXPath` of every rule.
  Values are parsed as PMD's value syntaxes parse them: strings and
  numbers are trimmed, lists are split at commas with `\` as escape, a
  number outside `min` and `max` fails. The properties a class of a jar of
  `java_classpath_entries` declares are not known, so any property can be
  set on such a rule.
- Rules are listed as upstream lists them: a rule of a custom ruleset that
  is not in `RULE_MAPPINGS` gets the severity of its priority and the tags
  `Recommended`, the ruleset names (without spaces), the language and
  `Custom`; a rule of `RULE_MAPPINGS` that a custom ruleset defines or
  references gets the severity of its (possibly overridden) priority and
  the tags of `RULE_MAPPINGS` followed by the custom ruleset names. The
  first ruleset that lists a rule (by language and name) gives its
  description, priority, link and definition; a reference with `name`
  lists the rule under the new name. Rules of `pom`, `wsdl` and `xsl` are
  not listed. Rules with Java classes from jars are listed like the others.

PMD reports problems of a ruleset to the wrapper's `PmdErrorListener`,
which fails the describe for every error and warning except the warnings
about rules scheduled for removal ("Discontinue using Rule name ..."),
which become Warn logs (upstream prefixes them with `[JAVA StdOut]: `; the
port does not, as no Java runs). The messages are PMD's: for a problem at
an element or attribute, nice-xml-messages' format (`rulesetxml.go`):
"Error at <file>:<line>:<column>" or "Warning at ...", up to two lines
before and after with their numbers, and under the line a row of `^` as
long as the element's name with `<` or the attribute's name, and the
message. The positions are found as `NewOffsetScanner` finds them: each
node starts at the first `<` after the end of the node before it, an
attribute at the first match of `<name>\s*=` in its element's start tag,
in UTF-16 code units of the text. A problem with a cause (a class not
found, a property value that does not parse, a document that is not
well-formed, which gives Xerces's message from the port's XML parser, or
a document type declaration) gives the cause's message. The describe's
error is then "PMD errored when attempting to load a custom ruleset
"<ruleset>". Make sure the resource is a valid ruleset file on disk or on
the Java classpath." and "PMD Exception: " with the lines of "Cannot load
ruleset <reference>: ..." after `  | `.

The jar files of the class path are read with `archive/zip` and closed
after the describe. `sfca/rulesets/examples.xml` can be listed in
`custom_rulesets`, as upstream's test does; its ExampleJavaBasedRule is
ported (`apex/rules/examplejavabasedrule.go`, with its rule test of
`pmd-rules`).

### Upstream bugs not reproduced

1. **Single quotes in rule messages are removed.** sf reports "Avoid empty
   if statements" for EmptyIfStmt, whose message is "Avoid empty 'if'
   statements"; likewise EmptyWhileStmt, ForLoopsMustUseBraces,
   IfElseStmtsMustUseBraces and WhileLoopsMustUseBraces among the ported
   rules, and among the others "This Queueable doesnt attach a Finalizer"
   (QueueableWithoutFinalizer), "Hardcoding Ids is bound to break"
   (AvoidHardcodingId), "Avoid using with - its bad news"
   (AvoidWithStatement) the quotes of ConsistentReturn,
   EqualComparison and ScopeForInVariable, and those of an attribute name
   in AvoidHardCodedCredentialsInAura's message (`it's_a_token`). Cause: `RuleContext.makeMessage`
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

17. **PMD runs the JavaScript rules on the tree Rhino builds after syntax
    errors.** Rhino 1.7.15 reports syntax errors for 658 of the 881
    JavaScript files of the seven projects measured under "JavaScript
    tree", mostly for `import` and `export` declarations, classes and
    other syntax it does not parse. Cause:
    `EcmascriptParser.parse` (`pmd-javascript/.../ecmascript/ast/EcmascriptParser.java`)
    logs the errors as a warning and builds the tree anyway (its comment:
    "can't throw ParseException as that would fail many analysis");
    `Parser.statement()` (Rhino `org/mozilla/javascript/Parser.java`)
    replaces each statement that fails with an `EmptyStatement` after
    skipping to the next semicolon or line break, so the statements of a
    class's methods become statements of the file and the class syntax
    disappears. sf reports no processing error for these files (the
    warning goes to code-analyzer's `slf4j-nop`), and 3,087 of its 18,527
    violations of the JavaScript rules on the seven projects are in them;
    2,469 of those are GlobalVariable, for example `this.error = error;`
    in a method's `catch` block, which Rhino parses as a statement of the
    file after it skipped the class and the `catch`, so that `error` is no
    longer declared. The
    port analyzes such files as skyfire parses them, with the mapping of
    "Modern syntax", and reports a file skyfire cannot parse as a
    processing error with skyfire's message. Rhino also rejects valid
    JavaScript in files that use only syntax it supports otherwise:
    `for (const x of y)` and a comment between `for (` and the loop's
    first token (`Parser.forLoop` peeks the comment as the loop's first
    token); the port parses them. Tests:
    `TestRunRules_matches_code_analyzer_on_the_javascript_workspace`
    (`lwc/bubbles/bubbles.js`, `modern/rejected.js`, `modern/module.mjs`,
    `invalid/syntaxError.js`), `TestParse_maps_modern_syntax_to_rhino_nodes`.
18. **ScopeForInVariable's message names the variable `'null'`.** sf
    reports "The for-in loop variable 'null' should be explicitly scoped
    with var to avoid pollution." for every violation. Cause: PMD 7.0.0
    removed the image of `ASTName` (commit `c8333f034d`, "[javascript]
    Avoid using @Image"), and `XPathRule.getFirstMessageArgFromNode`
    (`pmd-core/.../lang/rule/xpath/XPathRule.java`) falls back only to the
    attributes `Name`, `SimpleName`, `MethodName` and `Value`; a Name's
    attribute is `Identifier`, so the argument is null. PMD 6 gave the
    identifier. The port gives the identifier ("The for-in loop variable
    'key' ..."). Tests: `TestRunRules_matches_code_analyzer_on_the_javascript_workspace`
    (`es5/rules.js` line 23, `es5/upstream.js` line 31).
19. **PMD reports a node once for each rule chain node that selects it.**
    For `x = a ? b : c ? (d = 1) : e`, sf reports AssignmentInOperand
    twice at `d = 1`: the assignment is in the result of both conditional
    expressions. Cause: PMD evaluates an XPath rule that starts with
    `//Name` once for each node of that name (the rule chain,
    `SaxonXPathRuleQuery.evaluate` in
    `pmd-core/.../lang/rule/xpath/internal/SaxonXPathRuleQuery.java`), and
    `XPathRule.apply` reports every result of each evaluation; only the
    results of one evaluation are made unique. AssignmentInOperand's
    branches go from an `IfStatement`, a loop or a `ConditionalExpression`
    to all its descendants, so an assignment under nested ones is reported
    for each. On the files of the seven projects that Rhino parses without
    errors, 2,334 of sf's 15,440 JavaScript violations are such
    repetitions. The port evaluates each expression once and reports each
    node once. Test: `TestRunRules_matches_code_analyzer_on_the_javascript_workspace`
    (`es5/upstream.js` line 30).
20. **Rhino gives a labeled loop a wrong region.** For a loop with a
    label inside a function, or for the first loop inside a labeled block,
    sf reports ForLoopsMustUseBraces with an end far after the loop
    (`d3.v5.min.js` 2:78555-2:157302 for a loop that ends at 2:78694), or
    reports the processing error `ContextedRuntimeException:
    java.lang.IndexOutOfBoundsException: Region [start=175952, end=352342[
    is not in range of this document` and drops the violation
    (`jquery-ui-1.12.1.min.js` of Nonprofit-Success-Pack). Cause:
    `Parser.enterLoop` gives the loop the label as parent and shifts its
    position by the label's position before the loop is parsed, and
    `restoreRelativeLoopPosition` shifts it back by the position of the
    label's parent, which is not yet the label's final position. The port
    gives the loop its source region. Test:
    `TestRunRules_matches_code_analyzer_on_the_javascript_workspace`
    (`es5/labeledLoop.js`); `TestParse_builds_the_trees_of_pmd` lists the
    affected trees.
21. **Rhino leaves comments out of the comments of the file, and their
    NOPMD is lost.** sf reports GlobalVariable for
    `function f() {/* NOPMD */ g = 1; }` when another comment starts at
    offset 1 of the file. Cause: `AstRoot.addComment` (Rhino
    `org/mozilla/javascript/ast/AstRoot.java`) adds each comment to a
    `TreeSet` ordered by `AstNode.PositionComparator`, which compares
    positions relative to the parent; a comment inside a block has a
    position relative to the block and is dropped when it compares equal
    to a comment already in the set. PMD reads the suppression comments
    from that set (`EcmascriptParser.parse`) and `NumComments` is its
    size. The port keeps every comment. Test:
    `TestRunRules_matches_code_analyzer_on_the_javascript_workspace`
    (`es5/droppedComment.js`).
22. **Rhino gives some nodes regions that do not cover them.** The
    reported locations differ where a rule reports such a node or a node
    that ends with one:
    - a `UnaryExpression` starts at its operand, not at its operator
      (`UnaryExpression(int, int, AstNode)` ignores the operator
      position), so IfElseStmtsMustUseBraces reports `!n && go();` from
      `n`;
    - a concise arrow function and its `Block` end after the token that
      follows the body, which `parseFunctionBody` has peeked
      (`ts.tokenEnd`), so `n = () => 1` followed by `go();` on the next
      line ends after `go`;
    - a `throw` without a semicolon has the length of its expression
      (`new ThrowStatement(pos, expr)`);
    - a `do` loop without a semicolon ends at its body (`Parser.doLoop`);
    - a switch case without statements is measured from the `switch`
      (`switchStatement` uses the switch's position for the case's
      length);
    - a catch block starts at `catch` and ends one character before its
      `}`;
    - a generator declaration starts at `*`;
    - a line comment that ends the file without a line break ends one
      character early, and its value loses its last character;
    - a variable declarator that follows a comment starts at the comment,
      and ends with it when it has no initializer (`Parser.variables`).

    On the files of the seven projects that Rhino parses without errors,
    24 violations have different locations: 13 of
    IfElseStmtsMustUseBraces and 11 of IfStmtsMustUseBraces. The port
    gives each node the region of its source. A judgment call: these are
    the regions PMD's JavaScript tree has always had, but the javadoc of
    the `UnaryExpression` constructor says it encompasses the operator.
    Tests: `TestParse_gives_nodes_their_regions_where_rhino_does_not`,
    `TestRunRules_matches_code_analyzer_on_the_javascript_workspace`
    (`es5/upstream.js` lines 25 to 29).
23. **Names that Rhino does not define are global for GlobalVariable.**
    sf reports GlobalVariable for `y = x` in `var h = (x) => { var y; y = x; };`,
    for `e = 1` in `catch (e) { e = 1; }` and for `p = 2` after
    `var { p } = o;`. Cause: `Parser.arrowFunction` does not set the
    function's parent scope, which `Parser.function` sets in IDE mode, so
    `Name.isLocalName` finds every name an arrow function defines in a
    scope without parent; `Parser.tryStatement` does not define the catch
    parameter; `Parser.variables` defines the names of a destructuring
    declaration only when code is generated. On the files of the seven
    projects that Rhino parses without errors, 124 of sf's GlobalVariable
    violations are such names (in `cronstrue` of
    declarative-lookup-rollup-summaries, assignments in arrow functions).
    The port defines these names in the arrow function, the catch block
    and the declaration's scope. Tests:
    `TestParse_resolves_names_where_rhino_does_not`,
    `TestRunRules_matches_code_analyzer_on_the_javascript_workspace`
    (`es5/upstream.js` lines 11, 18 and 23).
24. **Rhino creates a tagged template without a region.** For
    `x = tag\`c\`;` sf reports the processing error
    `ContextedRuntimeException: java.lang.IllegalArgumentException: endLine must be >= beginLine (= 2), got 1`
    and drops the GlobalVariable violation. Cause:
    `Parser.taggedTemplateLiteral` creates the node with
    `new TaggedTemplateLiteral()`, whose position is -1 and length 1, so
    the node and the assignment that contains it get regions before their
    text. The port gives the node the region from the tag to the end of
    the template. Tests: `TestParse_gives_nodes_their_regions_where_rhino_does_not`,
    `TestRunRules_matches_code_analyzer_on_the_javascript_workspace`
    (`es5/taggedTemplate.js`).
25. **PMD fails on a `catch` without a parameter.** For `catch { ... }`,
    which Rhino parses in ES6 mode, sf reports the processing error
    `NullPointerException: null` and no violation for the file
    (`prism.min.js` of NebulaLogger: 96 violations). Cause:
    `CatchClause.visit` (Rhino `org/mozilla/javascript/ast/CatchClause.java`)
    visits `varName` without checking that it is set, and
    `EcmascriptTreeBuilder` builds the tree with Rhino's visitor. The port
    builds the clause without a `Name`. Test:
    `TestRunRules_matches_code_analyzer_on_the_javascript_workspace`
    (`es5/optionalCatch.js`).
26. **Rhino counts a character outside the Basic Multilingual Plane as one
    position.** After `"😀"` sf reports every location one column to the
    left. Cause: Rhino's `TokenStream.getChar` reads the source with
    `String.codePointAt` and advances its cursor by one for each code
    point, while PMD converts positions to lines and columns in UTF-16
    code units. The port uses UTF-16 positions. Test:
    `TestRunRules_matches_code_analyzer_on_the_javascript_workspace`
    (`es5/nonBmp.js`).
27. **InaccurateNumericLiteral fails on large hexadecimal literals.** For
    `0x1FFFFFFFF` sf reports the processing error
    `PmdXPathException: ValidationException: The string "" cannot be cast to a boolean`.
    Cause: `ASTNumberLiteral.getNormalizedImage`
    (`pmd-javascript/.../ecmascript/ast/ASTNumberLiteral.java`) converts
    hexadecimal, binary and octal literals with `Integer.parseInt`, which
    throws above 2^31-1, and `isInaccurate` uses `BigDecimal.valueOf`,
    which throws for an infinite double (`1e400`); the attributes are then
    null and `@Inaccurate = true()` is a type error. The port converts any
    value and reports `1e400`, which is Infinity at run time. Tests:
    `TestParse_gives_number_literals_pmds_attributes`,
    `TestRunRules_matches_code_analyzer_on_the_javascript_workspace`
    (`es5/hexLiteral.js`).

28. **GlobalVariable reports an assignment whose right side is a global
    name.** sf reports `this.error = undefined;` and `local = undefined;`
    (with `local` declared) as "Avoid using global variables". Cause: the
    rule's expression `//Assignment[Name/@GlobalName = true()]`
    (`category/ecmascript/bestpractices.xml`) tests every `Name` child of
    the assignment, its right side too, and `undefined`, `window` and any
    other undeclared name read on the right is global. The rule's
    description ("avoid using accidentally global variables by simply
    missing the 'var' declaration") and example, and PMD's tests (whose
    violations are all names assigned on the left), are about the
    assigned name. The port evaluates
    `//Assignment[*[1][self::Name]/@GlobalName = true()]`: the left side
    is a global name. On the files of the seven projects that Rhino parses
    without errors, sf reports 112 GlobalVariable violations that the
    port no longer reports (33 in lwc-recipes, 1 in dreamhouse-lwc, 78 in
    Nonprofit-Success-Pack). Tests:
    `TestGlobalVariable_reports_assignments_to_global_names_only`,
    `TestXPathOverrides_apply_to_the_vendored_rules`,
    `TestRunRules_matches_code_analyzer_on_the_javascript_workspace`
    (`es5/upstream.js` lines 35 and 37, `lwc/bubbles/bubbles.js` line 17).
29. **UnreachableCode reports a statement followed only by comments.** sf
    reports `return 1;` followed by `// a comment` on the next line, before
    the closing brace. Cause: Rhino's parser makes such a comment a
    statement of the block (see "JavaScript tree"), and the rule's
    expression `//ReturnStatement[following-sibling::node()]` and its
    branches for `continue`, `break` and `throw`
    (`category/ecmascript/codestyle.xml`) count any sibling. The rule's
    description is about statements that never execute; a comment does
    not execute. The port evaluates the same expression with
    `following-sibling::*[not(self::Comment)]`; the tree keeps the
    comment nodes. On the files of the seven projects that Rhino parses
    without errors, 26 of sf's 118 UnreachableCode violations are such
    (24 in Nonprofit-Success-Pack, 2 in declarative-lookup-rollup-summaries).
    Tests: `TestUnreachableCode_does_not_count_comments`,
    `TestXPathOverrides_apply_to_the_vendored_rules`,
    `TestRunRules_matches_code_analyzer_on_the_javascript_workspace`
    (`es5/rules.js` line 46).

30. **PMD reads the content of `script` and `style` elements as markup.**
    For `<script>var s = "<img src=q>";</script>` sf reports
    UseAltAttributeForImages for the `img` inside the string; markup in a
    JavaScript string or a CSS comment gives elements with
    AvoidInlineStyles violations, `</script>` written inside a string
    ends up as an attribute of such an element, and a script then holds
    the scripts that follow it (Nonprofit-Success-Pack's
    `NPSP_Robot_Library.html`: UnnecessaryTypeAttribute for a script from
    line 317 to line 516). Cause: `HtmlParser.parse`
    (`pmd-html/.../lang/html/ast/HtmlParser.java`) parses with
    `Parser.xmlParser()`, and jsoup's `XmlTreeBuilder.defaultTagSet`
    (`org/jsoup/parser/XmlTreeBuilder.java`) is an empty `TagSet`, so
    `Tag.textState()` is null for every tag and the tokenizer stays in the
    Data state. Aura and LWC templates cannot contain these elements; 30
    of the 5,203 files of the corpora under "HTML tree" (static resources
    and CKEditor samples) have such markup. The port reads the content as
    text (see "HTML tree"). Tests:
    `TestParse_gives_nodes_the_regions_of_their_source`,
    `TestHTMLRules_report_the_regions_of_the_source`,
    `TestRunRules_matches_code_analyzer_on_the_html_workspace`
    (`static/page.html`, `static/bom.html`, `static/malformed.html`).
31. **A void element without `/>` holds the nodes that follow it.** For
    `<img src="noalt.png">` followed by other elements, sf reports
    UseAltAttributeForImages from the `img` to the end tag of the
    enclosing element (`lwc/rules/rules.html` 13:9-15:5 for a tag that
    ends at 13:30); sf-plugin-use-example's `eslintExamples.html` ends one
    column later than the tag (the line break after the tag). In LWC templates
    `src={url}/>` is an unquoted value `{url}/`, so the tag does not end
    with `/>` and the image holds the rest of its parent. Cause: the empty
    `TagSet` of `XmlTreeBuilder` (bug 30) has no void elements, so
    `insertElementFor` opens every element whose start tag is not
    self-closing, and `LineNumbers.determineLocation`
    (`pmd-html/.../ast/LineNumbers.java`) ends the element after its
    children. PMD's own test "Github issue #3951 - violation should only
    cover <img> tag" (`UseAltAttributeForImages.xml`) expects the
    violation to cover the tag; it passes because its image is the last
    child. The port gives HTML's void elements no content. Tests:
    `TestParse_gives_nodes_the_regions_of_their_source`,
    `TestHTMLRules_report_the_regions_of_the_source`,
    `TestRunRules_matches_code_analyzer_on_the_html_workspace`
    (`lwc/rules/rules.html`, `lwc/voids/voids.html`).
32. **LineNumbers measures a text by its decoded length.** For
    `<p style="margin: 0">a &amp; b &lt; c</p>` sf reports the element at
    6:9-6:39; it ends at 6:50. The text that follows starts too early.
    Cause: `LineNumbers.determineLocation` adds
    `getWholeText().length()`, the length after jsoup decoded the
    character references, to the offset. The port gives each text its
    source region. Tests: `TestParse_gives_nodes_the_regions_of_their_source`,
    `TestHTMLRules_report_the_regions_of_the_source`,
    `TestRunRules_matches_code_analyzer_on_the_html_workspace`
    (`lwc/rules/rules.html` line 6, `lwc/voids/voids.html` line 9).
33. **LineNumbers ends a start tag at its first `>`.** For
    `<span class="{!v.count > 3}" style="font-weight: bold"></span>` sf
    reports 7:9-7:33 (the `>` inside the Aura expression); the element
    ends at 7:71. Cause: `determineLocation` sets the start tag's length
    to `htmlString.indexOf(">", nextIndex) - nextIndex + 1`. Aura
    expressions with `>` in attribute values are common. The port ends
    the start tag at its own `>`. Tests: as bug 32 (`lwc/rules/rules.html`
    line 7).
34. **LineNumbers searches for the markup of comments and declarations.**
    In PMD 7.29.0 a comment starts at the next `<!--`, or where the search
    is when there is none; it ends after the next `-->` when it starts
    with `<!--`, else after the next `>`, and at the end of the text when
    there is no such marker. A CDATA section starts at the next
    `<![CDATA[`, a declaration (`<?xml ...?>`, and `<!NAME ...>`, which
    jsoup's XML syntax reads as a declaration) at the next `<?` and ends
    after the next `?>`. A bogus comment (`<!x>`, `</ x>`, `<? x>`), a
    comment ending in `--!>`, an unterminated comment or a `<!NAME>`
    declaration therefore gets the region of another node, -1 (which
    PMD's `FileLocation` rejects) or a region that ends late or early, and
    the text after it starts at the wrong place. No rule reports these
    nodes, but an element whose start LineNumbers then does not find gets
    -1, and a rule that reports it fails with a processing error
    (`IndexOutOfBoundsException: offset must be in range [0,<length>],
    got -1`) and loses its other violations in the file. With 7.29.0 a
    comment ending in `--!>` makes LineNumbers search for `-->`; when no
    later comment has one, it continues at the end of the text, and no
    element after the comment is found (`static/page.html` and
    `static/bom.html` of `testdata/htmlWorkspace`, where AvoidInlineStyles
    fails; 7.26.0 reported their violations). Cause:
    `LineNumbers.determineLocation`, `indexOfComment` and `endOfComment`.
    The port gives these nodes their source regions. Tests:
    `TestParse_gives_nodes_the_regions_of_their_source`,
    `TestParse_builds_the_trees_of_pmd` (the quirks regions of
    `bogus.html` and `comments.html`),
    `TestRunRules_matches_code_analyzer_on_the_html_workspace`
    (`static/declaration.html`, `static/page.html`, `static/bom.html`).
35. **AvoidHardCodedCredentialsInAura fails on an `aura:attribute` without
    a name.** For `<aura:attribute type="String" default="x"/>` sf logs
    the processing error `ContextedRuntimeException:
    java.lang.NullPointerException` and reports none of the rule's
    violations in the file. Cause:
    `DetectHardCodedCredentialsInAura.detectSecretsInAuraAttrs`
    (`pmd-rules/src/main/java/com/salesforce/security/pmd/html/DetectHardCodedCredentialsInAura.java`)
    passes `getAttribute("name")`, null, to
    `SecretsInPackageUtils.isAPotentialSecret`, whose
    `isAPartialMatchInList` calls `toUpperCase()` on it. The port treats
    an attribute without a name as no secret. Tests:
    `TestAvoidHardCodedCredentialsInAura_goes_on_after_an_attribute_without_a_name`,
    `TestRunRules_matches_code_analyzer_on_the_html_workspace`
    (`aura/noName/noName.cmp`).
36. **UseAltAttributeForImages and AvoidInlineStyles match names in lower
    case only.** sf reports nothing for `<IMG SRC="upper.png">` and
    `<p STYLE="color: green">`. HTML names do not depend on case, and the
    other rules compare them ignoring case (`UnnecessaryTypeAttributeRule`
    with `equalsIgnoreCase`, `ASTHtmlElement.hasAttribute` and
    `getAttribute`, the AppExchange rules). Cause: jsoup's XML parser keeps
    names as written, `UseAltAttributeForImagesRule.buildTargetSelector`
    selects the XPath name `img`, and AvoidInlineStyles' expression
    `//*[@style]` (`category/html/bestpractices.xml`) tests the attribute
    name `style`. The port selects images in any case and evaluates
    `//*[@*[lower-case(local-name()) = 'style']]` (`xpathOverrides`).
    Tests: `TestHTMLRules_match_names_in_any_case`,
    `TestXPathOverrides_apply_to_the_vendored_rules`,
    `TestRunRules_matches_code_analyzer_on_the_html_workspace`
    (`lwc/rules/rules.html` lines 11 and 12).
37. **LineNumbers recognizes an end tag only as `</name>`.** For
    `<span style="color: blue"\n>wrapped</span\n>` (a format Prettier
    writes for LWC templates) sf reports the element at 8:9-9:21, ending
    at its text; the end tag ends at 10:10. Likewise `</p >`, and an end
    tag after an ignored end tag (`<u>e</x></u>`). Cause:
    `determineLocation` checks `htmlString.startsWith("</" + name + ">",
    nextIndex)`. The port ends an element closed by its own end tag at the
    end of that end tag. Tests: as bug 32 (`lwc/rules/rules.html` line 8).

38. **The include and exclude patterns of a custom ruleset are not
    applied.** With `<exclude-pattern>.*/generated/.*</exclude-pattern>`
    in a custom ruleset, sf reports its rule PublicField in
    `generated/Generated.cls`. Cause: for a run, `createRuleSetFileContentsFor`
    (`src/pmd-wrapper.ts`) writes a new ruleset that references each
    selected rule (`<rule ref="<ruleset file>/<rule name>"/>`), and
    `PmdRunner.runLanguage` runs that ruleset. PMD applies the patterns of
    the ruleset that lists a rule (`RuleSets.apply`, `RuleSet.applies`),
    which is the written ruleset, and a reference to a single rule does not
    take the patterns of the referenced ruleset. The port applies the
    patterns of the custom ruleset a rule comes from, as PMD applies them
    when it runs the custom ruleset itself. Tests:
    `TestRunRules_applies_the_exclude_and_include_patterns_of_a_custom_ruleset`,
    `TestRuleset_applies_include_patterns_over_exclude_patterns`,
    `TestRunRules_matches_code_analyzer_on_the_custom_rulesets_workspace`.
39. **The lines of PMD's message in the error of a custom ruleset are
    joined with the letter n.** sf reports "Cannot load ruleset ...: PMD
    threw an unexpected exception:n  | Error at ...:4:1n  |  2| <ruleset
    ...". Cause: `PmdErrorListener.handleThrowable`
    (`pmd-cpd-wrappers/src/main/java/com/salesforce/sfca/pmdwrapper/PmdRuleDescriber.java`)
    collects the lines with `Collectors.joining("n")`. The port joins them
    with line breaks. Test:
    `TestDescribeRules_matches_code_analyzer_on_invalid_custom_rulesets`.
40. **A custom ruleset without rules fails with the failure of the Java
    command.** sf reports "The following call to 'java' exited with
    non-zero exit code.", the command line with its temporary files, the
    exit code and the Java stack trace of "java.lang.RuntimeException: PMD
    threw an unexpected exception: No rules found in ruleset <file>".
    Cause: after loading a ruleset, PMD's
    `RuleSetLoader.printRulesInDebug` warns about a ruleset without rules;
    `PmdErrorListener.logEx` throws for the warning outside the code that
    turns ruleset errors into the wrapper's message, and the Java process
    ends with the exception. The port reports "PMD threw an unexpected
    exception:" and "No rules found in ruleset <file>"; the describe still
    fails. Test: `TestDescribeRules_matches_code_analyzer_on_invalid_custom_rulesets`
    (`no-rules`).
41. **The error for an unexpected element of a rule definition does not
    name the element.** For `<rule name="Unexp" ...><banana/>...` sf
    reports "Unexpected element 'rule Unexp' in {1}". Cause:
    `RuleFactory.buildRule`
    (`pmd-core/src/main/java/net/sourceforge/pmd/lang/rule/RuleFactory.java`)
    passes only "rule " + the name to `ERR__UNEXPECTED_ELEMENT_IN`
    ("Unexpected element ''{0}'' in {1}"); `decorateRule` passes the tag
    name and "rule " + the name. The port reports "Unexpected element
    'banana' in rule Unexp", at the same position. Test:
    `TestDescribeRules_names_the_unexpected_element_of_a_rule`.
42. **A ruleset with a processing instruction before its root element
    fails to load.** For a valid ruleset that starts with
    `<?xml-stylesheet href="x"?>` after the XML declaration, sf reports
    "Cannot load ruleset <file>: Unhandled node type 7 ([xml-stylesheet:
    href="x"])". Cause: `NewOffsetScanner.endOffsetImpl` of
    nice-xml-messages 3.1 has no case for processing instructions and
    throws `IllegalStateException`; `FullFilePositioner`, which
    `OoxmlFacade.parse` creates in `RuleSetFactory.readDocument`, computes
    the position of the root element from the end of the node before it.
    The port ends a processing instruction at its `?>` and loads the
    ruleset. Test: `TestDescribeRules_loads_a_ruleset_with_a_processing_instruction`.
43. **A rule that a ruleset lists twice has the ruleset's tag twice.** For
    two rules named Dup in the ruleset Probe, sf lists Dup with the tags
    "Recommended, Probe, Probe, Apex, Custom". Cause:
    `PmdRuleDescriber.describeRulesFor` adds the name of the ruleset of
    each later rule of the same language and name to the first rule's
    rulesets, also when it is the same ruleset, and `toRuleDescription`
    (`src/pmd-engine.ts`) makes a tag of each. The port adds each ruleset
    name once. Like PMD, it runs the first of the two rules. Test:
    `TestDescribeRules_matches_code_analyzer_on_invalid_custom_rulesets`
    (`duplicate-rule-names`).
44. **XPath rules whose expression is missing or does not compile are not
    run, and nothing says so.** sf lists such a rule, and when it is
    selected reports no violation, no warning and no error. Cause:
    `PmdRunner.runLanguage` creates its `PMDConfiguration` without a
    reporter; PMD reports "Removed misconfigured rule: <name> cause:
    Missing XPath expression" (`PmdAnalysis.removeBrokenRules`) and
    "Exception while initializing rule <name>, the rule will not be run"
    (`RuleSets.initializeRules`) to the default reporter, which logs with
    slf4j, and code-analyzer's `slf4j-nop` discards the logs. The port
    lists the rule as upstream does and, when it is selected, logs a
    warning that names it with the reason (see "runRules"). Test:
    `TestRunRules_matches_code_analyzer_on_the_custom_rulesets_workspace`
    (BrokenXPath, MissingXPath).

45. **A Visualforce page whose `apex:page` has a controller attribute
    without text fails.** For `<apex:page controller="">`,
    `controller="{!x}"` or `controller= ` (and likewise `extensions` and
    `standardController`), sf reports the processing error
    "NullPointerException: null" and no violation of the page, and
    `ast-dump` fails with "Failed to parse AST: NullPointerException".
    Cause: `VfExpressionTypeVisitor.getAttrValue`
    (`pmd-visualforce/src/main/java/net/sourceforge/pmd/lang/visualforce/ast/VfExpressionTypeVisitor.java`)
    returns `attr.firstChild(ASTAttributeValue.class).firstChild(ASTText.class).getImage()`,
    and an attribute value without text has no `ASTText` child. The visitor
    runs as part of the parse, so the whole file fails. The port takes such
    an attribute to name no class or object. Tests: `TestTrees_match_PMD`
    (`metadata/Resolution/c7`, `metadata/Resolution/sfdx/pages/emptyctrl.page`),
    `TestRunRules_matches_code_analyzer_on_the_visualforce_workspace`.
46. **A page whose standard controller's object has a field file without
    `fullName` fails.** For a field file of the source format
    (`objects/Account/fields/Industry.field-meta.xml`) without a
    `<fullName>` element, sf reports "NullPointerException: null" for each
    page that refers to the field through its standard controller.
    Cause: `ObjectFieldTypes.parseSfdxCustomField`
    (`.../visualforce/ast/ObjectFieldTypes.java`) builds the field's name
    from `fullNameNode.getNodeValue()`, and the XPath
    `/CustomField/fullName/text()` gives null; the exception is not one it
    catches. The source format names a field by its file name, which the
    port uses when the file has no full name. Tests: `TestTrees_match_PMD`
    (`metadata/Resolution/c1`),
    `TestRunRules_matches_code_analyzer_on_the_visualforce_workspace`.
47. **VfUnescapeEl fails on `IF` with fewer than three arguments.** For
    `<script>var a = "{!IF(x, y)}";</script>`, sf reports the processing
    error "ContextedRuntimeException:
    java.lang.ArrayIndexOutOfBoundsException: Index 2 out of bounds for
    length 2" and loses every violation of VfUnescapeEl in the file. Cause:
    `ElEscapeDetector.getXssableArguments`
    (`.../visualforce/rule/security/internal/ElEscapeDetector.java`)
    checks the arguments 1 and 2 of `IF` and calls `arguments.getChild(i)`
    without checking that the call has that many arguments; PMD's
    `AbstractNode.getChild` indexes its array. The port checks the
    arguments the call has. Test:
    `TestVfUnescapeEl_checks_IF_with_fewer_than_three_arguments`.
48. **AvoidHardcodedSecretsInVFAttrs fails on an `apex:attribute` without
    a usable name.** For an `apex:attribute` with a non-empty `default`
    and a type of String or none, but without a `name` attribute, or whose
    `name` value is empty or an EL expression, sf reports the processing
    error "ContextedRuntimeException: java.lang.NullPointerException" and
    loses every violation of the rule in the file. Cause:
    `DetectHardcodedSecretsInAttributes.processASTAttribute`
    (code-analyzer-core `pmd-rules/src/main/java/com/salesforce/security/pmd/visualforce/DetectHardcodedSecretsInAttributes.java`)
    calls `nameAttr.getFirstChild().getFirstChild().getImage()` without
    checking for a missing attribute, a value without children or an
    `ElExpression`, whose image is null. The port takes such an attribute
    to have no secret name, as for bug 35. Tests:
    `TestAvoidHardcodedSecretsInVFAttrs_goes_on_after_an_attribute_without_a_name`,
    `TestRunRules_matches_code_analyzer_on_the_visualforce_workspace`.
49. **The four static resource rules fail on an EL expression that holds
    only a comment.** For `<apex:includeScript value="{!/* c */}"/>`
    (and the same in `apex:stylesheet`, `link` and `script`), sf reports a
    processing error "ContextedRuntimeException:
    java.lang.NullPointerException" for the element. Cause:
    `handleExpression` of LoadCSSApexStylesheet, LoadCSSLinkHref,
    LoadJavaScriptHtmlScript and LoadJavaScriptIncludeScript
    (`pmd-rules/.../visualforce/*.java`) calls `getClass()` on the first
    child of the first expression, and an expression of only a comment
    has none. The port reports nothing for such a value. Test:
    `TestStaticResourceRules_skip_an_EL_expression_that_holds_only_a_comment`.

### Other differences

- Java is not run. `java_command` must be a command name or an absolute
  path, as upstream checks before it runs the command; the command is not
  run, so a missing command or an old Java is not reported, and the
  resolved `java_command` is the configured value or null where upstream
  gives the command it found. `java_classpath_entries` is validated as
  upstream validates it; its jar files are read for rulesets and rule
  classes, whose Java is not run. The descriptions of both fields say so
  (`code-analyzer config` shows them).
- The rules of a custom ruleset whose classes come from jars of
  `java_classpath_entries` are listed as upstream lists them, and not run:
  a warning names each one that is selected (see "runRules"). The
  properties such a class declares are not known, so a ruleset can set any
  property on its rules without the error PMD would report for a property
  the class does not declare. `DomXPathRule` and
  `UnnecessaryPmdSuppressionRule` are counted with the rules that are not
  ported.
- The warnings about rules scheduled for removal do not start with
  `[JAVA StdOut]: `, which upstream adds to the lines of its Java command.
- The message of a regular expression that does not compile (an
  `include-pattern`, `exclude-pattern` or `Regex` property) comes from
  regexp2 ("error parsing regexp: unterminated [] set in `([`") where
  upstream gives `PatternSyntaxException`'s ("Unclosed character class
  near index 1" with the pattern and a caret). The patterns are compiled
  with regexp2, whose syntax agrees with Java's for common constructs.
- A rule without a message gives one processing error per file, with the
  node described under "runRules"; PMD gives one for each node its rule
  chain applies the rule to that has a violation.
- A run uses the rule of the describe; upstream's written ruleset refers
  to each rule by its ruleset and name, and PMD takes the first rule of
  that name in the ruleset, whatever its language.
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
- PMD logs Rhino's syntax errors of a JavaScript file as a warning, which
  code-analyzer's `slf4j-nop` discards; the port logs nothing for them,
  since it does not run Rhino.
- The JavaScript tree counts every comment in `NumComments` (bug 21; see
  "JavaScript tree").
- The HTML tree differs from jsoup's for a document type with an unusual
  keyword after `SYSTEM` and a numeric reference to a surrogate (see "HTML
  tree").
- The type resolution of Visualforce parses each Apex class once per run;
  PMD parses it again for each name the class does not have. An Apex
  class that does not parse gives the Visualforce file the processing
  error PMD gives it, with the expected tokens of apexfmt's grammar.
- PMD logs the debug and warning messages of the type resolution
  ("Conflicting types for ...", "Couldn't determine data type ..."),
  which code-analyzer's `slf4j-nop` discards; the port logs nothing for
  them.

### Tests

- `plugin_test.go`: `plugin.test.ts` for the pmd engine, without the Java
  discovery and version tests.
- `engine_test.go`: `pmd-engine.test.ts` and `pmd-rule-mappings.test.ts`.
  The describe tests compare with upstream's goldfiles
  (`testdata/pmdGoldfiles`). The custom ruleset and classpath tests run upstream's cases with its
  rulesets and jar files (`testdata/custom rules`): severities and tags of
  references, rules from disk, from `sfca/rulesets/examples.xml`, from
  jars and from a folder of jars, a missing ruleset, the violations of
  custom rules and the processing error of a rule without a message.
- `customrulesets_test.go`: the rules and a run of
  `testdata/customRulesetsWorkspace` compared with sf's
  (`testdata/sf_rules_customRulesetsWorkspace.json` and
  `testdata/sf_run_customRulesetsWorkspace.json`, captured with
  code-analyzer 5.17.0 by `sf code-analyzer rules` and `run` with
  `-w force-app` and the selectors of `customRulesetsWorkspaceRules` in the
  workspace, with the processing errors and warnings of the log), the
  differences listed with their reasons in
  `customRulesetsWorkspaceDifferences`; the 22 cases of
  `testdata/customRulesetErrors` (each a folder with a `code-analyzer.yml`,
  a ruleset, an Apex file and `sf.txt`, the error, warnings and rules
  code-analyzer 5.17.0 logged for `sf code-analyzer rules -w . -r pmd:Probe
  -r pmd:NcssCount` in it); upstream bugs 38 to 44; references resolved
  next to the referencing ruleset and staged from the current folder
  (`rulesetstaging_test.go`, upstream's `ruleset-staging.test.ts`);
  reference parsing, rule chain nodes, property values, language
  versions, the suppression properties for each language and rulesets
  from URLs.
- `run_test.go`: a run of eight rules on `testdata/runWorkspace` compared
  with sf's results (`testdata/sf_run_runWorkspace.json`, captured with
  code-analyzer 5.16.0; 5.17.0 reports the same): `NOPMD` comments in several forms,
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
  5.16.0; 5.17.0 reports the same); the workspace has a file for each rule, Salesforce metadata
  with and without the metadata namespace, custom objects, custom
  metadata types and custom settings for ProtectSensitiveData, comments,
  processing instructions, CDATA sections, a document type with an
  entity, a byte order mark with CRLF line endings, and 22 malformed
  files; bugs 3 and 4. ProtectSensitiveData's cases (upstream has no test
  for it: its `ProtectSensitiveDataTest` is empty) and a malformed field
  file.
- `xml/tree_test.go`, `xml/rules_test.go`: see "XML tree".
- `jsworkspace_test.go`: a run of the 19 JavaScript rules on
  `testdata/jsWorkspace` compared with sf's violations and processing
  errors (`testdata/sf_run_jsWorkspace.json`, captured with code-analyzer
  5.16.0 by `sf code-analyzer run -w . -r pmd:JavaScript` in the
  workspace, with the processing errors of its log; 5.17.0 reports the
  same): `es5/rules.js`
  triggers every rule on code Rhino parses without errors, `es5/nopmd.js`
  and `es5/crlf.js` test `NOPMD` comments, a byte order mark and CRLF
  line endings, the other files of `es5` the upstream bugs 18 to 29, and
  `lwc`, `modern` and `invalid` files that Rhino rejects or that are not
  JavaScript. Each difference from sf is listed with its reason in
  `jsWorkspaceDifferences`; the other violations are equal and in sf's
  order.
- `jsrules_test.go`, `js/tree_test.go`: see "JavaScript rules" and
  "JavaScript tree". `engine_test.go` runs ConsistentReturn and
  WhileLoopsMustUseBraces-javascript as upstream's test does, and a
  JavaScript rule on `.txt` files.
- `htmlrules_test.go`, `htmlworkspace_test.go`, `html/tree_test.go`: see
  "HTML rules" and "HTML tree".
- `vfrules_test.go`, `vfworkspace_test.go`, `vf/*_test.go`: see
  "Visualforce rules" and "Visualforce tree". `engine_test.go` runs
  OperationWithLimitsInLoop and VfUnescapeEl on upstream's sample
  workspace as upstream's test does, with its two VfUnescapeEl
  violations; `run_test.go` checks the warning about rules that are not
  ported with the two classes of the engine's jars that only custom
  rulesets name.
- `apexjava_test.go`: a run of all 85 Apex rules on
  `testdata/apexJavaRulesWorkspace` compared with sf's violations
  (`testdata/sf_run_apexJavaRulesWorkspace.json`, captured with
  code-analyzer 5.17.0 by `sf code-analyzer run -w apexJavaRulesWorkspace -r pmd:Apex`):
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
`testdata/xmlWorkspace`, `xml/testdata/trees`, `testdata/jsWorkspace`
and `testdata/htmlWorkspace` are self-written; the `.pmd.txt` files are PMD's output for them.
`testdata/customRulesetsWorkspace` and `testdata/customRulesetErrors` are
self-written; `customRulesetsWorkspace/lib/custom-rules.jar` holds the
ruleset `lib/resources/category/customjar/jarrules.xml` and the class
`com.example.pmd.NamedVariableRule` compiled from `lib/src` against PMD
7.26.0 by `lib/build.sh`. `apex/rules/testdata/ExampleJavaBasedRule.xml`
is the rule test of `pmd-rules` at `e2ac4f9` (BSD-3-Clause).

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
| `compare_all.sh` with `-r pmd:JavaScript` (the 19 JavaScript rules) on sf-plugin-use-example, lwc-recipes, declarative-lookup-rollup-summaries and Nonprofit-Success-Pack (`--workspace .`): `rules`, `rules --view detail` | identical, 19 rules; sf's standard error also has Node.js's `ESLintIgnoreWarning` on declarative-lookup-rollup-summaries, and the eslint engine's log lines carry the time of each run |
| as above: `config` | differs as above |
| as above: `run` (table, detail, threshold), JSON, CSV and SARIF results | the violations differ as the next table shows (with the table's column widths and the counts), and the output of `run` with result files names each tool's own output folder; all other output identical |
| `run -r pmd` (all PMD rules) on the seven projects of "JavaScript tree" | outside JavaScript files the violations sf reports and the port does not are those of the HTML and Visualforce rules, which were not ported then, and those of bugs 1, 4, 11 and 13; in JavaScript files the results are those of the next table |
| `run` of the 19 rules on `testdata/jsWorkspace` | 67 violations in sf, 61 in the port; each difference is listed with its upstream bug in `jsworkspace_test.go`; sf reports 3 processing errors (bugs 24, 25, 27), the port 1 (a file that is not JavaScript) |
| `compare_all.sh` with `-r pmd:HTML` (the 5 HTML rules) on sf-plugin-use-example, lwc-recipes, dreamhouse-lwc, ebikes-lwc, NebulaLogger, declarative-lookup-rollup-summaries, Nonprofit-Success-Pack and `testdata/htmlWorkspace` (`--workspace .`): `rules`, `rules --view detail` | identical; the eslint engine's log lines carry the time of each run, sf's standard error also has Node.js's `ESLintIgnoreWarning` on declarative-lookup-rollup-summaries, and NebulaLogger configures an ESLint configuration file, which the port's eslint engine reports as an error (see engines/eslint/PORT_NOTES.md) |
| as above: `config` | differs as above |
| as above: `run` (table, detail, threshold), JSON, CSV and SARIF results | the violations of the next table; apart from them and the eslint engine's lines named above, identical, and the output of `run` with result files names each tool's own output folder |
| `run -r pmd:HTML --workspace .` on aura, lwc, nppatch, flyingsaucer, hugo and salesforcedx-vscode (violations of the JSON results) | the next table |
| `run -r pmd` (all PMD rules) on the seven projects | the violations of the HTML rules as in the next table; the violations of the other rules identical, in every field and order, to those of the port built from the commit before the HTML rules |
| `rules` (table, `--view detail`, JSON) of `testdata/customRulesetsWorkspace` with `-w force-app` and its seven custom rulesets (XPath rules of Apex, XML, JavaScript and HTML with typed properties, references with overridden messages, priorities, descriptions, links, names and properties, whole categories with excludes and a priority, include and exclude patterns, a jar ruleset with an XPath rule and a Java rule, `sfca/rulesets/examples.xml`, a rule with a PMD rule's name, a deprecated rule) | identical, 29 rules; standard error differs only by the `[JAVA StdOut]: ` of the deprecation warning |
| `run` of the same 29 rules (table, detail, JSON, CSV, SARIF, XML and HTML results) | 36 violations in sf, 34 in the port: the differences of `customRulesetsWorkspaceDifferences` (VfUnescapeEl, which was not ported then and now reports sf's violation, the jar's Java rule not run, bugs 38, 18, 31 and 17); the processing error of the rule without a message identical; the port's standard error adds the warnings about the four rules it does not run, and its standard output a blank line for each; everything else identical |
| `rules` with 22 invalid or unusual custom rulesets (`testdata/customRulesetErrors`) and about 50 more cases in scratch folders: missing files and resources, invalid XML, a document type, unknown rule and ruleset references, unknown classes, languages and properties, invalid priorities, versions, property types, values and bounds, blank attributes, unexpected elements, duplicate properties and values, comma and empty references, same-ruleset references, deprecated and renamed rules, excludes without a match, references listed twice, missing descriptions and names, CRLF line endings, characters outside the BMP, rulesets in jars with errors in nested references, rulesets from an `http` URL, a folder as ruleset | identical messages (positions, context lines and carets) after bug 39, except an invalid regular expression (regexp2's message), a ruleset without rules (bug 40), an unexpected element (bug 41) and a processing instruction (bug 42); the rules of the cases that load identical except bug 43 |
| `run` of rules without messages, with language version bounds, referenced under other names, from URLs | identical violations and processing errors, except the node of the processing error of a Java rule applied to the root node |
| `rules -r pmd` and `run -w . -r pmd` (all PMD rules) on sf-plugin-use-example, Nonprofit-Success-Pack, declarative-lookup-rollup-summaries and lwc-recipes, compared with the port before custom rulesets | identical rules and violations (59, 39,987, 14,474 and 3,900) |
| `run -w . -r pmd:Visualforce` (the 11 Visualforce rules) on sf-plugin-use-example, declarative-lookup-rollup-summaries, dlrs-2.24, NebulaLogger, Nonprofit-Success-Pack, nppatch, aer-AcctSeed-mock, aer-AcctSeedERP-mock, aer-box-mock, Portwood, apex-mdapi and MobileComponents (JSON results) | identical: 2, 14, 14, 0, 104, 74, 65, 6, 20, 0, 15 and 8 violations, every field and the order; no processing errors in either. On NebulaLogger the port's results also hold the error of its eslint engine for the project's ESLint configuration file (engines/eslint/PORT_NOTES.md). sf 7 s to 10 s, the port 1.0 s to 1.4 s |
| `run -w . -r pmd` (all PMD rules) on sf-plugin-use-example, declarative-lookup-rollup-summaries and Nonprofit-Success-Pack, compared with the port before the Visualforce rules | the violations of the other languages identical, every field and the order; 2, 14 and 104 Visualforce violations added |
| `run -w . -r pmd:Visualforce` on `testdata/vfWorkspace` | 39 violations in sf, 50 in the port: the 11 more are those that sf loses to the processing errors of bugs 45 to 48; the 39 others equal and in sf's order; sf's 16 processing errors are the port's 7 and the 9 of bugs 45 to 49 |
| a custom ruleset with an XPath rule of Visualforce (a typed property in the expression and the message, a message argument, `violationSuppressXPath`) | identical violations |

Runs of the 5 HTML rules. "Other end" counts the violations that sf and
the port report with the same rule, file, begin and message and another
end; all other violations are equal in every field, and both lists come in
the same order.

| Corpus | sf | port | equal | other end | only sf | only port |
|---|---|---|---|---|---|---|
| sf-plugin-use-example | 3 | 3 | 2 | 1 (bug 31) | 0 | 0 |
| lwc-recipes | 1 | 1 | 1 | 0 | 0 | 0 |
| dreamhouse-lwc | 2 | 2 | 2 | 0 | 0 | 0 |
| ebikes-lwc | 0 | 0 | 0 | 0 | 0 | 0 |
| NebulaLogger | 9 | 9 | 9 | 0 | 0 | 0 |
| declarative-lookup-rollup-summaries | 8 | 8 | 7 | 1 (bug 37) | 0 | 0 |
| Nonprofit-Success-Pack | 65 | 65 | 48 | 17 (12 bug 31, 5 bug 30) | 0 | 0 |
| aura | 914 | 914 | 867 | 47 (35 bug 32, 9 bug 31, 3 bug 37) | 0 | 0 |
| lwc | 280 | 280 | 275 | 5 (bug 31) | 0 | 0 |
| nppatch | 15 | 15 | 15 | 0 | 0 | 0 |
| flyingsaucer | 426 | 426 | 408 | 18 (10 bug 32, 8 bug 31) | 0 | 0 |
| hugo | 40 | 40 | 36 | 4 (1 bug 32, 3 bug 31) | 0 | 0 |
| salesforcedx-vscode | 6 | 6 | 6 | 0 | 0 | 0 |
| `testdata/htmlWorkspace` | 56 | 55 | 31 | 19 | 6 | 5 |

The differences of `testdata/htmlWorkspace` are listed with their bugs in
`htmlWorkspaceDifferences`; sf also reports the processing errors of bugs
34 and 35 there, and the port none. None of the projects and corpora has
a violation that bugs 30 (in a script's content), 34, 35 or 36 add or
remove. The runs took 11 s to 13 s with sf and 0.3 s to 2.5 s with the
port, except salesforcedx-vscode (92 s and 124 s), where both spend the
time listing the files of the workspace (`.nx` caches and `node_modules`);
the port's pmd engine ran for 12 ms.

`run -r pmd:JavaScript --workspace .` on the seven projects. "Rhino-clean"
are the 223 files that Rhino parses without errors; sf's repetitions are
bug 19. Every ScopeForInVariable message differs (bug 18), and the messages
of AvoidWithStatement, ConsistentReturn, EqualComparison and the brace
rules keep their quotes (bug 1); apart from that and the differences
named, the violations of Rhino-clean files are equal in every field and in
sf's order.

| Project | sf | Rhino-clean files: sf without repetitions / port | Differences in Rhino-clean files | Other files: sf / port / equal |
|---|---|---|---|---|
| lwc-recipes | 3,986 | 2,947 / 2,914 | 33 GlobalVariable only in sf (bug 28); 7 locations: 3 labeled loops (bug 20), 4 regions (bug 22) | 488 / 916 / 78 |
| dreamhouse-lwc | 755 | 585 / 584 | 1 GlobalVariable only in sf (bug 28); 2 locations (bug 22) | 99 / 6 / 4 |
| ebikes-lwc | 163 | 0 / 0 | none | 163 / 9 / 6 |
| NebulaLogger | 546 | 18 / 112 | 94 only in the port, in `prism.min.js`, which PMD fails to parse (bug 25) | 528 / 274 / 183 |
| Nonprofit-Success-Pack | 11,895 | 8,741 / 8,641 | 78 GlobalVariable (bug 28) and 24 UnreachableCode (bug 29) only in sf; 14 locations (bug 22); 2 labeled loops with wrong regions and 2 that sf drops with a processing error (bug 20) | 1,614 / 508 / 248 |
| declarative-lookup-rollup-summaries | 1,174 | 807 / 681 | 124 GlobalVariable (bug 23) and 2 UnreachableCode (bug 29) only in sf; 4 locations (bug 22) | 195 / 53 / 44 |
| sf-plugin-use-example | 8 | 8 / 8 | none | 0 / 2 / 0 |

These numbers were checked by running the engine with `RhinoQuirks`
before bugs 28 and 29 were fixed: its violations on the Rhino-clean files
were then equal to sf's without repetitions, except bugs 20 and 25.

In the 658 files Rhino rejects (bug 17), by rule over the seven projects
("equal": same location and message in both):

| Rule | Equal | Only sf | Only the port |
|---|---|---|---|
| AssignmentInOperand | 53 | 2 | 506 |
| AvoidConsoleStatements | 172 | 40 | 101 |
| AvoidLwcBubblesComposedTrue | 13 | 0 | 0 |
| AvoidTrailingComma | 222 | 0 | 156 |
| ConsistentReturn | 5 | 0 | 9 |
| EqualComparison | 19 | 0 | 9 |
| ForLoopsMustUseBraces | 10 | 0 | 129 |
| GlobalVariable | 3 | 2,466 | 1 |
| IfElseStmtsMustUseBraces | 4 | 0 | 36 |
| IfStmtsMustUseBraces | 27 | 9 | 165 |
| NoElseReturn | 16 | 0 | 76 |
| ScopeForInVariable | 1 | 0 | 1 |
| UnnecessaryBlock | 1 | 1 | 6 |
| UnnecessaryParentheses | 0 | 0 | 2 |
| UnreachableCode | 1 | 6 | 7 |
| UseBaseWithParseInt | 16 | 0 | 1 |
| total | 563 | 2,524 | 1,205 |

The violations only sf reports are in code that Rhino's error recovery
turned into other statements (most are GlobalVariable violations of
assignments whose names were declared in skipped code), or are the same
violation at another column after a character outside the Basic
Multilingual Plane (bug 26: the 40 AvoidConsoleStatements of
NebulaLogger's `logger.test.js`). The violations only the port reports are
in code Rhino skipped: most are in the minified `chartJs.js` of lwc-recipes
(502 AssignmentInOperand) and in LWC components. A sample of them in LWC
components was checked against the code: trailing commas in object
literals, `if` statements without braces, an `else` after a block that
returns, a `!= 0` comparison, `parseInt` without a radix, `case` blocks
and functions that mix `return;` and `return x;` are what the rules
describe. So are the GlobalVariable violation only the port reports
(`setTimeout = ...` in a test) and the UnreachableCode violations (`var`
declarations after a `return` in `chartJs.js`). Before bug 28 was fixed,
the port also reported 10 assignments of `undefined` to a property
(`this.error = undefined;`) in LWC components; it no longer does.

The runs of the 19 rules took 7 s to 10 s with sf and 1.0 s to 3.8 s with
the port.

The runs took 8.2 s and 10.1 s with sf and 3.3 s and 3.6 s with the port
(i7-14700HX). The run of the XML rules on Nonprofit-Success-Pack took
14.3 s with sf and 2.5 s with the port.

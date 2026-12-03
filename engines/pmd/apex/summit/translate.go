package summit

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"
	"github.com/octoberswimmer/apexfmt/parser"
)

// TranslationError mirrors Translate.TranslationException.
type TranslationError struct {
	Msg    string
	Line   int
	Column int
}

func (e *TranslationError) Error() string {
	return fmt.Sprintf("%d:%d: %s", e.Line, e.Column, e.Msg)
}

// translator mirrors com.google.summit.translation.Translate. Each visitX
// method corresponds to the Kotlin method of the same name; where apexfmt's
// grammar differs from apex-parser's, the method says how.
type translator struct {
	file   string
	tokens *antlr.CommonTokenStream
}

func (t *translator) fail(tree antlr.ParseTree, format string, args ...any) {
	e := &TranslationError{Msg: fmt.Sprintf(format, args...)}
	if tree != nil {
		iv := tree.GetSourceInterval()
		if iv.Start >= 0 && iv.Start < t.tokens.Size() {
			tok := t.tokens.Get(iv.Start)
			e.Line, e.Column = tok.GetLine(), tok.GetColumn()
		}
	}
	panic(e)
}

func (t *translator) unreachable(tree antlr.ParseTree) {
	t.fail(tree, "Unreachable case reached")
}

// Translate translates a compilation unit or anonymous unit parse tree.
func (t *translator) translate(tree antlr.ParserRuleContext) (cu *CompilationUnit, err error) {
	defer func() {
		if r := recover(); r != nil {
			if te, ok := r.(*TranslationError); ok {
				cu, err = nil, te
				return
			}
			panic(r)
		}
	}()
	switch tree := tree.(type) {
	case *parser.AnonymousUnitContext:
		cu = t.visitAnonymousUnit(tree)
	case parser.ICompilationUnitContext:
		if trigger := tree.TriggerUnit(); trigger != nil {
			cu = t.visitTriggerUnit(trigger)
		} else {
			cu = t.visitCompilationUnit(tree)
		}
	default:
		t.fail(tree, "Unexpected parse tree")
	}
	SetNodeParents(cu)
	return cu, nil
}

// toSourceLocation mirrors Translate.toSourceLocation: the end is the start
// of the token after the last token of the tree, whatever its channel.
func (t *translator) toSourceLocation(tree antlr.SyntaxTree) SourceLocation {
	iv := sourceInterval(tree)
	first := t.tokens.Get(iv.Start)
	next := t.tokens.Get(min(iv.Stop+1, t.tokens.Size()-1))
	return SourceLocation{
		StartLine:   first.GetLine(),
		StartColumn: first.GetColumn(),
		EndLine:     next.GetLine(),
		EndColumn:   next.GetColumn(),
	}
}

// sourceInterval returns the token interval of a tree. The Go runtime sets
// the stop token of a rule that ends with EOF to the token before EOF; the
// Java runtime sets it to the EOF token, so that case is adjusted. When EOF
// is the only token of the rule, as in an empty anonymous unit, the Go
// runtime has no stop token and the interval is invalid; the Java runtime's
// starts and stops at EOF.
func sourceInterval(tree antlr.SyntaxTree) antlr.Interval {
	iv := tree.GetSourceInterval()
	if ctx, ok := tree.(antlr.ParserRuleContext); ok {
		if n := ctx.GetChildCount(); n > 0 {
			if tn, ok := ctx.GetChild(n - 1).(antlr.TerminalNode); ok && tn.GetSymbol().GetTokenType() == antlr.TokenEOF {
				iv.Stop = tn.GetSymbol().GetTokenIndex()
				if iv.Start < 0 {
					iv.Start = iv.Stop
				}
			}
		}
	}
	return iv
}

// locationOfTokens is toSourceLocation for a token range that is not a rule
// of apexfmt's grammar but is one in apex-parser's.
func (t *translator) locationOfTokens(start, stop int) SourceLocation {
	first := t.tokens.Get(start)
	next := t.tokens.Get(min(stop+1, t.tokens.Size()-1))
	return SourceLocation{
		StartLine:   first.GetLine(),
		StartColumn: first.GetColumn(),
		EndLine:     next.GetLine(),
		EndColumn:   next.GetColumn(),
	}
}

// toSourceString mirrors Translate.toSourceString: the input text from the
// start of the first token to the end of the last, including hidden text.
func toSourceString(ctx antlr.ParserRuleContext) string {
	start, stop := ctx.GetStart(), ctx.GetStop()
	return start.GetInputStream().GetTextFromInterval(antlr.NewInterval(start.GetStart(), stop.GetStop()))
}

func (t *translator) visitId(ctx parser.IIdContext) *Identifier {
	if ctx.GetStart().GetTokenType() == parser.ApexLexerVOID {
		// apex-parser's id rule does not accept void.
		t.fail(ctx, "void is not an identifier")
	}
	return NewIdentifier(ctx.GetText(), t.toSourceLocation(ctx))
}

func (t *translator) visitAnyId(ctx parser.IAnyIdContext) *Identifier {
	if ctx.GetStart().GetTokenType() == parser.ApexLexerVOID {
		t.fail(ctx, "void is not an identifier")
	}
	return NewIdentifier(ctx.GetText(), t.toSourceLocation(ctx))
}

func (t *translator) visitCompilationUnit(ctx parser.ICompilationUnitContext) *CompilationUnit {
	cu := &CompilationUnit{TypeDeclaration: t.visitTypeDeclaration(ctx.TypeDeclaration()), File: t.file}
	cu.Loc = t.toSourceLocation(ctx)
	return cu
}

// visitAnonymousUnit mirrors Translate.visitAnonymousUnit and
// visitAnonymousBlock. apexfmt's anonymousUnit rule has no anonymousBlock
// rule: the block's location is that of its members, or of the EOF token
// when there are none, as for an empty rule in the Java runtime.
func (t *translator) visitAnonymousUnit(ctx *parser.AnonymousUnitContext) *CompilationUnit {
	members := ctx.AllAnonymousBlockMember()
	start := ctx.EOF().GetSymbol().GetTokenIndex()
	stop := start - 1
	if len(members) > 0 {
		start = members[0].GetStart().GetTokenIndex()
		stop = members[len(members)-1].GetStop().GetTokenIndex()
	}
	au := &AnonymousUnit{Body: t.visitAnonymousBlockMembers(members)}
	au.Loc = t.locationOfTokens(start, stop)
	cu := &CompilationUnit{AnonymousUnit: au, File: t.file}
	cu.Loc = t.toSourceLocation(ctx)
	return cu
}

func (t *translator) visitTriggerUnit(ctx parser.ITriggerUnitContext) *CompilationUnit {
	ids := ctx.AllId()
	if len(ids) != 2 {
		t.fail(ctx, "TriggerUnit rule should include 2 identifiers")
	}
	loc := t.toSourceLocation(ctx)
	td := &TriggerDeclaration{Target: t.visitId(ids[1])}
	td.ID = t.visitId(ids[0])
	for _, c := range ctx.AllTriggerCase() {
		td.Cases = append(td.Cases, t.visitTriggerCase(c))
	}
	td.Body = t.visitTriggerBlock(ctx.TriggerBlock())
	td.Loc = loc
	cu := &CompilationUnit{TypeDeclaration: td, File: t.file}
	cu.Loc = loc
	return cu
}

func (t *translator) visitTriggerCase(ctx parser.ITriggerCaseContext) TriggerCase {
	before := ctx.BEFORE() != nil
	switch {
	case ctx.INSERT() != nil:
		if before {
			return TriggerBeforeInsert
		}
		return TriggerAfterInsert
	case ctx.UPDATE() != nil:
		if before {
			return TriggerBeforeUpdate
		}
		return TriggerAfterUpdate
	case ctx.DELETE() != nil:
		if before {
			return TriggerBeforeDelete
		}
		return TriggerAfterDelete
	case ctx.UNDELETE() != nil:
		if before {
			return TriggerBeforeUndelete
		}
		return TriggerAfterUndelete
	}
	t.unreachable(ctx)
	return 0
}

func (t *translator) visitClassDeclaration(ctx parser.IClassDeclarationContext) *ClassDeclaration {
	d := &ClassDeclaration{}
	d.ID = t.visitId(ctx.Id())
	if ctx.TypeRef() != nil {
		d.ExtendsType = t.visitTypeRef(ctx.TypeRef())
	}
	if ctx.TypeList() != nil {
		d.ImplementsTypes = t.visitTypeList(ctx.TypeList())
	}
	d.BodyDeclarations = t.visitClassBody(ctx.ClassBody())
	d.Loc = t.toSourceLocation(ctx)
	return d
}

func (t *translator) visitInterfaceDeclaration(ctx parser.IInterfaceDeclarationContext) *InterfaceDeclaration {
	d := &InterfaceDeclaration{}
	d.ID = t.visitId(ctx.Id())
	if ctx.TypeList() != nil {
		d.ExtendsTypes = t.visitTypeList(ctx.TypeList())
	}
	for _, m := range ctx.InterfaceBody().AllInterfaceMethodDeclaration() {
		d.MethodDeclarations = append(d.MethodDeclarations, t.visitInterfaceMethodDeclaration(m))
	}
	d.Loc = t.toSourceLocation(ctx)
	return d
}

func (t *translator) visitEnumDeclaration(ctx parser.IEnumDeclarationContext) *EnumDeclaration {
	d := &EnumDeclaration{}
	d.ID = t.visitId(ctx.Id())
	if ctx.EnumConstants() != nil {
		for _, id := range ctx.EnumConstants().AllId() {
			d.Values = append(d.Values, &EnumValue{ID: t.visitId(id)})
		}
	}
	d.Loc = t.toSourceLocation(ctx)
	return d
}

func (t *translator) visitTypeDeclaration(ctx parser.ITypeDeclarationContext) TypeDeclaration {
	var decl TypeDeclaration
	switch {
	case ctx.ClassDeclaration() != nil:
		decl = t.visitClassDeclaration(ctx.ClassDeclaration())
	case ctx.InterfaceDeclaration() != nil:
		decl = t.visitInterfaceDeclaration(ctx.InterfaceDeclaration())
	case ctx.EnumDeclaration() != nil:
		decl = t.visitEnumDeclaration(ctx.EnumDeclaration())
	default:
		t.unreachable(ctx)
	}
	decl.SetModifiers(t.visitModifiers(ctx.AllModifier()))
	return decl
}

func (t *translator) visitModifiers(ctxs []parser.IModifierContext) []Modifier {
	var out []Modifier
	for _, m := range ctxs {
		out = append(out, t.visitModifier(m))
	}
	return out
}

func (t *translator) visitModifier(ctx parser.IModifierContext) Modifier {
	if ctx.Annotation() != nil {
		return t.visitAnnotation(ctx.Annotation())
	}
	return t.toKeywordModifier(ctx)
}

func (t *translator) toKeywordModifier(tree antlr.ParseTree) *KeywordModifier {
	k, ok := KeywordFromString(tree.GetText())
	if !ok {
		t.fail(tree, "Unexpected modifier keyword: %s", tree.GetText())
	}
	m := &KeywordModifier{Keyword: k}
	m.Loc = t.toSourceLocation(tree)
	return m
}

// visitAnnotation mirrors Translate.visitAnnotation. apex-parser's annotation
// name is an id, so a qualified name is rejected.
func (t *translator) visitAnnotation(ctx parser.IAnnotationContext) *AnnotationModifier {
	name := ctx.QualifiedName()
	if ids := name.AllId(); len(ids) > 1 {
		t.fail(name, "no viable alternative at input '@%s.'", ids[0].GetText())
	}
	a := &AnnotationModifier{Name: t.visitId(name.Id(0))}
	switch {
	case ctx.ElementValuePairs() != nil:
		a.Args = t.visitElementValuePairs(ctx.ElementValuePairs())
	case ctx.ElementValue() != nil:
		a.Args = []*ElementArgument{t.unnamedArgument(ctx.ElementValue())}
	}
	a.Loc = t.toSourceLocation(ctx)
	return a
}

// visitElementValuePairs: apexfmt splits "(COMMA? elementValuePair)*" into
// delimitedElementValuePair rules.
func (t *translator) visitElementValuePairs(ctx parser.IElementValuePairsContext) []*ElementArgument {
	out := []*ElementArgument{t.visitElementValuePair(ctx.ElementValuePair())}
	for _, d := range ctx.AllDelimitedElementValuePair() {
		out = append(out, t.visitElementValuePair(d.ElementValuePair()))
	}
	return out
}

func (t *translator) visitElementValuePair(ctx parser.IElementValuePairContext) *ElementArgument {
	a := &ElementArgument{Name: t.visitId(ctx.Id()), Value: t.visitElementValue(ctx.ElementValue())}
	a.Loc = t.toSourceLocation(ctx)
	return a
}

func (t *translator) unnamedArgument(ctx parser.IElementValueContext) *ElementArgument {
	a := &ElementArgument{Name: NewIdentifier("value", Unknown), Value: t.visitElementValue(ctx), IsNameImplicit: true}
	a.Loc = t.toSourceLocation(ctx)
	return a
}

// visitElementValue mirrors Translate.visitElementValue. apex-parser's
// elementValue is a literal; apexfmt's is an expression, an annotation or an
// array initializer, so anything but a literal is rejected.
func (t *translator) visitElementValue(ctx parser.IElementValueContext) ElementValue {
	var lit parser.ILiteralContext
	if pe, ok := ctx.Expression().(*parser.PrimaryExpressionContext); ok {
		if lp, ok := pe.Primary().(*parser.LiteralPrimaryContext); ok {
			lit = lp.Literal()
		}
	}
	if lit == nil {
		t.fail(ctx, "mismatched input '%s' expecting a literal", ctx.GetStart().GetText())
	}
	v := &ExpressionValue{Value: t.visitLiteral(lit)}
	v.Loc = t.toSourceLocation(ctx)
	return v
}

func (t *translator) visitQualifiedName(ctx parser.IQualifiedNameContext) *Identifier {
	return NewIdentifier(ctx.GetText(), t.toSourceLocation(ctx))
}

func (t *translator) visitTypeRef(ctx parser.ITypeRefContext) *TypeRef {
	nesting := 0
	if ctx.ArraySubscripts() != nil {
		nesting = len(ctx.ArraySubscripts().AllLBRACK())
	}
	tr := &TypeRef{ArrayNesting: nesting}
	for _, tn := range ctx.AllTypeName() {
		tr.Components = append(tr.Components, t.visitTypeName(tn))
	}
	return tr
}

// visitInstanceOfTypeRef translates apexfmt's instanceOfTypeRef rule, which
// apex-parser parses as a typeRef.
func (t *translator) visitInstanceOfTypeRef(ctx parser.IInstanceOfTypeRefContext) *TypeRef {
	nesting := 0
	if ctx.ArraySubscripts() != nil {
		nesting = len(ctx.ArraySubscripts().AllLBRACK())
	}
	tr := &TypeRef{ArrayNesting: nesting}
	for _, tn := range ctx.AllInstanceOfTypeName() {
		var id *Identifier
		switch {
		case tn.Id() != nil:
			id = t.visitId(tn.Id())
		case tn.LIST() != nil:
			id = NewIdentifier(tn.LIST().GetText(), t.toSourceLocation(tn.LIST()))
		case tn.SET() != nil:
			id = NewIdentifier(tn.SET().GetText(), t.toSourceLocation(tn.SET()))
		case tn.MAP() != nil:
			id = NewIdentifier(tn.MAP().GetText(), t.toSourceLocation(tn.MAP()))
		default:
			t.fail(tn, "Unexpected type name")
		}
		c := TypeRefComponent{ID: id}
		if tn.TypeArguments() != nil {
			c.Args = t.visitTypeList(tn.TypeArguments().TypeList())
		}
		tr.Components = append(tr.Components, c)
	}
	return tr
}

func (t *translator) visitTypeName(ctx parser.ITypeNameContext) TypeRefComponent {
	var id *Identifier
	switch {
	case ctx.Id() != nil:
		id = t.visitId(ctx.Id())
	case ctx.LIST() != nil:
		id = NewIdentifier(ctx.LIST().GetText(), t.toSourceLocation(ctx.LIST()))
	case ctx.SET() != nil:
		id = NewIdentifier(ctx.SET().GetText(), t.toSourceLocation(ctx.SET()))
	case ctx.MAP() != nil:
		id = NewIdentifier(ctx.MAP().GetText(), t.toSourceLocation(ctx.MAP()))
	default:
		t.fail(ctx, "Unexpected type name")
	}
	c := TypeRefComponent{ID: id}
	if ctx.TypeArguments() != nil {
		c.Args = t.visitTypeList(ctx.TypeArguments().TypeList())
	}
	return c
}

func (t *translator) visitTypeList(ctx parser.ITypeListContext) []*TypeRef {
	var out []*TypeRef
	for _, tr := range ctx.AllTypeRef() {
		out = append(out, t.visitTypeRef(tr))
	}
	return out
}

func (t *translator) visitClassBody(ctx parser.IClassBodyContext) []Node {
	var out []Node
	for _, d := range ctx.AllClassBodyDeclaration() {
		if n := t.visitClassBodyDeclaration(d); n != nil {
			out = append(out, n)
		}
	}
	return out
}

func (t *translator) visitClassBodyDeclaration(ctx parser.IClassBodyDeclarationContext) Node {
	switch {
	case ctx.MemberDeclaration() != nil:
		member := t.visitMemberDeclaration(ctx.MemberDeclaration())
		member.(HasModifiers).SetModifiers(t.visitModifiers(ctx.AllModifier()))
		return member
	case ctx.Block() != nil:
		// An anonymous initializer becomes a method with a special name.
		m := &MethodDeclaration{ReturnType: NewVoidTypeRef(), Body: t.visitBlock(ctx.Block())}
		m.ID = NewIdentifier(AnonymousInitializerName, Unknown)
		m.Loc = t.toSourceLocation(ctx)
		if ctx.STATIC() != nil {
			m.Modifiers = []Modifier{t.toKeywordModifier(ctx.STATIC())}
		}
		return m
	case ctx.SEMI() != nil:
		return nil
	}
	t.unreachable(ctx)
	return nil
}

// memberDeclarations is a rule whose alternatives are member declarations:
// memberDeclaration, and anonymousMemberDeclaration, which has the same
// alternatives except constructorDeclaration.
type memberDeclarations interface {
	antlr.ParserRuleContext
	MethodDeclaration() parser.IMethodDeclarationContext
	FieldDeclaration() parser.IFieldDeclarationContext
	ClassDeclaration() parser.IClassDeclarationContext
	InterfaceDeclaration() parser.IInterfaceDeclarationContext
	EnumDeclaration() parser.IEnumDeclarationContext
	PropertyDeclaration() parser.IPropertyDeclarationContext
}

func (t *translator) visitMemberDeclaration(ctx parser.IMemberDeclarationContext) Node {
	if c := ctx.ConstructorDeclaration(); c != nil {
		return t.visitConstructorDeclaration(c)
	}
	return t.visitMemberDeclarations(ctx)
}

func (t *translator) visitMemberDeclarations(ctx memberDeclarations) Node {
	switch {
	case ctx.MethodDeclaration() != nil:
		return t.visitMethodDeclaration(ctx.MethodDeclaration())
	case ctx.FieldDeclaration() != nil:
		return t.visitFieldDeclaration(ctx.FieldDeclaration())
	case ctx.ClassDeclaration() != nil:
		return t.visitClassDeclaration(ctx.ClassDeclaration())
	case ctx.InterfaceDeclaration() != nil:
		return t.visitInterfaceDeclaration(ctx.InterfaceDeclaration())
	case ctx.EnumDeclaration() != nil:
		return t.visitEnumDeclaration(ctx.EnumDeclaration())
	case ctx.PropertyDeclaration() != nil:
		return t.visitPropertyDeclaration(ctx.PropertyDeclaration())
	}
	t.unreachable(ctx)
	return nil
}

func (t *translator) visitFieldDeclaration(ctx parser.IFieldDeclarationContext) *FieldDeclarationGroup {
	g := &FieldDeclarationGroup{Type: t.visitTypeRef(ctx.TypeRef())}
	for _, d := range t.visitVariableDeclarators(ctx.VariableDeclarators()) {
		f := &FieldDeclaration{ID: d.id, Initializer: d.initializer}
		f.Loc = d.loc
		g.Declarations = append(g.Declarations, f)
	}
	g.Loc = t.toSourceLocation(ctx)
	return g
}

// visitMethodId: apexfmt accepts DML keywords as method names; apex-parser
// does not.
func (t *translator) visitMethodId(ctx parser.IMethodIdContext) *Identifier {
	if ctx.Id() == nil {
		t.fail(ctx, "mismatched input '%s'", ctx.GetText())
	}
	return t.visitId(ctx.Id())
}

// returnType translates "(typeRef | VOID)". apexfmt's id rule accepts void,
// so a void return type may come as a typeRef.
func (t *translator) returnType(tree antlr.ParseTree, typeRef parser.ITypeRefContext, void antlr.TerminalNode) *TypeRef {
	switch {
	case void != nil:
		return NewVoidTypeRef()
	case typeRef != nil:
		if typeRef.GetStart().GetTokenType() == parser.ApexLexerVOID && typeRef.GetStart() == typeRef.GetStop() {
			return NewVoidTypeRef()
		}
		return t.visitTypeRef(typeRef)
	}
	t.fail(tree, "Method should return void or a type")
	return nil
}

func (t *translator) visitMethodDeclaration(ctx parser.IMethodDeclarationContext) *MethodDeclaration {
	m := &MethodDeclaration{}
	m.ID = t.visitMethodId(ctx.MethodId())
	m.ReturnType = t.returnType(ctx, ctx.TypeRef(), ctx.VOID())
	m.ParameterDeclarations = t.visitFormalParameters(ctx.FormalParameters())
	switch {
	case ctx.Block() != nil:
		m.Body = t.visitBlock(ctx.Block())
	case ctx.SEMI() != nil:
	default:
		t.unreachable(ctx)
	}
	m.Loc = t.toSourceLocation(ctx)
	return m
}

func (t *translator) visitConstructorDeclaration(ctx parser.IConstructorDeclarationContext) *MethodDeclaration {
	m := &MethodDeclaration{ReturnType: NewVoidTypeRef(), IsConstructor: true}
	m.ID = t.visitQualifiedName(ctx.QualifiedName())
	m.ParameterDeclarations = t.visitFormalParameters(ctx.FormalParameters())
	m.Body = t.visitBlock(ctx.Block())
	m.Loc = t.toSourceLocation(ctx)
	return m
}

func (t *translator) visitInterfaceMethodDeclaration(ctx parser.IInterfaceMethodDeclarationContext) *MethodDeclaration {
	m := &MethodDeclaration{}
	m.ID = t.visitMethodId(ctx.MethodId())
	m.ReturnType = t.returnType(ctx, ctx.TypeRef(), ctx.VOID())
	m.ParameterDeclarations = t.visitFormalParameters(ctx.FormalParameters())
	m.Loc = t.toSourceLocation(ctx)
	m.Modifiers = t.visitModifiers(ctx.AllModifier())
	return m
}

// propertyAccessor mirrors Translate.PropertyAccessor.
type propertyAccessor struct {
	isGetter  bool
	id        *Identifier
	body      *CompoundStatement
	modifiers []Modifier
	loc       SourceLocation
}

func (a *propertyAccessor) toMethodDeclaration(typ *TypeRef) *MethodDeclaration {
	m := &MethodDeclaration{Body: a.body}
	m.ID = a.id
	if a.isGetter {
		m.ReturnType = typ
	} else {
		m.ReturnType = NewVoidTypeRef()
		p := &ParameterDeclaration{Type: typ}
		p.ID = NewIdentifier("value", Unknown)
		m.ParameterDeclarations = []*ParameterDeclaration{p}
	}
	m.Loc = a.loc
	m.Modifiers = a.modifiers
	return m
}

func (t *translator) visitPropertyDeclaration(ctx parser.IPropertyDeclarationContext) *PropertyDeclaration {
	var getters, setters []*propertyAccessor
	for _, b := range ctx.AllPropertyBlock() {
		a := t.visitPropertyBlock(b)
		if a.isGetter {
			getters = append(getters, a)
		} else {
			setters = append(setters, a)
		}
	}
	if len(getters) > 1 {
		t.fail(ctx, "There should only be zero or one getter")
	}
	if len(setters) > 1 {
		t.fail(ctx, "There should only be zero or one setter")
	}
	p := &PropertyDeclaration{}
	if len(getters) == 1 {
		p.Getter = getters[0].toMethodDeclaration(t.visitTypeRef(ctx.TypeRef()))
	}
	if len(setters) == 1 {
		p.Setter = setters[0].toMethodDeclaration(t.visitTypeRef(ctx.TypeRef()))
	}
	p.ID = t.visitId(ctx.Id())
	p.Type = t.visitTypeRef(ctx.TypeRef())
	p.Loc = t.toSourceLocation(ctx)
	return p
}

func (t *translator) visitPropertyBlock(ctx parser.IPropertyBlockContext) *propertyAccessor {
	var a *propertyAccessor
	switch {
	case ctx.Getter() != nil:
		g := ctx.Getter()
		a = &propertyAccessor{isGetter: true, id: NewIdentifier(g.GET().GetText(), t.toSourceLocation(g.GET()))}
		if g.Block() != nil {
			a.body = t.visitBlock(g.Block())
		}
	case ctx.Setter() != nil:
		s := ctx.Setter()
		a = &propertyAccessor{id: NewIdentifier(s.SET().GetText(), t.toSourceLocation(s.SET()))}
		if s.Block() != nil {
			a.body = t.visitBlock(s.Block())
		}
	default:
		t.unreachable(ctx)
	}
	a.modifiers = t.visitModifiers(ctx.AllModifier())
	a.loc = t.toSourceLocation(ctx)
	return a
}

func (t *translator) visitFormalParameters(ctx parser.IFormalParametersContext) []*ParameterDeclaration {
	if ctx.FormalParameterList() == nil {
		return nil
	}
	var out []*ParameterDeclaration
	for _, p := range ctx.FormalParameterList().AllFormalParameter() {
		out = append(out, t.visitFormalParameter(p))
	}
	return out
}

func (t *translator) visitFormalParameter(ctx parser.IFormalParameterContext) *ParameterDeclaration {
	p := &ParameterDeclaration{}
	p.ID = t.visitId(ctx.Id())
	p.Type = t.visitTypeRef(ctx.TypeRef())
	p.Loc = t.toSourceLocation(ctx)
	p.Modifiers = t.visitModifiers(ctx.AllModifier())
	return p
}

// variableDeclarator mirrors Translate.VariableDeclarator.
type variableDeclarator struct {
	id          *Identifier
	initializer Expression
	loc         SourceLocation
}

func (t *translator) visitVariableDeclarators(ctx parser.IVariableDeclaratorsContext) []variableDeclarator {
	var out []variableDeclarator
	for _, d := range ctx.AllVariableDeclarator() {
		v := variableDeclarator{id: t.visitId(d.Id()), loc: t.toSourceLocation(d)}
		if d.Expression() != nil {
			v.initializer = t.visitExpression(d.Expression())
		}
		out = append(out, v)
	}
	return out
}

var (
	trailingL = regexp.MustCompile(`[lL]$`)
	trailingD = regexp.MustCompile(`[dD]$`)
)

func (t *translator) newLiteral(kind LiteralKind, loc SourceLocation) *LiteralExpression {
	l := &LiteralExpression{Kind: kind}
	l.Loc = loc
	return l
}

func (t *translator) integerLiteral(tree antlr.ParseTree, text string, loc SourceLocation) *LiteralExpression {
	v, err := strconv.ParseInt(text, 10, 32)
	if err != nil {
		t.fail(tree, "Literal '%s' format is incorrect", text)
	}
	l := t.newLiteral(LiteralInteger, loc)
	l.CodeString = strconv.FormatInt(v, 10)
	return l
}

func (t *translator) longLiteral(tree antlr.ParseTree, text string, loc SourceLocation) *LiteralExpression {
	s := trailingL.ReplaceAllString(text, "")
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.fail(tree, "Literal '%s' format is incorrect", text)
	}
	l := t.newLiteral(LiteralLong, loc)
	l.CodeString = strconv.FormatInt(v, 10)
	return l
}

func removeSurroundingQuotes(s string) string {
	if len(s) >= 2 && strings.HasPrefix(s, "'") && strings.HasSuffix(s, "'") {
		return s[1 : len(s)-1]
	}
	return s
}

// multilineLiteral mirrors the MultilineStringLiteral case of
// Translate.visitLiteral: text.removeSurrounding("”'\n", "”'"), which
// removes nothing unless the text has both, so a literal whose opening line
// ends with CRLF keeps its quotes.
func (t *translator) multilineLiteral(text string, loc SourceLocation) *LiteralExpression {
	l := t.newLiteral(LiteralString, loc)
	l.Multiline = true
	l.StringValue = text
	if len(text) >= len("'''\n")+len("'''") && strings.HasPrefix(text, "'''\n") && strings.HasSuffix(text, "'''") {
		l.StringValue = text[len("'''\n") : len(text)-len("'''")]
	}
	return l
}

func (t *translator) visitLiteral(ctx parser.ILiteralContext) *LiteralExpression {
	loc := t.toSourceLocation(ctx)
	text := ctx.GetText()
	switch {
	case ctx.IntegerLiteral() != nil:
		return t.integerLiteral(ctx, text, loc)
	case ctx.LongLiteral() != nil:
		return t.longLiteral(ctx, text, loc)
	case ctx.NumberLiteral() != nil:
		if strings.HasSuffix(strings.ToLower(text), "d") {
			v, err := strconv.ParseFloat(trailingD.ReplaceAllString(text, ""), 64)
			if err != nil && !math.IsInf(v, 0) {
				t.fail(ctx, "Literal '%s' format is incorrect", text)
			}
			l := t.newLiteral(LiteralDouble, loc)
			l.CodeString = JavaDoubleToString(v)
			return l
		}
		s, ok := JavaBigDecimalToString(text)
		if !ok {
			t.fail(ctx, "Literal '%s' format is incorrect", text)
		}
		l := t.newLiteral(LiteralDecimal, loc)
		l.CodeString = s
		return l
	case ctx.StringLiteral() != nil:
		l := t.newLiteral(LiteralString, loc)
		l.StringValue = removeSurroundingQuotes(text)
		return l
	case ctx.BooleanLiteral() != nil:
		l := t.newLiteral(LiteralBoolean, loc)
		l.BoolValue = strings.EqualFold(text, "true")
		l.CodeString = strconv.FormatBool(l.BoolValue)
		return l
	case ctx.NULL() != nil:
		return t.newLiteral(LiteralNull, loc)
	case ctx.TextBlockLiteral() != nil:
		return t.multilineLiteral(text, loc)
	}
	t.fail(ctx, "Exactly one rule should match, but found 0")
	return nil
}

func (t *translator) visitExpressionList(ctx parser.IExpressionListContext) []Expression {
	if ctx == nil {
		return nil
	}
	var out []Expression
	for _, e := range ctx.AllExpression() {
		out = append(out, t.visitExpression(e))
	}
	return out
}

func (t *translator) visitBlock(ctx parser.IBlockContext) *CompoundStatement {
	c := &CompoundStatement{}
	for _, s := range ctx.AllStatement() {
		c.Statements = append(c.Statements, t.visitStatement(s))
	}
	c.Loc = t.toSourceLocation(ctx)
	return c
}

func (t *translator) visitTriggerBlock(ctx parser.ITriggerBlockContext) []Node {
	return t.visitBlockMembers(ctx.AllTriggerStatement())
}

// visitBlockMembers translates the members of a trigger body.
// apex-parser's triggerBlockMember tries "modifier* triggerMemberDeclaration"
// before "statement", so a local variable declaration at the top level is a
// field declaration there. apexfmt's triggerStatement tries "statement"
// first, so such declarations are converted back by visitTopLevelStatement,
// and it allows constructors, which triggerMemberDeclaration does not.
func (t *translator) visitBlockMembers(members []parser.ITriggerStatementContext) []Node {
	var out []Node
	for _, m := range members {
		switch {
		case m.BlockMemberDeclaration() != nil:
			bm := m.BlockMemberDeclaration()
			md := bm.MemberDeclaration()
			if md.ConstructorDeclaration() != nil {
				t.fail(md, "no viable alternative at input '%s'", md.GetText())
			}
			member := t.visitMemberDeclarations(md)
			member.(HasModifiers).SetModifiers(t.visitModifiers(bm.AllModifier()))
			out = append(out, member)
		case m.Statement() != nil:
			out = append(out, t.visitTopLevelStatement(m.Statement()))
		default:
			t.unreachable(m)
		}
	}
	return out
}

// visitAnonymousBlockMembers translates the members of anonymous Apex.
// apex-parser's anonymousBlockMember tries "modifier*
// anonymousMemberDeclaration" before "statement"; apexfmt's tries
// "statement" first, so local variable declarations are converted to field
// declarations by visitTopLevelStatement.
func (t *translator) visitAnonymousBlockMembers(members []parser.IAnonymousBlockMemberContext) []Node {
	var out []Node
	for _, m := range members {
		switch {
		case m.AnonymousMemberDeclaration() != nil:
			member := t.visitMemberDeclarations(m.AnonymousMemberDeclaration())
			member.(HasModifiers).SetModifiers(t.visitModifiers(m.AllModifier()))
			out = append(out, member)
		case m.Statement() != nil:
			out = append(out, t.visitTopLevelStatement(m.Statement()))
		default:
			t.unreachable(m)
		}
	}
	return out
}

// visitTopLevelStatement translates a statement of a trigger body or of
// anonymous Apex, where apex-parser reads a local variable declaration as a
// field declaration.
func (t *translator) visitTopLevelStatement(s parser.IStatementContext) Node {
	lv := s.LocalVariableDeclarationStatement()
	if lv == nil {
		return t.visitStatement(s)
	}
	decl := lv.LocalVariableDeclaration()
	g := &FieldDeclarationGroup{Type: t.visitTypeRef(decl.TypeRef())}
	for _, d := range t.visitVariableDeclarators(decl.VariableDeclarators()) {
		f := &FieldDeclaration{ID: d.id, Initializer: d.initializer}
		f.Loc = d.loc
		g.Declarations = append(g.Declarations, f)
	}
	g.Loc = t.locationOfTokens(decl.TypeRef().GetStart().GetTokenIndex(), lv.GetStop().GetTokenIndex())
	g.Modifiers = t.visitModifiers(decl.AllModifier())
	return g
}

func (t *translator) visitCatchClause(ctx parser.ICatchClauseContext) *CatchBlock {
	name := t.visitId(ctx.Id())
	c := &CatchBlock{
		Exception: NewVariableDeclarationGroupOf(name, TypeRefFromQualifiedName(ctx.QualifiedName().GetText()), t.visitModifiers(ctx.AllModifier()), nil, name.SourceLocation()),
		Body:      t.visitBlock(ctx.Block()),
	}
	c.Loc = t.toSourceLocation(ctx)
	return c
}

func (t *translator) visitLocalVariableDeclaration(ctx parser.ILocalVariableDeclarationContext) *VariableDeclarationGroup {
	g := &VariableDeclarationGroup{Type: t.visitTypeRef(ctx.TypeRef())}
	for _, d := range t.visitVariableDeclarators(ctx.VariableDeclarators()) {
		v := &VariableDeclaration{ID: d.id, Initializer: d.initializer}
		v.Loc = d.loc
		g.Declarations = append(g.Declarations, v)
	}
	g.Loc = t.toSourceLocation(ctx)
	g.Modifiers = t.visitModifiers(ctx.AllModifier())
	return g
}

func (t *translator) visitWhenControl(ctx parser.IWhenControlContext) When {
	wv := ctx.WhenValue()
	statement := t.visitBlock(ctx.Block())
	literals := wv.AllWhenLiteral()
	ids := wv.AllId()
	switch {
	case wv.ELSE() != nil:
		return &WhenElse{whenBase{Statement: statement}}
	case len(literals) > 0:
		w := &WhenValue{whenBase: whenBase{Statement: statement}}
		for _, l := range literals {
			w.Values = append(w.Values, t.visitWhenLiteral(l))
		}
		return w
	case wv.TypeRef() != nil || len(ids) == 2:
		return t.toWhenType(wv, statement)
	}
	t.fail(wv, "Exactly one rule should match, but found 0")
	return nil
}

// toWhenType mirrors Translate.toWhenType. apexfmt has an extra "id id"
// alternative, which apex-parser parses as "typeRef id".
func (t *translator) toWhenType(ctx parser.IWhenValueContext, statement Statement) *WhenType {
	whenTypeRef := func() *TypeRef {
		if ctx.TypeRef() != nil {
			return t.visitTypeRef(ctx.TypeRef())
		}
		return &TypeRef{Components: []TypeRefComponent{{ID: t.visitId(ctx.Id(0))}}}
	}
	var name parser.IIdContext
	if ctx.TypeRef() != nil {
		name = ctx.Id(0)
	} else {
		name = ctx.Id(1)
	}
	decl := NewVariableDeclarationGroupOf(t.visitId(name), whenTypeRef(), nil, nil, t.toSourceLocation(ctx))
	return &WhenType{whenBase: whenBase{Statement: statement}, Type: whenTypeRef(), Downcast: decl}
}

// visitWhenLiteral mirrors Translate.visitWhenLiteral. In apex-parser the
// sign is "(SUB|ADD)*", so ctx.SUB() is a list that is never null and Summit
// wraps every integer when-literal in a negation; that behavior is kept. A
// long when-literal is parsed from its text with the signs, as
// Long.parseLong does, so "-5L" is -5 and "- -5L" fails. A parenthesized
// when-literal is the literal inside the parentheses.
func (t *translator) visitWhenLiteral(ctx parser.IWhenLiteralContext) Expression {
	loc := t.toSourceLocation(ctx)
	text := ctx.GetText()
	switch {
	case ctx.IntegerLiteral() != nil:
		lit := t.integerLiteral(ctx, ctx.IntegerLiteral().GetText(), t.toSourceLocation(ctx.IntegerLiteral()))
		u := &UnaryExpression{Value: lit, Op: UnaryNegation}
		u.Loc = loc
		return u
	case ctx.LongLiteral() != nil:
		return t.longLiteral(ctx, text, loc)
	case ctx.StringLiteral() != nil:
		l := t.newLiteral(LiteralString, loc)
		l.StringValue = removeSurroundingQuotes(text)
		return l
	case ctx.TextBlockLiteral() != nil:
		return t.multilineLiteral(text, loc)
	case ctx.NULL() != nil:
		return t.newLiteral(LiteralNull, loc)
	case ctx.QualifiedName() != nil:
		v := &VariableExpression{ID: t.visitQualifiedName(ctx.QualifiedName())}
		v.Loc = loc
		return v
	case ctx.WhenLiteral() != nil:
		return t.visitWhenLiteral(ctx.WhenLiteral())
	}
	t.fail(ctx, "Exactly one rule should match, but found 0")
	return nil
}

func (t *translator) visitCreator(ctx parser.ICreatorContext) Initializer {
	typ := &TypeRef{}
	for _, p := range ctx.CreatedName().AllIdCreatedNamePair() {
		c := TypeRefComponent{ID: t.visitAnyId(p.AnyId())}
		if p.TypeList() != nil {
			c.Args = t.visitTypeList(p.TypeList())
		}
		typ.Components = append(typ.Components, c)
	}
	if ctx.ArrayCreatorRest() != nil {
		typ.ArrayNesting = 1
	}
	loc := t.toSourceLocation(ctx)
	switch {
	case ctx.NoRest() != nil:
		v := &ValuesInitializer{}
		v.Type, v.Loc = typ, loc
		return v
	case ctx.ClassCreatorRest() != nil:
		c := &ConstructorInitializer{Args: t.visitExpressionList(ctx.ClassCreatorRest().Arguments().ExpressionList())}
		c.Type, c.Loc = typ, loc
		return c
	case ctx.ArrayCreatorRest() != nil:
		rest := ctx.ArrayCreatorRest()
		if len(rest.AllLBRACK()) > 1 {
			// apex-parser accepts one pair of brackets.
			t.fail(rest, "mismatched input '['")
		}
		if rest.Expression() != nil {
			s := &SizedArrayInitializer{Size: t.visitExpression(rest.Expression())}
			s.Type, s.Loc = typ, loc
			return s
		}
		if rest.ArrayInitializer() != nil {
			v := &ValuesInitializer{}
			for _, e := range rest.ArrayInitializer().AllExpression() {
				v.Values = append(v.Values, t.visitExpression(e))
			}
			v.Type, v.Loc = typ, loc
			return v
		}
	case ctx.MapCreatorRest() != nil:
		m := &MapInitializer{}
		for _, p := range ctx.MapCreatorRest().AllMapCreatorRestPair() {
			m.Pairs = append(m.Pairs, [2]Expression{t.visitExpression(p.Expression(0)), t.visitExpression(p.Expression(1))})
		}
		m.Type, m.Loc = typ, loc
		return m
	case ctx.SetCreatorRest() != nil:
		v := &ValuesInitializer{}
		for _, e := range ctx.SetCreatorRest().AllExpression() {
			v.Values = append(v.Values, t.visitExpression(e))
		}
		v.Type, v.Loc = typ, loc
		return v
	}
	t.unreachable(ctx)
	return nil
}

func (t *translator) visitMethodCall(ctx parser.IMethodCallContext) *CallExpression {
	c := &CallExpression{Args: t.visitExpressionList(ctx.ExpressionList())}
	switch {
	case ctx.THIS() != nil:
		c.ID = NewIdentifier(ctx.THIS().GetText(), t.toSourceLocation(ctx.THIS()))
	case ctx.SUPER() != nil:
		c.ID = NewIdentifier(ctx.SUPER().GetText(), t.toSourceLocation(ctx.SUPER()))
	case ctx.Id() != nil:
		c.ID = t.visitId(ctx.Id())
	default:
		t.unreachable(ctx)
	}
	c.Loc = t.toSourceLocation(ctx)
	return c
}

func (t *translator) binary(ctx antlr.ParseTree, left, right parser.IExpressionContext, op BinaryOperator) *BinaryExpression {
	b := &BinaryExpression{Left: t.visitExpression(left), Op: op, Right: t.visitExpression(right)}
	b.Loc = t.toSourceLocation(ctx)
	return b
}

func (t *translator) binaryString(ctx antlr.ParseTree, left, right parser.IExpressionContext, op string) *BinaryExpression {
	o, err := ToOperator(op)
	if err != nil {
		t.fail(ctx, "%s", err.Error())
	}
	return t.binary(ctx, left, right, o)
}

func (t *translator) unary(ctx antlr.ParseTree, value parser.IExpressionContext, op UnaryOperator) *UnaryExpression {
	u := &UnaryExpression{Value: t.visitExpression(value), Op: op}
	u.Loc = t.toSourceLocation(ctx)
	return u
}

// visitExpression dispatches on the labeled alternatives of the expression
// rule as Summit's visit(ctx) does.
func (t *translator) visitExpression(ctx parser.IExpressionContext) Expression {
	switch c := ctx.(type) {
	case *parser.PrimaryExpressionContext:
		return t.visitPrimary(c.Primary())
	case *parser.MethodCallExpressionContext:
		return t.visitMethodCall(c.MethodCall())
	case *parser.Arth1ExpressionContext:
		switch {
		case c.MUL() != nil:
			return t.binaryString(c, c.Expression(0), c.Expression(1), c.MUL().GetText())
		case c.DIV() != nil:
			return t.binaryString(c, c.Expression(0), c.Expression(1), c.DIV().GetText())
		}
		// apex-parser has no % operator.
		t.fail(c, "token recognition error at: '%%'")
	case *parser.DotExpressionContext:
		obj := t.visitExpression(c.Expression())
		loc := t.toSourceLocation(c)
		if dm := c.DotMethodCall(); dm != nil {
			call := &CallExpression{Receiver: obj, ID: t.visitAnyId(dm.AnyId()), Args: t.visitExpressionList(dm.ExpressionList()), IsSafe: c.QUESTIONDOT() != nil}
			call.Loc = loc
			return call
		} else if c.AnyId() != nil {
			f := &FieldExpression{Obj: obj, Field: t.visitAnyId(c.AnyId()), IsSafe: c.QUESTIONDOT() != nil}
			f.Loc = loc
			return f
		}
		t.fail(c, "Either the 'anyId' or 'dotMethodCall' rule should match")
	case *parser.BitOrExpressionContext:
		return t.binary(c, c.Expression(0), c.Expression(1), OpBitwiseOr)
	case *parser.ArrayExpressionContext:
		a := &ArrayExpression{Array: t.visitExpression(c.Expression(0)), Index: t.visitExpression(c.Expression(1))}
		a.Loc = t.toSourceLocation(c)
		return a
	case *parser.NewInstanceExpressionContext:
		n := &NewExpression{Initializer: t.visitCreator(c.Creator())}
		n.Loc = t.toSourceLocation(c)
		return n
	case *parser.AssignExpressionContext:
		var op BinaryOperator
		switch {
		case c.ASSIGN() != nil:
			op = OpNone
		case c.ADD_ASSIGN() != nil:
			op = OpAddition
		case c.SUB_ASSIGN() != nil:
			op = OpSubtraction
		case c.MUL_ASSIGN() != nil:
			op = OpMultiplication
		case c.DIV_ASSIGN() != nil:
			op = OpDivision
		case c.AND_ASSIGN() != nil:
			op = OpBitwiseAnd
		case c.OR_ASSIGN() != nil:
			op = OpBitwiseOr
		case c.XOR_ASSIGN() != nil:
			op = OpBitwiseXor
		case c.RSHIFT_ASSIGN() != nil:
			op = OpRightShiftSigned
		case c.URSHIFT_ASSIGN() != nil:
			op = OpRightShiftUnsigned
		case c.LSHIFT_ASSIGN() != nil:
			op = OpLeftShift
		default:
			t.fail(c, "token recognition error at: '%%'")
		}
		a := &AssignExpression{Target: t.visitExpression(c.Expression(0)), Source: t.visitExpression(c.Expression(1)), PreOperation: op}
		a.Loc = t.toSourceLocation(c)
		return a
	case *parser.BitNotExpressionContext:
		return t.binary(c, c.Expression(0), c.Expression(1), OpBitwiseXor)
	case *parser.Arth2ExpressionContext:
		if c.ADD() != nil {
			return t.binaryString(c, c.Expression(0), c.Expression(1), c.ADD().GetText())
		}
		return t.binaryString(c, c.Expression(0), c.Expression(1), c.SUB().GetText())
	case *parser.LogAndExpressionContext:
		return t.binary(c, c.Expression(0), c.Expression(1), OpLogicalAnd)
	case *parser.CastExpressionContext:
		e := &CastExpression{Value: t.visitExpression(c.Expression()), Type: t.visitTypeRef(c.TypeRef())}
		e.Loc = t.toSourceLocation(c)
		return e
	case *parser.BitAndExpressionContext:
		return t.binary(c, c.Expression(0), c.Expression(1), OpBitwiseAnd)
	case *parser.CmpExpressionContext:
		var op string
		for _, tn := range []antlr.TerminalNode{c.GT(), c.LT(), c.ASSIGN()} {
			if tn != nil {
				op += tn.GetText()
			}
		}
		return t.binaryString(c, c.Expression(0), c.Expression(1), op)
	case *parser.BitExpressionContext:
		var op string
		for _, tn := range c.AllGT() {
			op += tn.GetText()
		}
		for _, tn := range c.AllLT() {
			op += tn.GetText()
		}
		return t.binaryString(c, c.Expression(0), c.Expression(1), op)
	case *parser.LogOrExpressionContext:
		return t.binary(c, c.Expression(0), c.Expression(1), OpLogicalOr)
	case *parser.CondExpressionContext:
		e := &TernaryExpression{Condition: t.visitExpression(c.Expression(0)), ThenValue: t.visitExpression(c.Expression(1)), ElseValue: t.visitExpression(c.Expression(2))}
		e.Loc = t.toSourceLocation(c)
		return e
	case *parser.EqualityExpressionContext:
		var op antlr.TerminalNode
		for _, tn := range []antlr.TerminalNode{c.TRIPLEEQUAL(), c.TRIPLENOTEQUAL(), c.EQUAL(), c.NOTEQUAL(), c.LESSANDGREATER()} {
			if tn != nil {
				op = tn
			}
		}
		return t.binaryString(c, c.Expression(0), c.Expression(1), op.GetText())
	case *parser.PostOpExpressionContext:
		if c.INC() != nil {
			return t.unary(c, c.Expression(), UnaryPostIncrement)
		}
		return t.unary(c, c.Expression(), UnaryPostDecrement)
	case *parser.NegExpressionContext:
		if c.TILDE() != nil {
			return t.unary(c, c.Expression(), UnaryBitwiseNot)
		}
		return t.unary(c, c.Expression(), UnaryLogicalComplement)
	case *parser.PreOpExpressionContext:
		switch {
		case c.ADD() != nil:
			return t.unary(c, c.Expression(), UnaryPlus)
		case c.SUB() != nil:
			return t.unary(c, c.Expression(), UnaryNegation)
		case c.INC() != nil:
			return t.unary(c, c.Expression(), UnaryPreIncrement)
		}
		return t.unary(c, c.Expression(), UnaryPreDecrement)
	case *parser.SubExpressionContext:
		return t.visitExpression(c.Expression())
	case *parser.InstanceOfExpressionContext:
		tr := c.InstanceOfTypeRef()
		right := &TypeRefExpression{TypeRef: t.visitInstanceOfTypeRef(tr)}
		right.Loc = t.toSourceLocation(tr)
		b := &BinaryExpression{Left: t.visitExpression(c.Expression()), Op: OpInstanceOf, Right: right}
		b.Loc = t.toSourceLocation(c)
		return b
	case *parser.CoalExpressionContext:
		return t.binary(c, c.Expression(0), c.Expression(1), OpNullCoalescing)
	}
	t.fail(ctx, "Expression translation should return an Expression")
	return nil
}

func (t *translator) visitPrimary(ctx parser.IPrimaryContext) Expression {
	switch c := ctx.(type) {
	case *parser.ThisPrimaryContext:
		e := &ThisExpression{}
		e.Loc = t.toSourceLocation(c)
		return e
	case *parser.SuperPrimaryContext:
		e := &SuperExpression{}
		e.Loc = t.toSourceLocation(c)
		return e
	case *parser.LiteralPrimaryContext:
		return t.visitLiteral(c.Literal())
	case *parser.TypeRefPrimaryContext:
		tr := c.TypeRef()
		if tr.GetStart().GetTokenType() == parser.ApexLexerVOID && tr.GetStart() == tr.GetStop() {
			// apex-parser's voidPrimary, which Summit does not translate.
			t.fail(c, "void.<class> not yet translated")
		}
		e := &TypeRefExpression{TypeRef: t.visitTypeRef(tr)}
		e.Loc = t.toSourceLocation(c)
		return e
	case *parser.IdPrimaryContext:
		id := t.visitId(c.Id())
		e := &VariableExpression{ID: id}
		e.Loc = id.SourceLocation()
		return e
	case *parser.SoqlPrimaryContext:
		return t.visitSoqlLiteral(c.SoqlLiteral())
	case *parser.SoslPrimaryContext:
		return t.visitSoslLiteral(c.SoslLiteral())
	}
	t.fail(ctx, "Primary translation should return an Expression")
	return nil
}

// Statements

func (t *translator) visitStatement(ctx parser.IStatementContext) Statement {
	switch {
	case ctx.Block() != nil:
		return t.visitBlock(ctx.Block())
	case ctx.IfStatement() != nil:
		c := ctx.IfStatement()
		s := &IfStatement{Condition: t.visitExpression(c.ParExpression().Expression()), ThenStatement: t.visitStatement(c.Statement(0))}
		if len(c.AllStatement()) > 1 {
			s.ElseStatement = t.visitStatement(c.Statement(1))
		}
		s.Loc = t.toSourceLocation(c)
		return s
	case ctx.SwitchStatement() != nil:
		c := ctx.SwitchStatement()
		s := &SwitchStatement{Condition: t.visitExpression(c.Expression())}
		for _, w := range c.AllWhenControl() {
			s.WhenClauses = append(s.WhenClauses, t.visitWhenControl(w))
		}
		s.Loc = t.toSourceLocation(c)
		return s
	case ctx.ForStatement() != nil:
		return t.visitForStatement(ctx.ForStatement())
	case ctx.WhileStatement() != nil:
		c := ctx.WhileStatement()
		s := &WhileLoopStatement{Condition: t.visitExpression(c.ParExpression().Expression())}
		if c.Statement() != nil {
			s.Body = t.visitStatement(c.Statement())
		} else {
			s.Body = &CompoundStatement{}
		}
		s.Loc = t.toSourceLocation(c)
		return s
	case ctx.DoWhileStatement() != nil:
		c := ctx.DoWhileStatement()
		if c.Statement().Block() == nil {
			// apex-parser requires a block after do.
			t.fail(c.Statement(), "missing '{' at '%s'", c.Statement().GetStart().GetText())
		}
		s := &DoWhileLoopStatement{Condition: t.visitExpression(c.ParExpression().Expression()), Body: t.visitBlock(c.Statement().Block())}
		s.Loc = t.toSourceLocation(c)
		return s
	case ctx.TryStatement() != nil:
		c := ctx.TryStatement()
		s := &TryStatement{}
		for _, cc := range c.AllCatchClause() {
			s.CatchBlocks = append(s.CatchBlocks, t.visitCatchClause(cc))
		}
		s.Body = t.visitBlock(c.Block())
		if c.FinallyBlock() != nil {
			s.FinallyBlock = t.visitBlock(c.FinallyBlock().Block())
		}
		s.Loc = t.toSourceLocation(c)
		return s
	case ctx.ReturnStatement() != nil:
		c := ctx.ReturnStatement()
		s := &ReturnStatement{}
		if c.Expression() != nil {
			s.Value = t.visitExpression(c.Expression())
		}
		s.Loc = t.toSourceLocation(c)
		return s
	case ctx.ThrowStatement() != nil:
		c := ctx.ThrowStatement()
		s := &ThrowStatement{Exception: t.visitExpression(c.Expression())}
		s.Loc = t.toSourceLocation(c)
		return s
	case ctx.BreakStatement() != nil:
		s := &BreakStatement{}
		s.Loc = t.toSourceLocation(ctx.BreakStatement())
		return s
	case ctx.ContinueStatement() != nil:
		s := &ContinueStatement{}
		s.Loc = t.toSourceLocation(ctx.ContinueStatement())
		return s
	case ctx.InsertStatement() != nil:
		c := ctx.InsertStatement()
		return t.dml(c, DmlInsert, c.Expression(), c.SYSTEM(), c.USER())
	case ctx.UpdateStatement() != nil:
		c := ctx.UpdateStatement()
		return t.dml(c, DmlUpdate, c.Expression(), c.SYSTEM(), c.USER())
	case ctx.DeleteStatement() != nil:
		c := ctx.DeleteStatement()
		return t.dml(c, DmlDelete, c.Expression(), c.SYSTEM(), c.USER())
	case ctx.UndeleteStatement() != nil:
		c := ctx.UndeleteStatement()
		return t.dml(c, DmlUndelete, c.Expression(), c.SYSTEM(), c.USER())
	case ctx.UpsertStatement() != nil:
		c := ctx.UpsertStatement()
		s := t.dml(c, DmlUpsert, c.Expression(), c.SYSTEM(), c.USER())
		if c.QualifiedName() != nil {
			s.Name = t.visitQualifiedName(c.QualifiedName())
		}
		return s
	case ctx.MergeStatement() != nil:
		c := ctx.MergeStatement()
		s := t.dml(c, DmlMerge, c.Expression(0), c.SYSTEM(), c.USER())
		s.From = t.visitExpression(c.Expression(1))
		return s
	case ctx.RunAsStatement() != nil:
		c := ctx.RunAsStatement()
		s := &RunAsStatement{Contexts: t.visitExpressionList(c.ExpressionList()), Body: t.visitBlock(c.Block())}
		s.Loc = t.toSourceLocation(c)
		return s
	case ctx.LocalVariableDeclarationStatement() != nil:
		c := ctx.LocalVariableDeclarationStatement()
		s := &VariableDeclarationStatement{Group: t.visitLocalVariableDeclaration(c.LocalVariableDeclaration())}
		s.Loc = t.toSourceLocation(c)
		return s
	case ctx.ExpressionStatement() != nil:
		c := ctx.ExpressionStatement()
		s := &ExpressionStatement{Expression: t.visitExpression(c.Expression())}
		s.Loc = t.toSourceLocation(c)
		return s
	}
	t.fail(ctx, "Exactly one rule should match, but found 0")
	return nil
}

func (t *translator) dml(ctx antlr.ParseTree, kind DmlKind, e parser.IExpressionContext, system, user antlr.TerminalNode) *DmlStatement {
	s := &DmlStatement{Kind: kind, Value: t.visitExpression(e)}
	switch {
	case system != nil:
		s.Access = AccessSystemMode
	case user != nil:
		s.Access = AccessUserMode
	}
	s.Loc = t.toSourceLocation(ctx)
	return s
}

func (t *translator) visitForStatement(ctx parser.IForStatementContext) Statement {
	loc := t.toSourceLocation(ctx)
	fc := ctx.ForControl()
	var body Statement
	if ctx.Statement() != nil {
		body = t.visitStatement(ctx.Statement())
	} else {
		body = &CompoundStatement{}
	}
	if efc := fc.EnhancedForControl(); efc != nil {
		group := NewVariableDeclarationGroupOf(t.visitId(efc.Id()), t.visitTypeRef(efc.TypeRef()), nil, nil, t.toSourceLocation(efc))
		s := &EnhancedForLoopStatement{Element: group, Collection: t.visitExpression(efc.Expression()), Body: body}
		s.Loc = loc
		return s
	}
	s := &ForLoopStatement{Body: body}
	if fi := fc.ForInit(); fi != nil {
		if fi.LocalVariableDeclaration() != nil {
			s.DeclarationGroup = t.visitLocalVariableDeclaration(fi.LocalVariableDeclaration())
		}
		s.Initializations = t.visitExpressionList(fi.ExpressionList())
	}
	if fu := fc.ForUpdate(); fu != nil {
		s.Updates = t.visitExpressionList(fu.ExpressionList())
	}
	if fc.Expression() != nil {
		s.Condition = t.visitExpression(fc.Expression())
	}
	s.Loc = loc
	return s
}

// SOQL and SOSL. Summit keeps the query text and collects the bound
// expressions of the clauses it visits; the functions below visit the same
// clauses.

func (t *translator) visitSoqlLiteral(ctx parser.ISoqlLiteralContext) *SoqlExpression {
	t.checkQuerySyntax(ctx)
	q := ctx.Query()
	e := &SoqlExpression{Query: toSourceString(q), Bindings: t.queryBindings(q)}
	e.Loc = t.toSourceLocation(ctx)
	return e
}

func (t *translator) visitSoslLiteral(ctx parser.ISoslLiteralContext) *SoslExpression {
	t.checkQuerySyntax(ctx)
	bindings := t.soslClausesBindings(ctx.SoslClauses())
	if ctx.BoundExpression() != nil {
		bindings = append(bindings, t.visitBoundExpression(ctx.BoundExpression()))
	}
	q := strings.TrimFunc(toSourceString(ctx), isKotlinWhitespace)
	if len(q) >= 2 && strings.HasPrefix(q, "[") && strings.HasSuffix(q, "]") {
		q = q[1 : len(q)-1]
	}
	e := &SoslExpression{Query: q, Bindings: bindings}
	e.Loc = t.toSourceLocation(ctx)
	return e
}

// checkQuerySyntax fails on query syntax that apexfmt's grammar accepts and
// apex-parser's does not:
//   - the FORMULA function anywhere but as the left side of a comparison in
//     a WHERE clause (apex-parser's whereFieldExpression);
//   - void as an alias;
//   - ALL ROWS after FOR clauses, UPDATE or SET OPTIONS (apex-parser reads
//     ALL ROWS before them, apexfmt after them);
//   - a GROUP BY list entry other than a field name or a function, such as
//     an aliased field, a subquery or TYPEOF (apex-parser's fieldGroupBy);
//   - a SOSL field list that starts with a TOLABEL, CONVERTCURRENCY or
//     FORMAT field and has more fields. In apex-parser such a field cannot
//     be followed by a comma unless a plain field comes before it.
func (t *translator) checkQuerySyntax(tree antlr.Tree) {
	switch c := tree.(type) {
	case *parser.QueryContext:
		if c.AllRowsClause() != nil && (len(c.ForClauses().AllForClause()) > 0 || c.UPDATE() != nil || c.SetOptionsClause() != nil) {
			t.fail(c.AllRowsClause(), "mismatched input 'ALL'")
		}
	case *parser.GroupByClauseContext:
		if l := c.SelectList(); l != nil {
			for _, e := range l.AllSelectEntry() {
				if (e.FieldName() == nil && e.SoqlFunction() == nil) || e.SoqlSelectAlias() != nil {
					t.fail(e, "extraneous input '%s'", e.GetStart().GetText())
				}
			}
		}
	case *parser.SoqlFunctionContext:
		if c.FORMULA() != nil && !isWhereFieldExpression(c.GetParent()) {
			t.fail(c, "mismatched input '('")
		}
	case *parser.SoqlSelectAliasContext:
		if c.VOID() != nil {
			t.fail(c, "extraneous input 'void'")
		}
	case *parser.FieldListContext:
		_, nested := c.GetParent().(*parser.FieldListContext)
		if !nested && (c.TOLABEL() != nil || c.CONVERT_CURRENCY() != nil || c.FORMAT() != nil) && len(c.AllCOMMA()) > 0 {
			t.fail(c.COMMA(0), "mismatched input ','")
		}
	}
	for i := 0; i < tree.GetChildCount(); i++ {
		t.checkQuerySyntax(tree.GetChild(i))
	}
}

// isWhereFieldExpression reports whether the tree is a field expression of
// the logical expression of a WHERE clause, at any depth of parentheses.
func isWhereFieldExpression(tree antlr.Tree) bool {
	if _, ok := tree.(*parser.FieldExpressionContext); !ok {
		return false
	}
	for p := tree.GetParent(); p != nil; p = p.GetParent() {
		switch p.(type) {
		case *parser.ConditionalExpressionContext, *parser.LogicalExpressionContext:
			continue
		case *parser.WhereClauseContext:
			return true
		}
		return false
	}
	return false
}

func isKotlinWhitespace(r rune) bool {
	switch r {
	case ' ', '\t', '\n', '\r', '\f', '\v', 0x1c, 0x1d, 0x1e, 0x1f, 0x85, 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000:
		return true
	}
	return r >= 0x2000 && r <= 0x200a
}

func (t *translator) visitBoundExpression(ctx parser.IBoundExpressionContext) *SoqlOrSoslBinding {
	return &SoqlOrSoslBinding{Expr: t.visitExpression(ctx.Expression())}
}

// queryBindings mirrors Translate.visitQuery, which does not visit the SET
// OPTIONS clause, so its bound expression is not a binding.
func (t *translator) queryBindings(ctx parser.IQueryContext) []*SoqlOrSoslBinding {
	var out []*SoqlOrSoslBinding
	if ctx.SelectList() != nil {
		out = append(out, t.selectListBindings(ctx.SelectList())...)
	}
	if ctx.WhereClause() != nil {
		out = append(out, t.logicalExpressionBindings(ctx.WhereClause().LogicalExpression())...)
	}
	if ctx.WithClause() != nil {
		out = append(out, t.withClauseBindings(ctx.WithClause())...)
	}
	if ctx.GroupByClause() != nil {
		out = append(out, t.groupByBindings(ctx.GroupByClause())...)
	}
	if ctx.LimitClause() != nil && ctx.LimitClause().BoundExpression() != nil {
		out = append(out, t.visitBoundExpression(ctx.LimitClause().BoundExpression()))
	}
	if ctx.OffsetClause() != nil && ctx.OffsetClause().BoundExpression() != nil {
		out = append(out, t.visitBoundExpression(ctx.OffsetClause().BoundExpression()))
	}
	return out
}

func (t *translator) subQueryBindings(ctx parser.ISubQueryContext) []*SoqlOrSoslBinding {
	var out []*SoqlOrSoslBinding
	if ctx.WhereClause() != nil {
		out = append(out, t.logicalExpressionBindings(ctx.WhereClause().LogicalExpression())...)
	}
	if ctx.LimitClause() != nil && ctx.LimitClause().BoundExpression() != nil {
		out = append(out, t.visitBoundExpression(ctx.LimitClause().BoundExpression()))
	}
	return out
}

func (t *translator) selectListBindings(ctx parser.ISelectListContext) []*SoqlOrSoslBinding {
	var out []*SoqlOrSoslBinding
	for _, e := range ctx.AllSelectEntry() {
		if e.SubQuery() != nil {
			out = append(out, t.subQueryBindings(e.SubQuery())...)
		}
	}
	return out
}

func (t *translator) withClauseBindings(ctx parser.IWithClauseContext) []*SoqlOrSoslBinding {
	if ctx.RECORDVISIBILITYCONTEXT() != nil {
		t.fail(ctx, "no viable alternative at input 'WITH RecordVisibilityContext'")
	}
	if ctx.LogicalExpression() != nil {
		return t.logicalExpressionBindings(ctx.LogicalExpression())
	}
	return nil
}

// groupByBindings mirrors Translate.visitGroupByClause: the fields and
// functions of the list have no bindings.
func (t *translator) groupByBindings(ctx parser.IGroupByClauseContext) []*SoqlOrSoslBinding {
	if ctx.LogicalExpression() != nil {
		return t.logicalExpressionBindings(ctx.LogicalExpression())
	}
	return nil
}

func (t *translator) logicalExpressionBindings(ctx parser.ILogicalExpressionContext) []*SoqlOrSoslBinding {
	var out []*SoqlOrSoslBinding
	for _, c := range ctx.AllConditionalExpression() {
		if c.LogicalExpression() != nil {
			out = append(out, t.logicalExpressionBindings(c.LogicalExpression())...)
		}
		if fe := c.FieldExpression(); fe != nil && fe.Value() != nil {
			// Translate.visitWhereFieldExpression does not visit the value
			// compared with a FORMULA function.
			if f := fe.SoqlFunction(); f != nil && f.FORMULA() != nil {
				continue
			}
			out = append(out, t.valueBindings(fe.Value())...)
		}
	}
	return out
}

func (t *translator) valueBindings(ctx parser.IValueContext) []*SoqlOrSoslBinding {
	switch c := ctx.(type) {
	case *parser.SubQueryValueContext:
		return t.subQueryBindings(c.SubQuery())
	case *parser.ValueListValueContext:
		var out []*SoqlOrSoslBinding
		for _, v := range c.ValueList().AllValue() {
			out = append(out, t.valueBindings(v)...)
		}
		return out
	case *parser.BoundExpressionValueContext:
		return []*SoqlOrSoslBinding{t.visitBoundExpression(c.BoundExpression())}
	}
	return nil
}

// soslClausesBindings mirrors Translate.visitSoslClauses: the bindings of
// the RETURNING list, then those of the WITH clauses in order, then that of
// LIMIT. apexfmt accepts the WITH clauses in one order only; apex-parser
// accepts any order.
func (t *translator) soslClausesBindings(ctx parser.ISoslClausesContext) []*SoqlOrSoslBinding {
	if sc := ctx.WithSpellCorrection(); sc != nil && sc.ASSIGN() == nil {
		// apex-parser requires a value.
		t.fail(sc, "mismatched input after 'SPELL_CORRECTION' expecting '='")
	}
	var out []*SoqlOrSoslBinding
	if ctx.ReturningFieldSpecList() != nil {
		out = append(out, t.fieldSpecListBindings(ctx.ReturningFieldSpecList().FieldSpecList())...)
	}
	if d := ctx.WithDivisionAssign(); d != nil && d.BoundExpression() != nil {
		out = append(out, t.visitBoundExpression(d.BoundExpression()))
	}
	if sc := ctx.WithSpellCorrection(); sc != nil && sc.BoundExpression() != nil {
		out = append(out, t.visitBoundExpression(sc.BoundExpression()))
	}
	if ctx.LimitClause() != nil && ctx.LimitClause().BoundExpression() != nil {
		out = append(out, t.visitBoundExpression(ctx.LimitClause().BoundExpression()))
	}
	return out
}

func (t *translator) fieldSpecListBindings(ctx parser.IFieldSpecListContext) []*SoqlOrSoslBinding {
	var out []*SoqlOrSoslBinding
	if fs := ctx.FieldSpec(); fs != nil && fs.FieldSpecClauses() != nil {
		c := fs.FieldSpecClauses()
		if c.LogicalExpression() != nil {
			out = append(out, t.logicalExpressionBindings(c.LogicalExpression())...)
		}
		if c.LimitClause() != nil && c.LimitClause().BoundExpression() != nil {
			out = append(out, t.visitBoundExpression(c.LimitClause().BoundExpression()))
		}
		if c.OffsetClause() != nil && c.OffsetClause().BoundExpression() != nil {
			out = append(out, t.visitBoundExpression(c.OffsetClause().BoundExpression()))
		}
	}
	for _, l := range ctx.AllFieldSpecList() {
		out = append(out, t.fieldSpecListBindings(l)...)
	}
	return out
}

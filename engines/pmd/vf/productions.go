package vf

// The productions of Vf.jjt, in the order of the grammar, as JavaCC
// generates them: each choice point records jj_gen in its jj_la1 entry
// before it gives up, which generateParseException reads.

func (p *parser) CompilationUnit() *Node {
	n := p.openNode(CompilationUnit)
	switch p.ntk() {
	case kindByteOrderMark:
		p.jj_consume_token(kindByteOrderMark)
	default:
		p.jj_la1[0] = p.jj_gen
	}
	p.Prolog()
	p.Content()
	p.jj_consume_token(kindEOF)
	p.closeNode(n)
	return n
}

func (p *parser) Prolog() {
	if p.jj_2_1(2147483647) {
	label_1:
		for {
			switch p.ntk() {
			case kindCommentStart:
			default:
				p.jj_la1[1] = p.jj_gen
				break label_1
			}
			p.CommentTag()
		}
		p.Declaration()
	}
	if p.jj_2_2(2147483647) {
	label_2:
		for {
			switch p.ntk() {
			case kindCommentStart:
			default:
				p.jj_la1[2] = p.jj_gen
				break label_2
			}
			p.CommentTag()
		}
		p.DoctypeDeclaration()
	}
}

func (p *parser) Content() {
	n := p.openNode(Content)
label_3:
	for {
		switch p.ntk() {
		case kindTagStart, kindCommentStart, kindCdataStart, kindHtmlScriptStart, kindELExpression, kindUnparsedText:
		default:
			p.jj_la1[3] = p.jj_gen
			break label_3
		}
		switch p.ntk() {
		case kindELExpression, kindUnparsedText:
			p.ElOrText()
		case kindTagStart, kindCommentStart, kindCdataStart, kindHtmlScriptStart:
			p.ContentElement()
		default:
			p.jj_la1[4] = p.jj_gen
			p.jj_consume_token(-1)
		}
	}
	p.closeNode(n)
}

func (p *parser) ContentElement() {
	switch p.ntk() {
	case kindCommentStart:
		p.CommentTag()
	case kindTagStart:
		p.Element()
	case kindCdataStart:
		p.CData()
	case kindHtmlScriptStart:
		p.HtmlScript()
	default:
		p.jj_la1[5] = p.jj_gen
		p.jj_consume_token(-1)
	}
}

func (p *parser) ElOrText() {
label_4:
	for {
		switch p.ntk() {
		case kindELExpression:
			p.ElExpression()
		case kindUnparsedText:
			p.Text()
		default:
			p.jj_la1[6] = p.jj_gen
			p.jj_consume_token(-1)
		}
		switch p.ntk() {
		case kindELExpression, kindUnparsedText:
		default:
			p.jj_la1[7] = p.jj_gen
			break label_4
		}
	}
}

// textNode parses a production that creates a Text node with the image of
// one token of the kind (Text, UnparsedTextNoWhitespace,
// UnparsedTextNoSingleQuotes, UnparsedTextNoDoubleQuotes).
func (p *parser) textNode(kind int) {
	n := p.openNode(Text)
	t := p.jj_consume_token(kind)
	p.closeNode(n)
	n.Image, n.HasImage = t.Image, true
}

func (p *parser) Text() { p.textNode(kindUnparsedText) }

func (p *parser) UnparsedTextNoWhitespace() { p.textNode(kindUnparsedTextNoWhitespace) }

func (p *parser) UnparsedTextNoSingleQuotes() { p.textNode(kindUnparsedTextNoSingleQuotes) }

func (p *parser) UnparsedTextNoDoubleQuotes() { p.textNode(kindUnparsedTextNoDoubleQuotes) }

// isExpressionStart reports whether a token starts an Expression: the
// tokens of jj_la1 entries 8, 40, 44 to 46 and 48.
func isExpressionStart(kind int) bool {
	switch kind {
	case kindNull, kindTrue, kindFalse, kindLparen, kindLsquare, kindPlus, kindMinus, kindExcl, kindStringLiteral, kindDigits, kindIdentifierEL, kindCommentOpenSQ, kindCommentOpenDQ, kindCommentOpenScript:
		return true
	}
	return false
}

// isConditionalStart reports whether a token starts a
// ConditionalExpression.
func isConditionalStart(kind int) bool {
	switch kind {
	case kindNull, kindTrue, kindFalse, kindLparen, kindLsquare, kindPlus, kindMinus, kindExcl, kindStringLiteral, kindDigits, kindIdentifierEL:
		return true
	}
	return false
}

func (p *parser) ElExpression() {
	n := p.openNode(ElExpression)
	p.jj_consume_token(kindELExpression)
	for {
		p.Expression()
		if !isExpressionStart(p.ntk()) {
			p.jj_la1[8] = p.jj_gen
			break
		}
	}
	p.jj_consume_token(kindEndOfEL)
	p.closeNode(n)
}

func (p *parser) Expression() {
	n := p.openNode(Expression)
	switch k := p.ntk(); {
	case isConditionalStart(k):
		p.ConditionalExpression()
		switch p.ntk() {
		case kindConcateq, kindDiveq, kindPluseq, kindMinuseq, kindMuleq, kindEQ:
			p.AssignmentOperator()
			p.Expression()
		default:
			p.jj_la1[9] = p.jj_gen
		}
	case k == kindCommentOpenScript:
		p.CommentExpression()
		p.commentedExpressions(kindCommentOpenScript, 10, 11, p.CommentExpression)
	case k == kindCommentOpenDQ:
		p.ELDQCommentExpression()
		p.commentedExpressions(kindCommentOpenDQ, 12, 13, p.ELDQCommentExpression)
	case k == kindCommentOpenSQ:
		p.ELSQCommentExpression()
		p.commentedExpressions(kindCommentOpenSQ, 14, 15, p.ELSQCommentExpression)
	default:
		p.jj_la1[16] = p.jj_gen
		p.jj_consume_token(-1)
	}
	p.closeNode(n)
}

// commentedExpressions is the loop after the first comment of an
// Expression: ( ConditionalExpression() | comment )*, with the jj_la1
// entries of the loop and of the choice.
func (p *parser) commentedExpressions(open, loopIndex, choiceIndex int, comment func()) {
	for {
		k := p.ntk()
		if !isConditionalStart(k) && k != open {
			p.jj_la1[loopIndex] = p.jj_gen
			return
		}
		switch k := p.ntk(); {
		case isConditionalStart(k):
			p.ConditionalExpression()
		case k == open:
			comment()
		default:
			p.jj_la1[choiceIndex] = p.jj_gen
			p.jj_consume_token(-1)
		}
	}
}

func (p *parser) AssignmentOperator() {
	switch k := p.ntk(); k {
	case kindMuleq, kindDiveq, kindConcateq, kindPluseq, kindMinuseq, kindEQ:
		p.jj_consume_token(k)
	default:
		p.jj_la1[17] = p.jj_gen
		p.jj_consume_token(-1)
	}
}

func (p *parser) ConditionalExpression() {
	p.ConditionalOrExpression()
	switch p.ntk() {
	case kindQQ:
		p.jj_consume_token(kindQQ)
		p.Expression()
		p.jj_consume_token(kindColon)
		p.ConditionalExpression()
	default:
		p.jj_la1[18] = p.jj_gen
	}
}

// binaryLoop parses ( operator operand )* where the operator is one of
// ops, with the jj_la1 entries of the loop and, for several operators, of
// the choice of operator.
func (p *parser) binaryLoop(operand func(), loopIndex, choiceIndex int, ops ...int) {
	for {
		k := p.ntk()
		if !containsInt(ops, k) {
			p.jj_la1[loopIndex] = p.jj_gen
			return
		}
		if choiceIndex >= 0 {
			if k = p.ntk(); !containsInt(ops, k) {
				p.jj_la1[choiceIndex] = p.jj_gen
				p.jj_consume_token(-1)
			}
		}
		p.jj_consume_token(k)
		operand()
	}
}

func (p *parser) ConditionalOrExpression() {
	p.ConditionalAndExpression()
	p.binaryLoop(p.ConditionalAndExpression, 19, -1, kindPipePipe)
}

func (p *parser) ConditionalAndExpression() {
	p.PowerExpression()
	p.binaryLoop(p.PowerExpression, 20, -1, kindAmpAmp)
}

func (p *parser) PowerExpression() {
	p.ConcatExpression()
	p.binaryLoop(p.ConcatExpression, 21, -1, kindPow)
}

func (p *parser) ConcatExpression() {
	p.EqualityExpression()
	p.binaryLoop(p.EqualityExpression, 22, -1, kindConcat)
}

func (p *parser) EqualityExpression() {
	p.RelationalExpression()
	p.binaryLoop(p.RelationalExpression, 23, 24, kindDoubleEQ, kindNotEQ)
}

func (p *parser) RelationalExpression() {
	p.AdditiveExpression()
	p.binaryLoop(p.AdditiveExpression, 25, 26, kindLE, kindGE, kindLT, kindGT)
}

func (p *parser) AdditiveExpression() {
	p.MultiplicativeExpression()
	for p.jj_2_3(2) {
		switch k := p.ntk(); k {
		case kindPlus, kindMinus:
			p.jj_consume_token(k)
		default:
			p.jj_la1[27] = p.jj_gen
			p.jj_consume_token(-1)
		}
		p.MultiplicativeExpression()
	}
}

func (p *parser) MultiplicativeExpression() {
	p.UnaryExpression()
	p.binaryLoop(p.UnaryExpression, 28, 29, kindDiv, kindMul, kindPercent)
}

func (p *parser) UnaryExpression() {
	switch k := p.ntk(); k {
	case kindPlus, kindMinus:
		switch k := p.ntk(); k {
		case kindPlus, kindMinus:
			p.jj_consume_token(k)
		default:
			p.jj_la1[30] = p.jj_gen
			p.jj_consume_token(-1)
		}
		p.UnaryExpression()
	case kindNull, kindTrue, kindFalse, kindLparen, kindLsquare, kindExcl, kindStringLiteral, kindDigits, kindIdentifierEL:
		p.PrimaryExpression()
	default:
		p.jj_la1[31] = p.jj_gen
		p.jj_consume_token(-1)
	}
}

func (p *parser) PrimaryExpression() {
	p.PrimaryPrefix()
	for p.jj_2_4(2) {
		p.PrimarySuffix()
	}
}

// commentTokens parses open ( inner )* close: the comments of
// ELSQCommentExpression, ELDQCommentExpression and CommentExpression.
func (p *parser) commentTokens(open, inner, close, index int) {
	p.jj_consume_token(open)
	for {
		if p.ntk() != inner {
			p.jj_la1[index] = p.jj_gen
			break
		}
		p.jj_consume_token(inner)
	}
	p.jj_consume_token(close)
}

func (p *parser) ELSQCommentExpression() {
	p.commentTokens(kindCommentOpenSQ, kindCommentInnerTextSQ, kindCommentCloseSQ, 32)
}

func (p *parser) ELDQCommentExpression() {
	p.commentTokens(kindCommentOpenDQ, kindCommentInnerTextDQ, kindCommentCloseDQ, 33)
}

func (p *parser) CommentExpression() {
	p.commentTokens(kindCommentOpenScript, kindCommentInnerTextScript, kindCommentCloseScript, 34)
}

// expressionList parses Expression() ( <COMMA> Expression() )*.
func (p *parser) expressionList(index int) {
	p.Expression()
	for {
		if p.ntk() != kindComma {
			p.jj_la1[index] = p.jj_gen
			return
		}
		p.jj_consume_token(kindComma)
		p.Expression()
	}
}

func (p *parser) PrimaryPrefix() {
	switch p.ntk() {
	case kindNull, kindTrue, kindFalse, kindStringLiteral, kindDigits:
		p.Literal()
	case kindIdentifierEL:
		p.Identifier()
	case kindLparen:
		p.jj_consume_token(kindLparen)
		p.Expression()
		p.jj_consume_token(kindRparen)
	case kindLsquare:
		p.jj_consume_token(kindLsquare)
		p.expressionList(35)
		p.jj_consume_token(kindRsquare)
	case kindExcl:
		p.NegationExpression()
	default:
		p.jj_la1[36] = p.jj_gen
		p.jj_consume_token(-1)
	}
}

func (p *parser) PrimarySuffix() {
	switch p.ntk() {
	case kindLsquare:
		p.jj_consume_token(kindLsquare)
		p.expressionList(37)
		p.jj_consume_token(kindRsquare)
	case kindExpDot:
		p.DotExpression()
	case kindLparen:
		p.Arguments()
	default:
		p.jj_la1[38] = p.jj_gen
		p.jj_consume_token(-1)
	}
}

func (p *parser) NegationExpression() {
	n := p.openNode(NegationExpression)
	p.jj_consume_token(kindExcl)
	p.Expression()
	p.closeNode(n)
}

func (p *parser) DotExpression() {
	n := p.openNode(DotExpression)
	p.jj_consume_token(kindExpDot)
	switch p.ntk() {
	case kindIdentifierEL:
		p.Identifier()
	case kindNull, kindTrue, kindFalse, kindStringLiteral, kindDigits:
		p.Literal()
	default:
		p.jj_la1[39] = p.jj_gen
		p.jj_consume_token(-1)
	}
	p.closeNode(n)
}

func (p *parser) Arguments() {
	n := p.openNode(Arguments)
	p.jj_consume_token(kindLparen)
	if isExpressionStart(p.ntk()) {
		p.expressionList(41)
	} else {
		p.jj_la1[40] = p.jj_gen
	}
	p.jj_consume_token(kindRparen)
	p.closeNode(n)
}

func (p *parser) Literal() {
	n := p.openNode(Literal)
	switch k := p.ntk(); k {
	case kindStringLiteral, kindDigits:
		t := p.jj_consume_token(k)
		p.closeNode(n)
		n.Image = t.Image
	case kindTrue, kindFalse:
		var t *Token
		switch k := p.ntk(); k {
		case kindTrue, kindFalse:
			t = p.jj_consume_token(k)
		default:
			p.jj_la1[43] = p.jj_gen
			p.jj_consume_token(-1)
		}
		p.closeNode(n)
		n.Image = t.Image
	case kindNull:
		t := p.jj_consume_token(kindNull)
		p.closeNode(n)
		n.Image = t.Image
	default:
		p.jj_la1[42] = p.jj_gen
		p.jj_consume_token(-1)
	}
	n.HasImage = true
}

func (p *parser) Identifier() {
	n := p.openNode(Identifier)
	t := p.jj_consume_token(kindIdentifierEL)
	p.closeNode(n)
	n.Image, n.HasImage = t.Image, true
}

func (p *parser) ElExpressionInAttribute() {
	n := p.openNode(ElExpression)
	var end, index int
	switch k := p.ntk(); k {
	case kindELExpressionInAttributeSQ:
		end, index = kindEndOfELAttribSQ, 44
	case kindELExpressionInAttributeDQ:
		end, index = kindEndOfELAttribDQ, 45
	case kindELExpressionInAttributeNQ:
		end, index = kindEndOfELAttribNQ, 46
	default:
		p.jj_la1[47] = p.jj_gen
		p.jj_consume_token(-1)
	}
	p.jj_consume_token(p.ntk())
	if isExpressionStart(p.ntk()) {
		p.Expression()
	} else {
		p.jj_la1[index] = p.jj_gen
	}
	p.jj_consume_token(end)
	p.closeNode(n)
}

func (p *parser) ElExpressionInScript() {
	n := p.openNode(ElExpression)
	p.jj_consume_token(kindELExpressionInScript)
	if isExpressionStart(p.ntk()) {
		p.Expression()
	} else {
		p.jj_la1[48] = p.jj_gen
	}
	p.jj_consume_token(kindEndOfELScript)
	p.closeNode(n)
}

func (p *parser) CData() {
	n := p.openNode(CData)
	var content []uint16
	p.jj_consume_token(kindCdataStart)
	for {
		if p.ntk() != kindUnparsed {
			p.jj_la1[49] = p.jj_gen
			break
		}
		t := p.jj_consume_token(kindUnparsed)
		content = append(content, p.doc.units[t.Start:t.End]...)
	}
	p.jj_consume_token(kindCdataEnd)
	p.closeNode(n)
	n.Image, n.HasImage = decodeUnits(content), true
}

func (p *parser) Element() {
	n := p.openNode(Element)
	p.jj_consume_token(kindTagStart)
	startTag := p.jj_consume_token(kindTagName)
	n.Name = startTag.Image
	p.openTag(n)
	for {
		if p.ntk() != kindAttrName {
			p.jj_la1[50] = p.jj_gen
			break
		}
		p.Attribute()
	}
	switch p.ntk() {
	case kindTagEnd:
		p.jj_consume_token(kindTagEnd)
		n.Empty = false
		p.Content()
		if p.jj_2_5(2) {
			p.jj_consume_token(kindEndtagStart)
			endTag := p.jj_consume_token(kindTagName)
			p.closeTag(endTag.Image)
			p.jj_consume_token(kindTagEnd)
		}
		p.closeNode(n)
	case kindTagSlashend:
		p.jj_consume_token(kindTagSlashend)
		p.closeNode(n)
		n.Empty = true
		n.Unclosed = false
	default:
		p.jj_la1[51] = p.jj_gen
		p.jj_consume_token(-1)
	}
}

func (p *parser) Attribute() {
	n := p.openNode(Attribute)
	t := p.jj_consume_token(kindAttrName)
	n.Name = t.Image
	p.jj_consume_token(kindAttrEQ)
	p.AttributeValue()
	p.closeNode(n)
}

// attributeValueParts parses the text and EL expressions of a quoted or
// unquoted value, with the jj_la1 entries of the loop and the choice.
func (p *parser) attributeValueParts(textKind int, text func(), loopIndex, choiceIndex int) {
	for {
		switch p.ntk() {
		case kindELExpressionInAttributeNQ, kindELExpressionInAttributeSQ, kindELExpressionInAttributeDQ, textKind:
		default:
			p.jj_la1[loopIndex] = p.jj_gen
			return
		}
		switch p.ntk() {
		case textKind:
			text()
		case kindELExpressionInAttributeNQ, kindELExpressionInAttributeSQ, kindELExpressionInAttributeDQ:
			p.ElExpressionInAttribute()
		default:
			p.jj_la1[choiceIndex] = p.jj_gen
			p.jj_consume_token(-1)
		}
	}
}

func (p *parser) AttributeValue() {
	n := p.openNode(AttributeValue)
	switch p.ntk() {
	case kindDoubleQuote:
		p.jj_consume_token(kindDoubleQuote)
		p.attributeValueParts(kindUnparsedTextNoDoubleQuotes, p.UnparsedTextNoDoubleQuotes, 52, 53)
		p.jj_consume_token(kindEndingDoubleQuote)
	case kindSingleQuote:
		p.jj_consume_token(kindSingleQuote)
		p.attributeValueParts(kindUnparsedTextNoSingleQuotes, p.UnparsedTextNoSingleQuotes, 54, 55)
		p.jj_consume_token(kindEndingSingleQuote)
	case kindNoQuoteNoWhitespace:
		p.jj_consume_token(kindNoQuoteNoWhitespace)
		p.attributeValueParts(kindUnparsedTextNoWhitespace, p.UnparsedTextNoWhitespace, 56, 57)
		p.jj_consume_token(kindEndingWhitespace)
	case kindInAttrWhitespace:
		p.jj_consume_token(kindInAttrWhitespace)
	default:
		p.jj_la1[58] = p.jj_gen
		p.jj_consume_token(-1)
	}
	p.closeNode(n)
}

func (p *parser) CommentTag() {
	p.jj_consume_token(kindCommentStart)
	for {
		if p.ntk() != kindCommentText {
			p.jj_la1[59] = p.jj_gen
			break
		}
		p.jj_consume_token(kindCommentText)
	}
	p.jj_consume_token(kindCommentEnd)
}

func (p *parser) Declaration() {
	n := p.openNode(Declaration)
	p.jj_consume_token(kindDeclStart)
	t := p.jj_consume_token(kindTagName)
	n.Name = t.Image
	for {
		if p.ntk() != kindAttrName {
			p.jj_la1[60] = p.jj_gen
			break
		}
		p.Attribute()
	}
	p.jj_consume_token(kindDeclEnd)
	p.closeNode(n)
}

func (p *parser) DoctypeDeclaration() {
	n := p.openNode(DoctypeDeclaration)
	p.jj_consume_token(kindDoctypeDeclStart)
	p.jj_consume_token(kindWhitespaces)
	t := p.jj_consume_token(kindName)
	n.Name = t.Image
	switch p.ntk() {
	case kindWhitespaces:
		p.jj_consume_token(kindWhitespaces)
	default:
		p.jj_la1[61] = p.jj_gen
	}
	switch p.ntk() {
	case kindPublic, kindSystem:
		p.DoctypeExternalId()
		switch p.ntk() {
		case kindWhitespaces:
			p.jj_consume_token(kindWhitespaces)
		default:
			p.jj_la1[62] = p.jj_gen
		}
	default:
		p.jj_la1[63] = p.jj_gen
	}
	p.jj_consume_token(kindDoctypeDeclEnd)
	p.closeNode(n)
}

func (p *parser) DoctypeExternalId() {
	n := p.openNode(DoctypeExternalID)
	switch p.ntk() {
	case kindSystem:
		p.jj_consume_token(kindSystem)
		p.jj_consume_token(kindWhitespaces)
		systemLiteral := p.jj_consume_token(kindQuotedLiteral)
		p.closeNode(n)
		n.URI = quoteContent(systemLiteral.Image)
	case kindPublic:
		p.jj_consume_token(kindPublic)
		p.jj_consume_token(kindWhitespaces)
		pubIDLiteral := p.jj_consume_token(kindQuotedLiteral)
		n.PublicID, n.HasPublicID = quoteContent(pubIDLiteral.Image), true
		p.jj_consume_token(kindWhitespaces)
		systemLiteral := p.jj_consume_token(kindQuotedLiteral)
		p.closeNode(n)
		n.URI = quoteContent(systemLiteral.Image)
	default:
		p.jj_la1[64] = p.jj_gen
		p.jj_consume_token(-1)
	}
}

// quoteContent removes the first and last char of a quoted literal.
func quoteContent(quote string) string {
	u := encodeUnits(quote)
	return decodeUnits(u[1 : len(u)-1])
}

func (p *parser) HtmlScript() {
	n := p.openNode(HtmlScript)
	p.jj_consume_token(kindHtmlScriptStart)
	for {
		if p.ntk() != kindAttrName {
			p.jj_la1[65] = p.jj_gen
			break
		}
		p.Attribute()
	}
	switch p.ntk() {
	case kindTagEnd:
		p.jj_consume_token(kindTagEnd)
		p.lexer.SwitchTo(stateHtmlScriptContent)
	label_32:
		for {
			switch p.ntk() {
			case kindELExpressionInScript, kindHtmlScriptContent:
			default:
				p.jj_la1[66] = p.jj_gen
				break label_32
			}
			switch p.ntk() {
			case kindHtmlScriptContent:
				p.HtmlScriptContent()
			case kindELExpressionInScript:
				p.ElExpressionInScript()
			default:
				p.jj_la1[67] = p.jj_gen
				p.jj_consume_token(-1)
			}
		}
		p.jj_consume_token(kindHtmlScriptEndTag)
	case kindTagSlashend:
		p.jj_consume_token(kindTagSlashend)
	default:
		p.jj_la1[68] = p.jj_gen
		p.jj_consume_token(-1)
	}
	p.closeNode(n)
}

func (p *parser) HtmlScriptContent() {
	n := p.openNode(Text)
	var content []uint16
	for {
		t := p.jj_consume_token(kindHtmlScriptContent)
		content = append(content, p.doc.units[t.Start:t.End]...)
		if p.ntk() != kindHtmlScriptContent {
			p.jj_la1[69] = p.jj_gen
			break
		}
	}
	p.closeNode(n)
	n.Image, n.HasImage = decodeUnits(content), true
}

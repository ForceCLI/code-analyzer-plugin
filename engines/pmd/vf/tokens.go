package vf

// Token kinds of PMD's Vf.jjt (VfTokenKinds): the ordinals JavaCC 5.0
// gives the tokens in the order of the grammar file. The names are the
// grammar's; kinds 23 and 24 are the unnamed white space tokens of the
// DEFAULT state (skipped) and of the other states (special tokens).
const (
	kindEOF                        = 0
	kindAlphaChar                  = 1
	kindNumChar                    = 2
	kindAlphanumChar               = 3
	kindIdentifierChar             = 4
	kindIdentifier                 = 5
	kindIdentifierDotted           = 6
	kindXmlname                    = 7
	kindQuotedStringNoBreaks       = 8
	kindQuotedString               = 9
	kindWhitespace                 = 10
	kindNewline                    = 11
	kindQuote                      = 12
	kindNoWhitespaceOrLTOrDollar   = 13
	kindNoBang                     = 14
	kindOpenbrace                  = 15
	kindNoLTOrOpenbrace            = 16
	kindNoEndtagStart              = 17
	kindTextInEL                   = 18
	kindClosebrace                 = 19
	kindDot                        = 20
	kindCommentMultiStart          = 21
	kindCommentMultiEnd            = 22
	kindSkipWhitespace             = 23
	kindSpecialWhitespace          = 24
	kindTagStart                   = 25
	kindEndtagStart                = 26
	kindCommentStart               = 27
	kindDeclStart                  = 28
	kindDoctypeDeclStart           = 29
	kindCdataStart                 = 30
	kindHtmlScriptStart            = 31
	kindELExpression               = 32
	kindUnparsedText               = 33
	kindNull                       = 34
	kindTrue                       = 35
	kindFalse                      = 36
	kindLparen                     = 37
	kindRparen                     = 38
	kindComma                      = 39
	kindLsquare                    = 40
	kindRsquare                    = 41
	kindExpDot                     = 42
	kindAmpAmp                     = 43
	kindConcateq                   = 44
	kindConcat                     = 45
	kindPow                        = 46
	kindDiveq                      = 47
	kindDiv                        = 48
	kindPluseq                     = 49
	kindPlus                       = 50
	kindMinuseq                    = 51
	kindMinus                      = 52
	kindMuleq                      = 53
	kindMul                        = 54
	kindPercent                    = 55
	kindDoubleEQ                   = 56
	kindEQ                         = 57
	kindNotEQ                      = 58
	kindLE                         = 59
	kindGE                         = 60
	kindLT                         = 61
	kindGT                         = 62
	kindExcl                       = 63
	kindPipePipe                   = 64
	kindStringLiteral              = 65
	kindDigits                     = 66
	kindIdentifierEL               = 67
	kindColon                      = 68
	kindQQ                         = 69
	kindEndOfEL                    = 70
	kindCommentOpenSQ              = 71
	kindEndOfELAttribSQ            = 72
	kindCommentOpenDQ              = 73
	kindEndOfELAttribDQ            = 74
	kindEndOfELAttribNQ            = 75
	kindCommentOpenScript          = 76
	kindEndOfELScript              = 77
	kindWhitespaces                = 78
	kindName                       = 79
	kindPublic                     = 80
	kindSystem                     = 81
	kindDoctypeDeclEnd             = 82
	kindQuotedLiteral              = 83
	kindUnparsed                   = 84
	kindCdataEnd                   = 85
	kindTagName                    = 86
	kindLstError                   = 87
	kindAttrName                   = 88
	kindTagEnd                     = 89
	kindDeclEnd                    = 90
	kindTagSlashend                = 91
	kindAttrEQ                     = 92
	kindInTagError                 = 93
	kindSingleQuote                = 94
	kindDoubleQuote                = 95
	kindNoQuoteNoWhitespace        = 96
	kindInAttrWhitespace           = 97
	kindEndingWhitespace           = 98
	kindELExpressionInAttributeNQ  = 99
	kindUnparsedTextNoWhitespace   = 100
	kindEndingSingleQuote          = 101
	kindELExpressionInAttributeSQ  = 102
	kindUnparsedTextNoSingleQuotes = 103
	kindEndingDoubleQuote          = 104
	kindELExpressionInAttributeDQ  = 105
	kindUnparsedTextNoDoubleQuotes = 106
	kindCommentEnd                 = 107
	kindCommentText                = 108
	kindCommentCloseScript         = 109
	kindCommentInnerTextScript     = 110
	kindCommentCloseSQ             = 111
	kindCommentInnerTextSQ         = 112
	kindCommentCloseDQ             = 113
	kindCommentInnerTextDQ         = 114
	kindHtmlScriptEndTag           = 115
	kindELExpressionInScript       = 116
	kindHtmlScriptContent          = 117
	kindByteOrderMark              = 118
)

// tokenNames are VfTokenKinds.TOKEN_NAMES: how PMD's messages name each
// kind.
var tokenNames = [...]string{
	`<EOF>`,
	`<ALPHA_CHAR>`,
	`<NUM_CHAR>`,
	`<ALPHANUM_CHAR>`,
	`<IDENTIFIER_CHAR>`,
	`<IDENTIFIER>`,
	`<IDENTIFIER_DOTTED>`,
	`<XMLNAME>`,
	`<QUOTED_STRING_NO_BREAKS>`,
	`<QUOTED_STRING>`,
	`<WHITESPACE>`,
	`<NEWLINE>`,
	`<QUOTE>`,
	`<NO_WHITESPACE_OR_LT_OR_DOLLAR>`,
	`<NO_BANG>`,
	`"{"`,
	`<NO_LT_OR_OPENBRACE>`,
	`<NO_ENDTAG_START>`,
	`<TEXT_IN_EL>`,
	`"}"`,
	`"."`,
	`"/*"`,
	`"*/"`,
	`<token of kind 23>`,
	`<token of kind 24>`,
	`"<"`,
	`"</"`,
	`"<!--"`,
	`"<?"`,
	`"<!DOCTYPE"`,
	`"<![CDATA["`,
	`"<script"`,
	`"{!"`,
	`<UNPARSED_TEXT>`,
	`"null"`,
	`"true"`,
	`"false"`,
	`"("`,
	`")"`,
	`","`,
	`"["`,
	`"]"`,
	`<EXP_DOT>`,
	`"&&"`,
	`"&="`,
	`"&"`,
	`"^"`,
	`"/="`,
	`"/"`,
	`"+="`,
	`"+"`,
	`"-="`,
	`"-"`,
	`"*="`,
	`"*"`,
	`"%"`,
	`"=="`,
	`"="`,
	`<NOT_EQ>`,
	`"<="`,
	`">="`,
	`"<"`,
	`">"`,
	`<EXCL>`,
	`"||"`,
	`<STRING_LITERAL>`,
	`<DIGITS>`,
	`<IDENTIFIER_EL>`,
	`":"`,
	`"?"`,
	`<END_OF_EL>`,
	`<COMMENT_OPEN_SQ>`,
	`<END_OF_EL_ATTRIB_SQ>`,
	`<COMMENT_OPEN_DQ>`,
	`<END_OF_EL_ATTRIB_DQ>`,
	`<END_OF_EL_ATTRIB_NQ>`,
	`<COMMENT_OPEN_SCRIPT>`,
	`<END_OF_EL_SCRIPT>`,
	`<WHITESPACES>`,
	`<NAME>`,
	`"PUBLIC"`,
	`"SYSTEM"`,
	`">"`,
	`<QUOTED_LITERAL>`,
	`<UNPARSED>`,
	`"]]>"`,
	`<TAG_NAME>`,
	`<LST_ERROR>`,
	`<ATTR_NAME>`,
	`">"`,
	`<DECL_END>`,
	`<TAG_SLASHEND>`,
	`"="`,
	`<IN_TAG_ERROR>`,
	`<SINGLE_QUOTE>`,
	`<DOUBLE_QUOTE>`,
	`<NO_QUOTE_NO_WHITESPACE>`,
	`<IN_ATTR_WHITESPACE>`,
	`" "`,
	`<EL_EXPRESSION_IN_ATTRIBUTE_NQ>`,
	`<UNPARSED_TEXT_NO_WHITESPACE>`,
	`"\'"`,
	`<EL_EXPRESSION_IN_ATTRIBUTE_SQ>`,
	`<UNPARSED_TEXT_NO_SINGLE_QUOTES>`,
	`"\""`,
	`<EL_EXPRESSION_IN_ATTRIBUTE_DQ>`,
	`<UNPARSED_TEXT_NO_DOUBLE_QUOTES>`,
	`<COMMENT_END>`,
	`<COMMENT_TEXT>`,
	`<COMMENT_CLOSE_SCRIPT>`,
	`<COMMENT_INNER_TEXT_SCRIPT>`,
	`<COMMENT_CLOSE_SQ>`,
	`<COMMENT_INNER_TEXT_SQ>`,
	`<COMMENT_CLOSE_DQ>`,
	`<COMMENT_INNER_TEXT_DQ>`,
	`"</script>"`,
	`<EL_EXPRESSION_IN_SCRIPT>`,
	`<HTML_SCRIPT_CONTENT>`,
	`"\ufeff"`,
}

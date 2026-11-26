package jsregex

import (
	"unicode"
)

var generalCategoryAliases = map[string]string{
	"Other": "C", "Control": "Cc", "cntrl": "Cc", "Format": "Cf", "Unassigned": "Cn",
	"Private_Use": "Co", "Surrogate": "Cs", "Letter": "L", "Cased_Letter": "LC",
	"Lowercase_Letter": "Ll", "Modifier_Letter": "Lm", "Other_Letter": "Lo",
	"Titlecase_Letter": "Lt", "Uppercase_Letter": "Lu", "Mark": "M", "Combining_Mark": "M",
	"Spacing_Mark": "Mc", "Enclosing_Mark": "Me", "Nonspacing_Mark": "Mn", "Number": "N",
	"Decimal_Number": "Nd", "digit": "Nd", "Letter_Number": "Nl", "Other_Number": "No",
	"Punctuation": "P", "punct": "P", "Connector_Punctuation": "Pc", "Dash_Punctuation": "Pd",
	"Close_Punctuation": "Pe", "Final_Punctuation": "Pf", "Initial_Punctuation": "Pi",
	"Other_Punctuation": "Po", "Open_Punctuation": "Ps", "Symbol": "S", "Currency_Symbol": "Sc",
	"Modifier_Symbol": "Sk", "Math_Symbol": "Sm", "Other_Symbol": "So", "Separator": "Z",
	"Line_Separator": "Zl", "Paragraph_Separator": "Zp", "Space_Separator": "Zs",
}

// scriptCodes maps the ISO 15924 codes that ECMAScript accepts as Script
// values to the long names Go uses.
var scriptCodes = map[string]string{
	"Adlm": "Adlam", "Ahom": "Ahom", "Hluw": "Anatolian_Hieroglyphs", "Arab": "Arabic",
	"Armn": "Armenian", "Avst": "Avestan", "Bali": "Balinese", "Bamu": "Bamum",
	"Bass": "Bassa_Vah", "Batk": "Batak", "Beng": "Bengali", "Bhks": "Bhaiksuki",
	"Bopo": "Bopomofo", "Brah": "Brahmi", "Brai": "Braille", "Bugi": "Buginese",
	"Buhd": "Buhid", "Cans": "Canadian_Aboriginal", "Cari": "Carian", "Aghb": "Caucasian_Albanian",
	"Cakm": "Chakma", "Cham": "Cham", "Cher": "Cherokee", "Chrs": "Chorasmian",
	"Zyyy": "Common", "Copt": "Coptic", "Qaac": "Coptic", "Xsux": "Cuneiform",
	"Cprt": "Cypriot", "Cpmn": "Cypro_Minoan", "Cyrl": "Cyrillic", "Dsrt": "Deseret",
	"Deva": "Devanagari", "Diak": "Dives_Akuru", "Dogr": "Dogra", "Dupl": "Duployan",
	"Egyp": "Egyptian_Hieroglyphs", "Elba": "Elbasan", "Elym": "Elymaic", "Ethi": "Ethiopic",
	"Geor": "Georgian", "Glag": "Glagolitic", "Goth": "Gothic", "Gran": "Grantha",
	"Grek": "Greek", "Gujr": "Gujarati", "Gong": "Gunjala_Gondi", "Guru": "Gurmukhi",
	"Hani": "Han", "Hang": "Hangul", "Rohg": "Hanifi_Rohingya", "Hano": "Hanunoo",
	"Hatr": "Hatran", "Hebr": "Hebrew", "Hira": "Hiragana", "Armi": "Imperial_Aramaic",
	"Zinh": "Inherited", "Qaai": "Inherited", "Phli": "Inscriptional_Pahlavi",
	"Prti": "Inscriptional_Parthian", "Java": "Javanese", "Kthi": "Kaithi", "Knda": "Kannada",
	"Kana": "Katakana", "Kawi": "Kawi", "Kali": "Kayah_Li", "Khar": "Kharoshthi",
	"Kits": "Khitan_Small_Script", "Khmr": "Khmer", "Khoj": "Khojki", "Sind": "Khudawadi",
	"Laoo": "Lao", "Latn": "Latin", "Lepc": "Lepcha", "Limb": "Limbu", "Lina": "Linear_A",
	"Linb": "Linear_B", "Lisu": "Lisu", "Lyci": "Lycian", "Lydi": "Lydian",
	"Mahj": "Mahajani", "Maka": "Makasar", "Mlym": "Malayalam", "Mand": "Mandaic",
	"Mani": "Manichaean", "Marc": "Marchen", "Gonm": "Masaram_Gondi", "Medf": "Medefaidrin",
	"Mtei": "Meetei_Mayek", "Mend": "Mende_Kikakui", "Merc": "Meroitic_Cursive",
	"Mero": "Meroitic_Hieroglyphs", "Plrd": "Miao", "Modi": "Modi", "Mong": "Mongolian",
	"Mroo": "Mro", "Mult": "Multani", "Mymr": "Myanmar", "Nbat": "Nabataean",
	"Nagm": "Nag_Mundari", "Nand": "Nandinagari", "Talu": "New_Tai_Lue", "Newa": "Newa",
	"Nkoo": "Nko", "Nshu": "Nushu", "Hmnp": "Nyiakeng_Puachue_Hmong", "Ogam": "Ogham",
	"Olck": "Ol_Chiki", "Hung": "Old_Hungarian", "Ital": "Old_Italic", "Narb": "Old_North_Arabian",
	"Perm": "Old_Permic", "Xpeo": "Old_Persian", "Sogo": "Old_Sogdian", "Sarb": "Old_South_Arabian",
	"Orkh": "Old_Turkic", "Ougr": "Old_Uyghur", "Orya": "Oriya", "Osge": "Osage",
	"Osma": "Osmanya", "Hmng": "Pahawh_Hmong", "Palm": "Palmyrene", "Pauc": "Pau_Cin_Hau",
	"Phag": "Phags_Pa", "Phnx": "Phoenician", "Phlp": "Psalter_Pahlavi", "Rjng": "Rejang",
	"Runr": "Runic", "Samr": "Samaritan", "Saur": "Saurashtra", "Shrd": "Sharada",
	"Shaw": "Shavian", "Sidd": "Siddham", "Sgnw": "SignWriting", "Sinh": "Sinhala",
	"Sogd": "Sogdian", "Sora": "Sora_Sompeng", "Soyo": "Soyombo", "Sund": "Sundanese",
	"Sylo": "Syloti_Nagri", "Syrc": "Syriac", "Tglg": "Tagalog", "Tagb": "Tagbanwa",
	"Tale": "Tai_Le", "Lana": "Tai_Tham", "Tavt": "Tai_Viet", "Takr": "Takri",
	"Taml": "Tamil", "Tnsa": "Tangsa", "Tang": "Tangut", "Telu": "Telugu", "Thaa": "Thaana",
	"Thai": "Thai", "Tibt": "Tibetan", "Tfng": "Tifinagh", "Tirh": "Tirhuta", "Toto": "Toto",
	"Ugar": "Ugaritic", "Vaii": "Vai", "Vith": "Vithkuqi", "Wcho": "Wancho",
	"Wara": "Warang_Citi", "Yezi": "Yezidi", "Yiii": "Yi", "Zanb": "Zanabazar_Square",
}

var binaryPropertyAliases = map[string]string{
	"AHex": "ASCII_Hex_Digit", "Alpha": "Alphabetic", "Bidi_C": "Bidi_Control",
	"Dep": "Deprecated", "Dia": "Diacritic", "Ext": "Extender", "Hex": "Hex_Digit",
	"IDSB": "IDS_Binary_Operator", "IDST": "IDS_Trinary_Operator", "Ideo": "Ideographic",
	"Join_C": "Join_Control", "LOE": "Logical_Order_Exception", "Lower": "Lowercase",
	"NChar": "Noncharacter_Code_Point", "Pat_Syn": "Pattern_Syntax", "Pat_WS": "Pattern_White_Space",
	"QMark": "Quotation_Mark", "RI": "Regional_Indicator", "STerm": "Sentence_Terminal",
	"SD": "Soft_Dotted", "Term": "Terminal_Punctuation", "UIdeo": "Unified_Ideograph",
	"Upper": "Uppercase", "VS": "Variation_Selector", "space": "White_Space",
	"IDC": "ID_Continue", "IDS": "ID_Start", "XIDC": "XID_Continue", "XIDS": "XID_Start",
	"Gr_Ext": "Grapheme_Extend",
}

func categorySet(names ...string) charSet {
	var s charSet
	for _, n := range names {
		if t, ok := unicode.Categories[n]; ok {
			s = s.union(fromTable(t))
		}
	}
	return s
}

func propertySet(name string) charSet {
	return fromTable(unicode.Properties[name])
}

func generalCategory(value string) (charSet, bool) {
	if short, ok := generalCategoryAliases[value]; ok {
		value = short
	}
	switch value {
	case "C":
		return categorySet("Cc", "Cf", "Cn", "Co", "Cs"), true
	}
	if _, ok := unicode.Categories[value]; ok {
		return categorySet(value), true
	}
	return nil, false
}

func script(value string) (charSet, bool) {
	if long, ok := scriptCodes[value]; ok {
		value = long
	}
	t, ok := unicode.Scripts[value]
	if !ok {
		return nil, false
	}
	return fromTable(t), true
}

func binaryProperty(name string) (charSet, bool) {
	if long, ok := binaryPropertyAliases[name]; ok {
		name = long
	}
	switch name {
	case "Any":
		return rangeChars(0, unicode.MaxRune), true
	case "ASCII":
		return rangeChars(0, 0x7F), true
	case "Assigned":
		return categorySet("Cn").complement(unicode.MaxRune), true
	case "Alphabetic":
		return categorySet("Lu", "Ll", "Lt", "Lm", "Lo", "Nl").union(propertySet("Other_Alphabetic")), true
	case "Lowercase":
		return categorySet("Ll").union(propertySet("Other_Lowercase")), true
	case "Uppercase":
		return categorySet("Lu").union(propertySet("Other_Uppercase")), true
	case "Cased":
		return categorySet("Lu", "Ll", "Lt").union(propertySet("Other_Lowercase")).union(propertySet("Other_Uppercase")), true
	case "Math":
		return categorySet("Sm").union(propertySet("Other_Math")), true
	case "Grapheme_Extend":
		return categorySet("Me", "Mn").union(propertySet("Other_Grapheme_Extend")), true
	case "ID_Start", "XID_Start":
		s := categorySet("L", "Nl").union(propertySet("Other_ID_Start"))
		return s.subtract(propertySet("Pattern_Syntax").union(propertySet("Pattern_White_Space")), unicode.MaxRune), true
	case "ID_Continue", "XID_Continue":
		s := categorySet("L", "Nl", "Mn", "Mc", "Nd", "Pc").union(propertySet("Other_ID_Start")).union(propertySet("Other_ID_Continue"))
		return s.subtract(propertySet("Pattern_Syntax").union(propertySet("Pattern_White_Space")), unicode.MaxRune), true
	case "Hyphen", "Prepended_Concatenation_Mark":
		return nil, false
	}
	if t, ok := unicode.Properties[name]; ok && name[:min(6, len(name))] != "Other_" {
		return fromTable(t), true
	}
	return nil, false
}

// unicodeProperty resolves the contents of \p{...}.
func unicodeProperty(body string) (charSet, bool) {
	name, value, hasValue := cutRune(body, '=')
	if hasValue {
		switch name {
		case "General_Category", "gc":
			return generalCategory(value)
		case "Script", "sc", "Script_Extensions", "scx":
			return script(value)
		}
		return nil, false
	}
	if s, ok := generalCategory(name); ok {
		return s, true
	}
	return binaryProperty(name)
}

func cutRune(s string, sep rune) (string, string, bool) {
	for i, r := range s {
		if r == sep {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

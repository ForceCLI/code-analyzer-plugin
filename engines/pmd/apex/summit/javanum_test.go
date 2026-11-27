package summit

import "testing"

func TestJavaDoubleToString(t *testing.T) {
	cases := map[float64]string{
		0:             "0.0",
		1.5:           "1.5",
		100:           "100.0",
		0.001:         "0.001",
		0.0001:        "1.0E-4",
		12345678.5:    "1.23456785E7",
		1e7:           "1.0E7",
		9999999:       "9999999.0",
		0.5:           "0.5",
		123.456:       "123.456",
		-2.25:         "-2.25",
		1.0e-10:       "1.0E-10",
		6.02214076e23: "6.02214076E23",
	}
	for v, want := range cases {
		if got := JavaDoubleToString(v); got != want {
			t.Errorf("JavaDoubleToString(%v) = %q, want %q", v, got, want)
		}
	}
}

func TestJavaBigDecimalToString(t *testing.T) {
	cases := map[string]string{
		"1.50":       "1.50",
		".5":         "0.5",
		"0.0000001":  "1E-7",
		"0.00000010": "1.0E-7",
		"0.000001":   "0.000001",
		"0.0000000":  "0E-7",
		"123.456":    "123.456",
		"007.10":     "7.10",
		"12":         "12",
	}
	for in, want := range cases {
		got, ok := JavaBigDecimalToString(in)
		if !ok || got != want {
			t.Errorf("JavaBigDecimalToString(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	if _, ok := JavaBigDecimalToString("1.2.3"); ok {
		t.Error("expected failure for 1.2.3")
	}
}

func TestParseAndTranslateTriggerFieldDeclarations(t *testing.T) {
	src := "trigger T on Account (before insert) {\n\tfinal Integer x = 1, y;\n\tx = 2;\n}\n"
	res, err := ParseAndTranslate("T.trigger", src)
	if err != nil {
		t.Fatal(err)
	}
	td := res.CompilationUnit.TypeDeclaration.(*TriggerDeclaration)
	if len(td.Body) != 2 {
		t.Fatalf("body has %d members", len(td.Body))
	}
	g, ok := td.Body[0].(*FieldDeclarationGroup)
	if !ok {
		t.Fatalf("first member is %T, want *FieldDeclarationGroup", td.Body[0])
	}
	if len(g.Declarations) != 2 || len(g.Modifiers) != 1 {
		t.Errorf("group has %d declarations and %d modifiers", len(g.Declarations), len(g.Modifiers))
	}
	// apex-parser's fieldDeclaration rule starts at the type, after the
	// modifiers.
	if g.Loc != (SourceLocation{StartLine: 2, StartColumn: 7, EndLine: 2, EndColumn: 24}) {
		t.Errorf("group location %s", g.Loc)
	}
	if _, ok := td.Body[1].(*ExpressionStatement); !ok {
		t.Errorf("second member is %T", td.Body[1])
	}
}

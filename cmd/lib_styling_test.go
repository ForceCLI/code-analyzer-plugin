package cmd

import "testing"

// Port of upstream test/lib/utils/StylingUtil.test.ts.

func libStylingComparisonFile(t *testing.T, name string) string {
	return libComparisonFile(t, "utils", "StylingUtil.test.ts", name)
}

func libSampleProperties(keysAndValues ...string) *propertyList {
	body := newPropertyList()
	for i := 0; i < len(keysAndValues); i += 2 {
		body.set(keysAndValues[i], textProperty(keysAndValues[i+1]))
	}
	return body
}

func TestStylingUtilToStyledHeaderAndBodyStylesHeaderAndBody(t *testing.T) {
	libForceColor(t)
	body := libSampleProperties("beep", "abcde", "boop", "true", "a", "3", "z", "7")

	actual := toStyledHeaderAndBody("SAMPLE HEADER TEXT", body, []string{"boop", "beep", "a"})

	if expected := libStylingComparisonFile(t, "styled-header-and-body.txt"); actual != expected {
		t.Errorf("got %q, want %q", actual, expected)
	}
}

func TestStylingUtilMakeGreyStylesInput(t *testing.T) {
	libForceColor(t)

	actual := makeGrey("this text is styled as a comment")

	if expected := libStylingComparisonFile(t, "styled-comment.txt"); actual != expected {
		t.Errorf("got %q, want %q", actual, expected)
	}
}

func TestStylingUtilToStyledHeaderStylesInput(t *testing.T) {
	libForceColor(t)

	actual := toStyledHeader("SAMPLE HEADER TEXT")

	if expected := libStylingComparisonFile(t, "styled-header.txt"); actual != expected {
		t.Errorf("got %q, want %q", actual, expected)
	}
}

func TestStylingUtilToStyledPropertyList(t *testing.T) {
	libForceColor(t)
	t.Run("When no keys are selected, all keys are returned in declaration order", func(t *testing.T) {
		body := libSampleProperties("beep", "abcde", "boop", "true", "a", "3", "z", "7")

		actual := toStyledPropertyList(body, nil)

		if expected := libStylingComparisonFile(t, "all-keys-printed.txt"); actual != expected {
			t.Errorf("got %q, want %q", actual, expected)
		}
	})

	t.Run("When some keys are selected, those keys are returned in selected order", func(t *testing.T) {
		body := libSampleProperties("beep", "abcde", "boop", "true", "lorem", "ipsum", "a", "3", "z", "7")

		actual := toStyledPropertyList(body, []string{"boop", "a", "beep"})

		if expected := libStylingComparisonFile(t, "subset-of-keys-printed.txt"); actual != expected {
			t.Errorf("got %q, want %q", actual, expected)
		}
	})

	t.Run("When a non-existent key is selected, an empty string is used instead", func(t *testing.T) {
		body := libSampleProperties("beep", "abcde", "boop", "true", "lorem", "ipsum", "a", "3", "z", "7")

		actual := toStyledPropertyList(body, []string{"notARealKey", "beep"})

		if expected := libStylingComparisonFile(t, "non-existent-key-printed.txt"); actual != expected {
			t.Errorf("got %q, want %q", actual, expected)
		}
	})

	t.Run("When key selection is empty list, an empty string is returned", func(t *testing.T) {
		body := libSampleProperties("beep", "abcde", "boop", "true", "lorem", "ipsum", "a", "3", "z", "7")

		if actual := toStyledPropertyList(body, []string{}); actual != "" {
			t.Errorf("got %q, want empty string", actual)
		}
	})

	t.Run("When provided object is null, an empty string is returned", func(t *testing.T) {
		if actual := toStyledPropertyList(nil, nil); actual != "" {
			t.Errorf("got %q, want empty string", actual)
		}
	})
}

func TestStylingUtilIndentAppliesIndentationToNonEmptyLinesOnly(t *testing.T) {
	actual := indent("line1\n\nline3\n    line4\n    ", 4)
	if expected := "    line1\n\n    line3\n        line4\n        "; actual != expected {
		t.Errorf("got %q, want %q", actual, expected)
	}
}

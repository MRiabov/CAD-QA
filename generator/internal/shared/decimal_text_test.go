package shared

import (
	"regexp"
	"testing"
)

// TestCanonicalDecimalTextHasNoExponent pins DS-REQ-14: a release number is
// plain decimal text, so a small or large magnitude is written in full.
func TestCanonicalDecimalTextHasNoExponent(t *testing.T) {
	cases := []struct {
		value float64
		want  string
	}{
		{0, "0"},
		{-0, "0"},
		{1e-9, "0.000000001"},
		{-2.959e-05, "-0.00002959"},
		{1.235e-05, "0.00001235"},
		{0.00012, "0.00012"},
		{25.1327412287, "25.13"},
		{22384, "22380"},
		{907291.958356732, "907300"},
		{1336300.57099905, "1336000"},
		{1e6, "1000000"},
		{-25.1327, "-25.13"},
		{9.9999, "10"},
	}
	exponent := regexp.MustCompile(`[eE]`)
	for _, testCase := range cases {
		got := CanonicalDecimalText(testCase.value, AnswerSignificantFigures)
		if got != testCase.want {
			t.Fatalf("%v formats as %q, want %q", testCase.value, got, testCase.want)
		}
		if exponent.MatchString(got) {
			t.Fatalf("%v kept an exponent in %q", testCase.value, got)
		}
	}
}

// TestFixedDecimalTextKeepsTheRecordedDigits pins the coordinate rule: a value
// shown as recorded is not re-rounded, but it is still written without an
// exponent.
func TestFixedDecimalTextKeepsTheRecordedDigits(t *testing.T) {
	cases := []struct {
		value float64
		want  string
	}{
		{0, "0"},
		{26.5, "26.5"},
		{1e-9, "0.000000001"},
		{-2.959e-05, "-0.00002959"},
		{1.2345678901, "1.2345678901"},
	}
	for _, testCase := range cases {
		if got := FixedDecimalText(testCase.value); got != testCase.want {
			t.Fatalf("%v formats as %q, want %q", testCase.value, got, testCase.want)
		}
	}
}

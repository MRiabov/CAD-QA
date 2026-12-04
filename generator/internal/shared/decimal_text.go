package shared

import (
	"math"
	"strconv"
	"strings"
)

// AnswerSignificantFigures is the default numeric-answer precision
// (DS-REQ-14).
const AnswerSignificantFigures = 4

// nearZeroMagnitude is the magnitude below which canonical decimal text is
// written as "0" (DS-REQ-14): a measured value inside the clear-case margin.
const nearZeroMagnitude = 1e-9

// CanonicalDecimalText formats a number at the stated precision as plain
// decimal text with no exponent (DS-REQ-14). A magnitude below
// nearZeroMagnitude is "0". The digits are the ones Go's shortest 'g' format
// picks, so the text is the same value a reader would get from a calculator,
// only written in full.
func CanonicalDecimalText(value float64, significantFigures int) string {
	if math.Abs(value) < nearZeroMagnitude {
		return "0"
	}
	return expandExponent(strconv.FormatFloat(value, 'g', significantFigures, 64))
}

// FixedDecimalText formats a number as the shortest decimal text that parses
// back to the same value, in plain decimal notation with no exponent. It is for
// a value shown as recorded rather than rounded to a stated precision, such as
// a probe point the kernel classified.
func FixedDecimalText(value float64) string {
	return expandExponent(strconv.FormatFloat(value, 'g', -1, 64))
}

// ExactDecimalText formats a measured value as the shortest decimal that
// round-trips to it, in plain decimal notation with no exponent. It is the
// stored gold answer: the release precision is a projection, not a rounding of
// this text (DS-REQ-14).
func ExactDecimalText(value float64) string {
	return FixedDecimalText(value)
}

// HalfUnitDecimalText is half a unit in the last place the stated precision
// reaches for value, as canonical decimal text. It is the default grading tolerance
// around the projected answer (DS-REQ-14).
func HalfUnitDecimalText(value float64, significantFigures int) string {
	return halfUnitText(lastStatedPlace(value, significantFigures))
}

// lastStatedPlace is the decimal exponent of the last place the precision states
// for a number. It rounds first, so 9.9999 states the hundredths place of 10.00,
// not the ten-thousandths place of 9.999.
func lastStatedPlace(value float64, significantFigures int) int {
	rounded := strconv.FormatFloat(value, 'e', significantFigures-1, 64)
	index := strings.IndexAny(rounded, "eE")
	exponent, err := strconv.Atoi(rounded[index+1:])
	if err != nil {
		return -(significantFigures - 1)
	}
	return exponent - (significantFigures - 1)
}

// halfUnitText is half a unit in the given decimal place, as canonical text.
func halfUnitText(place int) string {
	return strconv.FormatFloat(0.5*math.Pow(10, float64(place)), 'f', -1, 64)
}

// expandExponent rewrites a Go 'g' formatted number in fixed notation. 'g'
// switches to exponent form outside a magnitude window; the release writes the
// same digits in full instead, so `1e-09` becomes `0.000000001` and `2.238e+04`
// becomes `22380`.
func expandExponent(text string) string {
	index := strings.IndexAny(text, "eE")
	if index < 0 {
		return text
	}
	mantissa := text[:index]
	exponent, err := strconv.Atoi(text[index+1:])
	if err != nil {
		return text
	}
	sign := ""
	if strings.HasPrefix(mantissa, "-") {
		sign = "-"
		mantissa = mantissa[1:]
	}
	digits := strings.ReplaceAll(mantissa, ".", "")
	point := 1 + exponent
	switch {
	case point <= 0:
		return sign + "0." + strings.Repeat("0", -point) + digits
	case point >= len(digits):
		return sign + digits + strings.Repeat("0", point-len(digits))
	default:
		return sign + digits[:point] + "." + digits[point:]
	}
}

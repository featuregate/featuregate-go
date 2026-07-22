package evaluation

import (
	"crypto/sha256"
	"encoding/binary"
	"strconv"
	"strings"
)

// rolloutValue converts supported targeting scalars into the language-neutral
// text included in a percentage-rollout seed.
func rolloutValue(value any) (string, bool) {
	switch value := value.(type) {
	case string:
		return value, true

	case bool:
		return strconv.FormatBool(value), true

	case float64:
		return javascriptNumberString(value), true

	default:
		return "", false
	}
}

// rolloutBucket is a cross-SDK compatibility boundary. Changing the seed
// format, hash, byte order, or bucket count would reshuffle existing users.
func rolloutBucket(flagKey, attributePath, attributeValue string) uint32 {
	digest := sha256.Sum256([]byte(flagKey + ":" + attributePath + ":" + attributeValue))

	return binary.BigEndian.Uint32(digest[:4]) % 100
}

// javascriptNumberString mirrors JavaScript's Number string form because the
// same targeting value must produce the same rollout seed in every SDK. The
// boundary cases are locked down by the shared compatibility vectors.
func javascriptNumberString(number float64) string {
	if number == 0 {
		return "0"
	}

	prefix := ""

	if number < 0 {
		prefix = "-"
		number = -number
	}

	representation := strings.ToLower(strconv.FormatFloat(number, 'g', -1, 64))
	mantissa, exponentText, hasExponent := strings.Cut(representation, "e")
	exponent := 0

	if hasExponent {
		exponent, _ = strconv.Atoi(exponentText)
	}

	integer, fraction, hasFraction := strings.Cut(mantissa, ".")
	digits := integer

	if hasFraction {
		digits += fraction
	}

	decimalExponent := exponent - len(fraction)
	digits = strings.TrimLeft(digits, "0")
	trimmed := strings.TrimRight(digits, "0")

	decimalExponent += len(digits) - len(trimmed)
	digits = trimmed
	decimalPoint := len(digits) + decimalExponent

	var result string

	switch {
	case len(digits) <= decimalPoint && decimalPoint <= 21:
		result = digits + strings.Repeat("0", decimalPoint-len(digits))

	case 0 < decimalPoint && decimalPoint <= 21:
		result = digits[:decimalPoint] + "." + digits[decimalPoint:]

	case -6 < decimalPoint && decimalPoint <= 0:
		result = "0." + strings.Repeat("0", -decimalPoint) + digits

	default:
		fractionDigits := ""

		if len(digits) > 1 {
			fractionDigits = "." + digits[1:]
		}

		scientificExponent := decimalPoint - 1
		exponentSign := ""

		if scientificExponent >= 0 {
			exponentSign = "+"
		}

		result = digits[:1] + fractionDigits + "e" + exponentSign + strconv.Itoa(scientificExponent)
	}

	return prefix + result
}

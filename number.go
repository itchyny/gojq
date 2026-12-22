package gojq

import (
	"encoding/json"
	"math"
	"math/big"
	"strconv"
	"strings"
)

// ToInt returns the int value of v, and whether v is a number.
//
// This method is used by built-in operators and functions to convert numbers
// to integers, and accepts number types (int, float64, *big.Int, and
// json.Number); it returns false for other types. This method truncates
// floating-point numbers toward zero, and clamps numbers out of the int range
// (and infinities) to math.MinInt or math.MaxInt. NaN is converted to
// math.MinInt.
func ToInt(v any) (int, bool) {
	switch v := v.(type) {
	case int:
		return v, true
	case float64:
		return floatToInt(v), true
	case *big.Int:
		if v.IsInt64() {
			if i := v.Int64(); math.MinInt <= i && i <= math.MaxInt {
				return int(i), true
			}
		}
		if v.Sign() > 0 {
			return math.MaxInt, true
		}
		return math.MinInt, true
	case json.Number:
		return ToInt(parseNumber(v))
	default:
		return 0, false
	}
}

// ToFloat64 returns the float64 value of v, and whether v is a number.
//
// This method is used by built-in operators and functions to convert numbers
// to floating-point numbers, and accepts number types (int, float64, *big.Int,
// and json.Number); it returns false for other types. Note that large integers
// may lose precision, and numbers out of the float64 range are converted to
// infinities.
func ToFloat64(v any) (float64, bool) {
	switch v := v.(type) {
	case int:
		return float64(v), true
	case float64:
		return v, true
	case *big.Int:
		return bigToFloat(v), true
	case json.Number:
		return ToFloat64(parseNumber(v))
	default:
		return 0.0, false
	}
}

func floatToInt(x float64) int {
	if math.MinInt <= x && x < math.MaxInt {
		return int(x)
	}
	if x > 0 {
		return math.MaxInt
	}
	return math.MinInt
}

func bigToFloat(x *big.Int) float64 {
	if x.IsInt64() {
		return float64(x.Int64())
	}
	if f, err := strconv.ParseFloat(x.String(), 64); err == nil {
		return f
	}
	return math.Inf(x.Sign())
}

func parseNumber(v json.Number) any {
	if i, err := v.Int64(); err == nil && math.MinInt <= i && i <= math.MaxInt {
		return int(i)
	}
	if strings.ContainsAny(v.String(), ".eE") {
		if f, err := v.Float64(); err == nil {
			return f
		}
	}
	if bi, ok := new(big.Int).SetString(v.String(), 10); ok {
		return bi
	}
	if strings.HasPrefix(v.String(), "-") {
		return math.Inf(-1)
	}
	return math.Inf(1)
}

// maxNumberLiteralLength is the maximum length of a numeric literal that gojq
// converts into a number value.
//
// Converting a numeric literal into a big.Int is quadratic in the length of the
// literal: measured on this code, a 10,000 character literal takes about 4ms, a
// 1,000,000 character literal 1.3s, a 4,000,000 character literal 19s and an
// 8,000,000 character literal 75s, where jq answers all of them in under 40ms
// because it converts through strtod. jq bounds the same conversion in its JSON
// parser (DEC_MAX_DIGITS); gojq has no JSON parser of its own, so the bound is
// applied wherever gojq turns text into values. The threshold is set from that
// measured cost rather than from jq's limit, which only keeps jq's decimal
// library in range: 10,000 characters bounds one conversion to a few
// milliseconds, and it is also the depth gojq's decoders already refuse to
// exceed. No number a program works with is anywhere near that long.
const maxNumberLiteralLength = 10000

func checkNumberLiteral(n json.Number) error {
	if len(n) > maxNumberLiteralLength {
		return &numberLiteralTooLongError{len(n)}
	}
	return nil
}

// CheckNumberLiterals returns an error if v contains a numeric literal longer
// than gojq accepts, and nil otherwise. Call it on a value decoded with
// [encoding/json.Decoder.UseNumber] before running a query on it, so that a
// document cannot make gojq spend quadratic time converting a literal.
func CheckNumberLiterals(v any) error {
	switch v := v.(type) {
	case json.Number:
		return checkNumberLiteral(v)
	case []any:
		for _, v := range v {
			if err := CheckNumberLiterals(v); err != nil {
				return err
			}
		}
	case map[string]any:
		for _, v := range v {
			if err := CheckNumberLiterals(v); err != nil {
				return err
			}
		}
	}
	return nil
}

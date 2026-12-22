package store

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestComparingAnIntWithAnIntOrADecimalAllocatesNothing(t *testing.T) {
	allocs := []float64{
		testing.AllocsPerRun(10, func() { compareValues(12, 13) }),
		testing.AllocsPerRun(10, func() { compareValues(12, 12.5) }),
	}
	if !reflect.DeepEqual(allocs, []float64{0, 0}) {
		t.Errorf("allocations of 12 against 13, then against 12.5 = %v, want none", allocs)
	}
}

func TestTheDigitsOfAWholeNumberEqualTheSameDecimal(t *testing.T) {
	if !same(json.Number("18446744073709551616"), float64(1<<64)) {
		t.Error("same(2^64 as digits, 2^64 as a decimal) = false, want true")
	}
}

func TestDigitsBeyondTheLargestDecimalComeAfterEveryDecimal(t *testing.T) {
	if order := compareValues(json.Number("1"+strings.Repeat("0", 400)), 7.5); order != 1 {
		t.Errorf("compareValues(10^400 as digits, 7.5) = %d, want 1", order)
	}
}

func TestARowKeepsTheDigitsOfAWholeNumberOnly(t *testing.T) {
	got := []any{number(json.Number("1.5")), number(json.Number("1E30")), number(json.Number("9223372036854776000"))}
	if want := []any{1.5, 1e30, json.Number("9223372036854776000")}; !reflect.DeepEqual(got, want) {
		t.Errorf("number of 1.5, 1E30, 2^63 as digits = %#v, want %#v", got, want)
	}
}

func TestAJSONNumberIsBoundAsItsDigits(t *testing.T) {
	if value := sqlValue(json.Number("18446744073709551615")); value != "18446744073709551615" {
		t.Errorf("sqlValue = %#v, want the string of the digits", value)
	}
}

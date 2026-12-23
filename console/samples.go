package console

import (
	"errors"
	"math"
	"slices"
	"strings"
)

// The bounds of an example: a schema cannot make the test of a domain longer.
const (
	longestSample = 60
	mostElements  = 5
	// largestSample is the largest integer that JSON holds exactly.
	largestSample = 1 << 53
)

var errNoSample = errors.New("no short example fits its rules")

// formatSamples are two values of each format.
var formatSamples = map[string][2]string{
	"email":     {"first@example.com", "second@example.com"},
	"uri":       {"https://example.com/first", "https://example.com/second"},
	"uuid":      {"0b0e7c1e-52b1-4a50-9d0e-0c5d5c9f0a01", "0b0e7c1e-52b1-4a50-9d0e-0c5d5c9f0a02"},
	"date":      {"2026-01-01", "2026-01-02"},
	"date-time": {"2026-01-01T00:00:00Z", "2026-01-02T00:00:00Z"},
}

// elementSamples are two values of each kind of an element.
var elementSamples = map[string][2]string{
	"string": {`"first"`, `"second"`}, "integer": {"1", "2"}, "number": {"1.5", "2.5"}, "boolean": {"true", "false"},
}

// samples are two values that the schema takes, in JSON, for the test of a domain: the same one twice when there is no
// other.
func (s *schema) samples() ([2]string, error) {
	switch {
	case len(s.values) > 0:
		return firstTwo(s.values), nil
	case s.kind == "array":
		return s.listSamples()
	case s.isNumber():
		return s.numberSamples()
	case s.kind == "boolean":
		return elementSamples["boolean"], nil
	}

	return s.textSamples()
}

// firstTwo are the two first values in JSON, the same one twice when it is alone.
func firstTwo[T any](values []T) [2]string {
	return [2]string{asJSON(values[0]), asJSON(values[min(1, len(values)-1)])}
}

// listSamples are lists of as many elements as the bounds ask, one when they allow it.
func (s *schema) listSamples() ([2]string, error) {
	count, ok := s.length(1, mostElements)
	if !ok {
		return [2]string{}, errNoSample
	}

	one := elementSamples[s.element]

	return [2]string{listOf(one[0], count), listOf(one[1], count)}, nil
}

func listOf(element string, count int) string {
	return "[" + strings.Join(slices.Repeat([]string{element}, count), ",") + "]"
}

// length is the usual length within the bounds of the schema; none when they ask for more than the longest one.
func (s *schema) length(usual, longest float64) (int, bool) {
	least, most := s.limits()
	length := math.Ceil(max(least, 0, min(most, usual)))

	return int(min(length, longest)), length <= min(most, longest)
}

// limits are the bounds of the schema, infinite for those that it does not set.
func (s *schema) limits() (least, most float64) {
	least, most = math.Inf(-1), math.Inf(1)

	if s.least != nil {
		least = *s.least
	}

	if s.most != nil {
		most = *s.most
	}

	return least, most
}

// textSamples are two texts of the format, or two short words.
func (s *schema) textSamples() ([2]string, error) {
	length, ok := s.length(3, longestSample)
	texts := [2]string{strings.Repeat("a", length), strings.Repeat("b", length)}

	if known, isKnown := formatSamples[s.format]; isKnown {
		texts, ok = known, s.takesLength(known[0]) && s.takesLength(known[1])
	}

	if !ok {
		return [2]string{}, errNoSample
	}

	return firstTwo(texts[:]), nil
}

func (s *schema) takesLength(text string) bool {
	least, most := s.limits()

	return float64(len(text)) >= least && float64(len(text)) <= most
}

// numberSamples are plain numbers, or those near the bounds.
func (s *schema) numberSamples() ([2]string, error) {
	least, most := s.limits()
	numbers := []float64{1, 2, math.Ceil(least), math.Ceil(least) + 1, math.Floor(most)}

	if s.kind == "number" {
		numbers = []float64{1.5, 2.5, least, most}
	}

	numbers = slices.DeleteFunc(numbers, func(number float64) bool {
		return number < least || number > most || math.Abs(number) > largestSample
	})
	if len(numbers) == 0 {
		return [2]string{}, errNoSample
	}

	return firstTwo(slices.Compact(numbers)), nil
}

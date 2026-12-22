// Package bypasses holds code that the rules of orbel check must report, whatever hides it.
package bypasses

import "testing"

// OverTheLimit is over the complexity limit.
func OverTheLimit(a, b, c, d int) bool {
	return a > 0 && b > 0 && c > 0 && d > 0
}

// Skip skips a test, which forbidigo refuses.
func Skip(t *testing.T) {
	t.Skip()
}

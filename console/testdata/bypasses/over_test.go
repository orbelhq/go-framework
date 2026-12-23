package bypasses

import "testing"

func TestOverTheLimitTwice(t *testing.T) {
	if OverTheLimit(1, 2, 3) && OverTheLimit(3, 2, 1) && OverTheLimit(1, 1, 1) && OverTheLimit(2, 2, 2) &&
		OverTheLimit(1, 1, 2) && OverTheLimit(1, 2, 2) {
		t.Log("over the complexity limit in a test")
	}
}

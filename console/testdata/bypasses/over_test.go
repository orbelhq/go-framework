package bypasses

import "testing"

func TestOverTheLimitTwice(t *testing.T) {
	if OverTheLimit(1, 2, 3, 4) && OverTheLimit(4, 3, 2, 1) && OverTheLimit(1, 1, 1, 1) {
		t.Log("over the complexity limit in a test")
	}
}

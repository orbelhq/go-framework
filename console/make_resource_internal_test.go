package console

import "testing"

func TestGoNameSkipsTheEmptyWordsOfAPath(t *testing.T) {
	if name := goName("order__item_"); name != "OrderItem" {
		t.Errorf("goName(order__item_) = %q, want OrderItem", name)
	}
}

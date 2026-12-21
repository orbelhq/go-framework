package orbel

import (
	"encoding/json"
	"testing"
)

func TestRotateKeepsTheOldSessionWhenTheNewOneCannotStart(t *testing.T) {
	sessions := newApp(t, func(*Config) {}).Sessions()

	old, err := sessions.Start(t.Context(), map[string]int{"user_id": 7})
	if err != nil {
		t.Fatal(err)
	}

	// Data that is not JSON cannot be stored: the new session cannot start.
	broken := &Session{Token: old.Token, data: json.RawMessage("{")}

	if rotated, err := sessions.Rotate(t.Context(), broken); err == nil {
		t.Fatalf("Rotate = %v, want the error of Start", rotated)
	}

	if _, err := sessions.Find(t.Context(), old.Token); err != nil {
		t.Errorf("Find(old) = %v, want the old session still valid", err)
	}
}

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
	broken := &Session{token: old.token, content: json.RawMessage("{")}

	if rotated, err := sessions.Rotate(t.Context(), broken); err == nil {
		t.Fatalf("Rotate = %v, want the error of Start", rotated)
	}

	if _, err := sessions.Find(t.Context(), old.token); err != nil {
		t.Errorf("Find(old) = %v, want the old session still valid", err)
	}
}

func TestTheCSRFTokenIsTheHMACOfTheSessionToken(t *testing.T) {
	// hash_hmac('sha256', 'csrf', 'token') in PHP.
	want := "16542119ff1d76836cd5e8555198888e4f224c7c480a5955ecb23c305cc9a0e0"

	if got := (&Session{token: "token"}).CSRFToken(); got != want {
		t.Errorf("CSRFToken() = %s", got)
	}
}

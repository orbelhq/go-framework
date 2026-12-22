package orbel

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestRotateKeepsTheOldSessionWhenTheNewOneCannotStart(t *testing.T) {
	sessions := newApp(t, func(*Config) {}).Sessions()
	old, startErr := sessions.Start(t.Context(), map[string]int{"user_id": 7})

	// Data that is not JSON cannot be stored: the new session cannot start.
	_, rotateErr := sessions.Rotate(t.Context(), &Session{token: old.token, content: json.RawMessage("{")})
	_, findErr := sessions.Find(t.Context(), old.token)

	if got := []any{startErr, rotateErr != nil, findErr}; !reflect.DeepEqual(got, []any{nil, true, nil}) {
		t.Errorf("Start, Rotate failed, Find(old) = %v, want nil, true, nil", got)
	}
}

func TestTheCSRFTokenIsTheHMACOfTheSessionToken(t *testing.T) {
	// hash_hmac('sha256', 'csrf', 'token') in PHP.
	want := "16542119ff1d76836cd5e8555198888e4f224c7c480a5955ecb23c305cc9a0e0"

	if got := (&Session{token: "token"}).CSRFToken(); got != want {
		t.Errorf("CSRFToken() = %s", got)
	}
}

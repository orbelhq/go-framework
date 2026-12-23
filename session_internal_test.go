package orbel

import "testing"

func TestTheCSRFTokenIsTheHMACOfTheSessionToken(t *testing.T) {
	// hash_hmac('sha256', 'csrf', 'token') in PHP.
	want := "16542119ff1d76836cd5e8555198888e4f224c7c480a5955ecb23c305cc9a0e0"

	if got := (&Session{token: "token"}).CSRFToken(); got != want {
		t.Errorf("CSRFToken() = %s", got)
	}
}

package orbel

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/orbelhq/go-framework/v2/problem"
)

func TestAKeyThatAnotherAttemptHasIsRefused(t *testing.T) {
	keys := newApp(t, func(*Config) {}).keys

	_, err := keys.storage.Connection(t.Context()).ExecContext(t.Context(),
		"CREATE TABLE idempotency_keys (id TEXT PRIMARY KEY, owner TEXT, expires_at INTEGER)")
	if err != nil {
		t.Fatal(err)
	}

	_, givenBack := (*keptRow)(nil).answer(attempt{})
	_, lost := keys.keep(t.Context(), attempt{id: "a", owner: "b"}, func(context.Context) (*representation, error) {
		return nil, errors.New("it ran")
	})

	for _, err := range []error{givenBack, lost} {
		if refused, isProblem := errors.AsType[*problem.Error](err); !isProblem || refused.Status != http.StatusConflict {
			t.Errorf("error = %v, want a 409", err)
		}
	}
}

func TestAnAPIWithoutTheTableOfTheKeysIsAnError(t *testing.T) {
	keys := newApp(t, func(*Config) {}).keys

	_, claimErr := keys.claim(t.Context(), attempt{})
	_, takeErr := keys.take(t.Context(), attempt{})

	if claimErr == nil || takeErr == nil {
		t.Errorf("claim, take without a table = %v, %v, want errors", claimErr, takeErr)
	}
}

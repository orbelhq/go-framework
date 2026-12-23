package orbel_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/problem"
)

var errStore = errors.New("no space left")

// opens tells whether each session is found, by its token.
func opens(t *testing.T, sessions *orbel.Sessions, started ...*orbel.Session) []bool {
	t.Helper()

	found := make([]bool, len(started))

	for i, session := range started {
		_, err := sessions.Find(t.Context(), session.Token())
		found[i] = err == nil

		if err != nil && !errors.Is(err, orbel.ErrNoSession) {
			t.Fatal(err)
		}
	}

	return found
}

func TestEverySessionOfAnAccountEndsAtOnceAndTheNextOneOpens(t *testing.T) {
	sessions := built(t, empty).Sessions()
	phone, laptop := startedSession(t, sessions), startedSession(t, sessions)
	other, otherErr := sessions.Start(t.Context(), "8", "Alan")
	endErr := sessions.EndAll(t.Context(), phone.Account())
	next := startedSession(t, sessions)

	if err := errors.Join(otherErr, endErr); err != nil {
		t.Fatal(err)
	}

	got := opens(t, sessions, phone, laptop, other, next)
	if want := []bool{false, false, true, true}; !reflect.DeepEqual(got, want) {
		t.Errorf("phone, laptop, other account, next = %v, want %v", got, want)
	}

	if _, err := sessions.Rotate(t.Context(), phone); !errors.Is(err, orbel.ErrNoSession) {
		t.Errorf("Rotate of an ended session = %v, want ErrNoSession", err)
	}
}

func TestARotatedSessionKeepsItsAccount(t *testing.T) {
	sessions := built(t, empty).Sessions()

	rotated, err := sessions.Rotate(t.Context(), startedSession(t, sessions))
	if err != nil || rotated.Account() != "7" {
		t.Errorf("Rotate = %v, %v, want a session of the account 7", rotated, err)
	}

	found, err := sessions.Find(t.Context(), rotated.Token())
	if err != nil || found.Account() != "7" {
		t.Errorf("Find = %v, %v, want a session of the account 7", found, err)
	}
}

func TestAMarkOutlivesEverySession(t *testing.T) {
	store := &memoryStore{values: map[string][]byte{}}
	app := built(t, func(app *orbel.App) { app.SessionStore(store) },
		func(cfg *orbel.Config) { cfg.SessionLifetime = 5000 * 24 * time.Hour })
	session := startedSession(t, app.Sessions())
	endErr := app.Sessions().EndAll(t.Context(), session.Account())
	got := []any{endErr, store.written, app.Sessions().Cookie(session).MaxAge}

	if want := []any{nil, []time.Duration{9600 * time.Hour, 9624 * time.Hour}, 34_560_000}; !reflect.DeepEqual(got, want) {
		t.Errorf("EndAll, lifetimes, Max-Age = %v, want %v", got, want)
	}
}

func TestWhatAnOlderVersionStoredOpensNothing(t *testing.T) {
	for _, stored := range []any{"Ada", map[string]any{"user_id": 7}, []int{7}} {
		store, sessions := storedSessions(t)
		session := startedSession(t, sessions)

		for key := range store.values {
			store.values[key], _ = json.Marshal(stored)
		}

		if got := opens(t, sessions, session); got[0] {
			t.Errorf("the value %v opened a session", stored)
		}
	}
}

func TestAStoreThatRefusesLeavesTheSessionsAsTheyAre(t *testing.T) {
	store, sessions := storedSessions(t)
	session := startedSession(t, sessions)
	store.refused = errStore
	_, startErr := sessions.Start(t.Context(), "7", "Ada")
	_, rotateErr := sessions.Rotate(t.Context(), session)
	failures := []error{startErr, rotateErr, sessions.EndAll(t.Context(), "7"), sessions.End(t.Context(), session)}

	for i, err := range failures {
		if !errors.Is(err, errStore) || errors.Is(err, orbel.ErrNoSession) {
			t.Errorf("failure %d = %v, want that of the store", i, err)
		}
	}

	if got := opens(t, sessions, session); !got[0] {
		t.Error("the session ended while the store refused")
	}
}

// losingStore loses a race for each key: another request deletes it just before this one.
type losingStore struct{ *memoryStore }

func (l losingStore) Delete(ctx context.Context, key string) (bool, error) {
	_, err := l.memoryStore.Delete(ctx, key)

	return false, err
}

func TestTheRequestThatLosesTheRaceGetsNoSession(t *testing.T) {
	store := losingStore{&memoryStore{values: map[string][]byte{}}}
	sessions := built(t, func(app *orbel.App) { app.SessionStore(store) }).Sessions()
	_, err := sessions.Rotate(t.Context(), startedSession(t, sessions))

	refused, isProblem := errors.AsType[*problem.Error](err)
	if !isProblem || refused.Status != http.StatusUnauthorized || len(store.values) != 0 {
		t.Errorf("Rotate = %v with %d values left, want a 401 and none", err, len(store.values))
	}
}

func TestAMarkThatCannotBeReadIsAnErrorOfTheStore(t *testing.T) {
	store, sessions := storedSessions(t)
	session := startedSession(t, sessions)
	account := sha256.Sum256([]byte("7"))
	store.values["account."+hex.EncodeToString(account[:])] = []byte("{")
	_, findErr := sessions.Find(t.Context(), session.Token())
	_, startErr := sessions.Start(t.Context(), "7", "Ada")

	for _, err := range []error{findErr, startErr} {
		if err == nil || errors.Is(err, orbel.ErrNoSession) {
			t.Errorf("failure = %v, want that of the store", err)
		}
	}
}

func TestTheStoreOfTheSessionsIsPartOfTheDeclaration(t *testing.T) {
	app := built(t, empty)

	panics(t, func() { app.SessionStore(&memoryStore{}) })
}

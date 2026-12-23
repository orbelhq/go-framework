package orbel_test

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"os"
	"reflect"
	"slices"
	"sync"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
)

func TestRotateStopsWhenTheOldSessionCannotEnd(t *testing.T) {
	sessions := built(t, empty, cacheInAFile(t)).Sessions()

	if session, err := sessions.Rotate(t.Context(), orbel.SessionOf("old")); err == nil {
		t.Errorf("Rotate = %v, want the error of the cache", session)
	}
}

func TestRotateKeepsTheOldSessionAloneWhenItCannotEnd(t *testing.T) {
	folder := t.TempDir()
	sessions := built(t, empty, func(cfg *orbel.Config) { cfg.CachePath = folder }).Sessions()
	lockEntry(t, folder, "old")
	_, rotateErr := sessions.Rotate(t.Context(), orbel.SessionOf("old"))
	entries, readErr := os.ReadDir(folder)

	// Rotate fails, and the cache holds only the entry of the old session.
	if got := []any{rotateErr != nil, readErr, len(entries)}; !reflect.DeepEqual(got, []any{true, nil, 1}) {
		t.Errorf("Rotate failed, ReadDir error, entries = %v, want true, nil, 1", got)
	}
}

func TestATokenIsRotatedOnceInTheCache(t *testing.T) {
	sessions := built(t, empty).Sessions()

	// A few times, since requests may follow each other by luck.
	for range 5 {
		wantOneRotation(t, sessions)
	}
}

func TestATokenIsRotatedOnceInAStoreOfItsOwn(t *testing.T) {
	_, sessions := storedSessions(t)

	for range 5 {
		wantOneRotation(t, sessions)
	}
}

// rotatedTwice rotates the session of the request with PUT /v1/sessions, then its old token again.
func rotatedTwice(app *orbel.App) {
	app.Version(1, orbel.Routes{orbel.Put("/sessions", func(r *orbel.Request, _ orbel.None) (orbel.None, error) {
		_, firstErr := app.Sessions().Rotate(r.Context(), r.Session())
		_, secondErr := app.Sessions().Rotate(r.Context(), r.Session())

		return orbel.None{}, cmp.Or(firstErr, secondErr)
	}).RequireSession()})
}

func TestATokenAlreadyRotatedAnswers401(t *testing.T) {
	client := orbeltest.New(t, rotatedTwice)
	token := startedSession(t, client.App().Sessions()).Token()

	want(t, client.Put("/v1/sessions", nil, "Authorization", "Bearer "+token), status(http.StatusUnauthorized))
}

// wantOneRotation rotates a token twelve times at once: one request gets a session, for the others it is over.
func wantOneRotation(t *testing.T, sessions *orbel.Sessions) {
	t.Helper()

	answers := rotations(t.Context(), sessions, startedSession(t, sessions))
	others := slices.DeleteFunc(answers, func(err error) bool { return errors.Is(err, orbel.ErrNoSession) })

	if !reflect.DeepEqual(others, []error{nil}) {
		t.Errorf("answers other than ErrNoSession = %v, want one without error", others)
	}
}

// startedSession is a new session.
func startedSession(t *testing.T, sessions *orbel.Sessions) *orbel.Session {
	t.Helper()

	session, err := sessions.Start(t.Context(), "7", "Ada")
	if err != nil {
		t.Fatal(err)
	}

	return session
}

// rotations are the errors of twelve requests that rotate the session at once.
func rotations(ctx context.Context, sessions *orbel.Sessions, session *orbel.Session) []error {
	var requests sync.WaitGroup

	failures := make([]error, 12)

	for i := range failures {
		requests.Go(func() { _, failures[i] = sessions.Rotate(ctx, session) })
	}

	requests.Wait()

	return failures
}

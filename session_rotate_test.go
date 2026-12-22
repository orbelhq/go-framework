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

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestRotateStopsWhenTheOldSessionCannotEnd(t *testing.T) {
	sessions := built(t, configured(orbel.New, cacheInAFile(t))).Sessions()

	if session, err := sessions.Rotate(t.Context(), orbel.SessionOf("old")); err == nil {
		t.Errorf("Rotate = %v, want the error of the cache", session)
	}
}

func TestRotateKeepsTheOldSessionAloneWhenItCannotEnd(t *testing.T) {
	folder := t.TempDir()
	sessions := built(t, configured(orbel.New, func(cfg *orbel.Config) { cfg.CachePath = folder })).Sessions()
	lockEntry(t, folder, "old")
	_, rotateErr := sessions.Rotate(t.Context(), orbel.SessionOf("old"))
	entries, readErr := os.ReadDir(folder)

	// Rotate fails, and the cache holds only the entry of the old session.
	if got := []any{rotateErr != nil, readErr, len(entries)}; !reflect.DeepEqual(got, []any{true, nil, 1}) {
		t.Errorf("Rotate failed, ReadDir error, entries = %v, want true, nil, 1", got)
	}
}

func TestATokenIsRotatedOnceInTheCache(t *testing.T) {
	sessions := built(t, orbel.New).Sessions()

	// A few times, since requests may follow each other by luck.
	for range 5 {
		wantOneRotation(t, sessions)
	}
}

func TestATokenIsRotatedOnceInAStoreWithoutTake(t *testing.T) {
	_, sessions := storedSessions(t)

	for range 5 {
		wantOneRotation(t, sessions)
	}
}

// rotatedTwice rotates the session of the request with PUT /v1/sessions, then its old token again.
func rotatedTwice(r *orbel.Router, app *orbel.App) {
	orbel.Put(r, "/sessions", func(r *orbel.Request, _ orbel.None) (any, error) {
		_, firstErr := app.Sessions().Rotate(r.Context(), r.Session())
		_, secondErr := app.Sessions().Rotate(r.Context(), r.Session())

		return nil, cmp.Or(firstErr, secondErr)
	}).RequireSession()
}

func TestATokenAlreadyRotatedAnswers401(t *testing.T) {
	app := built(t, orbel.New)
	app.Version(1, rotatedTwice)

	client := orbeltest.New(t, func(orbel.Config) (*orbel.App, error) { return app, nil })
	token := startedSession(t, app.Sessions()).Token()
	refused := client.Put("/v1/sessions", nil, "Authorization", "Bearer "+token)
	want(t, refused, http.StatusUnauthorized)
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

	session, err := sessions.Start(t.Context(), "Ada")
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

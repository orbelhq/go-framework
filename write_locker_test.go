package orbel_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// sharedLocks is a WriteLocker of a test: it gives a lock or its error, and records what was locked and released.
type sharedLocks struct {
	err    error
	events []string
}

func (l *sharedLocks) Lock(_ context.Context, key string) (func(), error) {
	l.events = append(l.events, "lock "+key)

	return func() { l.events = append(l.events, "release "+key) }, l.err
}

// lockedWrites is the API of a write of /notes/{id} under the locks, which records when its handler runs.
func lockedWrites(t *testing.T, locks *sharedLocks) *orbeltest.Client {
	t.Helper()

	return orbeltest.New(t, func(cfg orbel.Config) (*orbel.App, error) {
		cfg.WriteLocker = locks

		app, err := orbel.New(cfg)
		if err != nil {
			return nil, err
		}

		app.Version(1, func(r *orbel.Router, _ *orbel.App) {
			orbel.Delete(r, "/notes/{id}", func(*orbel.Request, orbel.None) (orbel.None, error) {
				locks.events = append(locks.events, "write")

				return orbel.None{}, nil
			})
		})

		return app, nil
	})
}

func TestAConditionalWriteTakesTheLockOfTheWriteLockerOfTheApp(t *testing.T) {
	locks := &sharedLocks{}
	client := lockedWrites(t, locks)

	want(t, client.Delete("/v1/notes/07", "If-Match", `"tag"`), http.StatusNoContent)
	want(t, client.Delete("/v1/notes/7"), http.StatusNoContent)

	if want := []string{"lock /notes/7", "write", "release /notes/7", "write"}; !slices.Equal(locks.events, want) {
		t.Errorf("events = %v, want %v: the second write has no condition", locks.events, want)
	}
}

func TestAConditionalWriteWithoutItsLockAnswers500AndWritesNothing(t *testing.T) {
	locks := &sharedLocks{err: errors.New("the lock server is down")}

	want(t, lockedWrites(t, locks).Delete("/v1/notes/7", "If-Match", `"tag"`), http.StatusInternalServerError)

	if want := []string{"lock /notes/7"}; !slices.Equal(locks.events, want) {
		t.Errorf("events = %v, want %v: no write without the lock", locks.events, want)
	}
}

package orbel_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// Login is the body of POST /v1/sessions.
type Login struct {
	Name string `json:"name" validate:"required"`
}

// withSessions is an API with the routes of the sessions.
func withSessions(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(1, sessionRoutes)

	return app, nil
}

// sessionRoutes start a session with POST /v1/sessions, then the routes of a signed-in client.
func sessionRoutes(r *orbel.Router, app *orbel.App) {
	orbel.Post(r, "/sessions", func(r *orbel.Request, in Login) (any, error) {
		session, err := app.Sessions().Start(r.Context(), Login{Name: in.Name})
		if err != nil {
			return nil, err
		}

		token := orbel.JSON{"token": session.Token(), "csrf": session.CSRFToken()}
		started := &orbel.Response{Status: http.StatusCreated, Body: token}

		return started.WithCookie(app.Sessions().Cookie(session)), nil
	})
	signedInRoutes(r, app)
}

// signedInRoutes read the session with GET /v1/me, then rotate it with PUT or end it with DELETE.
func signedInRoutes(r *orbel.Router, app *orbel.App) {
	orbel.Get(r, "/me", func(r *orbel.Request, _ orbel.None) (any, error) {
		var login Login

		return login, r.Session().Decode(&login)
	}).RequireSession()
	orbel.Put(r, "/sessions", func(r *orbel.Request, _ orbel.None) (any, error) {
		session, err := app.Sessions().Rotate(r.Context(), r.Session())
		if err != nil {
			return nil, err
		}

		return orbel.JSON{"token": session.Token()}, nil
	}).RequireSession()
	orbel.Delete(r, "/sessions", func(r *orbel.Request, _ orbel.None) (any, error) {
		if err := app.Sessions().End(r.Context(), r.Session()); err != nil {
			return nil, err
		}

		return new(orbel.Response).WithCookie(app.Sessions().ExpiredCookie()), nil
	}).RequireSession()
}

func TestASessionStartsAnswersThenEnds(t *testing.T) {
	client := orbeltest.New(t, withSessions)
	started := client.Post("/v1/sessions", map[string]any{"name": "Ada"})
	want(t, started, http.StatusCreated)
	token, _ := jsonPath(t, started, "data.token").(string)

	want(t, client.Get("/v1/me", "Authorization", "Bearer "+token), http.StatusOK, body("data.name", "Ada"))
	want(t, client.Delete("/v1/sessions", "Authorization", "bearer "+token), http.StatusNoContent)
	want(
		t,
		client.Get("/v1/me", "Authorization", "Bearer "+token),
		401,
		body("detail", "The token is invalid or expired."),
	)
}

func TestARotatedSessionKeepsItsContentUnderANewToken(t *testing.T) {
	client := orbeltest.New(t, withSessions)
	old := tokenOf(t, client.Post("/v1/sessions", map[string]any{"name": "Ada"}))
	rotated := client.Put("/v1/sessions", nil, "Authorization", "Bearer "+old)
	want(t, rotated, http.StatusOK)

	if token := tokenOf(t, rotated); token == "" || token == old {
		t.Fatalf("token = %q, old %q", token, old)
	}

	want(t, client.Get("/v1/me", "Authorization", "Bearer "+old), http.StatusUnauthorized)
	want(t, client.Get("/v1/me", "Authorization", "Bearer "+tokenOf(t, rotated)), http.StatusOK, body("data.name", "Ada"))
}

func TestARouteWithASessionAnswers401WithoutToken(t *testing.T) {
	client := orbeltest.New(t, withSessions)

	want(
		t,
		client.Get("/v1/me"),
		401,
		header("WWW-Authenticate", "Bearer"),
		body("detail", "A bearer token is required."),
	)
	want(t, client.Get("/v1/me", "Authorization", "Basic YWRhOnNlY3JldA=="), 401)
}

func TestTheSessionCookieHoldsTheToken(t *testing.T) {
	_, started := cookieSession(t)
	cookie := "__Host-orbel_session=" + tokenOf(t, started) + "; Path=/; Max-Age=7200; HttpOnly; Secure; SameSite=Lax"

	// No cache may keep the cookie, nor the token beside it.
	want(t, started, 0, header("Set-Cookie", cookie), header("Cache-Control", "no-store"))
}

func TestTheSessionCookieNeedsTheCSRFTokenToChangeSomething(t *testing.T) {
	client, started := cookieSession(t)
	cookie := "__Host-orbel_session=" + tokenOf(t, started)
	csrf, _ := jsonPath(t, started, "data.csrf").(string)

	want(t, client.Get("/v1/me", "Cookie", cookie), http.StatusOK, body("data.name", "Ada"))
	want(
		t,
		client.Delete("/v1/sessions", "Cookie", cookie),
		403,
		body("detail", "The X-CSRF-Token header is missing or does not match the session."),
	)
	want(t, client.Delete("/v1/sessions", "Cookie", cookie, "X-CSRF-Token", "wrong"), 403)
	want(
		t,
		client.Delete("/v1/sessions", "Cookie", cookie, "X-CSRF-Token", csrf),
		http.StatusNoContent,
		header("Set-Cookie", "__Host-orbel_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax"),
	)
}

func TestTheSessionCookieIsIgnoredWhenCookiesAreOff(t *testing.T) {
	client := orbeltest.New(t, withSessions)
	token, _ := jsonPath(t, client.Post("/v1/sessions", map[string]any{"name": "Ada"}), "data.token").(string)

	want(t, client.Get("/v1/me", "Cookie", "__Host-orbel_session="+token), 401)
}

// cacheInAFile puts the cache in a file: the cache can neither read nor write.
func cacheInAFile(t *testing.T) func(cfg *orbel.Config) {
	t.Helper()

	file := filepath.Join(t.TempDir(), "cache")

	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	return func(cfg *orbel.Config) { cfg.CachePath = file }
}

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

func TestTheContentOfASessionIsJSON(t *testing.T) {
	if session, err := built(t, orbel.New).Sessions().Start(t.Context(), make(chan int)); err == nil {
		t.Errorf("Start = %v, want an error for data that is not JSON", session)
	}
}

func TestASessionTheCacheCannotReadAnswers500(t *testing.T) {
	sessions := built(t, configured(withSessions, cacheInAFile(t))).Sessions()

	if _, err := sessions.Find(t.Context(), "token"); err == nil || errors.Is(err, orbel.ErrNoSession) {
		t.Errorf("Find = %v, want the error of the cache", err)
	}

	client := orbeltest.New(t, configured(withSessions, cacheInAFile(t)))
	want(t, client.Get("/v1/me", "Authorization", "Bearer token"), http.StatusInternalServerError)
}

// memoryStore keeps sessions in a map, as a store that instances of the API share would.
type memoryStore struct {
	values map[string][]byte
}

func (m *memoryStore) Get(_ context.Context, key string, target any) (bool, error) {
	content, ok := m.values[key]
	if !ok {
		return false, nil
	}

	return true, json.Unmarshal(content, target)
}

func (m *memoryStore) Set(_ context.Context, key string, value any, _ time.Duration) error {
	content, err := json.Marshal(value)
	m.values[key] = content

	return err
}

func (m *memoryStore) Delete(_ context.Context, key string) error {
	delete(m.values, key)

	return nil
}

func TestSessionsLiveInTheStoreOfTheConfiguration(t *testing.T) {
	store, sessions := storedSessions(t)
	session, startErr := sessions.Start(t.Context(), map[string]string{"name": "Ada"})
	started := len(store.values)
	_, findErr := sessions.Find(t.Context(), session.Token())
	endErr := sessions.End(t.Context(), session)
	got := []any{startErr, started, findErr, endErr, len(store.values)}

	if want := []any{nil, 1, nil, nil, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("Start, entries, Find, End, entries = %v, want %v", got, want)
	}
}

func TestTheCookieOfASessionHoldsItsToken(t *testing.T) {
	sessions := built(t, orbel.New).Sessions()
	session, err := sessions.Start(t.Context(), map[string]string{"name": "Ada"})
	cookie := sessions.Cookie(session)
	got := []any{err, cookie.Value == session.Token(), cookie.MaxAge > 0}

	if !reflect.DeepEqual(got, []any{nil, true, true}) {
		t.Errorf("Start error, cookie holds the token, cookie lasts = %v, want nil, true, true", got)
	}
}

// storedSessions are the sessions of an API that keeps them in a memory store.
func storedSessions(t *testing.T) (*memoryStore, *orbel.Sessions) {
	t.Helper()

	store := &memoryStore{values: map[string][]byte{}}

	return store, built(t, configured(orbel.New, func(cfg *orbel.Config) { cfg.SessionStore = store })).Sessions()
}

// tokenOf is the session token in the body of an answer.
func tokenOf(t *testing.T, res *orbeltest.Response) string {
	t.Helper()

	token, _ := jsonPath(t, res, "data.token").(string)

	return token
}

// cookieSession starts the session of Ada with the session cookie on, and gives the client and the answer.
func cookieSession(t *testing.T) (*orbeltest.Client, *orbeltest.Response) {
	t.Helper()
	t.Setenv("SESSION_COOKIE", "true")

	client := orbeltest.New(t, withSessions)

	return client, client.Post("/v1/sessions", map[string]any{"name": "Ada"})
}

// lockEntry makes the cache entry of a session token a folder that is not empty: the cache cannot remove it.
func lockEntry(t *testing.T, folder, token string) {
	t.Helper()

	hash := sha256.Sum256([]byte(token))
	key := sha256.Sum256([]byte("session." + hex.EncodeToString(hash[:])))

	if err := os.MkdirAll(filepath.Join(folder, hex.EncodeToString(key[:])+".json", "kept"), 0o750); err != nil {
		t.Fatal(err)
	}
}

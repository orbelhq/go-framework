package orbel_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	old, _ := jsonPath(t, client.Post("/v1/sessions", map[string]any{"name": "Ada"}), "data.token").(string)
	rotated := client.Put("/v1/sessions", nil, "Authorization", "Bearer "+old)
	want(t, rotated, http.StatusOK)
	token, _ := jsonPath(t, rotated, "data.token").(string)

	if token == "" || token == old {
		t.Fatalf("token = %q, old %q", token, old)
	}

	want(t, client.Get("/v1/me", "Authorization", "Bearer "+old), http.StatusUnauthorized)
	want(t, client.Get("/v1/me", "Authorization", "Bearer "+token), http.StatusOK, body("data.name", "Ada"))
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

func TestTheSessionCookieNeedsTheCSRFTokenToChangeSomething(t *testing.T) {
	t.Setenv("SESSION_COOKIE", "true")
	client := orbeltest.New(t, withSessions)
	started := client.Post("/v1/sessions", map[string]any{"name": "Ada"})
	token, _ := jsonPath(t, started, "data.token").(string)
	csrf, _ := jsonPath(t, started, "data.csrf").(string)
	cookie := started.Header.Get("Set-Cookie")

	if cookie != "__Host-orbel_session="+token+"; Path=/; Max-Age=7200; HttpOnly; Secure; SameSite=Lax" {
		t.Errorf("Set-Cookie = %q", cookie)
	}

	// No cache may keep the cookie, nor the token beside it.
	want(t, started, 0, header("Cache-Control", "no-store"))

	want(t, client.Get("/v1/me", "Cookie", "__Host-orbel_session="+token), http.StatusOK, body("data.name", "Ada"))
	want(
		t,
		client.Delete("/v1/sessions", "Cookie", "__Host-orbel_session="+token),
		403,
		body("detail", "The X-CSRF-Token header is missing or does not match the session."),
	)
	want(t, client.Delete("/v1/sessions", "Cookie", "__Host-orbel_session="+token, "X-CSRF-Token", "wrong"), 403)
	ended := client.Delete("/v1/sessions", "Cookie", "__Host-orbel_session="+token, "X-CSRF-Token", csrf)
	want(t, ended, http.StatusNoContent)

	logout := "__Host-orbel_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax"

	if got := ended.Header.Get("Set-Cookie"); got != logout {
		t.Errorf("logout Set-Cookie = %q", got)
	}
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
	token := sha256.Sum256([]byte("old"))
	key := sha256.Sum256([]byte("session." + hex.EncodeToString(token[:])))
	// The entry of the old session is a folder that is not empty: the cache cannot remove it.
	entry := filepath.Join(folder, hex.EncodeToString(key[:])+".json")

	if err := os.MkdirAll(filepath.Join(entry, "kept"), 0o750); err != nil {
		t.Fatal(err)
	}

	if session, err := sessions.Rotate(t.Context(), orbel.SessionOf("old")); err == nil {
		t.Fatalf("Rotate = %v, want the error of the cache", session)
	}

	if entries, err := os.ReadDir(folder); err != nil || len(entries) != 1 {
		t.Errorf("cache = %v (%v), want only the entry of the old session", entries, err)
	}
}

func TestTheContentOfASessionIsJSON(t *testing.T) {
	if session, err := built(t, orbel.New).Sessions().Start(t.Context(), make(chan int)); err == nil {
		t.Errorf("Start = %v, want an error for data that is not JSON", session)
	}
}

func TestASessionTheCacheCannotReadAnswers500(t *testing.T) {
	app := built(t, configured(withSessions, cacheInAFile(t)))

	if _, err := app.Sessions().Find(t.Context(), "token"); err == nil || errors.Is(err, orbel.ErrNoSession) {
		t.Errorf("Find = %v, want the error of the cache", err)
	}

	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/me", nil)
	request.Header.Set("Authorization", "Bearer token")
	recorder := httptest.NewRecorder()
	app.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("GET /v1/me = %d, want 500", recorder.Code)
	}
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
	store := &memoryStore{values: map[string][]byte{}}
	sessions := built(t, configured(orbel.New, func(cfg *orbel.Config) { cfg.SessionStore = store })).Sessions()

	session, err := sessions.Start(t.Context(), map[string]string{"name": "Ada"})
	if err != nil || len(store.values) != 1 {
		t.Fatalf("Start = %v, store %v", err, store.values)
	}

	if _, err := sessions.Find(t.Context(), session.Token()); err != nil {
		t.Errorf("Find = %v", err)
	}

	if err := sessions.End(t.Context(), session); err != nil || len(store.values) != 0 {
		t.Errorf("End = %v, store %v", err, store.values)
	}

	if cookie := sessions.Cookie(session); cookie.Value != session.Token() || cookie.MaxAge <= 0 {
		t.Errorf("Cookie = %v", cookie)
	}
}

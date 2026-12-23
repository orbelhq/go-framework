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
	"sync"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
)

// Login is the body of POST /v1/sessions.
type Login struct {
	Name string `json:"name" validate:"required"`
}

// signedIn answers the routes of the sessions.
type signedIn struct{ sessions *orbel.Sessions }

// withSessions is an API with the routes of the sessions.
func withSessions(app *orbel.App) {
	h := signedIn{app.Sessions()}

	app.Version(1, orbel.Routes{
		orbel.Post("/sessions", h.start),
		orbel.Get("/me", h.show).RequireSession(),
		orbel.Put("/sessions", h.rotate).RequireSession(),
		orbel.Delete("/sessions", h.end).RequireSession(),
	})
}

// Token is what the API answers for a session.
type Token struct {
	Token string `json:"token"`
	CSRF  string `json:"csrf"`
}

func (h signedIn) start(r *orbel.Request, in Login) (orbel.Response[Token], error) {
	session, err := h.sessions.Start(r.Context(), "7", in)
	if err != nil {
		return orbel.Response[Token]{}, err
	}

	token := Token{Token: session.Token(), CSRF: session.CSRFToken()}

	return orbel.Response[Token]{Status: http.StatusCreated, Body: token}.WithCookie(h.sessions.Cookie(session)), nil
}

func (h signedIn) show(r *orbel.Request, _ orbel.None) (Login, error) {
	var login Login

	return login, r.Session().Decode(&login)
}

func (h signedIn) rotate(r *orbel.Request, _ orbel.None) (Token, error) {
	session, err := h.sessions.Rotate(r.Context(), r.Session())
	if err != nil {
		return Token{}, err
	}

	return Token{Token: session.Token()}, nil
}

func (h signedIn) end(r *orbel.Request, _ orbel.None) (orbel.Response[orbel.None], error) {
	return orbel.Response[orbel.None]{}.WithCookie(h.sessions.ExpiredCookie()), h.sessions.End(r.Context(), r.Session())
}

func TestASessionStartsAnswersThenEnds(t *testing.T) {
	client := orbeltest.New(t, withSessions)
	started := client.Post("/v1/sessions", map[string]any{"name": "Ada"})
	want(t, started, status(http.StatusCreated))
	token, _ := jsonPath(t, started, "data.token").(string)

	want(t, client.Get("/v1/me", "Authorization", "Bearer "+token), status(http.StatusOK), body("data.name", "Ada"))
	want(t, client.Delete("/v1/sessions", "Authorization", "bearer "+token), status(http.StatusNoContent))
	want(
		t,
		client.Get("/v1/me", "Authorization", "Bearer "+token),
		status(401),
		body("detail", "The token is invalid or expired."),
	)
}

func TestARotatedSessionKeepsItsContentUnderANewToken(t *testing.T) {
	client := orbeltest.New(t, withSessions)
	old := tokenOf(t, client.Post("/v1/sessions", map[string]any{"name": "Ada"}))
	rotated := client.Put("/v1/sessions", nil, "Authorization", "Bearer "+old)
	want(t, rotated, status(http.StatusOK))

	if token := tokenOf(t, rotated); token == "" || token == old {
		t.Fatalf("token = %q, old %q", token, old)
	}

	want(t, client.Get("/v1/me", "Authorization", "Bearer "+old), status(http.StatusUnauthorized))
	want(t, client.Get("/v1/me", "Authorization", "Bearer "+tokenOf(t, rotated)), status(http.StatusOK),
		body("data.name", "Ada"))
}

func TestARouteWithASessionAnswers401WithoutToken(t *testing.T) {
	client := orbeltest.New(t, withSessions)

	want(
		t,
		client.Get("/v1/me"),
		status(401),
		header("WWW-Authenticate", "Bearer"),
		body("detail", "A bearer token is required."),
	)
	want(t, client.Get("/v1/me", "Authorization", "Basic YWRhOnNlY3JldA=="), status(401))
}

func TestTheSessionCookieHoldsTheToken(t *testing.T) {
	_, started := cookieSession(t)
	cookie := "__Host-orbel_session=" + tokenOf(t, started) + "; Path=/; Max-Age=7200; HttpOnly; Secure; SameSite=Lax"

	// No cache may keep the cookie, nor the token beside it.
	want(t, started, header("Set-Cookie", cookie), header("Cache-Control", "no-store"))
}

func TestTheSessionCookieNeedsTheCSRFTokenToChangeSomething(t *testing.T) {
	client, started := cookieSession(t)
	cookie := "__Host-orbel_session=" + tokenOf(t, started)
	csrf, _ := jsonPath(t, started, "data.csrf").(string)

	want(t, client.Get("/v1/me", "Cookie", cookie), status(http.StatusOK), body("data.name", "Ada"))
	want(
		t,
		client.Delete("/v1/sessions", "Cookie", cookie),
		status(403),
		body("detail", "The X-CSRF-Token header is missing or does not match the session."),
	)
	want(t, client.Delete("/v1/sessions", "Cookie", cookie, "X-CSRF-Token", "wrong"), status(403))
	want(
		t,
		client.Delete("/v1/sessions", "Cookie", cookie, "X-CSRF-Token", csrf),
		status(http.StatusNoContent),
		header("Set-Cookie", "__Host-orbel_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax"),
	)
}

func TestTheSessionCookieIsIgnoredWhenCookiesAreOff(t *testing.T) {
	client := orbeltest.New(t, withSessions)
	token, _ := jsonPath(t, client.Post("/v1/sessions", map[string]any{"name": "Ada"}), "data.token").(string)

	want(t, client.Get("/v1/me", "Cookie", "__Host-orbel_session="+token), status(401))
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

func TestTheContentOfASessionIsJSON(t *testing.T) {
	if session, err := built(t, empty).Sessions().Start(t.Context(), "7", make(chan int)); err == nil {
		t.Errorf("Start = %v, want an error for data that is not JSON", session)
	}
}

func TestASessionTheCacheCannotReadAnswers500(t *testing.T) {
	sessions := built(t, withSessions, cacheInAFile(t)).Sessions()

	if _, err := sessions.Find(t.Context(), "token"); err == nil || errors.Is(err, orbel.ErrNoSession) {
		t.Errorf("Find = %v, want the error of the cache", err)
	}

	client := orbeltest.New(t, withSessions, cacheInAFile(t))
	want(t, client.Get("/v1/me", "Authorization", "Bearer token"), status(http.StatusInternalServerError))
}

// memoryStore keeps sessions in a map, as a store that instances of the API share would.
type memoryStore struct {
	mutex  sync.Mutex
	values map[string][]byte
	// written is how long each value lasts, in the order of the writes.
	written []time.Duration
	// refused is the error of every write and of every delete, nil for none.
	refused error
}

func (m *memoryStore) Get(_ context.Context, key string, target any) (bool, error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	content, ok := m.values[key]
	if !ok {
		return false, nil
	}

	return true, json.Unmarshal(content, target)
}

func (m *memoryStore) Set(_ context.Context, key string, value any, ttl time.Duration) error {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if m.refused != nil {
		return m.refused
	}

	content, err := json.Marshal(value)
	m.values[key], m.written = content, append(m.written, ttl)

	return err
}

func (m *memoryStore) Delete(_ context.Context, key string) (bool, error) {
	m.mutex.Lock()
	defer m.mutex.Unlock()

	if m.refused != nil {
		return false, m.refused
	}

	_, wasThere := m.values[key]
	delete(m.values, key)

	return wasThere, nil
}

func TestSessionsLiveInTheStoreOfTheAPI(t *testing.T) {
	store, sessions := storedSessions(t)
	session, startErr := sessions.Start(t.Context(), "7", map[string]string{"name": "Ada"})
	started := len(store.values)
	_, findErr := sessions.Find(t.Context(), session.Token())
	endErr := sessions.End(t.Context(), session)
	got := []any{startErr, started, findErr, endErr, len(store.values)}

	if want := []any{nil, 1, nil, nil, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("Start, entries, Find, End, entries = %v, want %v", got, want)
	}
}

func TestTheCookieOfASessionHoldsItsToken(t *testing.T) {
	sessions := built(t, empty).Sessions()
	session, err := sessions.Start(t.Context(), "7", map[string]string{"name": "Ada"})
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

	return store, built(t, func(app *orbel.App) { app.SessionStore(store) }).Sessions()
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

	client := orbeltest.New(t, withSessions, func(cfg *orbel.Config) { cfg.SessionCookie = true })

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

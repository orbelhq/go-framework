package orbel

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/orbelhq/go-framework/problem"
)

// ErrNoSession is the error of Sessions.Find for a token that is unknown or expired.
var ErrNoSession = errors.New("orbel: no session for this token")

// SessionCookieName is the name of the session cookie. The __Host- prefix binds it to this host, over HTTPS and on
// every path: no subdomain can set it.
const SessionCookieName = "__Host-orbel_session"

const csrfHeader = "X-CSRF-Token"

// Session is a signed-in client: its opaque token, sent as Authorization: Bearer <token>, and its data, the JSON of
// the value given to Sessions.Start.
type Session struct {
	token   string
	content json.RawMessage
}

// Token is the token of the session, to give to the client once: it sends it as Authorization: Bearer <token>.
func (s *Session) Token() string {
	return s.token
}

// Decode reads the data of the session into v, a pointer to the struct given to Sessions.Start:
//
//	var account auth.Account
//	err := r.Session().Decode(&account)
func (s *Session) Decode(v any) error {
	return json.Unmarshal(s.content, v)
}

// CSRFToken is the token a browser sends in X-CSRFToken-Token with the session cookie, on every request that changes
// something: an HMAC-SHA256 of the session token.
func (s *Session) CSRFToken() string {
	mac := hmac.New(sha256.New, []byte(s.token))
	mac.Write([]byte("csrf"))

	return hex.EncodeToString(mac.Sum(nil))
}

// SessionStore keeps the sessions under the hash of their token, for their lifetime. The cache of the API is one,
// in files of CachePath, for one instance; for several instances behind a load balancer, set Config.SessionStore to
// a store they share, such as Redis.
type SessionStore interface {
	// Get reads the value of key into target, a pointer, and tells whether the key holds a value that has not
	// expired.
	Get(ctx context.Context, key string, target any) (bool, error)
	// Set keeps the JSON of value under key for ttl.
	Set(ctx context.Context, key string, value any, ttl time.Duration) error
	// Delete removes key, if it is there.
	Delete(ctx context.Context, key string) error
}

// Sessions starts, finds and ends sessions. Only a hash of each token is stored, in Config.SessionStore or else
// the cache, for SESSION_LIFETIME seconds (7200 by default). With SESSION_COOKIE=true, the session cookie works too.
type Sessions struct {
	store    SessionStore
	lifetime time.Duration
	cookies  bool
}

// Cookie is the cookie that gives the session to a browser (HttpOnly, Secure, SameSite=Lax), for as long as the
// session lasts.
func (s *Sessions) Cookie(session *Session) *http.Cookie {
	return &http.Cookie{
		Name: SessionCookieName, Value: session.token, Path: "/", MaxAge: int(s.lifetime.Seconds()), HttpOnly: true,
		Secure: true, SameSite: http.SameSiteLaxMode,
	}
}

// ExpiredCookie is the cookie that removes the session cookie from a browser, on logout.
func (s *Sessions) ExpiredCookie() *http.Cookie {
	return &http.Cookie{
		Name: SessionCookieName, Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	}
}

// Start starts a session for the data, such as auth.Account{ID: 7}, and returns it: give its token to the client
// once. The data is kept as JSON, read back with Session.Decode.
func (s *Sessions) Start(ctx context.Context, value any) (*Session, error) {
	content, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("orbel: the data of a session must be JSON: %w", err)
	}

	session := &Session{token: newToken(), content: content}

	return session, s.store.Set(ctx, sessionKey(session.token), session.content, s.lifetime)
}

// Find returns the session of a token, or ErrNoSession when the token is unknown or expired.
func (s *Sessions) Find(ctx context.Context, token string) (*Session, error) {
	var content json.RawMessage

	found, err := s.store.Get(ctx, sessionKey(token), &content)
	if err != nil {
		return nil, err
	}

	if !found {
		return nil, ErrNoSession
	}

	return &Session{token: token, content: content}, nil
}

// Rotate gives the session a new token and ends the old one, for example after a login or a change of password:
// a token that leaked before stops working. Give the new token, or the new cookie, to the client. On an error, the
// old session goes on and no new one is left behind.
func (s *Sessions) Rotate(ctx context.Context, session *Session) (*Session, error) {
	rotated, err := s.Start(ctx, session.content)
	if err != nil {
		return nil, err
	}

	if err := s.End(ctx, session); err != nil {
		return nil, errors.Join(err, s.End(ctx, rotated))
	}

	return rotated, nil
}

// End ends a session, for example on logout: its token stops working.
func (s *Sessions) End(ctx context.Context, session *Session) error {
	return s.store.Delete(ctx, sessionKey(session.token))
}

func sessionKey(token string) string {
	sum := sha256.Sum256([]byte(token))

	return "session." + hex.EncodeToString(sum[:])
}

// RequireSession lets a request reach the handler only with a valid Authorization: Bearer <token>, otherwise 401.
// The handler reads the session with r.Session().
func (route *Route) RequireSession() *Route {
	route.requiresSession = true

	return route
}

// Session is the session of the request, on a route that requires one; nil otherwise.
func (r *Request) Session() *Session {
	return r.session
}

// authenticate finds the session of a route that requires one: by the bearer token, or by the session cookie with
// SESSION_COOKIE=true, which needs the X-CSRF-Token header on a request that changes something.
func (a *App) authenticate(r *http.Request, route *Route) (*Session, error) {
	if !route.requiresSession {
		return nil, nil
	}

	return a.session(r)
}

// session is the session of the request: 401 without a token or with one that is unknown or expired, 403 for the
// cookie without its CSRF token on a request that changes something, the error of the cache when it fails.
func (a *App) session(r *http.Request) (*Session, error) {
	token, byCookie := a.sessionToken(r)
	if token == "" {
		return nil, problem.New(http.StatusUnauthorized, "A bearer token is required.").
			WithHeader("WWW-Authenticate", "Bearer")
	}

	return a.verifiedSession(r, token, byCookie)
}

// verifiedSession is the session of the token, with its CSRF token checked when it came by cookie; nil on error.
func (a *App) verifiedSession(r *http.Request, token string, byCookie bool) (*Session, error) {
	session, err := a.findSession(r, token)
	if err != nil {
		return nil, err
	}

	if err := checkCSRF(r, session, byCookie); err != nil {
		return nil, err
	}

	return session, nil
}

// findSession is the session of the token: 401 when it is unknown or expired.
func (a *App) findSession(r *http.Request, token string) (*Session, error) {
	session, err := a.sessions.Find(r.Context(), token)
	if errors.Is(err, ErrNoSession) {
		return nil, invalidToken()
	}

	return session, err
}

// checkCSRF is the 403 of a request by cookie that changes something without the CSRF token of its session.
func checkCSRF(r *http.Request, session *Session, byCookie bool) error {
	if needsCSRF(r, byCookie) && !hmac.Equal([]byte(session.CSRFToken()), []byte(r.Header.Get(csrfHeader))) {
		return problem.New(http.StatusForbidden, "The "+csrfHeader+" header is missing or does not match the session.")
	}

	return nil
}

// needsCSRF tells whether the request must carry the CSRF token: it came by cookie and may change something.
func needsCSRF(r *http.Request, byCookie bool) bool {
	return byCookie && !isSafeMethod(r.Method)
}

// sessionToken is the bearer token of the request, or else its session cookie, when cookies are on; true for the
// cookie.
func (a *App) sessionToken(r *http.Request) (string, bool) {
	if token, ok := bearerToken(r); ok {
		return token, false
	}

	return a.cookieToken(r)
}

// bearerToken is the token of Authorization: Bearer <token>.
func bearerToken(r *http.Request) (string, bool) {
	fields := strings.Fields(r.Header.Get("Authorization"))
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return "", false
	}

	return fields[1], true
}

// cookieToken is the token of the session cookie, when cookies are on; false without one.
func (a *App) cookieToken(r *http.Request) (string, bool) {
	cookie, err := r.Cookie(SessionCookieName)
	if err != nil || !a.sessions.cookies {
		return "", false
	}

	return cookie.Value, cookie.Value != ""
}

// invalidToken is the 401 of RFC 6750 §3 for a token that is wrong or expired; without a token, the challenge is
// Bearer alone.
func invalidToken() *problem.Error {
	detail := "The token is invalid or expired."
	return problem.New(http.StatusUnauthorized, detail).
		WithHeader("WWW-Authenticate", `Bearer error="invalid_token", error_description="`+detail+`"`)
}

// newToken is a session token: 256 random bits in hexadecimal. crypto/rand.Read never fails: it stops the program
// rather than return an error.
func newToken() string {
	token := make([]byte, 32)
	_, _ = rand.Read(token)

	return hex.EncodeToString(token)
}

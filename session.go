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
	"regexp"
	"time"

	"github.com/orbelhq/go-framework/cache"
	"github.com/orbelhq/go-framework/problem"
)

var bearer = regexp.MustCompile(`(?i)^Bearer\s+(\S+)$`)

// ErrNoSession is the error of Sessions.Find for a token that is unknown or expired.
var ErrNoSession = errors.New("orbel: no session for this token")

// SessionCookie is the name of the session cookie. The __Host- prefix binds it to this host, over HTTPS and on every
// path: no subdomain can set it.
const SessionCookie = "__Host-orbel_session"

const csrf = "X-CSRF-Token"

// Session is a signed-in client: its opaque token, sent as Authorization: Bearer <token>, and its data, the JSON of
// the value given to Sessions.Start.
type Session struct {
	Token string
	data  json.RawMessage
}

// Decode reads the data of the session into v, a pointer to the struct given to Sessions.Start:
//
//	var account auth.Account
//	err := r.Session().Decode(&account)
func (s *Session) Decode(v any) error {
	return json.Unmarshal(s.data, v)
}

// CSRF is the token a browser sends in X-CSRF-Token with the session cookie, on every request that changes
// something: an HMAC-SHA256 of the session token.
func (s *Session) CSRF() string {
	mac := hmac.New(sha256.New, []byte(s.Token))
	mac.Write([]byte("csrf"))

	return hex.EncodeToString(mac.Sum(nil))
}

// Sessions starts, finds and ends sessions. Only a hash of each token is stored, in the cache, for
// SESSION_LIFETIME seconds (7200 by default). With SESSION_COOKIE=true, the session cookie works too.
type Sessions struct {
	cache    *cache.Cache
	lifetime time.Duration
	cookies  bool
}

// Cookie is the cookie that gives the session to a browser (HttpOnly, Secure, SameSite=Lax); for a nil session,
// the cookie that removes it, on logout.
func (s *Sessions) Cookie(session *Session) *http.Cookie {
	cookie := &http.Cookie{
		Name: SessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	}

	if session != nil {
		cookie.Value, cookie.MaxAge = session.Token, int(s.lifetime.Seconds())
	}

	return cookie
}

// Start starts a session for the data, such as auth.Account{ID: 7}, and returns it: give its token to the client
// once. The data is kept as JSON, read back with Session.Decode.
func (s *Sessions) Start(ctx context.Context, data any) (*Session, error) {
	content, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("orbel: the data of a session must be JSON: %w", err)
	}

	session := &Session{Token: newToken(), data: content}

	return session, s.cache.Set(ctx, sessionKey(session.Token), session.data, s.lifetime)
}

// Find returns the session of a token, or ErrNoSession when the token is unknown or expired.
func (s *Sessions) Find(ctx context.Context, token string) (*Session, error) {
	var data json.RawMessage

	found, err := s.cache.Get(ctx, sessionKey(token), &data)
	if err != nil {
		return nil, err
	}

	if !found {
		return nil, ErrNoSession
	}

	return &Session{Token: token, data: data}, nil
}

// Rotate gives the session a new token and ends the old one, for example after a login or a change of password:
// a token that leaked before stops working. Give the new token, or the new cookie, to the client. On an error, the
// old session goes on and no new one is left behind.
func (s *Sessions) Rotate(ctx context.Context, session *Session) (*Session, error) {
	rotated, err := s.Start(ctx, session.data)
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
	return s.cache.Delete(ctx, sessionKey(session.Token))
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
	unauthorized := problem.New(http.StatusUnauthorized, "A bearer token is required.").
		WithHeader("WWW-Authenticate", "Bearer")

	if token == "" {
		return nil, unauthorized
	}

	session, err := a.sessions.Find(r.Context(), token)
	if errors.Is(err, ErrNoSession) {
		return nil, invalidToken()
	}

	if err != nil {
		return nil, err
	}

	if byCookie && !safe(r.Method) && !hmac.Equal([]byte(session.CSRF()), []byte(r.Header.Get(csrf))) {
		return nil, problem.New(http.StatusForbidden, "The "+csrf+" header is missing or does not match the session.")
	}

	return session, nil
}

// sessionToken is the bearer token of the request, or else its session cookie, when cookies are on.
func (a *App) sessionToken(r *http.Request) (string, bool) {
	if match := bearer.FindStringSubmatch(r.Header.Get("Authorization")); match != nil {
		return match[1], false
	}

	cookie, err := r.Cookie(SessionCookie)
	if err != nil || !a.sessions.cookies || cookie.Value == "" {
		return "", false
	}

	return cookie.Value, true
}

// invalidToken is the 401 of RFC 6750 §3 for a token that is wrong or expired; without a token, the challenge is
// Bearer alone.
func invalidToken() *problem.Error {
	detail := "The token is invalid or expired."
	return problem.New(http.StatusUnauthorized, detail).
		WithHeader("WWW-Authenticate", `Bearer error="invalid_token", error_description="`+detail+`"`)
}

func safe(method string) bool {
	return reads(method) || method == http.MethodOptions
}

// reads tells whether the method only reads: GET or HEAD.
func reads(method string) bool {
	return method == http.MethodGet || method == http.MethodHead
}

// newToken is a session token: 256 random bits in hexadecimal. crypto/rand.Read never fails: it stops the program
// rather than return an error.
func newToken() string {
	token := make([]byte, 32)
	_, _ = rand.Read(token)

	return hex.EncodeToString(token)
}

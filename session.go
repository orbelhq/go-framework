package orbel

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"time"

	"github.com/orbelhq/go-framework/cache"
	"github.com/orbelhq/go-framework/problem"
)

var bearer = regexp.MustCompile(`(?i)^Bearer\s+(\S+)$`)

// Session is a signed-in client: its opaque token, sent as Authorization: Bearer <token>, and its data.
type Session struct {
	Token string
	Data  JSON
}

// Sessions starts, finds and ends sessions. Only a hash of each token is stored, in the cache, for
// SESSION_LIFETIME seconds (7200 by default).
type Sessions struct {
	cache    *cache.Cache
	lifetime time.Duration
}

// Start starts a session, for example after a login, and returns it: give its token to the client once.
func (s *Sessions) Start(data JSON) (*Session, error) {
	session := &Session{Token: hex.EncodeToString(randomBytes(32)), Data: data}

	return session, s.cache.Set(sessionKey(session.Token), data, s.lifetime)
}

// Find returns the session of a token, or nil when the token is unknown or expired.
func (s *Sessions) Find(token string) (*Session, error) {
	var data JSON

	found, err := s.cache.Get(sessionKey(token), &data)

	if !found || err != nil {
		return nil, err
	}

	return &Session{Token: token, Data: data}, nil
}

// End ends a session, for example on logout: its token stops working.
func (s *Sessions) End(token string) error {
	return s.cache.Delete(sessionKey(token))
}

func sessionKey(token string) string {
	sum := sha256.Sum256([]byte(token))

	return "session." + hex.EncodeToString(sum[:])
}

// RequireSession lets a request reach the handler only with a valid Authorization: Bearer <token>, otherwise 401.
// The handler reads the session with r.Session().
func (route *Route) RequireSession() *Route {
	route.session = true

	return route
}

// Session is the session of the request, on a route that requires one; nil otherwise.
func (r *Request) Session() *Session {
	return r.session
}

// authenticate finds the session of a route that requires one.
func (a *App) authenticate(r *http.Request, route *Route) (*Session, error) {
	if !route.session {
		return nil, nil
	}

	match := bearer.FindStringSubmatch(r.Header.Get("Authorization"))
	unauthorized := problem.New(http.StatusUnauthorized, "A bearer token is required.")
	unauthorized.Headers = map[string]string{"WWW-Authenticate": "Bearer"}

	if match == nil {
		return nil, unauthorized
	}

	session, err := a.Sessions.Find(match[1])

	if session == nil && err == nil {
		unauthorized.Detail = "The token is invalid or expired."

		return nil, unauthorized
	}

	return session, err
}

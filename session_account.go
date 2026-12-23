package orbel

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
)

const (
	// longestSession is the longest life of a session, that of a cookie in a browser.
	longestSession = 400 * 24 * time.Hour
	// markLifetime outlives every session that a mark ended, with a day for the clocks of the servers and the requests
	// in flight. It does not follow SESSION_LIFETIME, which a deployment may lower.
	markLifetime = longestSession + 24*time.Hour
)

// storedSession is what the store keeps of a session. Mark is the one that its account had when it started.
type storedSession struct {
	Account string          `json:"account"`
	Mark    string          `json:"mark"`
	Values  json.RawMessage `json:"values"`
}

// Start starts a session of an account for the data, for example after a login, and returns it: give its token to the
// client once. The account is what names the user for ever, such as an id: EndAll ends its sessions. The data is kept
// as JSON, read back with Session.Decode:
//
//	session, err := h.sessions.Start(r.Context(), strconv.Itoa(user.ID), auth.Account{Role: user.Role})
func (s *Sessions) Start(ctx context.Context, account string, value any) (*Session, error) {
	values, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("orbel: the data of a session must be JSON: %w", err)
	}

	mark, err := s.markOf(ctx, account)
	if err != nil {
		return nil, err
	}

	return s.open(ctx, storedSession{Account: account, Mark: mark, Values: values})
}

// open keeps a session under a new token.
func (s *Sessions) open(ctx context.Context, stored storedSession) (*Session, error) {
	session := &Session{token: newToken(), account: stored.Account, content: stored.Values}
	if err := s.store.Set(ctx, sessionKey(session.token), stored, s.lifetime); err != nil {
		return nil, err
	}

	return session, nil
}

// EndAll ends every session of an account, for example when its password changes: then start a new one for the client
// that changed it. On an error of the store, the sessions go on.
func (s *Sessions) EndAll(ctx context.Context, account string) error {
	return s.store.Set(ctx, accountKey(account), rand.Text(), markLifetime)
}

// read is the session of a token as it is stored: ErrNoSession when it is wrong or expired, or EndAll ended it.
func (s *Sessions) read(ctx context.Context, token string) (storedSession, error) {
	var content json.RawMessage

	found, err := s.store.Get(ctx, sessionKey(token), &content)
	if err != nil {
		return storedSession{}, err
	}

	stored, isSession := decodeSession(content)
	if !found || !isSession {
		return storedSession{}, ErrNoSession
	}

	return stored, s.checkMark(ctx, stored)
}

// decodeSession reads what the store keeps of a session: false for the value of another shape that an older version of
// the API may have stored.
func decodeSession(content json.RawMessage) (storedSession, bool) {
	var stored storedSession

	err := json.Unmarshal(content, &stored)

	return stored, err == nil && stored.Values != nil
}

// checkMark checks that the session started since the last EndAll of its account. A mark outlives the sessions that it
// ended: an account without one has ended none that could still open.
func (s *Sessions) checkMark(ctx context.Context, stored storedSession) error {
	mark, err := s.markOf(ctx, stored.Account)
	if err != nil {
		return err
	}

	if mark != "" && mark != stored.Mark {
		return ErrNoSession
	}

	return nil
}

// markOf is the mark that the last EndAll gave to the account, empty without one.
func (s *Sessions) markOf(ctx context.Context, account string) (string, error) {
	var mark string

	_, err := s.store.Get(ctx, accountKey(account), &mark)

	return mark, err
}

// sessionKey is the key of a session in the store, accountKey that of the mark of an account.
func sessionKey(token string) string {
	return "session." + digest(token)
}

func accountKey(account string) string {
	return "account." + digest(account)
}

// digest is the SHA-256 of a text, in hexadecimal.
func digest(text string) string {
	sum := sha256.Sum256([]byte(text))

	return hex.EncodeToString(sum[:])
}

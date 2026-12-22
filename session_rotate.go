package orbel

import (
	"context"
	"encoding/json"
	"errors"
)

// SessionTaker is a SessionStore that several instances of the API share. Its Take makes Sessions.Rotate give one new
// session for a token among them all; for a store without it, Rotate does so within one instance only.
type SessionTaker interface {
	SessionStore
	// Take removes key and tells whether it held a value that has not expired, in one step: of the calls made at
	// once, one gets true. In Redis, it is DEL, which answers 1 or 0.
	Take(ctx context.Context, key string) (bool, error)
}

// Rotate gives the session a new token and ends the old one, for example after a login or a change of password:
// a token that leaked before stops working. Give the new token, or the new cookie, to the client. A token is rotated
// once: when another request has rotated it, the error answers 401 and is ErrNoSession. On an error of the
// store, the old session goes on and no new one is left behind.
func (s *Sessions) Rotate(ctx context.Context, session *Session) (*Session, error) {
	rotated, err := s.Start(ctx, session.content)
	if err != nil {
		return nil, err
	}

	if err := s.claim(ctx, session); err != nil {
		return nil, errors.Join(err, s.End(ctx, rotated))
	}

	return rotated, nil
}

// claim ends the session for the one request that rotates it, and refuses the others.
func (s *Sessions) claim(ctx context.Context, session *Session) error {
	taken, err := s.take(ctx, sessionKey(session.token))
	if err != nil {
		return err
	}

	if !taken {
		return invalidToken().WithCause(ErrNoSession)
	}

	return nil
}

// take removes key from the store and tells whether it was there.
func (s *Sessions) take(ctx context.Context, key string) (bool, error) {
	if store, ok := s.store.(SessionTaker); ok {
		return store.Take(ctx, key)
	}

	return s.takeAlone(ctx, key)
}

// takeAlone is take for a store that cannot do it in one step: one request of this instance at a time.
func (s *Sessions) takeAlone(ctx context.Context, key string) (bool, error) {
	s.taking.Lock()
	defer s.taking.Unlock()

	var content json.RawMessage

	found, err := s.store.Get(ctx, key, &content)
	if err != nil || !found {
		return false, err
	}

	return true, s.store.Delete(ctx, key)
}

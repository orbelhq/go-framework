package orbel

import (
	"context"
	"errors"
)

// Rotate gives the session a new token and ends the old one, for example when a user gets more rights: a token that
// leaked before stops working. Give the new token, or the new cookie, to the client. The account keeps its other
// sessions. A token is rotated once: when another request has rotated it, or the session has ended, the error answers
// 401 and is ErrNoSession. On an error of the store, the old session goes on and no new one is left behind.
func (s *Sessions) Rotate(ctx context.Context, session *Session) (*Session, error) {
	stored, err := s.read(ctx, session.token)
	if err != nil {
		return nil, rotationError(err)
	}

	rotated, err := s.open(ctx, stored)
	if err != nil {
		return nil, err
	}

	if err := s.claim(ctx, session); err != nil {
		return nil, errors.Join(err, s.End(ctx, rotated))
	}

	return rotated, nil
}

// rotationError answers 401 for a session that is over, and is the error of the store otherwise.
func rotationError(err error) error {
	if errors.Is(err, ErrNoSession) {
		return invalidToken().WithCause(err)
	}

	return err
}

// claim ends the session for the one request that rotates it, and refuses the others.
func (s *Sessions) claim(ctx context.Context, session *Session) error {
	taken, err := s.store.Delete(ctx, sessionKey(session.token))
	if err == nil && !taken {
		return rotationError(ErrNoSession)
	}

	return err
}

package orbel

// SessionOf is a session of the token, for the tests of the package.
func SessionOf(token string) *Session {
	return &Session{token: token}
}

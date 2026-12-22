// Package failure holds the errors of a business rule, which know nothing of HTTP: the domain layer returns them, and
// the API answers them.
package failure

// Refused is the error of a rule that refuses an operation: failure.Refused("The user is already deactivated.").
// The API answers it with 409 and this message as the detail.
type Refused string

func (e Refused) Error() string {
	return string(e)
}

// NotFound is the error of something that does not exist: failure.NotFound("No user has this email.").
// The API answers it with 404 and this message as the detail.
type NotFound string

func (e NotFound) Error() string {
	return string(e)
}

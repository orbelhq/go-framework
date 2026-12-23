// Package domain holds the refusals of a business rule. A rule returns one without knowing HTTP: the API answers 409 to
// Refused, 404 to NotFound, and 422 to a TakenError, with the message.
//
//	func (u *User) Deactivate() error {
//		if !u.Active {
//			return domain.Refused("The user is already inactive.")
//		}
//
//		u.Active = false
//
//		return nil
//	}
package domain

import "fmt"

// RefusedError is the error of a business rule that refuses what is asked, in the state of what is stored.
type RefusedError struct {
	Message string
	// Cause is the error that made the refusal, for the log; nil when the rule itself refuses.
	Cause error
}

// Refused is a refusal with a message for the client.
func Refused(message string) error {
	return &RefusedError{Message: message}
}

func (e *RefusedError) Error() string { return e.Message }

// Unwrap is the cause of the refusal.
func (e *RefusedError) Unwrap() error { return e.Cause }

// NotFoundError is the error of a rule that needs what does not exist.
type NotFoundError struct {
	Message string
}

// NotFound is the absence of what a rule needs, with a message for the client.
func NotFound(message string) error {
	return &NotFoundError{Message: message}
}

func (e *NotFoundError) Error() string { return e.Message }

// TakenError is the error of a value that another row holds, in a field that no two rows share.
type TakenError struct {
	// Field is the name of the field in the input: email.
	Field string
}

// Taken is a value that another row holds in the field.
func Taken(field string) error {
	return &TakenError{Field: field}
}

func (e *TakenError) Error() string { return fmt.Sprintf("The %s field is already taken.", e.Field) }

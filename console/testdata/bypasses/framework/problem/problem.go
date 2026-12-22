// Package problem stands for the package of the HTTP errors of the core.
package problem

// Error is an HTTP error.
type Error struct{}

func (*Error) Error() string {
	return "409 Conflict"
}

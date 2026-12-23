package orbel_test

import (
	"fmt"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/failure"
	"github.com/orbelhq/go-framework/orbeltest"
	"github.com/orbelhq/go-framework/problem"
	"github.com/orbelhq/go-framework/store"
)

// errDeactivated is the refusal of a business rule.
const errDeactivated = failure.Refused("The user is already deactivated.")

// failures is an API whose routes fail as a business rule does, one with a stored row too, and the last one also as
// an HTTP error.
var failures = versioned(func(r *orbel.Router, _ *orbel.App) {
	orbel.Post(r, "/users/{id}/deactivate", func(*orbel.Request, orbel.None) (any, error) {
		return nil, fmt.Errorf("deactivate user 7: %w", errDeactivated)
	}).MCP()
	orbel.Get(r, "/users/by-email", func(*orbel.Request, orbel.None) (any, error) {
		return nil, fmt.Errorf("find the user by email: %w", failure.NotFound("No user has this email."))
	})
	orbel.Delete(r, "/users/{id}", func(*orbel.Request, orbel.None) (any, error) {
		return nil, fmt.Errorf("%w: %w", errDeactivated, store.ErrConflict)
	})
	orbel.Get(r, "/users/teapot", func(*orbel.Request, orbel.None) (any, error) {
		return nil, fmt.Errorf("%w: %w", problem.New(418, "I am a teapot."), errDeactivated)
	})
})

func TestTheFailureOfABusinessRuleAnswersWithItsMessage(t *testing.T) {
	client := orbeltest.New(t, failures)

	want(t, client.Post("/v1/users/7/deactivate", nil), 409, body("title", "Conflict"),
		body("detail", "The user is already deactivated."))
	want(t, client.Get("/v1/users/by-email"), 404, body("detail", "No user has this email."))
	want(t, client.Delete("/v1/users/7"), 409, body("detail", "The user is already deactivated."))
	want(t, client.Get("/v1/users/teapot"), 418, body("detail", "I am a teapot."))
}

func TestARefusedToolCallIsAnErrorWithItsDetail(t *testing.T) {
	want(t, callTool(orbeltest.New(t, failures), "post_v1_users_id_deactivate", orbel.JSON{"id": 7}), 0,
		body("result.isError", true), body("result.structuredContent.status", 409),
		body("result.structuredContent.detail", "The user is already deactivated."))
}

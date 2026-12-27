// Package posts is a domain that calls another one.
package posts

import (
	"net/http"

	"shop/internal/users"
)

// Client calls another API, and a file of queries of the users.
type Client struct {
	http   http.Client
	search *users.Search // want: leads to the tables of users: call its service instead
	users  *users.Service
}

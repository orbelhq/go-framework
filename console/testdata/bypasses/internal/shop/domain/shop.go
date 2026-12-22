// Package domain is the domain layer of shop, which refuses with an HTTP error.
package domain

import "github.com/orbelhq/go-framework/problem"

// ErrSoldOut is a refusal written as an HTTP error.
var ErrSoldOut error = &problem.Error{}

// Package domain is the domain of a domain in layers.
package domain

// Order is an entity.
type Order struct{ ID int }

// Clock is an interface that no adapter implements, and Any one that all do.
type (
	Clock interface{ Now() int }
	Any   interface{}
)

// Orders is a port.
type Orders interface{ Find(id int) Order }

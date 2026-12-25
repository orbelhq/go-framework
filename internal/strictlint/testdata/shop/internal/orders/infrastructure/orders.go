// Package infrastructure keeps the orders.
package infrastructure

import (
	"github.com/orbelhq/go-framework/v2/store"

	"shop/internal/orders/domain"
)

// Orders is the adapter.
type Orders struct{ storage *store.Storage }

// NewOrders keeps the orders there.
func NewOrders(storage *store.Storage) *Orders { return &Orders{storage: storage} }

// NewPort gives the adapter as the port.
func NewPort(storage *store.Storage) domain.Orders { return NewOrders(storage) }

// TryOrders may fail.
func TryOrders(storage *store.Storage) (*Orders, error) { return NewOrders(storage), nil }

// Hidden gives the adapter without its type.
func Hidden(storage *store.Storage) any { return NewOrders(storage) }

// Find is an order.
func (o *Orders) Find(id int) domain.Order { return domain.Order{ID: id} }

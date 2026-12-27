// Package application holds the use cases.
package application

import "shop/internal/orders/domain"

// Show shows an order.
type Show struct{ orders domain.Orders }

// NewShow shows the orders kept there.
func NewShow(orders domain.Orders) *Show { return &Show{orders: orders} }

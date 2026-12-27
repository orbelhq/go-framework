// Package interfaces answers the routes of the orders.
package interfaces

import (
	orbel "github.com/orbelhq/go-framework/v3"

	"shop/internal/orders/application"
	"shop/internal/orders/domain"
	"shop/internal/orders/infrastructure"
)

// UseCases are what the routes call.
type UseCases struct {
	Show   *application.Show
	Orders domain.Orders // want: call a use case, which uses this port
	Clock  domain.Clock
	Find   func(id int) domain.Order
}

// Routes are the routes.
func Routes(UseCases) orbel.Routes { return nil }

// Direct takes a port.
func Direct(domain.Orders) {} // want: call a use case, which uses this port

// Opens takes the application.
func Opens(app *orbel.App) { // want: app gives the tables
	_ = app.Uploads() // want: gives the tables
}

// The rule of the imports refuses it.
var _ = infrastructure.NewOrders

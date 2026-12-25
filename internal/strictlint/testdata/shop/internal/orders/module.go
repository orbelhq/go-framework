// Package orders binds the layers of the orders.
package orders

import (
	orbel "github.com/orbelhq/go-framework/v2"

	"shop/internal/orders/application"
	"shop/internal/orders/http"
	"shop/internal/orders/infrastructure"
)

// Module binds the adapter to the use case, then takes each way around.
func Module(app *orbel.App) orbel.Routes {
	orders := infrastructure.NewOrders(app.Storage())
	port := infrastructure.NewPort(app.Storage())
	same := []*infrastructure.Orders{orders}

	http.Direct(orders)                                          // want: never to what answers HTTP
	http.Direct(port)                                            // want: never to what answers HTTP
	_ = http.UseCases{Orders: orders}                            // want: never to what answers HTTP
	_ = http.UseCases{nil, (orders), nil, nil}                   // want: never to what answers HTTP
	_ = http.UseCases{Find: orders.Find}                         // want: calls none of its methods
	_ = func() any { return orders.Find(1) }                     // want: calls none of its methods
	_ = func() any { return orders }                             // want: this other type would hide
	_ = []any{orders}                                            // want: this other type would hide
	_ = struct{ any }{port}                                      // want: this other type would hide
	_ = infrastructure.Hidden(app.Storage())                     // want: gives the adapter, under its own type
	func(any) {}(orders)                                         // want: this other type would hide
	func(any, error) {}(infrastructure.TryOrders(app.Storage())) // want: another type would hide here

	return routes(app, same[0])
}

func routes(app *orbel.App, orders *infrastructure.Orders) orbel.Routes {
	_ = hide(orders) // want: this other type would hide

	return http.Routes(http.UseCases{Show: application.NewShow(orders)})
}

func hide(value any) any { return value }

func tried(app *orbel.App) (*infrastructure.Orders, error) {
	return infrastructure.TryOrders(app.Storage())
}

func tables(app *orbel.App) (any, error) {
	return infrastructure.TryOrders(app.Storage()) // want: another type would hide here
}

func again(app *orbel.App) any {
	orders, err := tried(app)
	orders, err = tried(app)

	var (
		first, _          = tried(app)
		second, wrong any = tried(app) // want: another type would hide here
	)

	second, _ = tried(app) // want: another type would hide here

	return []any{first == orders, err, second, wrong}
}

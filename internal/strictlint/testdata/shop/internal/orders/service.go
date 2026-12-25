package orders

import (
	"github.com/orbelhq/go-framework/v2/store"

	"shop/internal/orders/infrastructure"
)

// Service is what the other domains call.
type Service struct{ orders *infrastructure.Orders }

// NewService keeps the orders in the storage.
func NewService(storage *store.Storage) *Service {
	return &Service{orders: infrastructure.NewOrders(storage)}
}

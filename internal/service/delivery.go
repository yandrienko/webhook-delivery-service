package service

import (
	"context"
	"strings"

	"github.com/yandrienko/webhook-delivery-service/internal/domain"
	"github.com/yandrienko/webhook-delivery-service/internal/repository"
)

var _ DeliveryService = (*deliveryService)(nil)

type deliveryService struct {
	store repository.Store
}

// NewDeliveryService creates a delivery query service.
func NewDeliveryService(store repository.Store) DeliveryService {
	return &deliveryService{store: store}
}

func (s *deliveryService) Get(ctx context.Context, id string) (*domain.DeliveryDetails, error) {
	if strings.TrimSpace(id) == "" {
		validation := newValidationError()
		validation.Add("id", "must not be empty")
		return nil, validation
	}
	return s.store.GetDelivery(ctx, id)
}

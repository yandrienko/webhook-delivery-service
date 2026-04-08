package service

import (
	"context"
	"encoding/json"

	"github.com/yandrienko/webhook-delivery-service/internal/domain"
)

// WebhookService manages webhook registrations.
type WebhookService interface {
	Register(ctx context.Context, req RegisterWebhookRequest) (*domain.Webhook, error)
	List(ctx context.Context) ([]*domain.Webhook, error)
	Get(ctx context.Context, id string) (*domain.Webhook, error)
}

// EventService manages internal event ingest and lookup.
type EventService interface {
	Ingest(ctx context.Context, req IngestEventRequest) (*domain.IngestResult, error)
	Get(ctx context.Context, id string) (*domain.Event, error)
	ListDeliveries(ctx context.Context, eventID string) ([]*domain.Delivery, error)
}

// DeliveryService provides delivery debug views.
type DeliveryService interface {
	Get(ctx context.Context, id string) (*domain.DeliveryDetails, error)
}

// RegisterWebhookRequest is the API-independent webhook create request.
type RegisterWebhookRequest struct {
	URL        string
	EventTypes []string
	Secret     string
	Enabled    bool
}

// IngestEventRequest is the API-independent internal event request.
type IngestEventRequest struct {
	Source        string
	SourceEventID string
	EventType     string
	Payload       json.RawMessage
}

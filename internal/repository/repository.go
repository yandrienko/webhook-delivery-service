package repository

import (
	"context"
	"errors"
	"time"

	"github.com/yandrienko/webhook-delivery-service/internal/domain"
)

// ErrNotFound indicates that a requested record does not exist.
var ErrNotFound = errors.New("repository: not found")

// Store is the durable source of truth for webhooks, events and deliveries.
type Store interface {
	Ping(ctx context.Context) error

	CreateWebhook(ctx context.Context, params CreateWebhookParams) (*domain.Webhook, error)
	ListWebhooks(ctx context.Context) ([]*domain.Webhook, error)
	GetWebhook(ctx context.Context, id string) (*domain.Webhook, error)

	IngestEvent(ctx context.Context, params IngestEventParams) (*domain.IngestResult, error)
	GetEvent(ctx context.Context, id string) (*domain.Event, error)

	ListDeliveriesByEvent(ctx context.Context, eventID string) ([]*domain.Delivery, error)
	GetDelivery(ctx context.Context, id string) (*domain.DeliveryDetails, error)

	ClaimReadyDeliveries(ctx context.Context, limit int, leaseOwner string, leaseTTL time.Duration) ([]*domain.ClaimedDelivery, error)
	FinishDeliveryAttempt(ctx context.Context, params FinishDeliveryAttemptParams) error
	RecoverExpiredLeases(ctx context.Context, limit int) (int64, error)

	CountReadyDeliveries(ctx context.Context) (int64, error)
	CountInflightDeliveries(ctx context.Context) (int64, error)
}

// CreateWebhookParams is the repository input for a new webhook.
type CreateWebhookParams struct {
	ID         string
	URL        string
	Secret     string
	Enabled    bool
	EventTypes []string
}

// IngestEventParams captures the canonical payload and fanout settings.
type IngestEventParams struct {
	ID            string
	Source        string
	SourceEventID string
	EventType     string
	PayloadBody   []byte
	MaxAttempts   int
}

// FinishDeliveryAttemptParams persists an HTTP attempt and resulting state transition.
type FinishDeliveryAttemptParams struct {
	DeliveryID       string
	AttemptNo        int
	Outcome          string
	HTTPStatus       *int
	ErrorText        *string
	ResponseExcerpt  string
	Duration         time.Duration
	StartedAt        time.Time
	FinishedAt       time.Time
	FinalStatus      domain.DeliveryStatus
	NextAttemptAt    *time.Time
	AttemptCount     int
	DeliveredAt      *time.Time
	ClearLastError   bool
	ClearHTTPStatus  bool
	LeaseOwner       string
	ExpectedStatuses []domain.DeliveryStatus
}

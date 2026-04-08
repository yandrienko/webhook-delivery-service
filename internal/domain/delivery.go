package domain

import "time"

// DeliveryStatus captures the lifecycle of a webhook delivery.
type DeliveryStatus string

const (
	DeliveryStatusPending    DeliveryStatus = "pending"
	DeliveryStatusRetryable  DeliveryStatus = "retryable"
	DeliveryStatusProcessing DeliveryStatus = "processing"
	DeliveryStatusDelivered  DeliveryStatus = "delivered"
	DeliveryStatusDead       DeliveryStatus = "dead"
)

// Delivery stores one logical delivery for one event/webhook pair.
type Delivery struct {
	ID             string
	EventID        string
	WebhookID      string
	Status         DeliveryStatus
	AttemptCount   int
	MaxAttempts    int
	NextAttemptAt  *time.Time
	LeaseOwner     *string
	LeaseExpiresAt *time.Time
	LastHTTPStatus *int
	LastError      *string
	DeliveredAt    *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// DeliveryAttempt captures a historical HTTP attempt.
type DeliveryAttempt struct {
	ID              string
	DeliveryID      string
	AttemptNo       int
	Outcome         string
	HTTPStatus      *int
	ErrorText       *string
	DurationMS      int64
	ResponseExcerpt string
	StartedAt       time.Time
	FinishedAt      time.Time
}

// DeliveryDetails is the debug view for a single delivery.
type DeliveryDetails struct {
	Delivery *Delivery
	Event    *Event
	Webhook  *Webhook
	Attempts []*DeliveryAttempt
}

// ClaimedDelivery holds all data needed to execute one delivery attempt.
type ClaimedDelivery struct {
	DeliveryID     string
	EventID        string
	WebhookID      string
	WebhookURL     string
	WebhookSecret  string
	EventType      string
	PayloadBody    []byte
	AttemptCount   int
	MaxAttempts    int
	LeaseOwner     string
	LeaseExpiresAt time.Time
}

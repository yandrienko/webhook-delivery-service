package deliveries

import (
	"encoding/json"
	"time"
)

type deliveryAttemptResponse struct {
	ID              string    `json:"id"`
	DeliveryID      string    `json:"delivery_id"`
	AttemptNo       int       `json:"attempt_no"`
	Outcome         string    `json:"outcome"`
	HTTPStatus      *int      `json:"http_status,omitempty"`
	ErrorText       *string   `json:"error_text,omitempty"`
	DurationMS      int64     `json:"duration_ms"`
	ResponseExcerpt string    `json:"response_excerpt,omitempty"`
	StartedAt       time.Time `json:"started_at"`
	FinishedAt      time.Time `json:"finished_at"`
}

type deliveryDetailsResponse struct {
	ID             string                    `json:"id"`
	EventID        string                    `json:"event_id"`
	WebhookID      string                    `json:"webhook_id"`
	Status         string                    `json:"status"`
	AttemptCount   int                       `json:"attempt_count"`
	MaxAttempts    int                       `json:"max_attempts"`
	NextAttemptAt  *time.Time                `json:"next_attempt_at,omitempty"`
	LeaseOwner     *string                   `json:"lease_owner,omitempty"`
	LeaseExpiresAt *time.Time                `json:"lease_expires_at,omitempty"`
	LastHTTPStatus *int                      `json:"last_http_status,omitempty"`
	LastError      *string                   `json:"last_error,omitempty"`
	DeliveredAt    *time.Time                `json:"delivered_at,omitempty"`
	CreatedAt      time.Time                 `json:"created_at"`
	UpdatedAt      time.Time                 `json:"updated_at"`
	Event          deliveryDetailsEvent      `json:"event"`
	Webhook        deliveryDetailsWebhook    `json:"webhook"`
	Attempts       []deliveryAttemptResponse `json:"attempts"`
}

type deliveryDetailsEvent struct {
	ID            string          `json:"id"`
	Source        string          `json:"source"`
	SourceEventID string          `json:"source_event_id"`
	EventType     string          `json:"event_type"`
	Payload       json.RawMessage `json:"payload"`
	CreatedAt     time.Time       `json:"created_at"`
}

type deliveryDetailsWebhook struct {
	ID         string    `json:"id"`
	URL        string    `json:"url"`
	EventTypes []string  `json:"event_types"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"created_at"`
	UpdatedAt  time.Time `json:"updated_at"`
}

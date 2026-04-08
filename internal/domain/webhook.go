package domain

import "time"

// Webhook is a customer-defined subscription target.
type Webhook struct {
	ID         string
	URL        string
	Secret     string
	Enabled    bool
	EventTypes []string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

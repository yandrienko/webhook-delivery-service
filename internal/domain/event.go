package domain

import "time"

// Event is an internal event accepted by the delivery service.
type Event struct {
	ID            string
	Source        string
	SourceEventID string
	EventType     string
	PayloadBody   []byte
	CreatedAt     time.Time
}

// IngestResult describes the result of an idempotent ingest operation.
type IngestResult struct {
	Event      *Event
	Created    bool
	FanoutSize int
}

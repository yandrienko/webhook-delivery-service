package service

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"github.com/yandrienko/webhook-delivery-service/internal/domain"
	"github.com/yandrienko/webhook-delivery-service/internal/repository"
)

var _ EventService = (*eventService)(nil)

type eventService struct {
	store       repository.Store
	maxAttempts int
	metrics     *Metrics
}

// NewEventService creates an event service.
func NewEventService(store repository.Store, maxAttempts int, metrics *Metrics) EventService {
	return &eventService{
		store:       store,
		maxAttempts: maxAttempts,
		metrics:     metrics,
	}
}

func (s *eventService) Ingest(ctx context.Context, req IngestEventRequest) (*domain.IngestResult, error) {
	validation := newValidationError()

	source := strings.TrimSpace(req.Source)
	sourceEventID := strings.TrimSpace(req.SourceEventID)
	eventType := strings.TrimSpace(req.EventType)

	if source == "" {
		validation.Add("source", "must not be empty")
	}
	if sourceEventID == "" {
		validation.Add("source_event_id", "must not be empty")
	}
	if eventType == "" {
		validation.Add("event_type", "must not be empty")
	}
	if len(req.Payload) == 0 {
		validation.Add("payload", "must not be empty")
	}

	var canonical bytes.Buffer
	if len(req.Payload) > 0 {
		if !json.Valid(req.Payload) {
			validation.Add("payload", "must be valid JSON")
		} else if err := json.Compact(&canonical, req.Payload); err != nil {
			validation.Add("payload", "must be valid JSON")
		}
	}

	if validation.HasAny() {
		return nil, validation
	}

	result, err := s.store.IngestEvent(ctx, repository.IngestEventParams{
		ID:            uuid.NewString(),
		Source:        source,
		SourceEventID: sourceEventID,
		EventType:     eventType,
		PayloadBody:   canonical.Bytes(),
		MaxAttempts:   s.maxAttempts,
	})
	if err != nil {
		return nil, err
	}

	if result.Created {
		s.metrics.EventsAccepted.Inc()
	} else {
		s.metrics.EventsDeduplicated.Inc()
	}

	return result, nil
}

func (s *eventService) Get(ctx context.Context, id string) (*domain.Event, error) {
	if strings.TrimSpace(id) == "" {
		validation := newValidationError()
		validation.Add("id", "must not be empty")
		return nil, validation
	}
	return s.store.GetEvent(ctx, id)
}

func (s *eventService) ListDeliveries(ctx context.Context, eventID string) ([]*domain.Delivery, error) {
	if strings.TrimSpace(eventID) == "" {
		validation := newValidationError()
		validation.Add("event_id", "must not be empty")
		return nil, validation
	}

	if _, err := s.store.GetEvent(ctx, eventID); err != nil {
		return nil, err
	}
	return s.store.ListDeliveriesByEvent(ctx, eventID)
}

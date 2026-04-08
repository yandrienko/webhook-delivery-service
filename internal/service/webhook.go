package service

import (
	"context"
	"net/url"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/yandrienko/webhook-delivery-service/internal/domain"
	"github.com/yandrienko/webhook-delivery-service/internal/repository"
)

var _ WebhookService = (*webhookService)(nil)

type webhookService struct {
	store repository.Store
}

// NewWebhookService creates a webhook service.
func NewWebhookService(store repository.Store) WebhookService {
	return &webhookService{store: store}
}

func (s *webhookService) Register(ctx context.Context, req RegisterWebhookRequest) (*domain.Webhook, error) {
	validation := newValidationError()

	parsedURL, err := url.ParseRequestURI(strings.TrimSpace(req.URL))
	if err != nil || parsedURL == nil || (parsedURL.Scheme != "http" && parsedURL.Scheme != "https") {
		validation.Add("url", "must be a valid http or https URL")
	}

	if strings.TrimSpace(req.Secret) == "" {
		validation.Add("secret", "must not be empty")
	}

	eventTypes := normalizeEventTypes(req.EventTypes)
	if len(eventTypes) == 0 {
		validation.Add("event_types", "must contain at least one event type")
	}
	slices.Sort(eventTypes)

	if validation.HasAny() {
		return nil, validation
	}

	return s.store.CreateWebhook(ctx, repository.CreateWebhookParams{
		ID:         uuid.NewString(),
		URL:        strings.TrimSpace(req.URL),
		Secret:     req.Secret,
		Enabled:    req.Enabled,
		EventTypes: eventTypes,
	})
}

func (s *webhookService) List(ctx context.Context) ([]*domain.Webhook, error) {
	return s.store.ListWebhooks(ctx)
}

func (s *webhookService) Get(ctx context.Context, id string) (*domain.Webhook, error) {
	if strings.TrimSpace(id) == "" {
		validation := newValidationError()
		validation.Add("id", "must not be empty")
		return nil, validation
	}
	return s.store.GetWebhook(ctx, id)
}

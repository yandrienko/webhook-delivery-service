package service

import (
	"context"
	"sync"
	"time"

	"github.com/yandrienko/webhook-delivery-service/internal/domain"
	"github.com/yandrienko/webhook-delivery-service/internal/repository"
)

type fakeStore struct {
	mu sync.Mutex

	createWebhookParams repository.CreateWebhookParams
	createdWebhook      *domain.Webhook
	createWebhookErr    error

	ingestEventParams repository.IngestEventParams
	ingestResult      *domain.IngestResult
	ingestEventErr    error

	getEventResult *domain.Event
	getEventErr    error

	listDeliveriesResult []*domain.Delivery
	listDeliveriesErr    error

	getDeliveryResult *domain.DeliveryDetails
	getDeliveryErr    error

	finishParams []repository.FinishDeliveryAttemptParams
	finishErr    error
}

func (f *fakeStore) Ping(ctx context.Context) error {
	return nil
}

func (f *fakeStore) CreateWebhook(ctx context.Context, params repository.CreateWebhookParams) (*domain.Webhook, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.createWebhookParams = params
	if f.createWebhookErr != nil {
		return nil, f.createWebhookErr
	}
	if f.createdWebhook != nil {
		return f.createdWebhook, nil
	}
	return &domain.Webhook{
		ID:         params.ID,
		URL:        params.URL,
		Secret:     params.Secret,
		Enabled:    params.Enabled,
		EventTypes: append([]string(nil), params.EventTypes...),
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}, nil
}

func (f *fakeStore) ListWebhooks(ctx context.Context) ([]*domain.Webhook, error) {
	return nil, nil
}

func (f *fakeStore) GetWebhook(ctx context.Context, id string) (*domain.Webhook, error) {
	return nil, repository.ErrNotFound
}

func (f *fakeStore) IngestEvent(ctx context.Context, params repository.IngestEventParams) (*domain.IngestResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.ingestEventParams = params
	if f.ingestEventErr != nil {
		return nil, f.ingestEventErr
	}
	if f.ingestResult != nil {
		return f.ingestResult, nil
	}
	return &domain.IngestResult{
		Event: &domain.Event{
			ID:            params.ID,
			Source:        params.Source,
			SourceEventID: params.SourceEventID,
			EventType:     params.EventType,
			PayloadBody:   append([]byte(nil), params.PayloadBody...),
			CreatedAt:     time.Now().UTC(),
		},
		Created:    true,
		FanoutSize: 0,
	}, nil
}

func (f *fakeStore) GetEvent(ctx context.Context, id string) (*domain.Event, error) {
	if f.getEventErr != nil {
		return nil, f.getEventErr
	}
	if f.getEventResult != nil {
		return f.getEventResult, nil
	}
	return &domain.Event{ID: id}, nil
}

func (f *fakeStore) ListDeliveriesByEvent(ctx context.Context, eventID string) ([]*domain.Delivery, error) {
	return f.listDeliveriesResult, f.listDeliveriesErr
}

func (f *fakeStore) GetDelivery(ctx context.Context, id string) (*domain.DeliveryDetails, error) {
	return f.getDeliveryResult, f.getDeliveryErr
}

func (f *fakeStore) ClaimReadyDeliveries(ctx context.Context, limit int, leaseOwner string, leaseTTL time.Duration) ([]*domain.ClaimedDelivery, error) {
	return nil, nil
}

func (f *fakeStore) FinishDeliveryAttempt(ctx context.Context, params repository.FinishDeliveryAttemptParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.finishParams = append(f.finishParams, params)
	return f.finishErr
}

func (f *fakeStore) RecoverExpiredLeases(ctx context.Context, limit int) (int64, error) {
	return 0, nil
}

func (f *fakeStore) CountReadyDeliveries(ctx context.Context) (int64, error) {
	return 0, nil
}

func (f *fakeStore) CountInflightDeliveries(ctx context.Context) (int64, error) {
	return 0, nil
}

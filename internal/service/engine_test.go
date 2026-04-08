package service

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/yandrienko/webhook-delivery-service/internal/domain"
)

func TestDeliveryEngineHandleDeliverySuccess(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "order.created", r.Header.Get("X-Webhook-Event"))
		require.Equal(t, "delivery-1", r.Header.Get("X-Webhook-Delivery"))
		require.NotEmpty(t, r.Header.Get("X-Hub-Signature-256"))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`ok`))
	}))
	defer server.Close()

	store := &fakeStore{}
	engine := newTestEngine(store)

	engine.handleDelivery(t.Context(), 1, &domain.ClaimedDelivery{
		DeliveryID:    "delivery-1",
		EventID:       "event-1",
		WebhookID:     "webhook-1",
		WebhookURL:    server.URL,
		WebhookSecret: "secret",
		EventType:     "order.created",
		PayloadBody:   []byte(`{"hello":"world"}`),
		MaxAttempts:   5,
		LeaseOwner:    engine.leaseOwner,
	})

	require.Len(t, store.finishParams, 1)
	require.Equal(t, "success", store.finishParams[0].Outcome)
	require.Equal(t, domain.DeliveryStatusDelivered, store.finishParams[0].FinalStatus)
	require.NotNil(t, store.finishParams[0].DeliveredAt)
}

func TestDeliveryEngineHandleDeliveryRetriesOn500(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer server.Close()

	store := &fakeStore{}
	engine := newTestEngine(store)

	engine.handleDelivery(t.Context(), 1, &domain.ClaimedDelivery{
		DeliveryID:    "delivery-1",
		EventID:       "event-1",
		WebhookID:     "webhook-1",
		WebhookURL:    server.URL,
		WebhookSecret: "secret",
		EventType:     "order.created",
		PayloadBody:   []byte(`{"hello":"world"}`),
		MaxAttempts:   5,
		LeaseOwner:    engine.leaseOwner,
	})

	require.Len(t, store.finishParams, 1)
	require.Equal(t, "retryable", store.finishParams[0].Outcome)
	require.Equal(t, domain.DeliveryStatusRetryable, store.finishParams[0].FinalStatus)
	require.Equal(t, 500, *store.finishParams[0].HTTPStatus)
	require.NotNil(t, store.finishParams[0].NextAttemptAt)
}

func TestDeliveryEngineHandleDeliveryMarksDeadOn410(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "gone", http.StatusGone)
	}))
	defer server.Close()

	store := &fakeStore{}
	engine := newTestEngine(store)

	engine.handleDelivery(t.Context(), 1, &domain.ClaimedDelivery{
		DeliveryID:    "delivery-1",
		EventID:       "event-1",
		WebhookID:     "webhook-1",
		WebhookURL:    server.URL,
		WebhookSecret: "secret",
		EventType:     "order.created",
		PayloadBody:   []byte(`{"hello":"world"}`),
		MaxAttempts:   5,
		LeaseOwner:    engine.leaseOwner,
	})

	require.Len(t, store.finishParams, 1)
	require.Equal(t, "dead", store.finishParams[0].Outcome)
	require.Equal(t, domain.DeliveryStatusDead, store.finishParams[0].FinalStatus)
	require.Equal(t, 410, *store.finishParams[0].HTTPStatus)
}

func TestDeliveryEngineHandleDeliveryRetriesOnTimeout(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(50 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	store := &fakeStore{}
	engine := newTestEngine(store)
	engine.config.RequestTimeout = 10 * time.Millisecond

	engine.handleDelivery(t.Context(), 1, &domain.ClaimedDelivery{
		DeliveryID:    "delivery-1",
		EventID:       "event-1",
		WebhookID:     "webhook-1",
		WebhookURL:    server.URL,
		WebhookSecret: "secret",
		EventType:     "order.created",
		PayloadBody:   []byte(`{"hello":"world"}`),
		MaxAttempts:   5,
		LeaseOwner:    engine.leaseOwner,
	})

	require.Len(t, store.finishParams, 1)
	require.Equal(t, "retryable", store.finishParams[0].Outcome)
	require.Equal(t, domain.DeliveryStatusRetryable, store.finishParams[0].FinalStatus)
	require.Nil(t, store.finishParams[0].HTTPStatus)
	require.NotNil(t, store.finishParams[0].ErrorText)
}

func newTestEngine(store *fakeStore) *DeliveryEngine {
	metrics := NewMetrics(func() float64 { return 0 }, func() float64 { return 0 })
	return NewDeliveryEngine(store, testLogger(), metrics, DeliveryEngineConfig{
		Workers:              1,
		QueueCapacity:        1,
		MaxClaimBatch:        1,
		PollInterval:         time.Second,
		RecoveryInterval:     time.Second,
		LeaseTTL:             time.Second,
		RequestTimeout:       time.Second,
		BaseBackoff:          time.Second,
		MaxBackoff:           10 * time.Second,
		JitterFraction:       0,
		ResponseExcerptBytes: 1024,
		UserAgent:            "test-agent",
		HTTPMaxIdleConns:     10,
		HTTPMaxConnsPerHost:  10,
	})
}

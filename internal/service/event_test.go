package service

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/require"

	"github.com/yandrienko/webhook-delivery-service/internal/domain"
)

func TestEventServiceIngestCompactsPayloadAndIncrementsAcceptedMetric(t *testing.T) {
	t.Parallel()

	store := &fakeStore{
		ingestResult: &domain.IngestResult{
			Event: &domain.Event{
				ID:            "evt-1",
				Source:        "billing",
				SourceEventID: "src-1",
				EventType:     "order.created",
				PayloadBody:   []byte(`{"b":[2,3],"a":1}`),
			},
			Created:    true,
			FanoutSize: 3,
		},
	}
	metrics := NewMetrics(func() float64 { return 0 }, func() float64 { return 0 })
	svc := NewEventService(store, 8, metrics)

	result, err := svc.Ingest(t.Context(), IngestEventRequest{
		Source:        "billing",
		SourceEventID: "src-1",
		EventType:     "order.created",
		Payload:       []byte("{\n  \"b\": [2, 3],\n  \"a\": 1\n}"),
	})
	require.NoError(t, err)
	require.True(t, result.Created)
	require.Equal(t, []byte(`{"b":[2,3],"a":1}`), store.ingestEventParams.PayloadBody)
	require.Equal(t, float64(1), testutil.ToFloat64(metrics.EventsAccepted))
	require.Equal(t, float64(0), testutil.ToFloat64(metrics.EventsDeduplicated))
}

func TestEventServiceIngestRejectsInvalidJSON(t *testing.T) {
	t.Parallel()

	store := &fakeStore{}
	metrics := NewMetrics(func() float64 { return 0 }, func() float64 { return 0 })
	svc := NewEventService(store, 8, metrics)

	_, err := svc.Ingest(t.Context(), IngestEventRequest{
		Source:        "billing",
		SourceEventID: "src-1",
		EventType:     "order.created",
		Payload:       []byte("{"),
	})
	require.Error(t, err)

	validationErr, ok := err.(*ValidationError)
	require.True(t, ok)
	require.Contains(t, validationErr.Fields, "payload")
}

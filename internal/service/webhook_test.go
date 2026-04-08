package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestWebhookServiceRegisterNormalizesEventTypes(t *testing.T) {
	t.Parallel()

	store := &fakeStore{}
	svc := NewWebhookService(store)

	webhook, err := svc.Register(t.Context(), RegisterWebhookRequest{
		URL:        "https://example.com/hook",
		EventTypes: []string{" order.created ", "order.created", "invoice.paid"},
		Secret:     "secret",
		Enabled:    true,
	})
	require.NoError(t, err)
	require.NotNil(t, webhook)

	require.Equal(t, []string{"invoice.paid", "order.created"}, store.createWebhookParams.EventTypes)
}

func TestWebhookServiceRegisterRejectsInvalidURL(t *testing.T) {
	t.Parallel()

	store := &fakeStore{}
	svc := NewWebhookService(store)

	_, err := svc.Register(t.Context(), RegisterWebhookRequest{
		URL:        "ftp://example.com/hook",
		EventTypes: []string{"order.created"},
		Secret:     "secret",
		Enabled:    true,
	})
	require.Error(t, err)

	validationErr, ok := err.(*ValidationError)
	require.True(t, ok)
	require.Contains(t, validationErr.Fields, "url")
}

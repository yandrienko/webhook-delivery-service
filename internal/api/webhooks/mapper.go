package webhooks

import "github.com/yandrienko/webhook-delivery-service/internal/domain"

func toWebhookResponse(webhook *domain.Webhook) webhookResponse {
	return webhookResponse{
		ID:         webhook.ID,
		URL:        webhook.URL,
		EventTypes: append([]string(nil), webhook.EventTypes...),
		Enabled:    webhook.Enabled,
		CreatedAt:  webhook.CreatedAt,
		UpdatedAt:  webhook.UpdatedAt,
	}
}

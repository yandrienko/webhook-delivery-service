package deliveries

import "github.com/yandrienko/webhook-delivery-service/internal/domain"

func toDeliveryDetailsResponse(details *domain.DeliveryDetails) deliveryDetailsResponse {
	attempts := make([]deliveryAttemptResponse, 0, len(details.Attempts))
	for _, attempt := range details.Attempts {
		attempts = append(attempts, deliveryAttemptResponse{
			ID:              attempt.ID,
			DeliveryID:      attempt.DeliveryID,
			AttemptNo:       attempt.AttemptNo,
			Outcome:         attempt.Outcome,
			HTTPStatus:      attempt.HTTPStatus,
			ErrorText:       attempt.ErrorText,
			DurationMS:      attempt.DurationMS,
			ResponseExcerpt: attempt.ResponseExcerpt,
			StartedAt:       attempt.StartedAt,
			FinishedAt:      attempt.FinishedAt,
		})
	}

	return deliveryDetailsResponse{
		ID:             details.Delivery.ID,
		EventID:        details.Delivery.EventID,
		WebhookID:      details.Delivery.WebhookID,
		Status:         string(details.Delivery.Status),
		AttemptCount:   details.Delivery.AttemptCount,
		MaxAttempts:    details.Delivery.MaxAttempts,
		NextAttemptAt:  details.Delivery.NextAttemptAt,
		LeaseOwner:     details.Delivery.LeaseOwner,
		LeaseExpiresAt: details.Delivery.LeaseExpiresAt,
		LastHTTPStatus: details.Delivery.LastHTTPStatus,
		LastError:      details.Delivery.LastError,
		DeliveredAt:    details.Delivery.DeliveredAt,
		CreatedAt:      details.Delivery.CreatedAt,
		UpdatedAt:      details.Delivery.UpdatedAt,
		Event: deliveryDetailsEvent{
			ID:            details.Event.ID,
			Source:        details.Event.Source,
			SourceEventID: details.Event.SourceEventID,
			EventType:     details.Event.EventType,
			Payload:       append([]byte(nil), details.Event.PayloadBody...),
			CreatedAt:     details.Event.CreatedAt,
		},
		Webhook: deliveryDetailsWebhook{
			ID:         details.Webhook.ID,
			URL:        details.Webhook.URL,
			EventTypes: append([]string(nil), details.Webhook.EventTypes...),
			Enabled:    details.Webhook.Enabled,
			CreatedAt:  details.Webhook.CreatedAt,
			UpdatedAt:  details.Webhook.UpdatedAt,
		},
		Attempts: attempts,
	}
}

package events

import "github.com/yandrienko/webhook-delivery-service/internal/domain"

func toEventResponse(event *domain.Event) eventResponse {
	return eventResponse{
		ID:            event.ID,
		Source:        event.Source,
		SourceEventID: event.SourceEventID,
		EventType:     event.EventType,
		Payload:       append([]byte(nil), event.PayloadBody...),
		CreatedAt:     event.CreatedAt,
	}
}

func toDeliveryResponse(delivery *domain.Delivery) deliveryResponse {
	return deliveryResponse{
		ID:             delivery.ID,
		EventID:        delivery.EventID,
		WebhookID:      delivery.WebhookID,
		Status:         string(delivery.Status),
		AttemptCount:   delivery.AttemptCount,
		MaxAttempts:    delivery.MaxAttempts,
		NextAttemptAt:  delivery.NextAttemptAt,
		LeaseOwner:     delivery.LeaseOwner,
		LeaseExpiresAt: delivery.LeaseExpiresAt,
		LastHTTPStatus: delivery.LastHTTPStatus,
		LastError:      delivery.LastError,
		DeliveredAt:    delivery.DeliveredAt,
		CreatedAt:      delivery.CreatedAt,
		UpdatedAt:      delivery.UpdatedAt,
	}
}

package events

import (
	"log/slog"
	"net/http"

	"github.com/yandrienko/webhook-delivery-service/internal/api/common"
	"github.com/yandrienko/webhook-delivery-service/internal/service"
	"github.com/yandrienko/webhook-delivery-service/pkg/httputil"
)

// Handler serves event ingest and lookup endpoints.
type Handler struct {
	logger       *slog.Logger
	service      service.EventService
	maxBodyBytes int64
}

// NewHandler creates a new event API handler.
func NewHandler(logger *slog.Logger, service service.EventService, maxBodyBytes int64) *Handler {
	return &Handler{
		logger:       logger,
		service:      service,
		maxBodyBytes: maxBodyBytes,
	}
}

// RegisterRoutes attaches event endpoints to the mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/events", h.ingestEvent)
	mux.HandleFunc("GET /v1/events/{id}", h.getEvent)
	mux.HandleFunc("GET /v1/events/{id}/deliveries", h.listEventDeliveries)
}

func (h *Handler) ingestEvent(w http.ResponseWriter, r *http.Request) {
	req, err := decodeCreateEventRequest(r, h.maxBodyBytes)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}

	result, err := h.service.Ingest(r.Context(), service.IngestEventRequest{
		Source:        req.Source,
		SourceEventID: req.SourceEventID,
		EventType:     req.EventType,
		Payload:       req.Payload,
	})
	if err != nil {
		common.WriteServiceError(w, err)
		return
	}

	status := http.StatusAccepted
	if !result.Created {
		status = http.StatusOK
	}

	httputil.WriteJSON(w, status, ingestEventResponse{
		Created:    result.Created,
		FanoutSize: result.FanoutSize,
		Event:      toEventResponse(result.Event),
	})
}

func (h *Handler) getEvent(w http.ResponseWriter, r *http.Request) {
	event, err := h.service.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		common.WriteServiceError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toEventResponse(event))
}

func (h *Handler) listEventDeliveries(w http.ResponseWriter, r *http.Request) {
	deliveries, err := h.service.ListDeliveries(r.Context(), r.PathValue("id"))
	if err != nil {
		common.WriteServiceError(w, err)
		return
	}

	response := make([]deliveryResponse, 0, len(deliveries))
	for _, delivery := range deliveries {
		response = append(response, toDeliveryResponse(delivery))
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{"deliveries": response})
}

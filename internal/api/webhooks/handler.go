package webhooks

import (
	"log/slog"
	"net/http"

	"github.com/yandrienko/webhook-delivery-service/internal/api/common"
	"github.com/yandrienko/webhook-delivery-service/internal/service"
	"github.com/yandrienko/webhook-delivery-service/pkg/httputil"
)

// Handler serves webhook registration endpoints.
type Handler struct {
	logger       *slog.Logger
	service      service.WebhookService
	maxBodyBytes int64
}

// NewHandler creates a new webhook API handler.
func NewHandler(logger *slog.Logger, service service.WebhookService, maxBodyBytes int64) *Handler {
	return &Handler{
		logger:       logger,
		service:      service,
		maxBodyBytes: maxBodyBytes,
	}
}

// RegisterRoutes attaches the webhook endpoints to the mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/webhooks", h.createWebhook)
	mux.HandleFunc("GET /v1/webhooks", h.listWebhooks)
	mux.HandleFunc("GET /v1/webhooks/{id}", h.getWebhook)
}

func (h *Handler) createWebhook(w http.ResponseWriter, r *http.Request) {
	req, err := decodeCreateWebhookRequest(r, h.maxBodyBytes)
	if err != nil {
		httputil.WriteError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}

	webhook, err := h.service.Register(r.Context(), service.RegisterWebhookRequest{
		URL:        req.URL,
		EventTypes: req.EventTypes,
		Secret:     req.Secret,
		Enabled:    *req.Enabled,
	})
	if err != nil {
		common.WriteServiceError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusCreated, toWebhookResponse(webhook))
}

func (h *Handler) listWebhooks(w http.ResponseWriter, r *http.Request) {
	webhooks, err := h.service.List(r.Context())
	if err != nil {
		common.WriteServiceError(w, err)
		return
	}

	response := make([]webhookResponse, 0, len(webhooks))
	for _, webhook := range webhooks {
		response = append(response, toWebhookResponse(webhook))
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{"webhooks": response})
}

func (h *Handler) getWebhook(w http.ResponseWriter, r *http.Request) {
	webhook, err := h.service.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		common.WriteServiceError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toWebhookResponse(webhook))
}

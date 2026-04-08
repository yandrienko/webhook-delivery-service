package health

import (
	"context"
	"net/http"

	"github.com/yandrienko/webhook-delivery-service/pkg/httputil"
)

// Handler serves the health endpoint.
type Handler struct {
	ping func(context.Context) error
}

// NewHandler creates a health handler.
func NewHandler(ping func(context.Context) error) *Handler {
	return &Handler{ping: ping}
}

// RegisterRoutes attaches the health endpoint to the mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", h.healthz)
}

func (h *Handler) healthz(w http.ResponseWriter, r *http.Request) {
	if err := h.ping(r.Context()); err != nil {
		httputil.WriteJSON(w, http.StatusServiceUnavailable, map[string]any{
			"status": "degraded",
			"error":  err.Error(),
		})
		return
	}

	httputil.WriteJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

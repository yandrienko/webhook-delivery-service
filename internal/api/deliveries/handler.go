package deliveries

import (
	"log/slog"
	"net/http"

	"github.com/yandrienko/webhook-delivery-service/internal/api/common"
	"github.com/yandrienko/webhook-delivery-service/internal/service"
	"github.com/yandrienko/webhook-delivery-service/pkg/httputil"
)

// Handler serves delivery debug endpoints.
type Handler struct {
	logger  *slog.Logger
	service service.DeliveryService
}

// NewHandler creates a delivery API handler.
func NewHandler(logger *slog.Logger, service service.DeliveryService) *Handler {
	return &Handler{
		logger:  logger,
		service: service,
	}
}

// RegisterRoutes attaches delivery endpoints to the mux.
func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/deliveries/{id}", h.getDelivery)
}

func (h *Handler) getDelivery(w http.ResponseWriter, r *http.Request) {
	details, err := h.service.Get(r.Context(), normalizeID(r.PathValue("id")))
	if err != nil {
		common.WriteServiceError(w, err)
		return
	}

	httputil.WriteJSON(w, http.StatusOK, toDeliveryDetailsResponse(details))
}

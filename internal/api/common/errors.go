package common

import (
	"errors"
	"net/http"

	"github.com/yandrienko/webhook-delivery-service/internal/repository"
	"github.com/yandrienko/webhook-delivery-service/internal/service"
	"github.com/yandrienko/webhook-delivery-service/pkg/httputil"
)

// WriteServiceError maps service-layer errors to JSON HTTP responses.
func WriteServiceError(w http.ResponseWriter, err error) {
	var validationErr *service.ValidationError
	if errors.As(err, &validationErr) {
		httputil.WriteError(w, http.StatusBadRequest, validationErr.Error(), validationErr.Fields)
		return
	}

	if errors.Is(err, repository.ErrNotFound) {
		httputil.WriteError(w, http.StatusNotFound, "resource not found", nil)
		return
	}

	httputil.WriteError(w, http.StatusInternalServerError, "internal server error", nil)
}

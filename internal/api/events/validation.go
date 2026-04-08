package events

import (
	"net/http"

	"github.com/yandrienko/webhook-delivery-service/pkg/httputil"
)

func decodeCreateEventRequest(r *http.Request, maxBodyBytes int64) (*createEventRequest, error) {
	var req createEventRequest
	if err := httputil.DecodeJSON(r.Body, maxBodyBytes, &req); err != nil {
		return nil, err
	}
	return &req, nil
}

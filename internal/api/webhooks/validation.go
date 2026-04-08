package webhooks

import (
	"net/http"

	"github.com/yandrienko/webhook-delivery-service/pkg/httputil"
)

func decodeCreateWebhookRequest(r *http.Request, maxBodyBytes int64) (*createWebhookRequest, error) {
	var req createWebhookRequest
	if err := httputil.DecodeJSON(r.Body, maxBodyBytes, &req); err != nil {
		return nil, err
	}
	if req.Enabled == nil {
		enabled := true
		req.Enabled = &enabled
	}
	return &req, nil
}

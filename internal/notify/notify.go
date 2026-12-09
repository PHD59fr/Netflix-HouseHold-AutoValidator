// Package notify sends failure alerts to a webhook.
package notify

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"netflix-household-validator/internal/logging"
)

var client = &http.Client{Timeout: 10 * time.Second}

// Send posts message as plain text (ntfy compatible). It does nothing when no
// webhook is configured, and never fails the caller. Messages must not contain
// links or credentials.
func Send(webhook, message string) {
	if webhook == "" {
		return
	}

	req, err := http.NewRequest(http.MethodPost, webhook, strings.NewReader(message))
	if err == nil {
		req.Header.Set("Content-Type", "text/plain; charset=utf-8")
		req.Header.Set("Title", "Netflix household validator")
		var res *http.Response
		if res, err = client.Do(req); err == nil {
			_ = res.Body.Close()
			if res.StatusCode >= 300 {
				logging.Log.Warnf("Alert webhook answered %s", res.Status)
			}
			return
		}
	}

	// The webhook URL often carries a secret: keep it out of the logs.
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	logging.Log.Warnf("Failed to send alert: %v", err)
}

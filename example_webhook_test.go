package zohocpaas_test

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"

	"github.com/Taldres/zohocpaas-go"
)

func ExampleParseWebhook() {
	// The Authentication Key configured on the Agent's Webhooks tab.
	authenticationKey := os.Getenv("ZOHO_CPAAS_WEBHOOK_AUTHENTICATION_KEY")

	mux := http.NewServeMux()
	mux.HandleFunc("POST /webhooks/zoho-cpaas", func(w http.ResponseWriter, r *http.Request) {
		// Webhook requests are a few kilobytes; the limit keeps a forged request from exhausting memory.
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
			} else {
				w.WriteHeader(http.StatusBadRequest)
			}
			return
		}
		event, err := zohocpaas.ParseWebhook(body, r.Header.Get(zohocpaas.SignatureHeader), authenticationKey)
		if errors.Is(err, zohocpaas.ErrInvalidSignature) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		} else if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}

		// Deduplicate only when event.WebhookRequestID is nonempty.
		// Apply the application's missing-ID policy otherwise.
		if event.Channel == zohocpaas.ChannelEmail && event.Email != nil {
			switch event.Type {
			case zohocpaas.EventEmailHardBounce, zohocpaas.EventEmailSpamComplaint:
				if event.Email.Recipient != "" {
					slog.Info("recipient event received", "channel", event.Channel, "event", event.Type)
				}
			}
		}
		// Acknowledge intentionally ignored events as well.
		w.WriteHeader(http.StatusOK)
	})
}

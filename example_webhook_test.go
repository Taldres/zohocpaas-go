package zohocpaas_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/Taldres/zohocpaas-go"
	"github.com/Taldres/zohocpaas-go/zohocpaastest"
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

		if len(event.MalformedFields) > 0 {
			// The paths contain no values. Raw holds personal data and stays out of the log.
			slog.Warn("webhook fields not read", "event", event.Type, "fields", event.MalformedFields)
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

func ExampleVerifyWebhookSignature() {
	const authenticationKey = "example-authentication-key"
	// A request as Zoho CPaaS sends it, here of an event type that the SDK does not read.
	body := zohocpaastest.UnknownEvent()
	signature := zohocpaastest.SignWebhook(body, authenticationKey, time.UnixMilli(1596109465823))

	// Verify the original body before it is queued, forwarded, or read by a parser of the application's own.
	if err := zohocpaas.VerifyWebhookSignature(body, signature, authenticationKey); err != nil {
		fmt.Println("rejected") // A handler responds with 401 Unauthorized.
		return
	}
	fmt.Println("verified")

	// A body that changed after signing does not verify.
	changed := bytes.Replace(body, []byte("testrecipient@example.com"), []byte("other@example.com"), 1)
	err := zohocpaas.VerifyWebhookSignature(changed, signature, authenticationKey)
	fmt.Println("changed body rejected:", errors.Is(err, zohocpaas.ErrInvalidSignature))
	// Output:
	// verified
	// changed body rejected: true
}

func ExampleEmailEvent() {
	const authenticationKey = "example-authentication-key"
	signedAt := time.UnixMilli(1596109465823)
	for _, body := range [][]byte{zohocpaastest.EmailHardBounce(), zohocpaastest.EmailDelivered(), zohocpaastest.EmailOpen()} {
		signature := zohocpaastest.SignWebhook(body, authenticationKey, signedAt)
		event, err := zohocpaas.ParseWebhook(body, signature, authenticationKey)
		if err != nil || event.Email == nil {
			continue
		}
		email := event.Email
		fmt.Printf("%s: recipient %q from %q, time %s from %q\n", event.Type,
			email.Recipient, email.RecipientSource, email.Time.Format(time.RFC3339), email.TimeSource)

		// Which sources suffice is the application's decision. This one suppresses an address only when a hard
		// bounce names it itself.
		if event.Type == zohocpaas.EventEmailHardBounce && email.RecipientSource == zohocpaas.RecipientSourceEvent {
			fmt.Println("suppress", email.Recipient)
		}
	}
	// Output:
	// hardbounce: recipient "bouncerecipient@example.com" from "event", time 2026-10-11T08:21:00Z from "event"
	// suppress bouncerecipient@example.com
	// delivered: recipient "testrecipient@example.com" from "event", time 2026-10-11T08:21:00Z from "processed"
	// email_open: recipient "" from "", time 2026-10-11T08:20:53Z from "event"
}

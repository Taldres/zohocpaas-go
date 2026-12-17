package zohocpaastest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/Taldres/zohocpaas-go"
	"github.com/Taldres/zohocpaas-go/zohocpaastest"
)

// webhookHandler is the application's webhook handler, as it runs in production. It passes every verified event to
// handle.
func webhookHandler(authenticationKey string, handle func(zohocpaas.WebhookEvent)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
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
		handle(event)
		w.WriteHeader(http.StatusOK)
	})
}

// A test sends signed payloads through the application's real handler.
func Example() {
	// Any nonempty key works in a test; the handler and the signature only need the same one.
	const authenticationKey = "test-authentication-key"
	var recipients []string
	handler := webhookHandler(authenticationKey, func(event zohocpaas.WebhookEvent) {
		if event.Email != nil {
			recipients = append(recipients, event.Email.Recipient)
		}
	})
	send := func(body []byte, signature string) int {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/webhooks/zoho-cpaas", bytes.NewReader(body))
		r.Header.Set(zohocpaas.SignatureHeader, signature)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code
	}
	// A fixed time gives the same signature header on every run.
	signedAt := time.Date(2026, 10, 11, 8, 21, 0, 0, time.UTC)

	body := zohocpaastest.EmailHardBounce()
	signature := zohocpaastest.SignWebhook(body, authenticationKey, signedAt)
	fmt.Println("signed:", send(body, signature))
	fmt.Println("signed with another key:", send(body, zohocpaastest.SignWebhook(body, "another-key", signedAt)))

	// A changed body needs a signature of its own.
	changed := bytes.ReplaceAll(body, []byte("bouncerecipient@example.com"), []byte("user@example.com"))
	fmt.Println("changed, not signed again:", send(changed, signature))
	fmt.Println("changed and signed again:", send(changed, zohocpaastest.SignWebhook(changed, authenticationKey, signedAt)))

	fmt.Println("handled recipients:", recipients)
	// Output:
	// signed: 200
	// signed with another key: 401
	// changed, not signed again: 401
	// changed and signed again: 200
	// handled recipients: [bouncerecipient@example.com user@example.com]
}

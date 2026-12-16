package zohocpaas_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/Taldres/zohocpaas-go"
)

// assertJSON fails the test if got, encoded as JSON, differs from the JSON document want.
func assertJSON(t *testing.T, got any, want string) {
	t.Helper()
	gotJSON, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var w any
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("invalid JSON in want: %v", err)
	}
	wantJSON, _ := json.Marshal(w)
	if string(gotJSON) != string(wantJSON) {
		t.Errorf("JSON = %s\nwant   %s", gotJSON, wantJSON)
	}
}

func TestEmailSendRequest(t *testing.T) {
	var got receivedRequest
	srv := newTestServer(t, http.StatusCreated,
		`{"data":[{"code":"EM_104","additional_info":[],"message":"Email request received"}],"message":"OK","request_id":"req-1"}`,
		func(r receivedRequest) { got = r })

	requestID, err := newTestClient(srv).Email.Send(t.Context(), zohocpaas.Email{
		From:            zohocpaas.Address{Address: "sender@example.com", Name: "Sender"},
		To:              []zohocpaas.Address{{Address: "first@example.com"}, {Address: "second@example.com", Name: "Second"}},
		ReplyTo:         []zohocpaas.Address{{Address: "support@example.com", Name: "Support"}},
		Subject:         "Subject",
		Text:            "Plain text",
		HTML:            "<p>HTML</p>",
		Headers:         map[string]string{"X-Order-ID": "order-1"},
		IdempotencyKey:  "job-42",
		ClientReference: "email-7",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if requestID != "req-1" {
		t.Errorf("request ID = %q, want req-1", requestID)
	}
	if got.path != "/v1.1/email" {
		t.Errorf("path = %q, want /v1.1/email", got.path)
	}
	assertJSON(t, got.body, `{
		"from": {"address": "sender@example.com", "name": "Sender"},
		"to": [
			{"email_address": {"address": "first@example.com"}},
			{"email_address": {"address": "second@example.com", "name": "Second"}}
		],
		"reply_to": [{"address": "support@example.com", "name": "Support"}],
		"subject": "Subject",
		"textbody": "Plain text",
		"htmlbody": "<p>HTML</p>",
		"mime_headers": {"X-Order-ID": "order-1"},
		"idempotency_key": "job-42",
		"client_reference": "email-7"
	}`)
}

func TestEmailSendOmitsEmptyFields(t *testing.T) {
	var got receivedRequest
	srv := newTestServer(t, http.StatusCreated, "", func(r receivedRequest) { got = r })

	_, err := newTestClient(srv).Email.Send(t.Context(), zohocpaas.Email{
		From:    zohocpaas.Address{Address: "sender@example.com"},
		To:      []zohocpaas.Address{{Address: "recipient@example.com"}},
		Subject: "Subject",
		HTML:    "<p>HTML only</p>",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	assertJSON(t, got.body, `{
		"from": {"address": "sender@example.com"},
		"to": [{"email_address": {"address": "recipient@example.com"}}],
		"subject": "Subject",
		"htmlbody": "<p>HTML only</p>"
	}`)
}

func TestEmailSendValidatesIdempotencyKeyLength(t *testing.T) {
	requests := 0
	srv := newTestServer(t, http.StatusCreated, "", func(receivedRequest) { requests++ })
	client := newTestClient(srv)

	// The limit counts characters, not bytes: 100 umlauts are 200 bytes and still allowed.
	email := testEmail
	email.IdempotencyKey = strings.Repeat("ü", zohocpaas.MaxIdempotencyKeyLength)
	if _, err := client.Email.Send(t.Context(), email); err != nil {
		t.Fatalf("key of %d characters: %v", zohocpaas.MaxIdempotencyKeyLength, err)
	}

	email.IdempotencyKey = strings.Repeat("a", zohocpaas.MaxIdempotencyKeyLength+1)
	_, err := client.Email.Send(t.Context(), email)
	assertEmailRequestError(t, err)
	if !errors.Is(err, zohocpaas.ErrValidation) {
		t.Fatalf("error = %v, want ErrValidation", err)
	}
	if errors.Is(err, zohocpaas.ErrTransport) {
		t.Errorf("validation error matches ErrTransport: %v", err)
	}
	assertNoSensitiveData(t, err, email.IdempotencyKey)
	if requests != 1 {
		t.Errorf("requests = %d, want 1", requests)
	}
}

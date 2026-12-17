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

	requestID, err := newTestClient(t, srv).Email.Send(t.Context(), zohocpaas.Email{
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

	_, err := newTestClient(t, srv).Email.Send(t.Context(), zohocpaas.Email{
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
	client := newTestClient(t, srv)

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

func TestEmailSendWithResponse(t *testing.T) {
	// Raw is the body byte for byte, with its spacing and the fields that the SDK does not read.
	const body = `{"data":[{"code":"EM_104","additional_info":[],"message":"Email request received"}], ` +
		`"message":"OK","request_id":"req-1","future_field":{"nested":true}}`
	for _, status := range []int{http.StatusCreated, http.StatusAccepted} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			srv := newResponseServer(t, status, http.Header{"X-Example": {"value-1"}}, body)

			resp, err := newTestClient(t, srv).Email.SendWithResponse(t.Context(), testEmail)
			if err != nil {
				t.Fatalf("SendWithResponse: %v", err)
			}
			if resp.RequestID != "req-1" || resp.StatusCode != status {
				t.Errorf("request ID = %q, status = %d, want req-1 and %d", resp.RequestID, resp.StatusCode, status)
			}
			if got := resp.Header.Get("X-Example"); got != "value-1" {
				t.Errorf("X-Example = %q, want value-1", got)
			}
			if string(resp.Raw) != body || resp.Truncated || resp.ReadErr != nil {
				t.Errorf("Raw = %q, Truncated = %t, ReadErr = %v, want the complete body",
					resp.Raw, resp.Truncated, resp.ReadErr)
			}
		})
	}
}

func TestEmailSendWithResponseFailsLikeSend(t *testing.T) {
	// On failure, SendWithResponse returns no response and the error that Send returns. The details of a non-2xx
	// response are in its APIError.
	srv := newTestServer(t, http.StatusConflict,
		`{"code":"TM_7001","details":[{"code":"SM_158"}],"message":"Request Denied"}`, nil)
	longKey := testEmail
	longKey.IdempotencyKey = strings.Repeat("a", zohocpaas.MaxIdempotencyKeyLength+1)
	unreachable := mustNew(t, "example.com", testAPIKey,
		&http.Client{Transport: failingTransport{errors.New("connection refused")}})
	categories := []error{zohocpaas.ErrValidation, zohocpaas.ErrTransport, zohocpaas.ErrDuplicateIdempotencyKey}

	tests := []struct {
		name   string
		client *zohocpaas.Client
		email  zohocpaas.Email
		want   error
	}{
		{"validation", newTestClient(t, srv), longKey, zohocpaas.ErrValidation},
		{"transport", unreachable, testEmail, zohocpaas.ErrTransport},
		{"API", newTestClient(t, srv), testEmail, zohocpaas.ErrDuplicateIdempotencyKey},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp, err := tt.client.Email.SendWithResponse(t.Context(), tt.email)
			if resp != nil {
				t.Errorf("response = %+v along with an error", *resp)
			}
			assertEmailRequestError(t, err)
			if !errors.Is(err, tt.want) {
				t.Errorf("error = %v, want %v", err, tt.want)
			}

			_, sendErr := tt.client.Email.Send(t.Context(), tt.email)
			if sendErr == nil || sendErr.Error() != err.Error() {
				t.Errorf("error = %v, Send returned %v", err, sendErr)
			}
			for _, category := range categories {
				if errors.Is(err, category) != errors.Is(sendErr, category) {
					t.Errorf("errors.Is(%v) differs between SendWithResponse and Send", category)
				}
			}
		})
	}
}

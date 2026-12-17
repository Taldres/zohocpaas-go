package zohocpaas_test

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Taldres/zohocpaas-go"
)

// sensitiveMarkers are parts of request data, response data, credentials, URLs, and the text of transport causes and
// application wrappers. A safe description contains none of them.
var sensitiveMarkers = []string{
	"bob@example.com", "recipient@example.com", "sender@example.com", "example.com", "exa mple", "%zz",
	testAPIKey, testAuthenticationKey, "secret-channel", "req-secret", "Invalid address", "Request Denied",
	"FUTURE_", "127.0.0.1", "https://", "Post", "dial", "refused", "notify", "job", "TLS",
}

// webhookBody is a webhook payload that contains an address.
var webhookBody = []byte(`{"event_name":["hardbounce"],"event_message":[{"request_id":"req-secret","email_info":{"to":[{"email_address":{"address":"bob@example.com"}}]}}]}`)

// errorOf returns a function that returns err, for test cases that need no setup.
func errorOf(err error) func(*testing.T) error {
	return func(*testing.T) error { return err }
}

// sendError returns the error of a Send of email through client.
func sendError(t *testing.T, client *zohocpaas.Client, email zohocpaas.Email) error {
	t.Helper()
	_, err := client.Email.Send(t.Context(), email)
	return err
}

// responseError returns the error of a Send to a server that responds with status and body.
func responseError(t *testing.T, status int, body string) error {
	t.Helper()
	return sendError(t, newTestClient(t, newTestServer(t, status, body, nil)), testEmail)
}

// noRequestClient returns a client whose transport fails the test if a request is sent.
func noRequestClient(t *testing.T) *zohocpaas.Client {
	t.Helper()
	return mustNew(t, "cpaas.zoho.eu", testAPIKey, &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Error("a request was sent")
		return nil, errors.New("unexpected request")
	})})
}

// roundTripFunc adapts a function to http.RoundTripper.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// oversizedKeyError returns the error of a Send with an idempotency key that is one character too long.
func oversizedKeyError(t *testing.T) error {
	t.Helper()
	email := testEmail
	email.IdempotencyKey = strings.Repeat("k", zohocpaas.MaxIdempotencyKeyLength+1)
	return sendError(t, noRequestClient(t), email)
}

// nilContextError returns the error of a Send with a nil context, for which no HTTP request can be created.
func nilContextError(t *testing.T) error {
	t.Helper()
	var ctx context.Context
	_, err := noRequestClient(t).Email.Send(ctx, testEmail)
	return err
}

// invalidHostError returns the error of New for a URL with credentials.
func invalidHostError(t *testing.T) error {
	t.Helper()
	_, err := zohocpaas.New("https://bob:"+testAPIKey+"@example.com", testAPIKey, nil)
	return err
}

// emptyAPIKeyError returns the error of New for an API key that holds only its scheme.
func emptyAPIKeyError(t *testing.T) error {
	t.Helper()
	_, err := zohocpaas.New("cpaas.zoho.eu", "Zoho-enczapikey ", nil)
	return err
}

// closedServerError returns the error of a Send to a server that no longer listens.
func closedServerError(t *testing.T) error {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	baseURL, httpClient := srv.URL, srv.Client()
	srv.Close()
	return sendError(t, mustNew(t, baseURL, testAPIKey, httpClient), testEmail)
}

// failingTransportError returns the error of a Send through a transport that fails with a cause whose text contains
// an address and a URL.
func failingTransportError(t *testing.T) error {
	t.Helper()
	cause := errors.New("dial https://api.example.com/?to=bob@example.com: connection refused")
	client := mustNew(t, "api.example.com", testAPIKey, &http.Client{Transport: failingTransport{cause}})
	return sendError(t, client, testEmail)
}

// canceledError returns the error of a Send with a canceled context.
func canceledError(t *testing.T) error {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := newTestClient(t, newBlockingServer(t)).Email.Send(ctx, testEmail)
	return err
}

// deadlineError returns the error of a Send whose context deadline passes while the server does not respond.
func deadlineError(t *testing.T) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, err := newTestClient(t, newBlockingServer(t)).Email.Send(ctx, testEmail)
	return err
}

// clientTimeoutError returns the error of a Send whose HTTP client times out while the server does not respond.
func clientTimeoutError(t *testing.T) error {
	t.Helper()
	srv := newBlockingServer(t)
	httpClient := &http.Client{Transport: srv.Client().Transport, Timeout: 50 * time.Millisecond}
	return sendError(t, mustNew(t, srv.URL, testAPIKey, httpClient), testEmail)
}

// handshakeTimeoutError returns the error of a Send whose TLS handshake times out. The timeout of the handshake is a
// net.Error that does not match context.DeadlineExceeded.
func handshakeTimeoutError(t *testing.T) error {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		// Accept connections and keep them open without a word until the listener closes.
		defer close(done)
		var conns []net.Conn
		for {
			conn, err := ln.Accept()
			if err != nil {
				for _, c := range conns {
					_ = c.Close()
				}
				return
			}
			conns = append(conns, conn)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})
	httpClient := &http.Client{Transport: &http.Transport{TLSHandshakeTimeout: 50 * time.Millisecond}}
	return sendError(t, mustNew(t, ln.Addr().String(), testAPIKey, httpClient), testEmail)
}

// webhookError returns the error of ParseWebhook for body, signed with signingKey and verified with key.
func webhookError(t *testing.T, body []byte, signingKey, key string) error {
	t.Helper()
	_, err := zohocpaas.ParseWebhook(body, signature(body, signingKey), key)
	return err
}

// signatureError returns the error of ParseWebhook for a body signed with another key.
func signatureError(t *testing.T) error {
	t.Helper()
	return webhookError(t, webhookBody, "another-key", testAuthenticationKey)
}

// noKeyError returns the error of ParseWebhook without an authentication key.
func noKeyError(t *testing.T) error {
	t.Helper()
	return webhookError(t, webhookBody, "", "")
}

// payloadErrorOf returns the error of ParseWebhook for a signed body that is not one event.
func payloadErrorOf(body string) func(*testing.T) error {
	return func(t *testing.T) error {
		t.Helper()
		return webhookError(t, []byte(body), testAuthenticationKey, testAuthenticationKey)
	}
}

// causeOf returns the Err of the RequestError that fn returns.
func causeOf(fn func(*testing.T) error) func(*testing.T) error {
	return func(t *testing.T) error {
		t.Helper()
		reqErr, ok := errors.AsType[*zohocpaas.RequestError](fn(t))
		if !ok {
			t.Fatal("no RequestError")
		}
		return reqErr.Err
	}
}

// wrapped returns the error of fn wrapped by an application that adds an address.
func wrapped(fn func(*testing.T) error) func(*testing.T) error {
	return func(t *testing.T) error {
		t.Helper()
		return fmt.Errorf("notify %s: %w", "bob@example.com", fn(t))
	}
}

const (
	duplicateKeyBody = `{"error":{"code":"TM_7001","message":"Request Denied for bob@example.com","request_id":"req-secret",` +
		`"details":[{"code":"SM_158","message":"Duplicate key","target":"idempotency_key","target_value":"bob@example.com"}]}}`
	invalidAPIKeyBody = `{"error":{"code":"TM_4001","message":"Access Denied","request_id":"req-secret",` +
		`"details":[{},{"code":"FUTURE_123","message":"bob@example.com"},{"code":"SERR_157","message":"Invalid API Token found"}]}}`
	invalidAddressBody = `{"error":{"code":"FUTURE_123","message":"Invalid address bob@example.com","request_id":"req-secret",` +
		`"details":[{"code":"SM_113","message":"Invalid address","target":"to","target_value":"bob@example.com"}]}}`
)

func TestSafeError(t *testing.T) {
	sendDuplicate := func(t *testing.T) error {
		t.Helper()
		return responseError(t, http.StatusConflict, duplicateKeyBody)
	}
	tests := []struct {
		name string
		err  func(*testing.T) error
		want string
	}{
		{"nil", errorOf(nil), ""},

		// Validation errors.
		{"oversized idempotency key", oversizedKeyError,
			"zohocpaas: email: request validation failed: idempotency key exceeds 100 characters"},
		{"oversized idempotency key without RequestError", causeOf(oversizedKeyError),
			"zohocpaas: request validation failed: idempotency key exceeds 100 characters"},
		{"nil context", nilContextError,
			"zohocpaas: email: request validation failed: HTTP request cannot be created (nil context)"},
		{"nil context without RequestError", causeOf(nilContextError),
			"zohocpaas: request validation failed: HTTP request cannot be created (nil context)"},

		// Configuration errors.
		{"invalid host", invalidHostError,
			"zohocpaas: invalid configuration: host must not include user information"},
		{"wrapped invalid host", wrapped(invalidHostError),
			"zohocpaas: invalid configuration: host must not include user information"},
		{"empty API key", emptyAPIKeyError, "zohocpaas: invalid configuration: API key is empty"},

		// Transport errors.
		{"closed server", closedServerError, "zohocpaas: email: transport error"},
		{"failing transport", failingTransportError, "zohocpaas: email: transport error"},
		{"failing transport without RequestError", causeOf(failingTransportError), "zohocpaas: transport error"},
		{"canceled context", canceledError, "zohocpaas: email: transport error: context canceled"},
		{"context deadline", deadlineError, "zohocpaas: email: transport error: context deadline exceeded"},
		// The timeout error of http.Client matches context.DeadlineExceeded.
		{"HTTP client timeout", clientTimeoutError, "zohocpaas: email: transport error: context deadline exceeded"},
		{"TLS handshake timeout", handshakeTimeoutError, "zohocpaas: email: transport error: timeout"},

		// API errors.
		{"duplicate idempotency key", sendDuplicate, "zohocpaas: email: 409 Conflict (TM_7001; details: SM_158)"},
		{"unknown and empty detail codes", func(t *testing.T) error {
			t.Helper()
			return responseError(t, http.StatusUnauthorized, invalidAPIKeyBody)
		}, "zohocpaas: email: 401 Unauthorized (TM_4001; details: SERR_157)"},
		{"unknown error code", func(t *testing.T) error {
			t.Helper()
			return responseError(t, http.StatusBadRequest, invalidAddressBody)
		}, "zohocpaas: email: 400 Bad Request (details: SM_113)"},
		{"body that is not JSON", func(t *testing.T) error {
			t.Helper()
			return responseError(t, http.StatusBadGateway, `<html>Bad Gateway for bob@example.com</html>`)
		}, "zohocpaas: email: 502 Bad Gateway"},
		{"duplicate detail codes", errorOf(&zohocpaas.APIError{
			StatusCode: http.StatusBadRequest, Code: zohocpaas.CodeLimitExceeded,
			Details: []zohocpaas.ErrorDetail{{Code: "SM_127"}, {Code: "FUTURE_1"}, {Code: "SM_129"}, {Code: "SM_127"}},
		}), "zohocpaas: 400 Bad Request (TM_8001; details: SM_127, SM_129)"},
		{"only unknown codes", errorOf(&zohocpaas.APIError{
			StatusCode: http.StatusBadRequest, Code: "FUTURE_123", Details: []zohocpaas.ErrorDetail{{Code: "FUTURE_124"}},
		}), "zohocpaas: 400 Bad Request"},
		{"status without status text", errorOf(&zohocpaas.APIError{StatusCode: 599, Message: "bob@example.com", RequestID: "req-secret"}),
			"zohocpaas: 599"},
		{"status without status text with code", errorOf(&zohocpaas.APIError{StatusCode: 599, Code: zohocpaas.CodeMissingRequiredField}),
			"zohocpaas: 599 (TM_3201)"},
		{"response kept with the API error", errorOf(&zohocpaas.APIError{
			StatusCode: http.StatusTooManyRequests, Code: zohocpaas.CodeLimitExceeded,
			Header:    http.Header{"Retry-After": {"120"}, "Set-Cookie": {"session=req-secret"}},
			Raw:       []byte(`{"error":{"code":"TM_8001","message":"bob@example.com"}}`),
			Truncated: true,
			ReadErr:   errors.New("read https://api.example.com: connection refused"),
		}), "zohocpaas: 429 Too Many Requests (TM_8001)"},

		// Webhook errors.
		{"invalid signature", signatureError, "zohocpaas: invalid webhook signature"},
		{"no authentication key", noKeyError, "zohocpaas: invalid webhook signature: no authentication key configured"},
		{"body that is not a JSON object", payloadErrorOf(`bob@example.com`),
			"zohocpaas: invalid webhook payload: body is not a JSON object"},
		{"two event messages", payloadErrorOf(`{"event_name":["hardbounce"],"event_message":[{"request_id":"req-secret"},{"to":"bob@example.com"}]}`),
			"zohocpaas: invalid webhook payload: event_message contains 2 values, expected 1"},
		{"wrapped payload error", wrapped(payloadErrorOf(`{"event_name":["bob@example.com","x"],"event_message":[{}]}`)),
			"zohocpaas: invalid webhook payload: event_name contains 2 values, expected 1"},

		// Errors that an application wraps or joins.
		{"wrapped validation error", wrapped(oversizedKeyError),
			"zohocpaas: email: request validation failed: idempotency key exceeds 100 characters"},
		{"wrapped API error", wrapped(sendDuplicate), "zohocpaas: email: 409 Conflict (TM_7001; details: SM_158)"},
		{"wrapped transport error", wrapped(failingTransportError), "zohocpaas: email: transport error"},
		{"wrapped signature error", wrapped(noKeyError), "zohocpaas: invalid webhook signature: no authentication key configured"},
		{"several wrappers", func(t *testing.T) error {
			t.Helper()
			return fmt.Errorf("job %s: %w", "recipient@example.com", wrapped(sendDuplicate)(t))
		}, "zohocpaas: email: 409 Conflict (TM_7001; details: SM_158)"},
		{"joined with an application error", func(t *testing.T) error {
			t.Helper()
			return errors.Join(errors.New("notify bob@example.com"), sendDuplicate(t))
		}, "zohocpaas: email: 409 Conflict (TM_7001; details: SM_158)"},
		{"joined RequestErrors", func(t *testing.T) error {
			t.Helper()
			return errors.Join(oversizedKeyError(t), sendDuplicate(t))
		}, "zohocpaas: email: request validation failed: idempotency key exceeds 100 characters"},
		{"joined API error after local error", func(t *testing.T) error {
			t.Helper()
			return errors.Join(causeOf(oversizedKeyError)(t), &zohocpaas.APIError{StatusCode: http.StatusInternalServerError})
		}, "zohocpaas: 500 Internal Server Error"},

		// RequestErrors that an application builds.
		{"custom channel", errorOf(&zohocpaas.RequestError{
			Channel: "secret-channel", Err: &zohocpaas.APIError{StatusCode: http.StatusInternalServerError},
		}), "zohocpaas: 500 Internal Server Error"},
		{"custom channel with unrecognized cause", errorOf(&zohocpaas.RequestError{
			Channel: "secret-channel", Err: errors.New("bob@example.com"),
		}), "zohocpaas: unrecognized error"},
		{"unrecognized cause", errorOf(&zohocpaas.RequestError{Channel: zohocpaas.ChannelEmail, Err: errors.New("bob@example.com")}),
			"zohocpaas: email: unrecognized error"},
		{"context error as cause", errorOf(&zohocpaas.RequestError{Channel: zohocpaas.ChannelEmail, Err: context.Canceled}),
			"zohocpaas: email: unrecognized error"},
		{"nil cause", errorOf(&zohocpaas.RequestError{Channel: zohocpaas.ChannelEmail}), "zohocpaas: email: unrecognized error"},
		{"sentinel as cause", errorOf(&zohocpaas.RequestError{
			Channel: zohocpaas.ChannelEmail, Err: fmt.Errorf("%w: bob@example.com", zohocpaas.ErrValidation),
		}), "zohocpaas: email: request validation failed"},

		// Sentinels that an application wraps with sensitive text.
		{"wrapped ErrValidation", errorOf(fmt.Errorf("%w: bob@example.com", zohocpaas.ErrValidation)),
			"zohocpaas: request validation failed"},
		{"wrapped ErrTransport", errorOf(fmt.Errorf("%w: https://api.example.com", zohocpaas.ErrTransport)),
			"zohocpaas: transport error"},
		{"wrapped ErrInvalidSignature", errorOf(fmt.Errorf("%w: key %s", zohocpaas.ErrInvalidSignature, testAuthenticationKey)),
			"zohocpaas: invalid webhook signature"},
		{"wrapped ErrInvalidPayload", errorOf(fmt.Errorf("%w: bob@example.com", zohocpaas.ErrInvalidPayload)),
			"zohocpaas: invalid webhook payload"},
		{"wrapped ErrInvalidConfig", errorOf(fmt.Errorf("%w: host exa mple.com", zohocpaas.ErrInvalidConfig)),
			"zohocpaas: invalid configuration"},
		{"wrapped ErrDuplicateIdempotencyKey", errorOf(fmt.Errorf("job for bob@example.com: %w", zohocpaas.ErrDuplicateIdempotencyKey)),
			"zohocpaas: duplicate idempotency key"},

		// Nil pointers of the error types of this package, which fmt prints as <nil>.
		{"nil RequestError", errorOf((*zohocpaas.RequestError)(nil)), "unrecognized error"},
		{"wrapped nil RequestError", wrapped(errorOf((*zohocpaas.RequestError)(nil))), "unrecognized error"},
		{"nil APIError", errorOf((*zohocpaas.APIError)(nil)), "unrecognized error"},
		{"nil APIError as cause", errorOf(&zohocpaas.RequestError{Channel: zohocpaas.ChannelEmail, Err: (*zohocpaas.APIError)(nil)}),
			"zohocpaas: email: unrecognized error"},
		{"nil RequestError as cause", errorOf(&zohocpaas.RequestError{Channel: zohocpaas.ChannelEmail, Err: (*zohocpaas.RequestError)(nil)}),
			"zohocpaas: email: unrecognized error"},
		{"wrapped nil RequestError as cause", wrapped(errorOf(&zohocpaas.RequestError{
			Channel: zohocpaas.ChannelEmail, Err: fmt.Errorf("retry: %w", (*zohocpaas.RequestError)(nil)),
		})), "zohocpaas: email: unrecognized error"},
		{"nil RequestError joined with an API error", errorOf(errors.Join(
			(*zohocpaas.RequestError)(nil), &zohocpaas.APIError{StatusCode: http.StatusInternalServerError},
		)), "zohocpaas: 500 Internal Server Error"},
		{"nil APIError joined with a validation error", func(t *testing.T) error {
			t.Helper()
			return errors.Join((*zohocpaas.APIError)(nil), causeOf(oversizedKeyError)(t))
		}, "zohocpaas: request validation failed: idempotency key exceeds 100 characters"},

		// Errors of other packages.
		{"application error", errorOf(errors.New("notify bob@example.com")), "unrecognized error"},
		{"text that imitates an error of this package", errorOf(errors.New("zohocpaas: request validation failed: bob@example.com")),
			"unrecognized error"},
		{"context canceled", errorOf(context.Canceled), "context canceled"},
		{"wrapped context deadline", errorOf(fmt.Errorf("job for bob@example.com: %w", context.DeadlineExceeded)),
			"context deadline exceeded"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := zohocpaas.SafeError(tt.err(t))
			if got != tt.want {
				t.Errorf("SafeError = %q, want %q", got, tt.want)
			}
			for _, marker := range sensitiveMarkers {
				if strings.Contains(got, marker) {
					t.Errorf("SafeError = %q contains %q", got, marker)
				}
			}
		})
	}
}

func TestSafeErrorEqualsTextOfLocalErrors(t *testing.T) {
	// The SDK writes the text of these errors in full, so the safe description is the text itself.
	for name, fn := range map[string]func(*testing.T) error{
		"oversized idempotency key":               oversizedKeyError,
		"oversized idempotency key without cause": causeOf(oversizedKeyError),
		"nil context":                             nilContextError,
		"nil context without cause":               causeOf(nilContextError),
		"invalid host":                            invalidHostError,
		"empty API key":                           emptyAPIKeyError,
		"invalid signature":                       signatureError,
		"no authentication key":                   noKeyError,
		"body that is not a JSON object":          payloadErrorOf(`[]`),
		"missing event name":                      payloadErrorOf(`{"event_message":{}}`),
		"two event messages":                      payloadErrorOf(`{"event_name":"x","event_message":[{},{}]}`),
	} {
		t.Run(name, func(t *testing.T) {
			err := fn(t)
			if err == nil {
				t.Fatal("no error")
			}
			if got := zohocpaas.SafeError(err); got != err.Error() {
				t.Errorf("SafeError = %q, want the error text %q", got, err.Error())
			}
		})
	}
}

func TestSafeErrorKeepsOriginalError(t *testing.T) {
	tests := []struct {
		name     string
		err      func(*testing.T) error
		text     string
		sentinel error
	}{
		{"oversized idempotency key", oversizedKeyError,
			"zohocpaas: email: request validation failed: idempotency key exceeds 100 characters", zohocpaas.ErrValidation},
		{"nil context", nilContextError,
			"zohocpaas: email: request validation failed: HTTP request cannot be created (nil context)",
			zohocpaas.ErrValidation},
		{"invalid host", invalidHostError,
			"zohocpaas: invalid configuration: host must not include user information",
			zohocpaas.ErrInvalidConfig},
		{"no authentication key", noKeyError, "zohocpaas: invalid webhook signature: no authentication key configured",
			zohocpaas.ErrInvalidSignature},
		{"two event messages", payloadErrorOf(`{"event_name":"x","event_message":[{},{}]}`),
			"zohocpaas: invalid webhook payload: event_message contains 2 values, expected 1", zohocpaas.ErrInvalidPayload},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.err(t)
			if err == nil {
				t.Fatal("no error")
			}
			_ = zohocpaas.SafeError(err)
			if err.Error() != tt.text {
				t.Errorf("error = %q, want %q", err, tt.text)
			}
			if !errors.Is(err, tt.sentinel) {
				t.Errorf("error = %v, want a match for %v", err, tt.sentinel)
			}
			cause := err
			if reqErr, ok := errors.AsType[*zohocpaas.RequestError](err); ok {
				cause = reqErr.Err
			}
			// The cause unwraps to the sentinel itself, not to another error that wraps it.
			if got := errors.Unwrap(cause); !errors.Is(got, tt.sentinel) || got.Error() != tt.sentinel.Error() {
				t.Errorf("errors.Unwrap(%v) = %v, want %v", cause, got, tt.sentinel)
			}
		})
	}
}

func TestSafeErrorShowsEveryConstant(t *testing.T) {
	constants := declaredConstants(t, "ErrorCode", "DetailCode", "Channel")
	// Known constants keep the test from passing without reading any declaration.
	for _, c := range []struct{ typeName, name, value string }{
		{"ErrorCode", "CodeAccessDenied", string(zohocpaas.CodeAccessDenied)},
		{"ErrorCode", "EmailCodeInvalidRequest", string(zohocpaas.EmailCodeInvalidRequest)},
		{"DetailCode", "DetailInvalidAPIKey", string(zohocpaas.DetailInvalidAPIKey)},
		{"DetailCode", "EmailDetailCountLimitExceeded", string(zohocpaas.EmailDetailCountLimitExceeded)},
		{"Channel", "ChannelEmail", string(zohocpaas.ChannelEmail)},
	} {
		if got, ok := constants[c.typeName][c.name]; !ok || got != c.value {
			t.Fatalf("declared constant %s = %q, %t, want %q", c.name, got, ok, c.value)
		}
	}

	for name, value := range constants["ErrorCode"] {
		err := &zohocpaas.APIError{StatusCode: http.StatusBadRequest, Code: zohocpaas.ErrorCode(value)}
		if got, want := zohocpaas.SafeError(err), "zohocpaas: 400 Bad Request ("+value+")"; got != want {
			t.Errorf("%s: SafeError = %q, want %q; add the constant to knownErrorCode", name, got, want)
		}
	}
	for name, value := range constants["DetailCode"] {
		err := &zohocpaas.APIError{StatusCode: http.StatusBadRequest, Details: []zohocpaas.ErrorDetail{{Code: zohocpaas.DetailCode(value)}}}
		if got, want := zohocpaas.SafeError(err), "zohocpaas: 400 Bad Request (details: "+value+")"; got != want {
			t.Errorf("%s: SafeError = %q, want %q; add the constant to knownDetailCode", name, got, want)
		}
	}
	for name, value := range constants["Channel"] {
		err := &zohocpaas.RequestError{Channel: zohocpaas.Channel(value), Err: &zohocpaas.APIError{StatusCode: http.StatusInternalServerError}}
		want := "zohocpaas: " + value + ": 500 Internal Server Error"
		if value == "" {
			// ChannelUnknown names no channel.
			want = "zohocpaas: 500 Internal Server Error"
		}
		if got := zohocpaas.SafeError(err); got != want {
			t.Errorf("%s: SafeError = %q, want %q; add the constant to knownChannel", name, got, want)
		}
	}

	// Codes that are not constants of the package are omitted, and so is an empty code.
	err := &zohocpaas.APIError{StatusCode: http.StatusBadRequest, Code: "FUTURE_123", Details: []zohocpaas.ErrorDetail{{Code: "FUTURE_123"}, {}}}
	if got, want := zohocpaas.SafeError(err), "zohocpaas: 400 Bad Request"; got != want {
		t.Errorf("SafeError = %q, want %q", got, want)
	}
	if got, want := zohocpaas.SafeError(&zohocpaas.APIError{StatusCode: http.StatusBadRequest}), "zohocpaas: 400 Bad Request"; got != want {
		t.Errorf("SafeError = %q, want %q", got, want)
	}
}

// declaredConstants returns the string values of the constants of the given types that the non-test files of the
// package declare, by type name and constant name. It reads declarations of the forms `Name Type = "value"` and
// `Name = Type("value")`, and fails the test for a constant of one of the types whose value it cannot read.
func declaredConstants(t *testing.T, types ...string) map[string]map[string]string {
	t.Helper()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	constants := make(map[string]map[string]string)
	for _, typeName := range types {
		constants[typeName] = make(map[string]string)
	}
	fset := token.NewFileSet()
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				valueSpec, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, ident := range valueSpec.Names {
					typeExpr, valueExpr := valueSpec.Type, ast.Expr(nil)
					if i < len(valueSpec.Values) {
						valueExpr = valueSpec.Values[i]
					}
					if call, ok := valueExpr.(*ast.CallExpr); ok && typeExpr == nil && len(call.Args) == 1 {
						typeExpr, valueExpr = call.Fun, call.Args[0]
					}
					typeIdent, ok := typeExpr.(*ast.Ident)
					if !ok || !slices.Contains(types, typeIdent.Name) {
						continue
					}
					lit, ok := valueExpr.(*ast.BasicLit)
					if !ok || lit.Kind != token.STRING {
						t.Errorf("%s: cannot read the value of %s", fset.Position(ident.Pos()), ident.Name)
						continue
					}
					value, err := strconv.Unquote(lit.Value)
					if err != nil {
						t.Fatal(err)
					}
					constants[typeIdent.Name][ident.Name] = value
				}
			}
		}
	}
	return constants
}

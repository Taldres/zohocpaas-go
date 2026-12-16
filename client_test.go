package zohocpaas_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Taldres/zohocpaas-go"
)

const testAPIKey = "test-api-key"

// receivedRequest is a request as the test server received it.
type receivedRequest struct {
	method, path, authorization, contentType, accept string
	body                                             map[string]any
}

// newTestServer starts a TLS server that responds to every request with status and body. Each request it receives is
// passed to observe, if observe is not nil.
func newTestServer(t *testing.T, status int, body string, observe func(receivedRequest)) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		received := receivedRequest{
			method:        r.Method,
			path:          r.URL.Path,
			authorization: r.Header.Get("Authorization"),
			contentType:   r.Header.Get("Content-Type"),
			accept:        r.Header.Get("Accept"),
		}
		_ = json.Unmarshal(raw, &received.body)
		if observe != nil {
			observe(received)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newTestClient(srv *httptest.Server) *zohocpaas.Client {
	return zohocpaas.New(srv.URL, testAPIKey, srv.Client())
}

// testEmail is a valid email whose address must not appear in an error.
var testEmail = zohocpaas.Email{
	From:    zohocpaas.Address{Address: "sender@example.com"},
	To:      []zohocpaas.Address{{Address: "recipient@example.com"}},
	Subject: "Subject",
	Text:    "Body",
}

// assertNoSensitiveData fails the test if the message of err contains one of the values.
func assertNoSensitiveData(t *testing.T, err error, values ...string) {
	t.Helper()
	for _, v := range values {
		if strings.Contains(err.Error(), v) {
			t.Errorf("error %q contains %q", err, v)
		}
	}
}

func TestNewAcceptsAPIKeyWithOrWithoutPrefix(t *testing.T) {
	for _, key := range []string{
		testAPIKey,
		"Zoho-enczapikey " + testAPIKey,
		"zoho-enczapikey  " + testAPIKey,
		"Zoho-enczapikey\t" + testAPIKey,
		"  " + testAPIKey + "\n",
	} {
		var got string
		srv := newTestServer(t, http.StatusCreated, "", func(r receivedRequest) { got = r.authorization })
		client := zohocpaas.New(srv.URL, key, srv.Client())
		if _, err := client.Email.Send(t.Context(), testEmail); err != nil {
			t.Fatalf("key %q: Send: %v", key, err)
		}
		if want := "Zoho-enczapikey " + testAPIKey; got != want {
			t.Errorf("key %q: Authorization = %q, want %q", key, got, want)
		}
	}
}

func TestNewTrimsTrailingSlashFromBaseURL(t *testing.T) {
	var got string
	srv := newTestServer(t, http.StatusCreated, "", func(r receivedRequest) { got = r.path })

	client := zohocpaas.New(srv.URL+"/", testAPIKey, srv.Client())
	if _, err := client.Email.Send(t.Context(), testEmail); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if got != "/v1.1/email" {
		t.Errorf("path = %q, want /v1.1/email", got)
	}
}

func TestNewWithNilHTTPClientUsesDefaultClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"request_id":"req-1"}`)
	}))
	t.Cleanup(srv.Close)

	client := zohocpaas.New(srv.URL, testAPIKey, nil)
	requestID, err := client.Email.Send(t.Context(), testEmail)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if requestID != "req-1" {
		t.Errorf("request ID = %q, want req-1", requestID)
	}
}

func TestClientSetsRequestHeaders(t *testing.T) {
	var got receivedRequest
	srv := newTestServer(t, http.StatusCreated, "", func(r receivedRequest) { got = r })

	if _, err := newTestClient(srv).Email.Send(t.Context(), testEmail); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if got.method != http.MethodPost {
		t.Errorf("method = %s, want POST", got.method)
	}
	if got.authorization != "Zoho-enczapikey "+testAPIKey {
		t.Errorf("Authorization = %q", got.authorization)
	}
	if got.contentType != "application/json" || got.accept != "application/json" {
		t.Errorf("Content-Type = %q, Accept = %q, want application/json", got.contentType, got.accept)
	}
}

func TestClientAcceptsAny2xxStatus(t *testing.T) {
	// A 2xx status means that the API accepted the request; a body that cannot be decoded must not turn it into an
	// error that would invite a second send.
	for _, status := range []int{http.StatusOK, http.StatusCreated, http.StatusAccepted} {
		for _, body := range []string{"", "not JSON", `{"request_id": 42}`} {
			srv := newTestServer(t, status, body, nil)
			requestID, err := newTestClient(srv).Email.Send(t.Context(), testEmail)
			if err != nil {
				t.Errorf("status %d, body %q: %v", status, body, err)
			}
			if requestID != "" {
				t.Errorf("status %d, body %q: request ID = %q, want empty", status, body, requestID)
			}
		}
	}
}

func TestClientTransportError(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	baseURL, httpClient := srv.URL, srv.Client()
	srv.Close() // Nothing listens any more.

	client := zohocpaas.New(baseURL, testAPIKey, httpClient)
	_, err := client.Email.Send(t.Context(), testEmail)
	assertEmailRequestError(t, err)
	if !errors.Is(err, zohocpaas.ErrTransport) {
		t.Fatalf("error = %v, want ErrTransport", err)
	}
	if _, ok := errors.AsType[*zohocpaas.APIError](err); ok {
		t.Errorf("transport error is an *APIError: %v", err)
	}
	if errors.Is(err, zohocpaas.ErrValidation) {
		t.Errorf("transport error matches ErrValidation: %v", err)
	}
	urlErr, ok := errors.AsType[*url.Error](err)
	if !ok || urlErr.URL != baseURL+"/v1.1/email" {
		t.Fatalf("expected the original URL error, got %v", err)
	}
}

// newBlockingServer starts a TLS server that does not respond until the client gives up on the request.
func newBlockingServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		// The server notices that the client closed the connection only after the request body has been read.
		_, _ = io.Copy(io.Discard, r.Body)
		<-r.Context().Done()
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestClientHonorsContextCancellation(t *testing.T) {
	srv := newBlockingServer(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := newTestClient(srv).Email.Send(ctx, testEmail)
	assertEmailRequestError(t, err)
	if !errors.Is(err, context.Canceled) || !errors.Is(err, zohocpaas.ErrTransport) {
		t.Fatalf("error = %v, want context.Canceled and ErrTransport", err)
	}
}

func TestClientHonorsContextDeadline(t *testing.T) {
	srv := newBlockingServer(t)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()

	_, err := newTestClient(srv).Email.Send(ctx, testEmail)
	assertEmailRequestError(t, err)
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, zohocpaas.ErrTransport) {
		t.Fatalf("error = %v, want context.DeadlineExceeded and ErrTransport", err)
	}
}

func TestClientRejectsInvalidBaseURL(t *testing.T) {
	client := zohocpaas.New("https://exa mple.com/%zz", testAPIKey, nil)
	_, err := client.Email.Send(t.Context(), testEmail)
	assertEmailRequestError(t, err)
	if !errors.Is(err, zohocpaas.ErrValidation) {
		t.Fatalf("error = %v, want ErrValidation", err)
	}
	assertNoSensitiveData(t, err, "exa mple", "%zz")
}

func TestClientLimitsResponseBodySize(t *testing.T) {
	// A response that exceeds the limit is cut off and cannot be decoded; the status still decides the outcome.
	body := `{"error":{"code":"TM_3201","message":"` + strings.Repeat("x", 128<<10) + `"}}`
	srv := newTestServer(t, http.StatusBadRequest, body, nil)

	_, err := newTestClient(srv).Email.Send(t.Context(), testEmail)
	apiErr, ok := errors.AsType[*zohocpaas.APIError](err)
	if !ok {
		t.Fatalf("error = %v, want an *APIError", err)
	}
	if apiErr.StatusCode != http.StatusBadRequest || apiErr.Code != "" {
		t.Errorf("APIError = %+v, want status 400 without code", *apiErr)
	}
}

func TestClientIsSafeForConcurrentUse(t *testing.T) {
	var counter atomic.Int64
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		_, _ = fmt.Fprintf(w, `{"request_id":"req-%d"}`, counter.Add(1))
	}))
	// The HTTP client may dial more connections than it uses; closing the server during their TLS handshake is
	// expected here and not worth a log line.
	srv.Config.ErrorLog = log.New(io.Discard, "", 0)
	srv.StartTLS()
	t.Cleanup(srv.Close)
	client := newTestClient(srv)

	const senders = 32
	var (
		wg   sync.WaitGroup
		mu   sync.Mutex
		seen = make(map[string]bool)
	)
	for range senders {
		wg.Go(func() {
			requestID, err := client.Email.Send(t.Context(), testEmail)
			if err != nil {
				t.Errorf("Send: %v", err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			seen[requestID] = true
		})
	}
	wg.Wait()
	if len(seen) != senders {
		t.Errorf("distinct request IDs = %d, want %d", len(seen), senders)
	}
}

type failingTransport struct{ cause error }

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, f.cause
}

func TestTransportErrorPreservesCause(t *testing.T) {
	cause := errors.New("custom transport failure")
	client := zohocpaas.New("https://example.com", testAPIKey, &http.Client{Transport: failingTransport{cause}})
	_, err := client.Email.Send(t.Context(), testEmail)
	assertEmailRequestError(t, err)
	if !errors.Is(err, zohocpaas.ErrTransport) || !errors.Is(err, cause) {
		t.Fatalf("transport error does not preserve its category and cause")
	}
	if !strings.Contains(err.Error(), cause.Error()) {
		t.Errorf("missing transport cause in %q", err)
	}
}

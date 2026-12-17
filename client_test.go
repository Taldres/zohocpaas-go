package zohocpaas_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/iotest"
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

// newResponseServer starts a TLS server that responds to every request with status, the fields of header, and body.
func newResponseServer(t *testing.T, status int, header http.Header, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		maps.Copy(w.Header(), header)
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
			client := newTestClient(srv)
			requestID, err := client.Email.Send(t.Context(), testEmail)
			if err != nil {
				t.Errorf("status %d, body %q: %v", status, body, err)
			}
			if requestID != "" {
				t.Errorf("status %d, body %q: request ID = %q, want empty", status, body, requestID)
			}

			resp, err := client.Email.SendWithResponse(t.Context(), testEmail)
			if err != nil {
				t.Errorf("status %d, body %q: %v", status, body, err)
				continue
			}
			if resp.RequestID != "" || resp.StatusCode != status || string(resp.Raw) != body ||
				resp.Truncated || resp.ReadErr != nil {
				t.Errorf("status %d, body %q: response = %+v, want the status and body without request ID",
					status, body, *resp)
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

// responseBodyLimit is the number of bytes of a response body that SendResponse.Raw and APIError.Raw hold at most.
const responseBodyLimit = 64 << 10

func TestClientKeepsResponseBodyUpToLimit(t *testing.T) {
	// The limit applies to every status. Only a body longer than the limit is truncated.
	for _, status := range []int{http.StatusCreated, http.StatusBadRequest} {
		for _, size := range []int{responseBodyLimit, responseBodyLimit + 1} {
			t.Run(fmt.Sprintf("status %d, %d bytes", status, size), func(t *testing.T) {
				// Bytes that differ along the body show which part of it Raw holds.
				body := strings.Repeat("0123456789abcdef", size/16+1)[:size]
				srv := newTestServer(t, status, body, nil)

				var raw []byte
				var truncated bool
				var readErr error
				resp, err := newTestClient(srv).Email.SendWithResponse(t.Context(), testEmail)
				if apiErr, ok := errors.AsType[*zohocpaas.APIError](err); ok {
					raw, truncated, readErr = apiErr.Raw, apiErr.Truncated, apiErr.ReadErr
				} else if err == nil {
					raw, truncated, readErr = resp.Raw, resp.Truncated, resp.ReadErr
				} else {
					t.Fatalf("SendWithResponse: %v", err)
				}

				if want := size > responseBodyLimit; truncated != want {
					t.Errorf("Truncated = %t, want %t", truncated, want)
				}
				if len(raw) != responseBodyLimit || string(raw) != body[:responseBodyLimit] {
					t.Errorf("Raw holds %d bytes, want the first %d bytes of the body", len(raw), responseBodyLimit)
				}
				if readErr != nil {
					t.Errorf("ReadErr = %v, want nil", readErr)
				}
			})
		}
	}
}

// failingBodyTransport responds with status and a body that returns data and then fails with err.
type failingBodyTransport struct {
	status int
	data   string
	err    error
}

func (f failingBodyTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: f.status,
		Header:     http.Header{"Retry-After": {"30"}},
		Body:       io.NopCloser(io.MultiReader(strings.NewReader(f.data), iotest.ErrReader(f.err))),
	}, nil
}

// headerTransport responds with status, an empty JSON object, and header, which it keeps, as a transport that reuses
// or changes its header maps can.
type headerTransport struct {
	status int
	header http.Header
}

func (h headerTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: h.status, Header: h.header, Body: io.NopCloser(strings.NewReader("{}"))}, nil
}

func TestClientCopiesResponseHeaders(t *testing.T) {
	for _, status := range []int{http.StatusCreated, http.StatusTooManyRequests} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			header := http.Header{"Retry-After": {"30"}, "X-Values": {"a", "b"}}
			client := zohocpaas.New("https://example.com", testAPIKey, &http.Client{Transport: headerTransport{status, header}})
			resp, err := client.Email.SendWithResponse(t.Context(), testEmail)
			var got http.Header
			if apiErr, ok := errors.AsType[*zohocpaas.APIError](err); ok {
				got = apiErr.Header
			} else if err != nil {
				t.Fatalf("SendWithResponse: %v", err)
			} else {
				got = resp.Header
			}

			// The transport changes its map and the value slices that it returned.
			header["X-Values"][0] = "changed"
			header["Retry-After"][0] = "0"
			header.Add("X-Values", "c")
			header.Set("X-New", "1")
			header.Del("Retry-After")

			want := http.Header{"Retry-After": {"30"}, "X-Values": {"a", "b"}}
			if !maps.EqualFunc(got, want, slices.Equal) {
				t.Errorf("Header = %v, want %v", got, want)
			}
		})
	}
}

func TestClientKeepsBodyReadBeforeError(t *testing.T) {
	cause := errors.New("connection reset while reading the body")
	const partial = `{"request_id":"req-1","mess`
	newClient := func(status int) *zohocpaas.Client {
		return zohocpaas.New("https://example.com", testAPIKey,
			&http.Client{Transport: failingBodyTransport{status: status, data: partial, err: cause}})
	}

	t.Run("2xx", func(t *testing.T) {
		// The API accepted the email. An error would invite a second send, so the read error is only reported.
		resp, err := newClient(http.StatusCreated).Email.SendWithResponse(t.Context(), testEmail)
		if err != nil {
			t.Fatalf("SendWithResponse: %v", err)
		}
		if !errors.Is(resp.ReadErr, cause) {
			t.Errorf("ReadErr = %v, want %v", resp.ReadErr, cause)
		}
		if string(resp.Raw) != partial || resp.Truncated {
			t.Errorf("Raw = %q, Truncated = %t, want %q and false", resp.Raw, resp.Truncated, partial)
		}
		if resp.StatusCode != http.StatusCreated || resp.RequestID != "" {
			t.Errorf("status = %d, request ID = %q, want 201 and no ID from an incomplete body",
				resp.StatusCode, resp.RequestID)
		}
		if _, err := newClient(http.StatusCreated).Email.Send(t.Context(), testEmail); err != nil {
			t.Errorf("Send: %v", err)
		}
	})

	t.Run("2xx with a complete body", func(t *testing.T) {
		// A read error after the last byte of the JSON costs nothing that the SDK decodes, so the request ID stays,
		// as Send has always returned it.
		client := zohocpaas.New("https://example.com", testAPIKey, &http.Client{
			Transport: failingBodyTransport{status: http.StatusCreated, data: `{"request_id":"req-1"}`, err: cause},
		})
		resp, err := client.Email.SendWithResponse(t.Context(), testEmail)
		if err != nil {
			t.Fatalf("SendWithResponse: %v", err)
		}
		if resp.RequestID != "req-1" || !errors.Is(resp.ReadErr, cause) {
			t.Errorf("request ID = %q, ReadErr = %v, want req-1 and %v", resp.RequestID, resp.ReadErr, cause)
		}
	})

	t.Run("2xx with a body of exactly the limit", func(t *testing.T) {
		// The error ends the body exactly at the limit: it is not cut off at the limit but incomplete.
		data := strings.Repeat("x", responseBodyLimit)
		client := zohocpaas.New("https://example.com", testAPIKey, &http.Client{
			Transport: failingBodyTransport{status: http.StatusCreated, data: data, err: cause},
		})
		resp, err := client.Email.SendWithResponse(t.Context(), testEmail)
		if err != nil {
			t.Fatalf("SendWithResponse: %v", err)
		}
		if len(resp.Raw) != responseBodyLimit || resp.Truncated || !errors.Is(resp.ReadErr, cause) {
			t.Errorf("len(Raw) = %d, Truncated = %t, ReadErr = %v, want %d, false, and %v",
				len(resp.Raw), resp.Truncated, resp.ReadErr, responseBodyLimit, cause)
		}
	})

	t.Run("non-2xx", func(t *testing.T) {
		_, err := newClient(http.StatusServiceUnavailable).Email.SendWithResponse(t.Context(), testEmail)
		assertEmailRequestError(t, err)
		apiErr, ok := errors.AsType[*zohocpaas.APIError](err)
		if !ok {
			t.Fatalf("error = %v, want an *APIError", err)
		}
		if !errors.Is(apiErr.ReadErr, cause) {
			t.Errorf("ReadErr = %v, want %v", apiErr.ReadErr, cause)
		}
		if string(apiErr.Raw) != partial || apiErr.Truncated {
			t.Errorf("Raw = %q, Truncated = %t, want %q and false", apiErr.Raw, apiErr.Truncated, partial)
		}
		if apiErr.StatusCode != http.StatusServiceUnavailable || apiErr.Header.Get("Retry-After") != "30" {
			t.Errorf("status = %d, Retry-After = %q, want 503 and 30", apiErr.StatusCode, apiErr.Header.Get("Retry-After"))
		}
		// The status decides the outcome. The read error is kept for inspection but changes neither the
		// classification nor the text of the error.
		if errors.Is(err, cause) || errors.Is(err, zohocpaas.ErrTransport) {
			t.Errorf("error = %v, want neither the read error nor ErrTransport in its chain", err)
		}
		if want := "zohocpaas: email: 503 Service Unavailable"; err.Error() != want {
			t.Errorf("error = %q, want %q", err, want)
		}
	})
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

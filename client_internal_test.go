package zohocpaas

import (
	"errors"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// roundTripperFunc adapts a function to http.RoundTripper.
type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPostRejectsBodyThatCannotBeEncoded(t *testing.T) {
	// No request type of this package fails to encode, so the check is reached only through post itself.
	httpClient := &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
		t.Error("a request was sent")
		return nil, errors.New("unexpected request")
	})}
	c, err := New("cpaas.zoho.eu", "test-api-key", httpClient)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = c.post(t.Context(), emailPath, c.Email.authorization, map[string]float64{"amount": math.Inf(1)})
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("error = %v, want ErrValidation", err)
	}
	// The encoding error quotes the value it could not encode; the returned error must not.
	for _, leaked := range []string{"Inf", "amount", "unsupported"} {
		if strings.Contains(err.Error(), leaked) {
			t.Errorf("error %q contains %q", err, leaked)
		}
	}
}

func TestNewWithNilHTTPClientUsesDefaultTimeout(t *testing.T) {
	c, err := New("cpaas.zoho.eu", "test-api-key", nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if c.httpClient == nil || c.httpClient.Timeout != defaultTimeout || c.httpClient.Transport != nil {
		t.Errorf("HTTP client = %+v, want the default transport with a timeout of %v", c.httpClient, defaultTimeout)
	}
}

func TestDefaultHTTPClientDoesNotFollowRedirects(t *testing.T) {
	var followed atomic.Bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != emailPath {
			followed.Store(true)
			w.WriteHeader(http.StatusCreated)
			return
		}
		http.Redirect(w, r, "/moved", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(srv.Close)

	c, err := New(srv.URL, "test-api-key", nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	// Only the transport changes, so that the client trusts the test server. The redirect policy stays the default's.
	c.httpClient.Transport = srv.Client().Transport

	_, err = c.Email.Send(t.Context(), Email{
		From:    Address{Address: "sender@example.com"},
		To:      []Address{{Address: "recipient@example.com"}},
		Subject: "Subject",
		Text:    "Body",
	})
	apiErr, ok := errors.AsType[*APIError](err)
	if !ok {
		t.Fatalf("error = %v, want an *APIError", err)
	}
	if apiErr.StatusCode != http.StatusTemporaryRedirect || apiErr.Header.Get("Location") != "/moved" {
		t.Errorf("status = %d, Location = %q, want 307 and /moved", apiErr.StatusCode, apiErr.Header.Get("Location"))
	}
	if !errors.As(err, new(*RequestError)) {
		t.Errorf("error = %v, want a *RequestError", err)
	}
	if followed.Load() {
		t.Error("the default HTTP client followed the redirect")
	}
}

func TestNewUsesSuppliedHTTPClientUnchanged(t *testing.T) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := &http.Transport{}
	supplied := &http.Client{Transport: transport, Jar: jar, Timeout: 3 * time.Second}

	c, err := New("cpaas.zoho.eu", "test-api-key", supplied)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if c.httpClient != supplied {
		t.Error("New did not use the supplied HTTP client itself")
	}
	if supplied.Transport != transport || supplied.Jar != jar || supplied.Timeout != 3*time.Second || supplied.CheckRedirect != nil {
		t.Errorf("supplied HTTP client = %+v, want it unchanged", supplied)
	}
}

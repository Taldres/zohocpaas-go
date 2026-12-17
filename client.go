package zohocpaas

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// MaxIdempotencyKeyLength is the maximum number of characters in an idempotency key.
const MaxIdempotencyKeyLength = 100

const (
	// defaultTimeout bounds a request when New is given no HTTP client.
	defaultTimeout = 10 * time.Second
	// maxResponseSize limits how much of a response body the client keeps. API responses are far smaller.
	maxResponseSize = 64 << 10
	// authorizationScheme is the scheme of the Authorization header for an API key.
	authorizationScheme = "Zoho-enczapikey"
)

// Client provides access to Zoho CPaaS services.
//
// A Client is safe for concurrent use by multiple goroutines.
type Client struct {
	// Email provides access to transactional email operations.
	Email *EmailService

	baseURL    string
	httpClient *http.Client
}

// New returns a client for the API at host.
//
// host is the API host of the account's data center as the Agent's SMTP/API tab shows it, such as cpaas.zoho.eu or
// cpaas.zoho.com. An https URL without a path, such as https://cpaas.zoho.eu, names the same host. A single trailing
// slash is optional: cpaas.zoho.eu/ and https://cpaas.zoho.eu/ name it as well. A custom domain, an IPv4 address, a
// bracketed IPv6 address, and an explicit port are allowed. The client always builds the initial request of a send
// with HTTPS and adds the API version itself. apiKey is the email API key from the same tab, with or without its
// "Zoho-enczapikey" prefix. Zoho CPaaS generates a separate API key for each channel of an Agent. New ignores
// whitespace around both values, as in values read from a file.
//
// The HTTP client decides what happens after a redirect. If httpClient is nil, New uses an HTTP client with a timeout
// of 10 seconds that does not follow redirects: a 3xx response is returned as an [APIError]. New uses an HTTP client
// that the caller passes as it is, so its redirect policy, transport, timeout, and cookie jar apply. Such a client
// controls every request after the initial one: without a CheckRedirect function it follows redirects, also to another
// host or to a plain HTTP URL. Pass one to set another timeout, a proxy, or a transport for tests.
//
// New returns an error that matches [ErrInvalidConfig] if host has a scheme other than https, user information, a path
// other than a single trailing slash, a query, or a fragment, if its host name or port is empty, if its port is not
// from 1 to 65535, or if it is otherwise not a host name or IP address with an optional port. It does so as well if
// apiKey is empty or contains control characters. The error names the rule, never the value. New does not resolve the
// host or contact the API, so a host that cannot be reached or a key that Zoho rejects shows only when a request is
// sent.
func New(host, apiKey string, httpClient *http.Client) (*Client, error) {
	baseURL, err := hostBaseURL(host)
	if err != nil {
		return nil, err
	}
	key, err := bareAPIKey(apiKey)
	if err != nil {
		return nil, err
	}
	if httpClient == nil {
		httpClient = &http.Client{
			Timeout: defaultTimeout,
			// A redirect would send the email to another URL. The 3xx response is reported as an APIError instead.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	c := &Client{baseURL: baseURL, httpClient: httpClient}
	c.Email = &EmailService{client: c, authorization: authorizationScheme + " " + key}
	return c, nil
}

// configError returns an error that matches [ErrInvalidConfig] with reason. reason must not quote the value.
func configError(reason string) error {
	return &localError{kind: ErrInvalidConfig, reason: reason}
}

// hostBaseURL returns the base URL of the API at host: https:// followed by the host and its port, if any. host is a
// host name or IP address with an optional port, bare or as an https URL without a path. A single trailing slash is
// optional.
func hostBaseURL(host string) (string, error) {
	raw := strings.TrimSpace(host)
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil || u.Scheme == "":
		// The parsing error quotes the value, so it is not wrapped.
		return "", configError("host must be a host name or IP address with an optional port, such as cpaas.zoho.eu")
	case u.Scheme != "https":
		return "", configError("scheme must be https")
	case u.Hostname() == "":
		return "", configError("host name is empty")
	case u.User != nil:
		return "", configError("host must not include user information")
	case u.Path != "" && u.Path != "/":
		return "", configError("host must not include a path; the client adds the API version")
	case strings.ContainsAny(raw, "?#"):
		// url.Parse keeps no trace of an empty fragment, so the value itself is searched. Neither character can
		// appear in a host.
		return "", configError("host must not include a query or fragment")
	case strings.HasSuffix(u.Host, ":"):
		return "", configError("port is empty")
	}
	if port := u.Port(); port != "" {
		// url.Parse has checked that the port consists of digits only.
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return "", configError("port must be between 1 and 65535")
		}
	}
	// String escapes the host again, such as the zone of an IPv6 address, which url.Parse unescaped.
	return (&url.URL{Scheme: "https", Host: u.Host}).String(), nil
}

// bareAPIKey returns apiKey without surrounding whitespace and without its scheme prefix, which the key may carry when
// it is copied together with it.
func bareAPIKey(apiKey string) (string, error) {
	key := strings.TrimSpace(apiKey)
	n := len(authorizationScheme)
	if len(key) >= n && strings.EqualFold(key[:n], authorizationScheme) && (len(key) == n || key[n] == ' ' || key[n] == '\t') {
		key = strings.TrimSpace(key[n:])
	}
	if key == "" {
		return "", configError("API key is empty")
	}
	// A control character makes the Authorization header invalid, and the HTTP client would refuse the request only
	// when it is sent.
	if strings.ContainsFunc(key, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return "", configError("API key contains control characters")
	}
	return key, nil
}

// validateIdempotencyKey checks the length limit that the API applies to the idempotency keys of every channel.
func validateIdempotencyKey(key string) error {
	if utf8.RuneCountInString(key) > MaxIdempotencyKeyLength {
		return &localError{kind: ErrValidation, reason: fmt.Sprintf("idempotency key exceeds %d characters", MaxIdempotencyKeyLength)}
	}
	return nil
}

// post sends body as JSON to path with the given Authorization header value. For a 2xx response it returns the status,
// headers, and body and leaves decoding the body to the caller; for any other status it returns an *APIError.
func (c *Client) post(ctx context.Context, path, authorization string, body any) (SendResponse, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		// The cause is not wrapped: an encoding error may quote a value of the request.
		return SendResponse{}, &localError{kind: ErrValidation, reason: "request body cannot be encoded"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		// New accepts only a valid host, so the remaining cause is a nil context.
		return SendResponse{}, &localError{kind: ErrValidation, reason: "HTTP request cannot be created (nil context)"}
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return SendResponse{}, fmt.Errorf("%w: %w", ErrTransport, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, truncated, readErr := readBody(resp.Body)

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		apiErr := newAPIError(resp.StatusCode, data)
		apiErr.Header, apiErr.Raw, apiErr.Truncated, apiErr.ReadErr = resp.Header.Clone(), data, truncated, readErr
		return SendResponse{}, apiErr
	}
	// A 2xx status means that the API accepted the request, even if the body cannot be read in full or decoded. An
	// error here would invite a retry that sends the message twice.
	return SendResponse{
		StatusCode: resp.StatusCode,
		Header:     resp.Header.Clone(),
		Raw:        data,
		Truncated:  truncated,
		ReadErr:    readErr,
	}, nil
}

// readBody reads a response body up to maxResponseSize bytes. It reads one byte more to tell a body of exactly that
// size from a longer one, which it reports as truncated. err is the error that ended reading early, if any; data then
// holds the bytes read before it.
func readBody(body io.Reader) (data []byte, truncated bool, err error) {
	data, err = io.ReadAll(io.LimitReader(body, maxResponseSize+1))
	if len(data) > maxResponseSize {
		return data[:maxResponseSize], true, err
	}
	return data, false, err
}

// SendResponse describes a 2xx response to a send request, such as one made with [EmailService.SendWithResponse].
// A 2xx status means that Zoho accepted the message. Use webhooks to track delivery.
//
// A failed request returns no SendResponse. For a non-2xx response, the returned error holds an [APIError] with the
// status, headers, and body of the response instead.
//
// The body does not change the outcome. A body that is empty, not JSON, longer than 64 KiB, or that could not be read
// in full still belongs to an accepted message, and the request returns no error. Retrying because of the body would
// send the message twice.
//
// Header, Raw, and ReadErr may contain sensitive data. Log chosen fields rather than the SendResponse as a whole,
// which prints them.
type SendResponse struct {
	// RequestID identifies the request in Zoho's logs and webhook events. It is empty if the body omits it or it
	// cannot be decoded. An empty ID alone is insufficient reason to retry.
	RequestID string
	// StatusCode is the HTTP response status code, such as 201 or 202.
	StatusCode int
	// Header holds a copy of the response headers, which a custom HTTP transport cannot change afterwards. It may
	// contain sensitive data.
	Header http.Header
	// Raw is the response body as read, at most 64 KiB. It keeps the fields that the SDK does not read and a body that
	// is not JSON. Raw is the complete body only if Truncated is false and ReadErr is nil. It may contain sensitive
	// data.
	Raw []byte
	// Truncated reports whether the body is longer than 64 KiB. Raw then holds its first 64 KiB.
	Truncated bool
	// ReadErr is the error that ended reading the body early, or nil. Raw then holds the bytes read before it. The
	// message was accepted all the same, so ReadErr alone is no reason to retry. Its text comes from the HTTP client
	// and may contain network details.
	ReadErr error
}

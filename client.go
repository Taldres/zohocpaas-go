package zohocpaas

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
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

// New returns a client for the API at baseURL.
//
// baseURL is the API host for the account's data center, such as https://cpaas.zoho.eu or
// https://cpaas.zoho.com. apiKey is the email API key from the Agent's SMTP/API tab, with or
// without its "Zoho-enczapikey" prefix. Zoho CPaaS generates a separate API key for each channel of an Agent.
//
// If httpClient is nil, New uses an HTTP client with a timeout of 10 seconds. Pass an HTTP client to set another
// timeout, a proxy, or a transport for tests.
func New(baseURL, apiKey string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}
	c := &Client{baseURL: strings.TrimRight(baseURL, "/"), httpClient: httpClient}
	c.Email = &EmailService{client: c, authorization: apiKeyAuthorization(apiKey)}
	return c
}

// apiKeyAuthorization returns the Authorization header value for apiKey. It accepts the key with or without the
// scheme prefix and ignores surrounding whitespace, as in a key read from a file.
func apiKeyAuthorization(apiKey string) string {
	key := strings.TrimSpace(apiKey)
	n := len(authorizationScheme)
	if len(key) > n && strings.EqualFold(key[:n], authorizationScheme) && (key[n] == ' ' || key[n] == '\t') {
		key = strings.TrimSpace(key[n:])
	}
	return authorizationScheme + " " + key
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
		// The cause is not wrapped: a URL parsing error quotes the URL.
		return SendResponse{}, &localError{kind: ErrValidation,
			reason: "HTTP request cannot be created (invalid base URL or nil context)"}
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

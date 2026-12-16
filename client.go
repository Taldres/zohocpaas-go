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
	// maxResponseSize limits how much of a response body is read. API responses are far smaller.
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
		return fmt.Errorf("%w: idempotency key exceeds %d characters", ErrValidation, MaxIdempotencyKeyLength)
	}
	return nil
}

// post sends body as JSON to path with the given Authorization header value. For a 2xx response it decodes the
// response body into out; for any other status it returns an *APIError.
func (c *Client) post(ctx context.Context, path, authorization string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		// The cause is not wrapped: an encoding error may quote a value of the request.
		return fmt.Errorf("%w: request body cannot be encoded", ErrValidation)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		// The cause is not wrapped: a URL parsing error quotes the URL.
		return fmt.Errorf("%w: HTTP request cannot be created (invalid base URL or nil context)", ErrValidation)
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrTransport, err)
	}
	defer func() { _ = resp.Body.Close() }()
	// A body that cannot be read in full is handled like a body that cannot be decoded.
	data, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return newAPIError(resp.StatusCode, data)
	}
	// A 2xx status means that the API accepted the request, even if the body cannot be decoded. An error here would
	// invite a retry that sends the message twice.
	_ = json.Unmarshal(data, out)
	return nil
}

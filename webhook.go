package zohocpaas

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// SignatureHeader is the name of the HTTP header that carries the signature of a webhook request.
const SignatureHeader = "producer-signature"

// signatureAlgorithm is the only signing algorithm that Zoho CPaaS documents.
const signatureAlgorithm = "HmacSHA256"

// EventType identifies a webhook event by its name in the payload, such as "hardbounce" or "sms_delivered".
type EventType string

// WebhookEvent represents a single verified webhook event.
//
// Unrecognized events retain their original event name and any available IDs.
type WebhookEvent struct {
	// Channel identifies the originating channel, or [ChannelUnknown] if it
	// cannot be determined. An unrecognized event can still have a known channel.
	Channel Channel
	// Type identifies the event.
	Type EventType
	// RequestID identifies the original send request. It is required for recognized email events
	// and may be empty for other events.
	RequestID string
	// WebhookRequestID identifies the webhook request. If omitted, it is empty.
	// Only use a nonempty ID for deduplication.
	WebhookRequestID string
	// MailAgentKey identifies the Mail Agent that the event belongs to. If omitted, it is empty.
	MailAgentKey string
	// Email contains details for recognized email events. It may be nil even
	// when Channel is [ChannelEmail].
	Email *EmailEvent
}

// ParseWebhook verifies the signature of a webhook request and parses its event.
//
// Pass the original request body, the value of [SignatureHeader], and the Agent's
// webhook authentication key. Use errors.Is with [ErrInvalidSignature] for verification
// failures or [ErrInvalidPayload] for malformed signed events.
//
// For unrecognized event types, ParseWebhook preserves the event name and IDs.
// An email_info object identifies the email channel unless its object marker
// contradicts that identification. Event name prefixes alone do not identify a channel.
//
// ParseWebhook does not check the timestamp in the signature header. The signature covers only the body, so the
// timestamp can be changed without invalidating the signature and does not protect against a replayed request.
func ParseWebhook(body []byte, signature, authenticationKey string) (WebhookEvent, error) {
	if err := verifySignature(body, signature, authenticationKey); err != nil {
		return WebhookEvent{}, err
	}
	return parseWebhookEvent(body)
}

// verifySignature checks the HMAC-SHA256 of body under authenticationKey against signature, which has the form
// "ts=<milliseconds>;s=<URL-encoded Base64>;s-algorithm=HmacSHA256".
func verifySignature(body []byte, signature, authenticationKey string) error {
	if authenticationKey == "" {
		return fmt.Errorf("%w: no authentication key configured", ErrInvalidSignature)
	}
	var sig, algorithm string
	for part := range strings.SplitSeq(signature, ";") {
		name, value, _ := strings.Cut(part, "=")
		switch strings.TrimSpace(name) {
		case "s":
			sig = strings.TrimSpace(value)
		case "s-algorithm":
			algorithm = strings.TrimSpace(value)
		}
	}
	// The algorithm comes with the request, so it is only compared, never used to select the MAC.
	if algorithm != signatureAlgorithm || sig == "" {
		return ErrInvalidSignature
	}
	// Unlike QueryUnescape, PathUnescape keeps a "+" of a Base64 signature that arrives unescaped.
	unescaped, err := url.PathUnescape(sig)
	if err != nil {
		return ErrInvalidSignature
	}
	got, err := base64.StdEncoding.DecodeString(unescaped)
	if err != nil {
		return ErrInvalidSignature
	}
	mac := hmac.New(sha256.New, []byte(authenticationKey))
	mac.Write(body)
	if !hmac.Equal(got, mac.Sum(nil)) {
		return ErrInvalidSignature
	}
	return nil
}

// webhookPayload is the envelope that the webhook requests of every channel share.
type webhookPayload struct {
	EventName        json.RawMessage `json:"event_name"`
	EventMessage     json.RawMessage `json:"event_message"`
	WebhookRequestID string          `json:"webhook_request_id"`
	MailAgentKey     string          `json:"mailagent_key"`
}

// eventMessage is the part of event_message that every channel shares.
type eventMessage struct {
	RequestID string `json:"request_id"`
}

func parseWebhookEvent(body []byte) (WebhookEvent, error) {
	var p webhookPayload
	if json.Unmarshal(body, &p) != nil {
		return WebhookEvent{}, payloadError("body is not a JSON object")
	}
	var name string
	if err := single(p.EventName, &name, "event_name"); err != nil {
		return WebhookEvent{}, err
	}
	if strings.TrimSpace(name) == "" {
		return WebhookEvent{}, payloadError("event_name is empty")
	}
	var message json.RawMessage
	if err := single(p.EventMessage, &message, "event_message"); err != nil {
		return WebhookEvent{}, err
	}
	var m eventMessage
	if json.Unmarshal(message, &m) != nil {
		return WebhookEvent{}, payloadError("event_message is not a JSON object")
	}
	event := WebhookEvent{
		Type:             EventType(name),
		RequestID:        m.RequestID,
		WebhookRequestID: p.WebhookRequestID,
		MailAgentKey:     p.MailAgentKey,
	}

	if eventType, ok := emailEventType(name); ok {
		if strings.TrimSpace(m.RequestID) == "" {
			return WebhookEvent{}, payloadError("request_id is missing")
		}
		email, err := parseEmailEvent(eventType, message)
		if err != nil {
			return WebhookEvent{}, err
		}
		event.Channel = ChannelEmail
		event.Type, event.Email = eventType, email
	} else if hasEmailInfo(message) {
		event.Channel = ChannelEmail
	}
	return event, nil
}

// eventDetails decodes the single entry of details in the single entry of event_data, where every channel reports
// the details of its event.
func eventDetails[T any](eventData json.RawMessage, v *T) error {
	var data struct {
		Details json.RawMessage `json:"details"`
	}
	if err := single(eventData, &data, "event_data"); err != nil {
		return err
	}
	return single(data.Details, v, "details")
}

// single decodes the value of field, which the payload wraps in a list of one. A list of several values is
// rejected, because decoding only the first would drop the others silently.
func single[T any](raw json.RawMessage, v *T, field string) error {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return payloadError("%s is missing", field)
	}
	if raw[0] != '[' {
		if json.Unmarshal(raw, v) != nil {
			return payloadError("%s has an unexpected type", field)
		}
		return nil
	}
	var list []*T
	if json.Unmarshal(raw, &list) != nil {
		return payloadError("%s has an unexpected type", field)
	}
	if len(list) != 1 {
		return payloadError("%s contains %d values, expected 1", field, len(list))
	}
	if list[0] == nil {
		return payloadError("%s is missing", field)
	}
	*v = *list[0]
	return nil
}

// payloadError returns an error that wraps ErrInvalidPayload. Its message must not contain a value of the payload.
func payloadError(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalidPayload}, args...)...)
}

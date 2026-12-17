package zohocpaas

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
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
	// Raw is a copy of the verified body. It holds everything that Zoho sent, also the fields that the SDK does not
	// read or could not read, and with them personal data such as addresses.
	Raw json.RawMessage
	// MalformedFields lists the paths of the fields that the SDK reads but could not: a field of an unexpected type
	// or format, an identifier or address of only white space, one that every event of its type carries and that is
	// missing, or fields that name different recipients. Their typed fields are the zero value, and Raw holds what Zoho sent. A path such as
	// "event_message.email_info.processed_time" names a field and contains no value of the payload; a path into a
	// list, such as "event_message.email_info.to.email_address.name", names no entry.
	MalformedFields []string
}

// ParseWebhook verifies the signature of a webhook request as [VerifyWebhookSignature] does and then parses its event.
//
// Pass the original request body, the value of [SignatureHeader], and the Agent's
// webhook authentication key. Use errors.Is with [ErrInvalidSignature] for verification
// failures or [ErrInvalidPayload] for a signed body that is not one event: a body that is
// not a JSON object, a missing or blank event name, or several values where the payload
// carries one. Any other deviation from the expected payload leaves the fields concerned
// empty and lists them in [WebhookEvent.MalformedFields].
//
// For unrecognized event types, ParseWebhook preserves the event name and IDs.
// An email_info object identifies the email channel unless its object marker
// contradicts that identification. Event name prefixes alone do not identify a channel.
//
// ParseWebhook does not check the timestamp in the signature header. The signature covers only the body, so the
// timestamp can be changed without invalidating the signature and does not protect against a replayed request.
func ParseWebhook(body []byte, signature, authenticationKey string) (WebhookEvent, error) {
	if err := VerifyWebhookSignature(body, signature, authenticationKey); err != nil {
		return WebhookEvent{}, err
	}
	return parseWebhookEvent(body)
}

// VerifyWebhookSignature verifies that body is signed with the Agent's webhook authentication key. It checks the
// HMAC-SHA256 of body under authenticationKey against signature, the value of [SignatureHeader], which has the form
// "ts=<Unix milliseconds>;s=<URL-encoded Base64>;s-algorithm=HmacSHA256". [ParseWebhook] calls it before it reads
// the body.
//
// Pass the original request body, byte for byte as it arrived, and the raw value of [SignatureHeader]. A body that was
// decoded and encoded again, or changed in any other way, does not verify. Call VerifyWebhookSignature directly to
// handle a verified body without [ParseWebhook]: to read it with a parser of one's own, to queue it for later
// processing, to handle an event type that the SDK does not read, or to forward it.
//
// The error matches [ErrInvalidSignature] when the signature is missing or malformed, names another algorithm, or does
// not match the body under authenticationKey. An empty authenticationKey always fails.
//
// The signature covers only the body. The timestamp ts is not signed, and VerifyWebhookSignature does not check it: a
// verified body comes unchanged from a holder of the key, but verification does not show when it was sent and does
// not prevent a replayed request. VerifyWebhookSignature does not parse the body, so a verified body can still be any
// JSON value, or no JSON at all.
func VerifyWebhookSignature(body []byte, signature, authenticationKey string) error {
	if authenticationKey == "" {
		return &localError{kind: ErrInvalidSignature, reason: "no authentication key configured"}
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

func parseWebhookEvent(body []byte) (WebhookEvent, error) {
	var root map[string]json.RawMessage
	if json.Unmarshal(body, &root) != nil || root == nil {
		return WebhookEvent{}, payloadError("body is not a JSON object")
	}
	nameValue, err := single(root, "", "event_name")
	if err != nil {
		return WebhookEvent{}, err
	}
	var name string
	if json.Unmarshal(nameValue, &name) != nil || strings.TrimSpace(name) == "" {
		return WebhookEvent{}, payloadError("event_name is missing")
	}
	messageValue, err := single(root, "", "event_message")
	if err != nil {
		return WebhookEvent{}, err
	}

	r := &payloadReader{}
	event := WebhookEvent{Type: EventType(name), Raw: bytes.Clone(body)}
	event.WebhookRequestID, _ = nonBlankField(r, root, "", "webhook_request_id")
	event.MailAgentKey, _ = nonBlankField(r, root, "", "mailagent_key")
	message := r.requiredObject(messageValue, "event_message")
	if message != nil {
		requestID, ok := nonBlankField(r, message, "event_message", "request_id")
		event.RequestID = requestID
		eventType, isEmail := emailEventType(name)
		switch {
		case isEmail:
			if ok && requestID == "" {
				r.mark("event_message.request_id")
			}
			email, err := parseEmailEvent(r, eventType, message)
			if err != nil {
				return WebhookEvent{}, err
			}
			event.Channel, event.Type, event.Email = ChannelEmail, eventType, email
		case hasEmailInfo(message):
			event.Channel = ChannelEmail
		}
	}
	event.MalformedFields = r.malformed
	return event, nil
}

// payloadReader reads the fields of a payload one by one, so that a field that changed does not cost the others. It
// records the path of every field that it could not read.
type payloadReader struct {
	malformed []string
}

// mark records path once; a field that two readings need is still one field.
func (r *payloadReader) mark(path string) {
	if !slices.Contains(r.malformed, path) {
		r.malformed = append(r.malformed, path)
	}
}

// requiredObject returns the fields of the JSON object value, which every event carries at path. A missing value, or
// one that is not an object, is recorded and returns nil.
func (r *payloadReader) requiredObject(value json.RawMessage, path string) map[string]json.RawMessage {
	var fields map[string]json.RawMessage
	if json.Unmarshal(value, &fields) != nil || fields == nil {
		r.mark(path)
		return nil
	}
	return fields
}

// field decodes the field key of fields at path. A missing or null field is the zero value. A field of another type is
// recorded, is the zero value, and reports false.
func field[T any](r *payloadReader, fields map[string]json.RawMessage, path, key string) (T, bool) {
	var v T
	value, ok := fields[key]
	if !ok || isNull(value) {
		return v, true
	}
	if json.Unmarshal(value, &v) != nil {
		r.mark(join(path, key))
		var zero T
		return zero, false
	}
	return v, true
}

// nonBlankField decodes the string key of fields at path as field does, for an identifier or an address: a value of
// only white space names nothing, so it is recorded, is empty, and reports false.
func nonBlankField(r *payloadReader, fields map[string]json.RawMessage, path, key string) (string, bool) {
	value, ok := field[string](r, fields, path, key)
	if ok && value != "" && isBlank(value) {
		r.mark(join(path, key))
		return "", false
	}
	return value, ok
}

// nonBlankList decodes the list of addresses key of fields at path as field does. Entries of only white space name
// nothing: they are recorded and left out, and the list reports false.
func nonBlankList(r *payloadReader, fields map[string]json.RawMessage, path, key string) ([]string, bool) {
	list, ok := field[[]string](r, fields, path, key)
	if slices.ContainsFunc(list, isBlank) {
		r.mark(join(path, key))
		list, ok = slices.DeleteFunc(list, isBlank), false
	}
	if len(list) == 0 {
		return nil, ok
	}
	return list, ok
}

func isBlank(value string) bool {
	return strings.TrimSpace(value) == ""
}

// timeField decodes the RFC 3339 timestamp key of fields at path as field does; a timestamp in another format is
// recorded as well.
func timeField(r *payloadReader, fields map[string]json.RawMessage, path, key string) (time.Time, bool) {
	value, ok := field[string](r, fields, path, key)
	if !ok || value == "" {
		return time.Time{}, ok
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		r.mark(join(path, key))
		return time.Time{}, false
	}
	return t, true
}

// single returns the value of the field key of fields, which the payload wraps in a list of one. A missing, null or
// empty one is nil. A list of several values is an error: one event cannot hold them, and taking one would drop the
// others silently.
func single(fields map[string]json.RawMessage, path, key string) (json.RawMessage, error) {
	value := bytes.TrimSpace(fields[key])
	if len(value) == 0 || value[0] != '[' {
		return value, nil
	}
	var list []json.RawMessage
	if json.Unmarshal(value, &list) != nil || len(list) == 0 {
		return nil, nil
	}
	if len(list) > 1 {
		return nil, payloadError("%s contains %d values, expected 1", join(path, key), len(list))
	}
	return list[0], nil
}

func isNull(value json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(value), []byte("null"))
}

func join(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

// payloadError returns an error that wraps ErrInvalidPayload. Its message must not contain a value of the payload.
func payloadError(format string, args ...any) error {
	return &localError{kind: ErrInvalidPayload, reason: fmt.Sprintf(format, args...)}
}

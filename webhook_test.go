package zohocpaas_test

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/Taldres/zohocpaas-go"
	"github.com/Taldres/zohocpaas-go/zohocpaastest"
)

const testAuthenticationKey = "test-authentication-key"

// signature returns the value of the signature header for body under key, URL-encoded as Zoho CPaaS sends it.
func signature(body []byte, key string) string {
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write(body)
	s := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return "ts=1596109465823;s=" + url.QueryEscape(s) + ";s-algorithm=HmacSHA256"
}

// parseSigned signs body with the test key and parses it.
func parseSigned(t *testing.T, body []byte) (zohocpaas.WebhookEvent, error) {
	t.Helper()
	return zohocpaas.ParseWebhook(body, signature(body, testAuthenticationKey), testAuthenticationKey)
}

func TestParseWebhookRejectsInvalidSignature(t *testing.T) {
	body := zohocpaastest.EmailHardBounce()
	valid := signature(body, testAuthenticationKey)
	tests := []struct {
		name      string
		body      []byte
		signature string
		key       string
	}{
		{"another key", body, signature(body, "another-key"), testAuthenticationKey},
		{"altered body", []byte(strings.Replace(string(body), "bad-mailbox", "good-mailbox", 1)), valid, testAuthenticationKey},
		{"missing header", body, "", testAuthenticationKey},
		{"missing signature", body, "ts=1596109465823;s-algorithm=HmacSHA256", testAuthenticationKey},
		{"empty signature", body, "ts=1596109465823;s=;s-algorithm=HmacSHA256", testAuthenticationKey},
		{"another algorithm", body, strings.Replace(valid, "HmacSHA256", "HmacSHA1", 1), testAuthenticationKey},
		{"missing algorithm", body, strings.Replace(valid, ";s-algorithm=HmacSHA256", "", 1), testAuthenticationKey},
		{"signature that is not Base64", body, "s=not*base64;s-algorithm=HmacSHA256", testAuthenticationKey},
		{"invalid percent-encoding", body, "s=abc%zz;s-algorithm=HmacSHA256", testAuthenticationKey},
		{"truncated signature", body, valid[:len(valid)-30] + ";s-algorithm=HmacSHA256", testAuthenticationKey},
		{"no authentication key", body, signature(body, ""), ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// VerifyWebhookSignature is the check of ParseWebhook, so it rejects the same signatures.
			verifyErr := zohocpaas.VerifyWebhookSignature(tt.body, tt.signature, tt.key)
			if !errors.Is(verifyErr, zohocpaas.ErrInvalidSignature) {
				t.Errorf("VerifyWebhookSignature = %v, want ErrInvalidSignature", verifyErr)
			}
			event, err := zohocpaas.ParseWebhook(tt.body, tt.signature, tt.key)
			if !reflect.DeepEqual(event, zohocpaas.WebhookEvent{}) {
				t.Errorf("invalid signature returned an event: %+v", event)
			}
			if _, ok := errors.AsType[*zohocpaas.RequestError](err); ok {
				t.Fatalf("unexpected RequestError for an incoming webhook: %v", err)
			}
			if !errors.Is(err, zohocpaas.ErrInvalidSignature) {
				t.Fatalf("error = %v, want ErrInvalidSignature", err)
			}
			if errors.Is(err, zohocpaas.ErrInvalidPayload) {
				t.Errorf("signature error matches ErrInvalidPayload: %v", err)
			}
			assertNoSensitiveData(t, err, "@", testAuthenticationKey)
		})
	}
}

func TestParseWebhookAcceptsUnescapedSignature(t *testing.T) {
	// Find a body whose signature contains "+" and "/", which URL encoding turns into %2B and %2F.
	var body []byte
	var plain string
	for i := 0; ; i++ {
		body = fmt.Appendf(nil, `{"event_name":["sms_delivered"],"event_message":[{"request_id":"r-%d"}]}`, i)
		mac := hmac.New(sha256.New, []byte(testAuthenticationKey))
		mac.Write(body)
		plain = base64.StdEncoding.EncodeToString(mac.Sum(nil))
		if strings.Contains(plain, "+") && strings.Contains(plain, "/") {
			break
		}
	}
	for _, header := range []string{
		"s=" + plain + ";s-algorithm=HmacSHA256",
		"s=" + url.QueryEscape(plain) + ";s-algorithm=HmacSHA256",
		" ts = 1596109465823 ; s=" + url.QueryEscape(plain) + " ; s-algorithm = HmacSHA256 ",
	} {
		if _, err := zohocpaas.ParseWebhook(body, header, testAuthenticationKey); err != nil {
			t.Errorf("signature header %q: %v", header, err)
		}
	}
}

// referenceSignatures were computed independently of the SDK, the Base64 with
//
//	printf '%s' "$BODY" | openssl dgst -sha256 -hmac "$KEY" -binary | base64
//
// and its URL encoding by replacing "+", "/" and "=" with %2B, %2F and %3D.
var referenceSignatures = []struct {
	name, body, key, plain, escaped string
}{
	{
		"signature without plus or slash", `{"event_name":["hardbounce"],"event_message":[{"request_id":"r-3"}]}`, testAuthenticationKey,
		"vpDpYmayj0MG8qFqyt5fzSpBAq3SFDpwWLbvNBqQct8=", "vpDpYmayj0MG8qFqyt5fzSpBAq3SFDpwWLbvNBqQct8%3D",
	},
	{
		"signature with plus and slash", `{"event_name":["hardbounce"],"event_message":[{"request_id":"r-1"}]}`, testAuthenticationKey,
		"d+9mErGy9X+k4KQbZ22FwvAXkbI/WlRSAgiLj0ddYTo=", "d%2B9mErGy9X%2Bk4KQbZ22FwvAXkbI%2FWlRSAgiLj0ddYTo%3D",
	},
	{
		"body that is not JSON", "not a JSON body", "another-key",
		"dnmI1osIGc33pR1rr4nm7AEa1cxPy5elyzSaT17DXC0=", "dnmI1osIGc33pR1rr4nm7AEa1cxPy5elyzSaT17DXC0%3D",
	},
	{
		"empty body", "", testAuthenticationKey,
		"NbJMYqUkrTKCeHFFFv+Zj/pSKzKpsn3SvHZLp293Bh4=", "NbJMYqUkrTKCeHFFFv%2BZj%2FpSKzKpsn3SvHZLp293Bh4%3D",
	},
}

// signatureHeader returns the signature header with the signature s, as Zoho CPaaS sends it.
func signatureHeader(s string) string {
	return "ts=1596109465823;s=" + s + ";s-algorithm=HmacSHA256"
}

func TestVerifyWebhookSignatureAcceptsReferenceSignatures(t *testing.T) {
	for _, v := range referenceSignatures {
		t.Run(v.name, func(t *testing.T) {
			for _, s := range []string{v.escaped, v.plain} {
				if err := zohocpaas.VerifyWebhookSignature([]byte(v.body), signatureHeader(s), v.key); err != nil {
					t.Errorf("signature %q: %v", s, err)
				}
			}
		})
	}
}

func TestVerifyWebhookSignatureRejectsAlteredReferenceSignatures(t *testing.T) {
	for i, v := range referenceSignatures {
		t.Run(v.name, func(t *testing.T) {
			// Changing the first character of the Base64 changes the first byte of the MAC.
			altered := "A" + v.escaped[1:]
			if v.escaped[0] == 'A' {
				altered = "B" + v.escaped[1:]
			}
			other := referenceSignatures[(i+1)%len(referenceSignatures)]
			tests := []struct {
				name, body, signature, key string
			}{
				{"body with one more byte", v.body + " ", v.escaped, v.key},
				{"signature of another body", v.body, other.escaped, v.key},
				{"another key", v.body, v.escaped, v.key + "x"},
				{"altered signature", v.body, altered, v.key},
				{"empty key", v.body, v.escaped, ""},
			}
			for _, tt := range tests {
				err := zohocpaas.VerifyWebhookSignature([]byte(tt.body), signatureHeader(tt.signature), tt.key)
				if !errors.Is(err, zohocpaas.ErrInvalidSignature) {
					t.Errorf("%s: error = %v, want ErrInvalidSignature", tt.name, err)
				}
			}
		})
	}
}

// The signature under an empty key is a valid HMAC, but an empty key always fails, so that a missing configuration
// cannot accept requests.
func TestVerifyWebhookSignatureRejectsEmptyKey(t *testing.T) {
	// printf '%s' 'not a JSON body' | openssl dgst -sha256 -hmac '' -binary | base64
	header := signatureHeader("eFTD%2BPYZcSUz8pz8cCa7wDmQlOZ4p8rjYG2jZSQm7tY%3D")
	err := zohocpaas.VerifyWebhookSignature([]byte("not a JSON body"), header, "")
	if !errors.Is(err, zohocpaas.ErrInvalidSignature) {
		t.Errorf("error = %v, want ErrInvalidSignature", err)
	}
}

// VerifyWebhookSignature does not parse the body, while ParseWebhook verifies the signature before it parses the body.
func TestVerifyWebhookSignatureAcceptsAnySignedBody(t *testing.T) {
	for _, body := range []string{"not a JSON body", "", "null", "[]", `{"unknown": "structure"}`} {
		signed := signature([]byte(body), testAuthenticationKey)
		if err := zohocpaas.VerifyWebhookSignature([]byte(body), signed, testAuthenticationKey); err != nil {
			t.Errorf("%q: VerifyWebhookSignature: %v", body, err)
		}
		_, err := zohocpaas.ParseWebhook([]byte(body), signed, testAuthenticationKey)
		if !errors.Is(err, zohocpaas.ErrInvalidPayload) {
			t.Errorf("%q: ParseWebhook = %v, want ErrInvalidPayload", body, err)
		}
		_, err = zohocpaas.ParseWebhook([]byte(body), signature([]byte(body), "another-key"), testAuthenticationKey)
		if !errors.Is(err, zohocpaas.ErrInvalidSignature) || errors.Is(err, zohocpaas.ErrInvalidPayload) {
			t.Errorf("%q: ParseWebhook with another key = %v, want only ErrInvalidSignature", body, err)
		}
	}
}

func TestParseWebhookIgnoresSignatureTimestamp(t *testing.T) {
	// The signature covers only the body, so its timestamp proves nothing; an old or a missing one is accepted.
	body := zohocpaastest.EmailDelivered()
	for _, header := range []string{
		signature(body, testAuthenticationKey),
		strings.Replace(signature(body, testAuthenticationKey), "ts=1596109465823;", "", 1),
	} {
		if _, err := zohocpaas.ParseWebhook(body, header, testAuthenticationKey); err != nil {
			t.Errorf("signature header %q: %v", header, err)
		}
	}
}

func TestParseWebhookReturnsUnknownEvents(t *testing.T) {
	tests := []struct {
		name string
		body string
		want zohocpaas.WebhookEvent
	}{
		{
			name: "unknown email event with a new payload shape",
			body: `{"event_name":["new_event"],"event_message":[{"email_info":{"object":"email","to":"new format"},"request_id":"r-3"}],"webhook_request_id":"w-3"}`,
			want: zohocpaas.WebhookEvent{Channel: zohocpaas.ChannelEmail, Type: "new_event", RequestID: "r-3", WebhookRequestID: "w-3"},
		},
		{
			name: "email metadata without object marker or request ID",
			body: `{"event_name":"new_event","event_message":{"email_info":{"client_reference":"ref"}}}`,
			want: zohocpaas.WebhookEvent{Channel: zohocpaas.ChannelEmail, Type: "new_event"},
		},
		{
			name: "email prefix alone",
			body: `{"event_name":"email_future","event_message":{}}`,
			want: zohocpaas.WebhookEvent{Channel: zohocpaas.ChannelUnknown, Type: "email_future"},
		},
		{
			name: "null metadata",
			body: `{"event_name":"new_event","event_message":{"email_info":null}}`,
			want: zohocpaas.WebhookEvent{Channel: zohocpaas.ChannelUnknown, Type: "new_event"},
		},
		{
			name: "unexpected metadata shape",
			body: `{"event_name":"new_event","event_message":{"email_info":[]}}`,
			want: zohocpaas.WebhookEvent{Channel: zohocpaas.ChannelUnknown, Type: "new_event"},
		},
		{
			name: "conflicting object marker",
			body: `{"event_name":"new_event","event_message":{"email_info":{"object":"sms"}}}`,
			want: zohocpaas.WebhookEvent{Channel: zohocpaas.ChannelUnknown, Type: "new_event"},
		},
		{
			name: "event of another channel",
			body: `{
				"event_name": ["sms_delivered"],
				"event_message": [{
					"sms_info": {"to": "+491700000000", "client_reference": "sms-1"},
					"event_data": [{"details": [{"status": "DELIVERED"}], "object": "sms_delivered"}],
					"request_id": "r-1"
				}],
				"webhook_request_id": "w-1"
			}`,
			want: zohocpaas.WebhookEvent{Channel: zohocpaas.ChannelUnknown, Type: "sms_delivered", RequestID: "r-1", WebhookRequestID: "w-1"},
		},
		{
			name: "unknown event without request ID",
			body: `{"event_name": ["new_event"], "event_message": [{}], "webhook_request_id": "w-2"}`,
			want: zohocpaas.WebhookEvent{Channel: zohocpaas.ChannelUnknown, Type: "new_event", WebhookRequestID: "w-2"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSigned(t, []byte(tt.body))
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if string(got.Raw) != tt.body {
				t.Errorf("Raw = %s, want the body", got.Raw)
			}
			got.Raw = nil
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("event = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseWebhookRejectsMalformedPayload(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"not JSON", `recipient@example.com`},
		{"JSON array", `[]`},
		{"empty name", `{"event_name":"","event_message":{}}`},
		{"blank name", `{"event_name":["  "],"event_message":[{}]}`},
		{"null name in array", `{"event_name":[null],"event_message":[{}]}`},
		{"missing event name", `{"event_message": [{"request_id": "r-1"}]}`},
		{"null event name", `{"event_name": null, "event_message": [{"request_id": "r-1"}]}`},
		{"event name of another type", `{"event_name": 42, "event_message": [{"request_id": "r-1"}]}`},
		{"event name of another type in a list", `{"event_name": [42], "event_message": [{"request_id": "r-1"}]}`},
		{"two event names", `{"event_name": ["hardbounce", "softbounce"], "event_message": [{"request_id": "r-1"}]}`},
		{"no event name in the list", `{"event_name": [], "event_message": [{"request_id": "r-1"}]}`},
		{"two event messages", `{"event_name": ["hardbounce"], "event_message": [{"request_id": "r-1"}, {"request_id": "r-2"}]}`},
		{"null body", `null`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseSigned(t, []byte(tt.body))
			if _, ok := errors.AsType[*zohocpaas.RequestError](err); ok {
				t.Fatalf("unexpected RequestError for an incoming webhook: %v", err)
			}
			if !errors.Is(err, zohocpaas.ErrInvalidPayload) {
				t.Fatalf("error = %v, want ErrInvalidPayload", err)
			}
			if errors.Is(err, zohocpaas.ErrInvalidSignature) {
				t.Errorf("payload error matches ErrInvalidSignature: %v", err)
			}
			assertNoSensitiveData(t, err, "recipient@example.com")
		})
	}
}

func TestParseWebhookAllowsMissingWebhookRequestID(t *testing.T) {
	event, err := parseSigned(t, []byte(`{"event_name":"delivered","event_message":{
 "request_id":"r-1","email_info":{},"event_data":{"details":{}}}}`))
	if err != nil || event.WebhookRequestID != "" || event.RequestID != "r-1" || event.Email == nil {
		t.Fatalf("ParseWebhook = %+v, %v", event, err)
	}
}

func TestParseWebhookMarksMalformedEnvelope(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		want      zohocpaas.WebhookEvent
		malformed []string
	}{
		{
			name:      "missing event message",
			body:      `{"event_name": ["hardbounce"], "webhook_request_id": "w-1"}`,
			want:      zohocpaas.WebhookEvent{Type: zohocpaas.EventEmailHardBounce, WebhookRequestID: "w-1"},
			malformed: []string{"event_message"},
		},
		{
			name:      "null event message in a list",
			body:      `{"event_name": ["new_event"], "event_message": [null]}`,
			want:      zohocpaas.WebhookEvent{Type: "new_event"},
			malformed: []string{"event_message"},
		},
		{
			name:      "event message that is not an object",
			body:      `{"event_name": ["sms_delivered"], "event_message": ["recipient@example.com"]}`,
			want:      zohocpaas.WebhookEvent{Type: "sms_delivered"},
			malformed: []string{"event_message"},
		},
		{
			name: "identifiers of only white space",
			body: `{"event_name": "new_event", "event_message": {"request_id": "  "}, "webhook_request_id": " ", "mailagent_key": "\t"}`,
			want: zohocpaas.WebhookEvent{Type: "new_event"},
			malformed: []string{
				"webhook_request_id", "mailagent_key", "event_message.request_id",
			},
		},
		{
			name: "identifiers of another type",
			body: `{"event_name": "new_event", "event_message": {"request_id": 7}, "webhook_request_id": 8, "mailagent_key": 9}`,
			want: zohocpaas.WebhookEvent{Type: "new_event"},
			malformed: []string{
				"webhook_request_id", "mailagent_key", "event_message.request_id",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSigned(t, []byte(tt.body))
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if !slicesEqual(got.MalformedFields, tt.malformed) {
				t.Errorf("MalformedFields = %q, want %q", got.MalformedFields, tt.malformed)
			}
			assertNoValueInPaths(t, got.MalformedFields, "recipient@example.com", "7", "8", "9")
			got.Raw, got.MalformedFields = nil, nil
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("event = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseWebhookKeepsACopyOfTheBody(t *testing.T) {
	body := zohocpaastest.EmailHardBounce()
	want := bytes.Clone(body)
	event, err := parseSigned(t, body)
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	clear(body)
	if !bytes.Equal(event.Raw, want) {
		t.Error("Raw changed with the body that was passed in")
	}
}

func slicesEqual(got, want []string) bool {
	return len(got) == len(want) && (len(got) == 0 || reflect.DeepEqual(got, want))
}

// assertNoValueInPaths fails when a path of MalformedFields contains a value of the payload.
func assertNoValueInPaths(t *testing.T, paths []string, values ...string) {
	t.Helper()
	for _, p := range paths {
		for _, v := range values {
			if strings.Contains(p, v) {
				t.Errorf("path %q contains %q", p, v)
			}
		}
	}
}

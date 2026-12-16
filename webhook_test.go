package zohocpaas_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/Taldres/zohocpaas-go"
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

// emailFixture returns the content of testdata/email/<name>.json.
func emailFixture(t *testing.T, name string) []byte {
	t.Helper()
	body, err := fs.ReadFile(os.DirFS("testdata/email"), name+".json")
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestParseWebhookRejectsInvalidSignature(t *testing.T) {
	body := emailFixture(t, "hard_bounce")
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
			event, err := zohocpaas.ParseWebhook(tt.body, tt.signature, tt.key)
			if event != (zohocpaas.WebhookEvent{}) {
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

func TestParseWebhookIgnoresSignatureTimestamp(t *testing.T) {
	// The signature covers only the body, so its timestamp proves nothing; an old or a missing one is accepted.
	body := emailFixture(t, "delivered")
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
			if got != tt.want {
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
		{"null message in array", `{"event_name":["new_event"],"event_message":[null]}`},
		{"missing event name", `{"event_message": [{"request_id": "r-1"}]}`},
		{"null event name", `{"event_name": null, "event_message": [{"request_id": "r-1"}]}`},
		{"event name of another type", `{"event_name": 42, "event_message": [{"request_id": "r-1"}]}`},
		{"event name of another type in a list", `{"event_name": [42], "event_message": [{"request_id": "r-1"}]}`},
		{"two event names", `{"event_name": ["hardbounce", "softbounce"], "event_message": [{"request_id": "r-1"}]}`},
		{"no event name in the list", `{"event_name": [], "event_message": [{"request_id": "r-1"}]}`},
		{"missing event message", `{"event_name": ["hardbounce"]}`},
		{"two event messages", `{"event_name": ["hardbounce"], "event_message": [{"request_id": "r-1"}, {"request_id": "r-2"}]}`},
		{"event message that is not an object", `{"event_name": ["sms_delivered"], "event_message": ["recipient@example.com"]}`},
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

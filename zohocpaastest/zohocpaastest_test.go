package zohocpaastest_test

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Taldres/zohocpaas-go"
	"github.com/Taldres/zohocpaas-go/zohocpaastest"
)

const testAuthenticationKey = "test-authentication-key"

// signedAt is the ts of the reference signatures.
var signedAt = time.UnixMilli(1596109465823)

var payloads = []struct {
	name      string
	payload   func() []byte
	eventType zohocpaas.EventType
	email     bool
}{
	{"EmailDelivered", zohocpaastest.EmailDelivered, zohocpaas.EventEmailDelivered, true},
	{"EmailHardBounce", zohocpaastest.EmailHardBounce, zohocpaas.EventEmailHardBounce, true},
	{"EmailSoftBounce", zohocpaastest.EmailSoftBounce, zohocpaas.EventEmailSoftBounce, true},
	{"EmailSpamComplaint", zohocpaastest.EmailSpamComplaint, zohocpaas.EventEmailSpamComplaint, true},
	{"EmailOpen", zohocpaastest.EmailOpen, zohocpaas.EventEmailOpen, true},
	{"EmailLinkClick", zohocpaastest.EmailLinkClick, zohocpaas.EventEmailLinkClick, true},
	{"UnknownEvent", zohocpaastest.UnknownEvent, "unknown_event", false},
}

func TestPayloadsAreEmailEvents(t *testing.T) {
	for _, p := range payloads {
		t.Run(p.name, func(t *testing.T) {
			body := p.payload()
			signature := zohocpaastest.SignWebhook(body, testAuthenticationKey, signedAt)
			event, err := zohocpaas.ParseWebhook(body, signature, testAuthenticationKey)
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if event.Channel != zohocpaas.ChannelEmail || event.Type != p.eventType || (event.Email != nil) != p.email {
				t.Errorf("event = %+v, want an email event of type %q with details %t", event, p.eventType, p.email)
			}
			if event.RequestID == "" || event.WebhookRequestID == "" || event.MailAgentKey == "" {
				t.Errorf("event = %+v, want every ID", event)
			}
			if len(event.MalformedFields) > 0 {
				t.Errorf("MalformedFields = %q, want none", event.MalformedFields)
			}
			if !bytes.Equal(event.Raw, body) {
				t.Error("Raw is not the body")
			}
		})
	}
}

func TestPayloadsReturnANewSliceOnEveryCall(t *testing.T) {
	for _, p := range payloads {
		first := p.payload()
		want := bytes.Clone(first)
		clear(first)
		if got := p.payload(); !bytes.Equal(got, want) {
			t.Errorf("%s changed with the result of an earlier call", p.name)
		}
	}
}

// The payloads contain no addresses but those of example.com and no IP addresses but those reserved for documentation.
func TestPayloadsAreSynthetic(t *testing.T) {
	address := regexp.MustCompile(`[\w.+-]+@([\w-]+\.)*([\w-]+\.[\w-]+)`)
	ip := regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b`)
	for _, p := range payloads {
		body := p.payload()
		for _, m := range address.FindAllSubmatch(body, -1) {
			if string(m[2]) != "example.com" {
				t.Errorf("%s contains the address %s", p.name, m[0])
			}
		}
		for _, m := range ip.FindAll(body, -1) {
			if !bytes.HasPrefix(m, []byte("192.0.2.")) && !bytes.HasPrefix(m, []byte("198.51.100.")) &&
				!bytes.HasPrefix(m, []byte("203.0.113.")) {
				t.Errorf("%s contains the IP address %s", p.name, m)
			}
		}
	}
}

func TestSignWebhookReproducesReferenceSignatures(t *testing.T) {
	// The signatures were computed independently of Go, the Base64 with
	//
	//	printf '%s' "$BODY" | openssl dgst -sha256 -hmac "$KEY" -binary | base64
	//
	// and its URL encoding by replacing "+", "/" and "=" with %2B, %2F and %3D.
	tests := []struct {
		name, body, key, want string
	}{
		{
			"signature without plus or slash", `{"event_name":["hardbounce"],"event_message":[{"request_id":"r-3"}]}`, testAuthenticationKey,
			"ts=1596109465823;s=vpDpYmayj0MG8qFqyt5fzSpBAq3SFDpwWLbvNBqQct8%3D;s-algorithm=HmacSHA256",
		},
		{
			"signature with plus and slash", `{"event_name":["hardbounce"],"event_message":[{"request_id":"r-1"}]}`, testAuthenticationKey,
			"ts=1596109465823;s=d%2B9mErGy9X%2Bk4KQbZ22FwvAXkbI%2FWlRSAgiLj0ddYTo%3D;s-algorithm=HmacSHA256",
		},
		{
			"body that is not JSON", "not a JSON body", "another-key",
			"ts=1596109465823;s=dnmI1osIGc33pR1rr4nm7AEa1cxPy5elyzSaT17DXC0%3D;s-algorithm=HmacSHA256",
		},
		{
			"empty body", "", testAuthenticationKey,
			"ts=1596109465823;s=NbJMYqUkrTKCeHFFFv%2BZj%2FpSKzKpsn3SvHZLp293Bh4%3D;s-algorithm=HmacSHA256",
		},
		{
			"empty key", "not a JSON body", "",
			"ts=1596109465823;s=eFTD%2BPYZcSUz8pz8cCa7wDmQlOZ4p8rjYG2jZSQm7tY%3D;s-algorithm=HmacSHA256",
		},
	}
	for _, tt := range tests {
		if got := zohocpaastest.SignWebhook([]byte(tt.body), tt.key, signedAt); got != tt.want {
			t.Errorf("%s: SignWebhook = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestSignWebhookSignsAnyBody(t *testing.T) {
	for _, body := range [][]byte{nil, []byte("not a JSON body"), {0x00, 0xff, '\n'}, zohocpaastest.EmailHardBounce()} {
		signature := zohocpaastest.SignWebhook(body, testAuthenticationKey, signedAt)
		if err := zohocpaas.VerifyWebhookSignature(body, signature, testAuthenticationKey); err != nil {
			t.Errorf("%q: VerifyWebhookSignature: %v", body, err)
		}
		changed := append(bytes.Clone(body), ' ')
		if err := zohocpaas.VerifyWebhookSignature(changed, signature, testAuthenticationKey); !errors.Is(err, zohocpaas.ErrInvalidSignature) {
			t.Errorf("%q changed: error = %v, want ErrInvalidSignature", body, err)
		}
		if err := zohocpaas.VerifyWebhookSignature(body, signature, "another-key"); !errors.Is(err, zohocpaas.ErrInvalidSignature) {
			t.Errorf("%q under another key: error = %v, want ErrInvalidSignature", body, err)
		}
	}
}

func TestSignWebhookSignsAChangedBodyAgain(t *testing.T) {
	body := zohocpaastest.EmailHardBounce()
	signature := zohocpaastest.SignWebhook(body, testAuthenticationKey, signedAt)
	changed := bytes.ReplaceAll(body, []byte("bouncerecipient@example.com"), []byte("user@example.com"))
	if _, err := zohocpaas.ParseWebhook(changed, signature, testAuthenticationKey); !errors.Is(err, zohocpaas.ErrInvalidSignature) {
		t.Errorf("changed body with the original signature: error = %v, want ErrInvalidSignature", err)
	}
	event, err := zohocpaas.ParseWebhook(changed, zohocpaastest.SignWebhook(changed, testAuthenticationKey, signedAt), testAuthenticationKey)
	if err != nil {
		t.Fatalf("changed body signed again: ParseWebhook: %v", err)
	}
	if event.Email == nil || event.Email.Recipient != "user@example.com" {
		t.Errorf("email event = %+v, want user@example.com as recipient", event.Email)
	}
}

// The timestamp is ts in Unix milliseconds. It is not signed, so it does not change the signature.
func TestSignWebhookPutsTheTimestampInTs(t *testing.T) {
	body := zohocpaastest.EmailDelivered()
	_, want, _ := strings.Cut(zohocpaastest.SignWebhook(body, testAuthenticationKey, signedAt), ";")
	tests := []struct {
		timestamp time.Time
		ts        string
	}{
		{signedAt, "1596109465823"},
		{time.Date(2026, 10, 11, 8, 21, 0, 999_999, time.UTC), "1791706860000"},
		{time.Date(2026, 10, 11, 10, 21, 0, 0, time.FixedZone("UTC+2", 2*60*60)), "1791706860000"},
		{time.Unix(0, 0), "0"},
	}
	for _, tt := range tests {
		ts, rest, _ := strings.Cut(zohocpaastest.SignWebhook(body, testAuthenticationKey, tt.timestamp), ";")
		if ts != "ts="+tt.ts || rest != want {
			t.Errorf("SignWebhook at %v = %q, want ts=%s;%s", tt.timestamp, ts+";"+rest, tt.ts, want)
		}
	}
}

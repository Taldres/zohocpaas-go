package zohocpaas_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Taldres/zohocpaas-go"
)

func parseTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestParseWebhookParsesEmailEvents(t *testing.T) {
	const clientReference = "customer-unique-reference-to-identify-the-mail"
	tests := []struct {
		fixture string
		want    zohocpaas.WebhookEvent
		email   zohocpaas.EmailEvent
	}{
		{
			fixture: "delivered",
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailDelivered,
				RequestID:        "1a2b.0123456789abcdef.m1.00000006-0000-1000-8000-000000000006.00000000006",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.00000007-0000-1000-8000-000000000007.00000000007",
			},
			email: zohocpaas.EmailEvent{
				ClientReference: clientReference,
				Time:            parseTime(t, "2026-10-11T08:21:00Z"),
				Recipient:       "testrecipient@example.com",
			},
		},
		{
			fixture: "soft_bounce",
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailSoftBounce,
				RequestID:        "1a2b.0123456789abcdef.m1.0000000e-0000-1000-8000-00000000000e.0000000000e",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.0000000f-0000-1000-8000-00000000000f.0000000000f",
			},
			email: zohocpaas.EmailEvent{
				ClientReference:   clientReference,
				Time:              parseTime(t, "2026-10-11T08:21:00Z"),
				Recipient:         "bouncerecipient@example.com",
				BounceReason:      "relaying-issues",
				DiagnosticMessage: "policy-related",
			},
		},
		{
			fixture: "hard_bounce",
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailHardBounce,
				RequestID:        "1a2b.0123456789abcdef.m1.00000008-0000-1000-8000-000000000008.00000000008",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.00000009-0000-1000-8000-000000000009.00000000009",
			},
			email: zohocpaas.EmailEvent{
				ClientReference:   clientReference,
				Time:              parseTime(t, "2026-10-11T08:21:00Z"),
				Recipient:         "bouncerecipient@example.com",
				BounceReason:      "relaying-issues",
				DiagnosticMessage: "bad-mailbox",
			},
		},
		{
			fixture: "hard_bounce_minimal",
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailHardBounce,
				RequestID:        "1a2b.0123456789abcdef.m1.0000000a-0000-1000-8000-00000000000a.0000000000a",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.0000000b-0000-1000-8000-00000000000b.0000000000b",
			},
			email: zohocpaas.EmailEvent{
				Time:              parseTime(t, "2026-10-11T08:30:53Z"),
				Recipient:         "test+hard_bounce@example.com",
				BounceReason:      "uncategorized-bounce",
				DiagnosticMessage: "sandbox testing",
			},
		},
		{
			fixture: "open",
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailOpen,
				RequestID:        "1a2b.0123456789abcdef.m1.0000000c-0000-1000-8000-00000000000c.0000000000c",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.0000000d-0000-1000-8000-00000000000d.0000000000d",
			},
			// The email had four recipients, and an open does not identify the one who opened it.
			email: zohocpaas.EmailEvent{
				ClientReference: clientReference,
				Time:            parseTime(t, "2026-10-11T08:20:53Z"),
			},
		},
		{
			fixture: "click",
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailLinkClick,
				RequestID:        "1a2b.0123456789abcdef.m1.00000002-0000-1000-8000-000000000002.00000000002",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.00000003-0000-1000-8000-000000000003.00000000003",
			},
			email: zohocpaas.EmailEvent{
				ClientReference: clientReference,
				Time:            parseTime(t, "2024-10-29T09:29:22Z"),
				ClickedLink:     "https://example.com/orders/42",
			},
		},
		{
			fixture: "complaint",
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailSpamComplaint,
				RequestID:        "1a2b.0123456789abcdef.m1.00000004-0000-1000-8000-000000000004.00000000004",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.00000005-0000-1000-8000-000000000005.00000000005",
			},
			email: zohocpaas.EmailEvent{
				ClientReference: clientReference,
				Time:            parseTime(t, "2026-10-11T08:21:00Z"),
				Recipient:       "testrecipient@example.com",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			got, err := parseSigned(t, emailFixture(t, tt.fixture))
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if got.Email == nil {
				t.Fatalf("event = %+v without email details", got)
			}
			if *got.Email != tt.email {
				t.Errorf("email event = %+v\nwant          %+v", *got.Email, tt.email)
			}
			got.Email = nil
			if got != tt.want {
				t.Errorf("event = %+v\nwant    %+v", got, tt.want)
			}
		})
	}
}

func TestParseWebhookAcceptsBothSpamComplaintSpellings(t *testing.T) {
	// The payloads spell the event fbl_compliant, the documentation fbl_complaint.
	for _, name := range []string{"fbl_compliant", "fbl_complaint"} {
		body := strings.Replace(string(emailFixture(t, "complaint")), `"fbl_compliant"`, `"`+name+`"`, 1)
		got, err := parseSigned(t, []byte(body))
		if err != nil {
			t.Fatalf("%s: ParseWebhook: %v", name, err)
		}
		if got.Channel != zohocpaas.ChannelEmail || got.Type != zohocpaas.EventEmailSpamComplaint || got.Email == nil {
			t.Errorf("%s: event = %+v", name, got)
		}
	}
}

func TestParseWebhookSetsRecipientOfSingleRecipientEmail(t *testing.T) {
	body := []byte(`{
		"event_name": ["email_open"],
		"event_message": [{
			"email_info": {"to": [{"email_address": {"address": "recipient@example.com"}}], "processed_time": "2026-10-11T08:20:00Z"},
			"event_data": [{"details": [{"time": "2026-10-11T08:20:53Z", "ip_location_info": {"ip_address": "203.0.113.10"}}], "object": "email_open"}],
			"request_id": "r-1"
		}],
		"webhook_request_id": "w-1"
	}`)
	got, err := parseSigned(t, body)
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if got.Email == nil || got.Email.Recipient != "recipient@example.com" {
		t.Errorf("event = %+v, want recipient@example.com as recipient", got.Email)
	}
}

func TestParseWebhookLeavesRecipientOfMultipleComplaintRecipientsEmpty(t *testing.T) {
	body := []byte(`{
		"event_name": ["fbl_compliant"],
		"event_message": [{
			"email_info": {"processed_time": "2026-10-11T08:21:00Z"},
			"event_data": [{"details": [{"to": ["first@example.com", "second@example.com"]}], "object": "fbl_compliant"}],
			"request_id": "r-1"
		}],
		"webhook_request_id": "w-1"
	}`)
	got, err := parseSigned(t, body)
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if got.Email == nil || got.Email.Recipient != "" {
		t.Errorf("email event = %+v, want no recipient", got.Email)
	}
}

func TestParseWebhookAcceptsValuesWithoutList(t *testing.T) {
	body := []byte(`{
		"event_name": "hardbounce",
		"event_message": {
			"email_info": {"processed_time": "2026-10-11T08:20:00Z"},
			"event_data": {"details": {"bounced_recipient": "recipient@example.com", "time": "2026-10-11T08:21:00Z"}},
			"request_id": "r-1"
		},
		"webhook_request_id": "w-1"
	}`)
	got, err := parseSigned(t, body)
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if got.Channel != zohocpaas.ChannelEmail || got.Type != zohocpaas.EventEmailHardBounce || got.Email == nil ||
		got.Email.Recipient != "recipient@example.com" || !got.Email.Time.Equal(parseTime(t, "2026-10-11T08:21:00Z")) {
		t.Errorf("event = %+v, email event = %+v", got, got.Email)
	}
}

func TestParseWebhookRejectsMalformedEmailEvent(t *testing.T) {
	info := `"email_info": {"to": [{"email_address": {"address": "recipient@example.com"}}]}`
	details := `"event_data": [{"details": [{"bounced_recipient": "recipient@example.com", "time": "2026-10-11T08:21:00Z"}]}]`
	tests := []struct {
		name string
		body string
	}{
		{"missing email_info", `{"event_name": ["hardbounce"], "event_message": [{` + details + `, "request_id": "r-1"}]}`},
		{"email_info of another type", `{"event_name": ["hardbounce"], "event_message": [{"email_info": ["recipient@example.com"], ` + details + `, "request_id": "r-1"}]}`},
		{"missing request_id", `{"event_name": ["hardbounce"], "event_message": [{` + info + `, ` + details + `}]}`},
		{"blank request_id", `{"event_name":"delivered","event_message":{` + info + `, ` + details + `, "request_id":"  "}}`},
		{"null event data", `{"event_name":"delivered","event_message":{` + info + `, "event_data":[null],"request_id":"r-1"}}`},
		{"null details", `{"event_name":"delivered","event_message":{` + info + `, "event_data":[{"details":[null]}],"request_id":"r-1"}}`},
		{"missing event_data", `{"event_name": ["hardbounce"], "event_message": [{` + info + `, "request_id": "r-1"}]}`},
		{"missing details", `{"event_name": ["hardbounce"], "event_message": [{` + info + `, "event_data": [{}], "request_id": "r-1"}]}`},
		{"two details", `{"event_name": ["hardbounce"], "event_message": [{` + info + `, "event_data": [{"details": [{}, {}]}], "request_id": "r-1"}]}`},
		{"details of another type", `{"event_name": ["hardbounce"], "event_message": [{` + info + `, "event_data": [{"details": ["recipient@example.com"]}], "request_id": "r-1"}]}`},
		{"time not in RFC 3339", `{"event_name": ["hardbounce"], "event_message": [{` + info + `, "event_data": [{"details": [{"time": "11.10.2026 08:21"}]}], "request_id": "r-1"}]}`},
		{"processed time not in RFC 3339", `{"event_name": ["delivered"], "event_message": [{"email_info": {"processed_time": "yesterday"}, "event_data": [{"details": [{}]}], "request_id": "r-1"}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event, err := parseSigned(t, []byte(tt.body))
			if event != (zohocpaas.WebhookEvent{}) {
				t.Errorf("invalid email payload returned an event: %+v", event)
			}
			if !errors.Is(err, zohocpaas.ErrInvalidPayload) {
				t.Fatalf("error = %v, want ErrInvalidPayload", err)
			}
			assertNoSensitiveData(t, err, "recipient@example.com", "11.10.2026", "yesterday")
		})
	}
}

package zohocpaas_test

import (
	"errors"
	"reflect"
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

// dashboardInfo is the email_info of the fixtures that follow the test events of Zoho's dashboard. They differ in the
// reference and the processing time of the email.
func dashboardInfo(t *testing.T, reference, processed string) zohocpaas.EmailInfo {
	t.Helper()
	return zohocpaas.EmailInfo{
		Subject: "webhook test email",
		From:    zohocpaas.Address{Address: "webhooktest@example.com", Name: "webhooktest"},
		To: []zohocpaas.Address{
			{Address: "bouncerecipient@example.com", Name: "BounceRecipient"},
			{Address: "testrecipient@example.com", Name: "TestRecipient"},
		},
		Cc:              []zohocpaas.Address{{Address: "cc@example.com", Name: "TestCC"}},
		Bcc:             []zohocpaas.Address{{Address: "bcc@example.com", Name: "TestBCC"}},
		ReplyTo:         []zohocpaas.Address{{Address: "replyto@example.com", Name: "TestReplyTo"}},
		BounceAddress:   "webhooktest@example.com",
		ClientReference: "customer-unique-reference-to-identify-the-mail",
		EmailReference:  "1a2b.0123456789abcdef.m1." + reference + "@example.com",
		Tag:             "unknown",
		ProcessedAt:     parseTime(t, processed),
	}
}

func TestParseWebhookParsesEmailEvents(t *testing.T) {
	const (
		agent     = "1a2b.0123456789abcdef.fedcba9876543210"
		userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_13_6) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/78.0.3904.87 Safari/537.36"
	)
	chrome := zohocpaas.SoftwareInfo{Name: "Chrome", Version: "78.0.3904.87"}
	macOS := zohocpaas.SoftwareInfo{Name: "Mac OS X", Version: "10_13_6"}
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
				MailAgentKey:     agent,
			},
			email: zohocpaas.EmailEvent{
				Recipient: "testrecipient@example.com",
				Time:      parseTime(t, "2026-10-11T08:21:00Z"),
				Info:      dashboardInfo(t, "00000006-0000-1000-8000-000000000006.00000000006", "2026-10-11T08:21:00Z"),
				Delivery:  &zohocpaas.EmailDelivery{Status: "DELIVERED"},
			},
		},
		{
			fixture: "soft_bounce",
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailSoftBounce,
				RequestID:        "1a2b.0123456789abcdef.m1.0000000e-0000-1000-8000-00000000000e.0000000000e",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.0000000f-0000-1000-8000-00000000000f.0000000000f",
				MailAgentKey:     agent,
			},
			email: zohocpaas.EmailEvent{
				Recipient: "bouncerecipient@example.com",
				Time:      parseTime(t, "2026-10-11T08:21:00Z"),
				Info:      dashboardInfo(t, "0000000e-0000-1000-8000-00000000000e.0000000000e", "2026-10-11T08:21:00Z"),
				Bounce:    &zohocpaas.EmailBounce{Reason: "relaying-issues", DiagnosticMessage: "policy-related"},
			},
		},
		{
			fixture: "hard_bounce",
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailHardBounce,
				RequestID:        "1a2b.0123456789abcdef.m1.00000008-0000-1000-8000-000000000008.00000000008",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.00000009-0000-1000-8000-000000000009.00000000009",
				MailAgentKey:     agent,
			},
			email: zohocpaas.EmailEvent{
				Recipient: "bouncerecipient@example.com",
				Time:      parseTime(t, "2026-10-11T08:21:00Z"),
				Info:      dashboardInfo(t, "00000008-0000-1000-8000-000000000008.00000000008", "2026-10-11T08:21:00Z"),
				Bounce:    &zohocpaas.EmailBounce{Reason: "relaying-issues", DiagnosticMessage: "bad-mailbox"},
			},
		},
		{
			fixture: "hard_bounce_minimal",
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailHardBounce,
				RequestID:        "1a2b.0123456789abcdef.m1.0000000a-0000-1000-8000-00000000000a.0000000000a",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.0000000b-0000-1000-8000-00000000000b.0000000000b",
				MailAgentKey:     agent,
			},
			email: zohocpaas.EmailEvent{
				Recipient: "test+hard_bounce@example.com",
				Time:      parseTime(t, "2026-10-11T08:30:53Z"),
				Info: zohocpaas.EmailInfo{
					Subject:        "Test email",
					From:           zohocpaas.Address{Address: "sender@example.com"},
					To:             []zohocpaas.Address{{Address: "test+hard_bounce@example.com"}},
					BounceAddress:  "sender@bounce.example.com",
					EmailReference: "1a2b.0123456789abcdef.m1.0000000a-0000-1000-8000-00000000000a.0000000000a@bounce.example.com",
					RemoteIP:       "203.0.113.10",
					ProcessedAt:    parseTime(t, "2026-10-11T08:30:53Z"),
				},
				Bounce: &zohocpaas.EmailBounce{Reason: "uncategorized-bounce", DiagnosticMessage: "sandbox testing"},
			},
		},
		{
			fixture: "open",
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailOpen,
				RequestID:        "1a2b.0123456789abcdef.m1.0000000c-0000-1000-8000-00000000000c.0000000000c",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.0000000d-0000-1000-8000-00000000000d.0000000000d",
				MailAgentKey:     agent,
			},
			// The email had four recipients, and an open does not identify the one who opened it.
			email: zohocpaas.EmailEvent{
				Time: parseTime(t, "2026-10-11T08:20:53Z"),
				Info: dashboardInfo(t, "0000000c-0000-1000-8000-00000000000c.0000000000c", "2026-10-11T08:20:53Z"),
				Engagement: &zohocpaas.EmailEngagement{
					UserAgent:       userAgent,
					EmailClient:     zohocpaas.SoftwareInfo{Name: "unknown", Version: "unknown"},
					Browser:         chrome,
					OperatingSystem: macOS,
					DeviceType:      "Computer",
					Location: zohocpaas.IPLocation{
						IP: "203.0.113.10", City: "EXAMPLE CITY", Region: "EXAMPLE REGION", PostalCode: "00000",
						CountryCode: "ZZ", CountryName: "EXAMPLE COUNTRY", Latitude: "0.00", Longitude: "0.00", TimeZone: "+000",
					},
					ModifiedAt: parseTime(t, "2026-10-11T08:20:53Z"),
				},
			},
		},
		{
			fixture: "click",
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailLinkClick,
				RequestID:        "1a2b.0123456789abcdef.m1.00000002-0000-1000-8000-000000000002.00000000002",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.00000003-0000-1000-8000-000000000003.00000000003",
				MailAgentKey:     agent,
			},
			email: zohocpaas.EmailEvent{
				Time: parseTime(t, "2024-10-29T09:29:22Z"),
				Info: zohocpaas.EmailInfo{
					Subject: "Your order has shipped",
					From:    zohocpaas.Address{Address: "orders@example.com", Name: "Example Shop"},
					To: []zohocpaas.Address{
						{Address: "testrecipient@example.com", Name: "TestRecipient"},
						{Address: "secondrecipient@example.com", Name: "SecondRecipient"},
					},
					Cc:              []zohocpaas.Address{{Address: "cc@example.com", Name: "TestCC"}},
					Bcc:             []zohocpaas.Address{{Address: "bcc@example.com", Name: "TestBCC"}},
					ReplyTo:         []zohocpaas.Address{{Address: "replyto@example.com", Name: "TestReplyTo"}},
					BounceAddress:   "orders@example.com",
					ClientReference: "customer-unique-reference-to-identify-the-mail",
					EmailReference:  "1a2b.0123456789abcdef.m1.00000001-0000-1000-8000-000000000001.00000000001@example.com",
					Tag:             "unknown",
					ProcessedAt:     parseTime(t, "2024-10-29T07:47:42Z"),
				},
				Engagement: &zohocpaas.EmailEngagement{
					ClickedLink:     "https://example.com/orders/42",
					UserAgent:       userAgent,
					EmailClient:     zohocpaas.SoftwareInfo{Name: "Example Mail", Version: "1.0"},
					Browser:         chrome,
					OperatingSystem: macOS,
					DeviceType:      "Computer",
					Location: zohocpaas.IPLocation{
						IP: "198.51.100.20", City: "SAMPLE TOWN", Region: "SAMPLE REGION", PostalCode: "99999",
						CountryCode: "ZZ", CountryName: "EXAMPLE COUNTRY", Latitude: "1.00", Longitude: "1.00", TimeZone: "+100",
					},
					ModifiedAt: parseTime(t, "2024-10-29T09:29:22Z"),
				},
			},
		},
		{
			fixture: "complaint",
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailSpamComplaint,
				RequestID:        "1a2b.0123456789abcdef.m1.00000004-0000-1000-8000-000000000004.00000000004",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.00000005-0000-1000-8000-000000000005.00000000005",
				MailAgentKey:     agent,
			},
			// The complaint names a return path that is not the recipient who complained.
			email: zohocpaas.EmailEvent{
				Recipient: "testrecipient@example.com",
				Time:      parseTime(t, "2026-10-11T08:21:00Z"),
				Info:      dashboardInfo(t, "00000004-0000-1000-8000-000000000004.00000000004", "2026-10-11T08:21:00Z"),
				SpamComplaint: &zohocpaas.EmailSpamComplaint{
					Recipients:       []string{"testrecipient@example.com"},
					From:             "webhooktest@example.com",
					ReturnPath:       "bouncerecipient@example.com",
					FeedbackLoopFrom: "mail.example.com",
					IP:               "203.0.113.10",
				},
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
			if !reflect.DeepEqual(*got.Email, tt.email) {
				t.Errorf("email event = %#v\nwant          %#v", *got.Email, tt.email)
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
		{"processed time not in RFC 3339 beside an event time", `{"event_name": ["hardbounce"], "event_message": [{"email_info": {"processed_time": "yesterday"}, ` + details + `, "request_id": "r-1"}]}`},
		{"modified time not in RFC 3339", `{"event_name": ["email_open"], "event_message": [{` + info + `, "event_data": [{"details": [{"modified_time": "yesterday"}]}], "request_id": "r-1"}]}`},
		{"field of another type", `{"event_name": ["email_open"], "event_message": [{` + info + `, "event_data": [{"details": [{"ip_location_info": {"latitude": 0}}]}], "request_id": "r-1"}]}`},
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

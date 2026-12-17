package zohocpaas_test

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Taldres/zohocpaas-go"
	"github.com/Taldres/zohocpaas-go/zohocpaastest"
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
	minimal, err := os.ReadFile("testdata/email/hard_bounce_minimal.json")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name  string
		body  []byte
		want  zohocpaas.WebhookEvent
		email zohocpaas.EmailEvent
	}{
		{
			name: "delivered",
			body: zohocpaastest.EmailDelivered(),
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailDelivered,
				RequestID:        "1a2b.0123456789abcdef.m1.00000006-0000-1000-8000-000000000006.00000000006",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.00000007-0000-1000-8000-000000000007.00000000007",
				MailAgentKey:     agent,
			},
			// The delivery names its recipient but no time.
			email: zohocpaas.EmailEvent{
				Recipient:       "testrecipient@example.com",
				RecipientSource: zohocpaas.RecipientSourceEvent,
				Time:            parseTime(t, "2026-10-11T08:21:00Z"),
				TimeSource:      zohocpaas.TimeSourceProcessed,
				Info:            dashboardInfo(t, "00000006-0000-1000-8000-000000000006.00000000006", "2026-10-11T08:21:00Z"),
				Delivery:        &zohocpaas.EmailDelivery{Status: "DELIVERED"},
			},
		},
		{
			name: "soft_bounce",
			body: zohocpaastest.EmailSoftBounce(),
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailSoftBounce,
				RequestID:        "1a2b.0123456789abcdef.m1.0000000e-0000-1000-8000-00000000000e.0000000000e",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.0000000f-0000-1000-8000-00000000000f.0000000000f",
				MailAgentKey:     agent,
			},
			email: zohocpaas.EmailEvent{
				Recipient:       "bouncerecipient@example.com",
				RecipientSource: zohocpaas.RecipientSourceEvent,
				Time:            parseTime(t, "2026-10-11T08:21:00Z"),
				TimeSource:      zohocpaas.TimeSourceEvent,
				Info:            dashboardInfo(t, "0000000e-0000-1000-8000-00000000000e.0000000000e", "2026-10-11T08:21:00Z"),
				Bounce:          &zohocpaas.EmailBounce{Reason: "relaying-issues", DiagnosticMessage: "policy-related"},
			},
		},
		{
			name: "hard_bounce",
			body: zohocpaastest.EmailHardBounce(),
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailHardBounce,
				RequestID:        "1a2b.0123456789abcdef.m1.00000008-0000-1000-8000-000000000008.00000000008",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.00000009-0000-1000-8000-000000000009.00000000009",
				MailAgentKey:     agent,
			},
			email: zohocpaas.EmailEvent{
				Recipient:       "bouncerecipient@example.com",
				RecipientSource: zohocpaas.RecipientSourceEvent,
				Time:            parseTime(t, "2026-10-11T08:21:00Z"),
				TimeSource:      zohocpaas.TimeSourceEvent,
				Info:            dashboardInfo(t, "00000008-0000-1000-8000-000000000008.00000000008", "2026-10-11T08:21:00Z"),
				Bounce:          &zohocpaas.EmailBounce{Reason: "relaying-issues", DiagnosticMessage: "bad-mailbox"},
			},
		},
		{
			name: "hard_bounce_minimal",
			body: minimal,
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailHardBounce,
				RequestID:        "1a2b.0123456789abcdef.m1.0000000a-0000-1000-8000-00000000000a.0000000000a",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.0000000b-0000-1000-8000-00000000000b.0000000000b",
				MailAgentKey:     agent,
			},
			email: zohocpaas.EmailEvent{
				Recipient:       "test+hard_bounce@example.com",
				RecipientSource: zohocpaas.RecipientSourceEvent,
				Time:            parseTime(t, "2026-10-11T08:30:53Z"),
				TimeSource:      zohocpaas.TimeSourceEvent,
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
			name: "open",
			body: zohocpaastest.EmailOpen(),
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailOpen,
				RequestID:        "1a2b.0123456789abcdef.m1.0000000c-0000-1000-8000-00000000000c.0000000000c",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.0000000d-0000-1000-8000-00000000000d.0000000000d",
				MailAgentKey:     agent,
			},
			// The email had four recipients, and an open does not identify the one who opened it.
			email: zohocpaas.EmailEvent{
				RecipientSource: zohocpaas.RecipientSourceUnknown,
				Time:            parseTime(t, "2026-10-11T08:20:53Z"),
				TimeSource:      zohocpaas.TimeSourceEvent,
				Info:            dashboardInfo(t, "0000000c-0000-1000-8000-00000000000c.0000000000c", "2026-10-11T08:20:53Z"),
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
			name: "click",
			body: zohocpaastest.EmailLinkClick(),
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailLinkClick,
				RequestID:        "1a2b.0123456789abcdef.m1.00000002-0000-1000-8000-000000000002.00000000002",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.00000003-0000-1000-8000-000000000003.00000000003",
				MailAgentKey:     agent,
			},
			email: zohocpaas.EmailEvent{
				RecipientSource: zohocpaas.RecipientSourceUnknown,
				Time:            parseTime(t, "2024-10-29T09:29:22Z"),
				TimeSource:      zohocpaas.TimeSourceEvent,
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
			name: "complaint",
			body: zohocpaastest.EmailSpamComplaint(),
			want: zohocpaas.WebhookEvent{
				Channel:          zohocpaas.ChannelEmail,
				Type:             zohocpaas.EventEmailSpamComplaint,
				RequestID:        "1a2b.0123456789abcdef.m1.00000004-0000-1000-8000-000000000004.00000000004",
				WebhookRequestID: "1a2b.0123456789abcdef.w1.00000005-0000-1000-8000-000000000005.00000000005",
				MailAgentKey:     agent,
			},
			// The complaint names a return path that is not the recipient who complained, and no time.
			email: zohocpaas.EmailEvent{
				Recipient:       "testrecipient@example.com",
				RecipientSource: zohocpaas.RecipientSourceEvent,
				Time:            parseTime(t, "2026-10-11T08:21:00Z"),
				TimeSource:      zohocpaas.TimeSourceProcessed,
				Info:            dashboardInfo(t, "00000004-0000-1000-8000-000000000004.00000000004", "2026-10-11T08:21:00Z"),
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
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseSigned(t, tt.body)
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if got.Email == nil {
				t.Fatalf("event = %+v without email details", got)
			}
			if !reflect.DeepEqual(*got.Email, tt.email) {
				t.Errorf("email event = %#v\nwant          %#v", *got.Email, tt.email)
			}
			if string(got.Raw) != string(tt.body) {
				t.Error("Raw is not the body")
			}
			got.Email, got.Raw = nil, nil
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("event = %+v\nwant    %+v", got, tt.want)
			}
		})
	}
}

func TestParseWebhookAcceptsBothSpamComplaintSpellings(t *testing.T) {
	// The payloads spell the event fbl_compliant, the documentation fbl_complaint.
	for _, name := range []string{"fbl_compliant", "fbl_complaint"} {
		body := strings.Replace(string(zohocpaastest.EmailSpamComplaint()), `"fbl_compliant"`, `"`+name+`"`, 1)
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
	if got.Email == nil || got.Email.Recipient != "recipient@example.com" ||
		got.Email.RecipientSource != zohocpaas.RecipientSourceSingleRecipient {
		t.Errorf("event = %+v, want recipient@example.com as the single recipient", got.Email)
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
	if got.Email == nil || got.Email.Recipient != "" || got.Email.RecipientSource != zohocpaas.RecipientSourceUnknown {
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

func TestParseWebhookRejectsSeveralDetails(t *testing.T) {
	info := `"email_info": {"to": [{"email_address": {"address": "recipient@example.com"}}]}`
	for _, data := range []string{
		`"event_data": [{"details": [{"bounced_recipient": "recipient@example.com"}, {}]}]`,
		`"event_data": [{"details": [{"bounced_recipient": "recipient@example.com"}]}, {"details": [{}]}]`,
	} {
		body := `{"event_name": ["hardbounce"], "event_message": [{` + info + `, ` + data + `, "request_id": "r-1"}]}`
		event, err := parseSigned(t, []byte(body))
		if !reflect.DeepEqual(event, zohocpaas.WebhookEvent{}) {
			t.Errorf("several details returned an event: %+v", event)
		}
		if !errors.Is(err, zohocpaas.ErrInvalidPayload) {
			t.Fatalf("error = %v, want ErrInvalidPayload", err)
		}
		assertNoSensitiveData(t, err, "recipient@example.com")
	}
}

func TestParseWebhookMarksMalformedEmailFields(t *testing.T) {
	info := `"email_info": {"to": [{"email_address": {"address": "recipient@example.com"}}]}`
	details := `"event_data": [{"details": [{"bounced_recipient": "recipient@example.com", "time": "2026-10-11T08:21:00Z"}]}]`
	tests := []struct {
		name      string
		body      string
		malformed []string
	}{
		{"missing email_info", `{"event_name": ["hardbounce"], "event_message": [{` + details + `, "request_id": "r-1"}]}`,
			[]string{"event_message.email_info"}},
		{"email_info of another type", `{"event_name": ["hardbounce"], "event_message": [{"email_info": ["recipient@example.com"], ` + details + `, "request_id": "r-1"}]}`,
			[]string{"event_message.email_info"}},
		{"missing request_id", `{"event_name": ["hardbounce"], "event_message": [{` + info + `, ` + details + `}]}`,
			[]string{"event_message.request_id"}},
		{"blank request_id", `{"event_name":"delivered","event_message":{` + info + `, ` + details + `, "request_id":"  "}}`,
			[]string{"event_message.request_id"}},
		{"null event data", `{"event_name":"delivered","event_message":{` + info + `, "event_data":[null],"request_id":"r-1"}}`,
			[]string{"event_message.event_data"}},
		{"missing event_data", `{"event_name": ["hardbounce"], "event_message": [{` + info + `, "request_id": "r-1"}]}`,
			[]string{"event_message.event_data"}},
		{"null details", `{"event_name":"delivered","event_message":{` + info + `, "event_data":[{"details":[null]}],"request_id":"r-1"}}`,
			[]string{"event_message.event_data.details"}},
		{"missing details", `{"event_name": ["hardbounce"], "event_message": [{` + info + `, "event_data": [{}], "request_id": "r-1"}]}`,
			[]string{"event_message.event_data.details"}},
		{"details of another type", `{"event_name": ["hardbounce"], "event_message": [{` + info + `, "event_data": [{"details": ["recipient@example.com"]}], "request_id": "r-1"}]}`,
			[]string{"event_message.event_data.details"}},
		{"time not in RFC 3339", `{"event_name": ["hardbounce"], "event_message": [{` + info + `, "event_data": [{"details": [{"time": "11.10.2026 08:21"}]}], "request_id": "r-1"}]}`,
			[]string{"event_message.event_data.details.time"}},
		{"processed time not in RFC 3339", `{"event_name": ["delivered"], "event_message": [{"email_info": {"processed_time": "yesterday"}, "event_data": [{"details": [{}]}], "request_id": "r-1"}]}`,
			[]string{"event_message.email_info.processed_time"}},
		{"modified time not in RFC 3339", `{"event_name": ["email_open"], "event_message": [{` + info + `, "event_data": [{"details": [{"modified_time": "yesterday"}]}], "request_id": "r-1"}]}`,
			[]string{"event_message.event_data.details.modified_time"}},
		{"location field of another type", `{"event_name": ["email_open"], "event_message": [{` + info + `, "event_data": [{"details": [{"ip_location_info": {"latitude": 0, "city": "SAMPLE TOWN"}}]}], "request_id": "r-1"}]}`,
			[]string{"event_message.event_data.details.ip_location_info.latitude"}},
		{"device of another type", `{"event_name": ["email_link_click"], "event_message": [{` + info + `, "event_data": [{"details": [{"device": "Computer", "browser": {"version": 78}}]}], "request_id": "r-1"}]}`,
			[]string{"event_message.event_data.details.browser.version", "event_message.event_data.details.device"}},
		{"complaint recipients of another type", `{"event_name": ["fbl_compliant"], "event_message": [{` + info + `, "event_data": [{"details": [{"to": "recipient@example.com"}]}], "request_id": "r-1"}]}`,
			[]string{"event_message.event_data.details.to"}},
		{"bounce fields of another type", `{"event_name": ["softbounce"], "event_message": [{` + info + `, "event_data": [{"details": [{"reason": 1, "diagnostic_message": 2}]}], "request_id": "r-1"}]}`,
			[]string{"event_message.event_data.details.reason", "event_message.event_data.details.diagnostic_message"}},
		{"delivery status of another type", `{"event_name": ["delivered"], "event_message": [{` + info + `, "event_data": [{"details": [{"status": true}]}], "request_id": "r-1"}]}`,
			[]string{"event_message.event_data.details.status"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event, err := parseSigned(t, []byte(tt.body))
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if event.Channel != zohocpaas.ChannelEmail || event.Email == nil {
				t.Fatalf("event = %+v, want an email event", event)
			}
			if !reflect.DeepEqual(event.MalformedFields, tt.malformed) {
				t.Errorf("MalformedFields = %q, want %q", event.MalformedFields, tt.malformed)
			}
			assertNoValueInPaths(t, event.MalformedFields, "recipient@example.com", "11.10.2026", "yesterday", "Computer")
		})
	}
}

// A field that changed at Zoho costs only itself: a hard bounce with a subject of another type still names its
// recipient.
func TestParseWebhookKeepsTheRestOfAnEventWithAMalformedField(t *testing.T) {
	body := strings.Replace(string(zohocpaastest.EmailHardBounce()), `"subject": "webhook test email"`, `"subject": {"text": "webhook test email"}`, 1)
	event, err := parseSigned(t, []byte(body))
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if event.Email == nil || event.Email.Recipient != "bouncerecipient@example.com" || event.Email.Bounce == nil ||
		event.Email.Bounce.DiagnosticMessage != "bad-mailbox" || event.Email.Info.Subject != "" {
		t.Errorf("email event = %+v", event.Email)
	}
	if want := []string{"event_message.email_info.subject"}; !reflect.DeepEqual(event.MalformedFields, want) {
		t.Errorf("MalformedFields = %q, want %q", event.MalformedFields, want)
	}
}

// When a field that could name the recipient cannot be read, the only recipient of the email is no safe guess.
func TestParseWebhookNamesNoRecipientItCannotRead(t *testing.T) {
	info := `"email_info": {"to": [{"email_address": {"address": "recipient@example.com"}}]}`
	for name, message := range map[string]string{
		"bounced recipient of another type":       info + `, "event_data": [{"details": [{"bounced_recipient": ["other@example.com"]}]}]`,
		"recipient of another type":               info + `, "event_data": [{"details": [{"recipient": 1}]}]`,
		"missing details":                         info + `, "event_data": [{}]`,
		"bounced recipient of only white space":   info + `, "event_data": [{"details": [{"bounced_recipient": "  "}]}]`,
		"recipient of only white space":           info + `, "event_data": [{"details": [{"recipient": " "}]}]`,
		"complaint recipient of only white space": info + `, "event_data": [{"details": [{"to": [" "]}]}]`,
		"recipient address of only white space":   `"email_info": {"to": [{"email_address": {"address": "  "}}]}, "event_data": [{"details": [{}]}]`,
		"recipients of the email of another type": `"email_info": {"to": [{"email_address": {"address": "recipient@example.com"}}], "cc": "copy@example.com"},
			"event_data": [{"details": [{}]}]`,
	} {
		body := `{"event_name": ["hardbounce"], "event_message": [{` + message + `, "request_id": "r-1"}]}`
		event, err := parseSigned(t, []byte(body))
		if err != nil {
			t.Fatalf("%s: ParseWebhook: %v", name, err)
		}
		if event.Email == nil || event.Email.Recipient != "" || event.Email.RecipientSource != zohocpaas.RecipientSourceUnknown ||
			len(event.MalformedFields) == 0 {
			t.Errorf("%s: email event = %+v, malformed = %q", name, event.Email, event.MalformedFields)
		}
	}
}

// An event time that cannot be read stays unknown instead of becoming the processing time.
func TestParseWebhookKeepsAnUnreadableEventTimeUnknown(t *testing.T) {
	body := []byte(`{"event_name": ["hardbounce"], "event_message": [{"email_info": {"processed_time": "2026-10-11T08:20:00Z"},
		"event_data": [{"details": [{"bounced_recipient": "recipient@example.com", "time": "soon"}]}], "request_id": "r-1"}]}`)
	event, err := parseSigned(t, body)
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if event.Email == nil || !event.Email.Time.IsZero() || event.Email.TimeSource != zohocpaas.TimeSourceUnknown ||
		!event.Email.Info.ProcessedAt.Equal(parseTime(t, "2026-10-11T08:20:00Z")) {
		t.Errorf("email event = %+v", event.Email)
	}
}

// hardBounce is a hard bounce with the given email_info and details.
func hardBounce(info, details string) []byte {
	return emailEvent(zohocpaas.EventEmailHardBounce, info, details)
}

// emailEvent is an email event of the given type with the given email_info and details.
func emailEvent(eventType zohocpaas.EventType, info, details string) []byte {
	return []byte(`{"event_name": ["` + string(eventType) + `"], "event_message": [{"email_info": ` + info +
		`, "event_data": [{"details": [` + details + `]}], "request_id": "r-1"}]}`)
}

// The recipient comes from the details of the event, or from the email if they name none.
func TestParseWebhookReportsTheSourceOfTheRecipient(t *testing.T) {
	const (
		two = `{"to": [{"email_address": {"address": "a@example.com"}}, {"email_address": {"address": "b@example.com"}}]}`
		one = `{"to": [{"email_address": {"address": "only@example.com"}}]}`
	)
	tests := []struct {
		name      string
		eventType zohocpaas.EventType
		info      string
		details   string
		recipient string
		source    zohocpaas.RecipientSource
	}{
		{"recipient of a delivery", zohocpaas.EventEmailDelivered, two, `{"recipient": "a@example.com"}`,
			"a@example.com", zohocpaas.RecipientSourceEvent},
		{"bounced recipient", zohocpaas.EventEmailHardBounce, two, `{"bounced_recipient": "b@example.com"}`,
			"b@example.com", zohocpaas.RecipientSourceEvent},
		{"one complaint recipient", zohocpaas.EventEmailSpamComplaint, two, `{"to": ["a@example.com"]}`,
			"a@example.com", zohocpaas.RecipientSourceEvent},
		{"details that name another address than the email", zohocpaas.EventEmailHardBounce, one, `{"bounced_recipient": "b@example.com"}`,
			"b@example.com", zohocpaas.RecipientSourceEvent},
		{"only recipient of the email", zohocpaas.EventEmailOpen, one, `{}`,
			"only@example.com", zohocpaas.RecipientSourceSingleRecipient},
		{"only recipient of the email in bcc", zohocpaas.EventEmailLinkClick, `{"bcc": [{"email_address": {"address": "hidden@example.com"}}]}`, `{}`,
			"hidden@example.com", zohocpaas.RecipientSourceSingleRecipient},
		{"several recipients of the email", zohocpaas.EventEmailOpen, two, `{}`, "", zohocpaas.RecipientSourceUnknown},
		{"recipients in to and cc", zohocpaas.EventEmailOpen, `{"to": [{"email_address": {"address": "a@example.com"}}],
			"cc": [{"email_address": {"address": "b@example.com"}}]}`, `{}`, "", zohocpaas.RecipientSourceUnknown},
		{"no recipients", zohocpaas.EventEmailOpen, `{}`, `{}`, "", zohocpaas.RecipientSourceUnknown},
		{"only recipient without an address", zohocpaas.EventEmailOpen, `{"to": [{"email_address": {"name": "Only"}}]}`, `{}`,
			"", zohocpaas.RecipientSourceUnknown},
		{"several complaint recipients", zohocpaas.EventEmailSpamComplaint, one, `{"to": ["a@example.com", "b@example.com"]}`,
			"", zohocpaas.RecipientSourceUnknown},
		{"empty complaint recipients", zohocpaas.EventEmailSpamComplaint, one, `{"to": []}`,
			"only@example.com", zohocpaas.RecipientSourceSingleRecipient},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event, err := parseSigned(t, emailEvent(tt.eventType, tt.info, tt.details))
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if event.Email == nil {
				t.Fatalf("event = %+v, want an email event", event)
			}
			if event.Email.Recipient != tt.recipient || event.Email.RecipientSource != tt.source {
				t.Errorf("recipient = %q from %q, want %q from %q",
					event.Email.Recipient, event.Email.RecipientSource, tt.recipient, tt.source)
			}
			if len(event.MalformedFields) > 0 {
				t.Errorf("MalformedFields = %q, want none", event.MalformedFields)
			}
		})
	}
}

// The time comes from the details of the event, or from the processing time of the email if they name none.
func TestParseWebhookReportsTheSourceOfTheTime(t *testing.T) {
	const (
		processed = `{"processed_time": "2026-10-11T08:20:00Z"}`
		zero      = "0001-01-01T00:00:00Z"
	)
	tests := []struct {
		name      string
		info      string
		details   string
		time      string
		source    zohocpaas.TimeSource
		malformed []string
	}{
		{"event time", processed, `{"time": "2026-10-11T08:21:00Z"}`, "2026-10-11T08:21:00Z", zohocpaas.TimeSourceEvent, nil},
		{"event time without processing time", `{}`, `{"time": "2026-10-11T08:21:00Z"}`, "2026-10-11T08:21:00Z", zohocpaas.TimeSourceEvent, nil},
		{"missing event time", processed, `{}`, "2026-10-11T08:20:00Z", zohocpaas.TimeSourceProcessed, nil},
		{"null event time", processed, `{"time": null}`, "2026-10-11T08:20:00Z", zohocpaas.TimeSourceProcessed, nil},
		{"empty event time", processed, `{"time": ""}`, "2026-10-11T08:20:00Z", zohocpaas.TimeSourceProcessed, nil},
		{"event time of the zero value", processed, `{"time": "` + zero + `"}`, "2026-10-11T08:20:00Z", zohocpaas.TimeSourceProcessed, nil},
		{"no time at all", `{}`, `{}`, "", zohocpaas.TimeSourceUnknown, nil},
		{"processing time of the zero value", `{"processed_time": "` + zero + `"}`, `{}`, "", zohocpaas.TimeSourceUnknown, nil},
		{"unreadable processing time", `{"processed_time": "yesterday"}`, `{}`, "", zohocpaas.TimeSourceUnknown,
			[]string{"event_message.email_info.processed_time"}},
		{"unreadable event time", processed, `{"time": "soon"}`, "", zohocpaas.TimeSourceUnknown,
			[]string{"event_message.event_data.details.time"}},
		{"event time of another type", processed, `{"time": 1791706860}`, "", zohocpaas.TimeSourceUnknown,
			[]string{"event_message.event_data.details.time"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event, err := parseSigned(t, hardBounce(tt.info, tt.details))
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if event.Email == nil {
				t.Fatalf("event = %+v, want an email event", event)
			}
			var want time.Time
			if tt.time != "" {
				want = parseTime(t, tt.time)
			}
			if !event.Email.Time.Equal(want) || event.Email.TimeSource != tt.source {
				t.Errorf("time = %v from %q, want %v from %q", event.Email.Time, event.Email.TimeSource, want, tt.source)
			}
			if !slicesEqual(event.MalformedFields, tt.malformed) {
				t.Errorf("MalformedFields = %q, want %q", event.MalformedFields, tt.malformed)
			}
		})
	}
}

// Without details, an event names neither a recipient nor a time, and nothing falls back to the email.
func TestParseWebhookReportsNoSourcesWithoutDetails(t *testing.T) {
	for _, data := range []string{`[{}]`, `[{"details": null}]`, `[{"details": ["a@example.com"]}]`, `null`} {
		body := `{"event_name": ["hardbounce"], "event_message": [{"email_info": {"processed_time": "2026-10-11T08:20:00Z",
			"to": [{"email_address": {"address": "a@example.com"}}]}, "event_data": ` + data + `, "request_id": "r-1"}]}`
		event, err := parseSigned(t, []byte(body))
		if err != nil {
			t.Fatalf("%s: ParseWebhook: %v", data, err)
		}
		e := event.Email
		if e == nil || e.Recipient != "" || e.RecipientSource != zohocpaas.RecipientSourceUnknown ||
			!e.Time.IsZero() || e.TimeSource != zohocpaas.TimeSourceUnknown || len(event.MalformedFields) != 1 {
			t.Errorf("%s: email event = %+v, MalformedFields = %q", data, e, event.MalformedFields)
		}
	}
}

// Fields that name different recipients leave the recipient unknown: either could be the wrong one.
func TestParseWebhookNamesNoRecipientOfConflictingFields(t *testing.T) {
	const unknown, stated = zohocpaas.RecipientSourceUnknown, zohocpaas.RecipientSourceEvent
	tests := []struct {
		name      string
		details   string
		recipient string
		source    zohocpaas.RecipientSource
		malformed []string
	}{
		{"recipient and bounced recipient differ", `{"recipient": "a@example.com", "bounced_recipient": "b@example.com"}`, "", unknown,
			[]string{"event_message.event_data.details.recipient", "event_message.event_data.details.bounced_recipient"}},
		{"bounced recipient and complaint recipient differ", `{"bounced_recipient": "a@example.com", "to": ["b@example.com"]}`, "", unknown,
			[]string{"event_message.event_data.details.bounced_recipient", "event_message.event_data.details.to"}},
		{"the same address", `{"recipient": "a@example.com", "bounced_recipient": "a@example.com"}`, "a@example.com", stated, nil},
		{"the same address in another case", `{"recipient": "A@example.com", "bounced_recipient": "a@example.com"}`, "A@example.com", stated, nil},
		{"the same address in all three fields", `{"recipient": "a@example.com", "bounced_recipient": "A@example.com", "to": ["a@EXAMPLE.com"]}`,
			"a@example.com", stated, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event, err := parseSigned(t, hardBounce(`{"to": [{"email_address": {"address": "a@example.com"}}]}`, tt.details))
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if event.Email == nil || event.Email.Recipient != tt.recipient || event.Email.RecipientSource != tt.source {
				t.Errorf("email event = %+v, want recipient %q from %q", event.Email, tt.recipient, tt.source)
			}
			if !slicesEqual(event.MalformedFields, tt.malformed) {
				t.Errorf("MalformedFields = %q, want %q", event.MalformedFields, tt.malformed)
			}
		})
	}
}

// An address that cannot be read costs only itself, and a name that cannot be read costs only the name.
func TestParseWebhookReadsAddressesOneByOne(t *testing.T) {
	tests := []struct {
		name      string
		info      string
		details   string
		want      zohocpaas.EmailInfo
		recipient string
		malformed []string
	}{
		{
			name: "name of one recipient of another type",
			info: `{"to": [{"email_address": {"address": "first@example.com", "name": 7}},
				{"email_address": {"address": "second@example.com", "name": "Second"}}]}`,
			details: `{"bounced_recipient": "second@example.com"}`,
			want: zohocpaas.EmailInfo{To: []zohocpaas.Address{
				{Address: "first@example.com"}, {Address: "second@example.com", Name: "Second"},
			}},
			recipient: "second@example.com",
			malformed: []string{"event_message.email_info.to.email_address.name"},
		},
		{
			name:      "name of the only recipient of another type",
			info:      `{"to": [{"email_address": {"address": "only@example.com", "name": 7}}]}`,
			details:   `{}`,
			want:      zohocpaas.EmailInfo{To: []zohocpaas.Address{{Address: "only@example.com"}}},
			recipient: "only@example.com",
			malformed: []string{"event_message.email_info.to.email_address.name"},
		},
		{
			name:      "address of the only recipient of another type",
			info:      `{"to": [{"email_address": {"address": 7, "name": "Only"}}]}`,
			details:   `{}`,
			want:      zohocpaas.EmailInfo{To: []zohocpaas.Address{{Name: "Only"}}},
			malformed: []string{"event_message.email_info.to.email_address.address"},
		},
		{
			name:      "recipient entry that is not an object",
			info:      `{"cc": ["copy@example.com", {"email_address": {"address": "second@example.com"}}]}`,
			details:   `{}`,
			want:      zohocpaas.EmailInfo{Cc: []zohocpaas.Address{{Address: "second@example.com"}}},
			malformed: []string{"event_message.email_info.cc"},
		},
		{
			name:      "wrapped address that is not an object",
			info:      `{"bcc": [{"email_address": "hidden@example.com"}]}`,
			details:   `{}`,
			want:      zohocpaas.EmailInfo{Bcc: []zohocpaas.Address{{}}},
			malformed: []string{"event_message.email_info.bcc.email_address"},
		},
		{
			name:      "sender and reply address of another type",
			info:      `{"from": {"address": 5, "name": "Sender"}, "reply_to": [{"address": "reply@example.com", "name": 6}]}`,
			details:   `{"bounced_recipient": "a@example.com"}`,
			want:      zohocpaas.EmailInfo{From: zohocpaas.Address{Name: "Sender"}, ReplyTo: []zohocpaas.Address{{Address: "reply@example.com"}}},
			recipient: "a@example.com",
			malformed: []string{"event_message.email_info.from.address", "event_message.email_info.reply_to.name"},
		},
		{
			name:      "sender that is not an object",
			info:      `{"from": "sender@example.com"}`,
			details:   `{"bounced_recipient": "a@example.com"}`,
			recipient: "a@example.com",
			malformed: []string{"event_message.email_info.from"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			event, err := parseSigned(t, hardBounce(tt.info, tt.details))
			if err != nil {
				t.Fatalf("ParseWebhook: %v", err)
			}
			if event.Email == nil {
				t.Fatalf("event = %+v, want an email event", event)
			}
			if !reflect.DeepEqual(event.Email.Info, tt.want) {
				t.Errorf("info = %+v, want %+v", event.Email.Info, tt.want)
			}
			if event.Email.Recipient != tt.recipient {
				t.Errorf("recipient = %q, want %q", event.Email.Recipient, tt.recipient)
			}
			if !reflect.DeepEqual(event.MalformedFields, tt.malformed) {
				t.Errorf("MalformedFields = %q, want %q", event.MalformedFields, tt.malformed)
			}
			assertNoValueInPaths(t, event.MalformedFields, "@example.com", "Sender", "Only")
		})
	}
}

func TestParseWebhookLeavesABlankRequestIDEmpty(t *testing.T) {
	body := []byte(`{"event_name": "delivered", "event_message": {"email_info": {}, "event_data": {"details": {}}, "request_id": "  "}}`)
	event, err := parseSigned(t, body)
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if event.RequestID != "" || !reflect.DeepEqual(event.MalformedFields, []string{"event_message.request_id"}) {
		t.Errorf("RequestID = %q, MalformedFields = %q", event.RequestID, event.MalformedFields)
	}
}

// A complaint keeps the recipients it names; an entry of only white space names nobody and is left out.
func TestParseWebhookLeavesOutBlankComplaintRecipients(t *testing.T) {
	body := []byte(`{"event_name": ["fbl_compliant"], "event_message": [{"email_info": {},
		"event_data": [{"details": [{"to": ["a@example.com", " "]}]}], "request_id": "r-1"}]}`)
	event, err := parseSigned(t, body)
	if err != nil {
		t.Fatalf("ParseWebhook: %v", err)
	}
	if event.Email == nil || event.Email.Recipient != "" || event.Email.SpamComplaint == nil ||
		!reflect.DeepEqual(event.Email.SpamComplaint.Recipients, []string{"a@example.com"}) {
		t.Errorf("email event = %+v", event.Email)
	}
	if want := []string{"event_message.event_data.details.to"}; !reflect.DeepEqual(event.MalformedFields, want) {
		t.Errorf("MalformedFields = %q, want %q", event.MalformedFields, want)
	}
}

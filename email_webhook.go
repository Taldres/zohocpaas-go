package zohocpaas

import (
	"encoding/json"
	"time"
)

// Email webhook event types.
const (
	// EventEmailDelivered reports that the recipient's mail server accepted the email. It does not mean that the
	// email reached the inbox.
	EventEmailDelivered EventType = "delivered"
	// EventEmailSoftBounce reports a temporary delivery failure, such as a full mailbox.
	EventEmailSoftBounce EventType = "softbounce"
	// EventEmailHardBounce reports a permanent delivery failure, such as an address that does not exist.
	EventEmailHardBounce EventType = "hardbounce"
	// EventEmailOpen reports the first time a recipient opens the email.
	EventEmailOpen EventType = "email_open"
	// EventEmailLinkClick reports the first time a recipient clicks a tracked link.
	EventEmailLinkClick EventType = "email_link_click"
	// EventEmailSpamComplaint reports a spam complaint received through a feedback loop.
	EventEmailSpamComplaint EventType = "fbl_complaint"
)

// EmailEvent contains the details of an email event.
//
// Open and click events omit IP addresses, location, and device information.
// The original webhook body may still contain this data.
type EmailEvent struct {
	// ClientReference contains the application-defined reference, if supplied.
	ClientReference string
	// Time is the event timestamp, falling back to the email processing time.
	// It is the zero value if both timestamps are missing.
	Time time.Time
	// Recipient is empty when the payload does not identify a single recipient.
	Recipient string
	// BounceReason is the reason for a bounce, such as "relaying-issues".
	BounceReason string
	// DiagnosticMessage is the receiving mail server's diagnostic message for a bounce.
	DiagnosticMessage string
	// ClickedLink is the URL of a link click.
	ClickedLink string
}

// emailEventType reports whether name is an email event and returns its event type.
func emailEventType(name string) (EventType, bool) {
	switch t := EventType(name); t {
	case EventEmailDelivered, EventEmailSoftBounce, EventEmailHardBounce, EventEmailOpen, EventEmailLinkClick,
		EventEmailSpamComplaint:
		return t, true
	case "fbl_compliant":
		// The payloads spell the spam complaint this way; the documentation spells it fbl_complaint.
		return EventEmailSpamComplaint, true
	}
	return "", false
}

// Read only the channel marker so new event types can use a different payload shape.
func hasEmailInfo(message json.RawMessage) bool {
	var m struct {
		EmailInfo *struct {
			Object string `json:"object"`
		} `json:"email_info"`
	}
	if json.Unmarshal(message, &m) != nil || m.EmailInfo == nil {
		return false
	}
	return m.EmailInfo.Object == "" || m.EmailInfo.Object == "email"
}

// emailMessage is the event_message of an email event.
type emailMessage struct {
	EmailInfo *emailInfo      `json:"email_info"`
	EventData json.RawMessage `json:"event_data"`
}

type emailInfo struct {
	ClientReference string           `json:"client_reference"`
	ProcessedTime   string           `json:"processed_time"`
	To              []emailRecipient `json:"to"`
	Cc              []emailRecipient `json:"cc"`
	Bcc             []emailRecipient `json:"bcc"`
}

// emailEventDetails holds the details of every email event; each event type fills some of the fields.
type emailEventDetails struct {
	Time              string `json:"time"`
	Recipient         string `json:"recipient"`
	BouncedRecipient  string `json:"bounced_recipient"`
	Reason            string `json:"reason"`
	DiagnosticMessage string `json:"diagnostic_message"`
	ClickedLink       string `json:"clicked_link"`
	// To lists the recipients of a spam complaint.
	To []string `json:"to"`
}

func parseEmailEvent(message json.RawMessage) (*EmailEvent, error) {
	var m emailMessage
	if json.Unmarshal(message, &m) != nil {
		return nil, payloadError("event_message is not an email event")
	}
	if m.EmailInfo == nil {
		return nil, payloadError("email_info is missing")
	}
	var d emailEventDetails
	if err := eventDetails(m.EventData, &d); err != nil {
		return nil, err
	}

	event := &EmailEvent{
		ClientReference:   m.EmailInfo.ClientReference,
		Recipient:         d.recipient(m.EmailInfo),
		BounceReason:      d.Reason,
		DiagnosticMessage: d.DiagnosticMessage,
		ClickedLink:       d.ClickedLink,
	}
	at := d.Time
	if at == "" {
		at = m.EmailInfo.ProcessedTime
	}
	if at != "" {
		t, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return nil, payloadError("event time is not in RFC 3339 format")
		}
		event.Time = t
	}
	return event, nil
}

// recipient returns the address that the details name, or the only recipient of the email if they name none.
func (d emailEventDetails) recipient(info *emailInfo) string {
	switch {
	case d.Recipient != "":
		return d.Recipient
	case d.BouncedRecipient != "":
		return d.BouncedRecipient
	case len(d.To) == 1:
		return d.To[0]
	case len(d.To) > 1:
		return ""
	}
	var all []string
	for _, list := range [][]emailRecipient{info.To, info.Cc, info.Bcc} {
		for _, r := range list {
			all = append(all, r.EmailAddress.Address)
		}
	}
	if len(all) == 1 {
		return all[0]
	}
	return ""
}

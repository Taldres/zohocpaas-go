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

// EmailEvent contains everything that an email event reports: the email it is about and the details of its event
// type. Of Bounce, Delivery, Engagement and SpamComplaint, only the one that belongs to the event type is set.
type EmailEvent struct {
	// Recipient is the address that the event is about. It is empty when the payload does not identify a single
	// recipient.
	Recipient string
	// Time is the event timestamp, falling back to the email processing time.
	// It is the zero value if both timestamps are missing.
	Time time.Time
	// Info describes the email.
	Info EmailInfo
	// Bounce holds the details of a hard or soft bounce.
	Bounce *EmailBounce
	// Delivery holds the details of a delivery.
	Delivery *EmailDelivery
	// Engagement holds the details of an open or a link click.
	Engagement *EmailEngagement
	// SpamComplaint holds the details of a spam complaint.
	SpamComplaint *EmailSpamComplaint
}

// EmailInfo describes the email that an event is about, as the payload's email_info does. A field that the payload
// omits is the zero value.
type EmailInfo struct {
	Subject string
	From    Address
	To      []Address
	Cc      []Address
	Bcc     []Address
	ReplyTo []Address
	// BounceAddress is the address that bounces of the email return to.
	BounceAddress string
	// ClientReference contains the application-defined reference from the send request.
	ClientReference string
	// EmailReference is Zoho's reference to the email.
	EmailReference string
	// Tag is the payload's tag, such as "unknown".
	Tag string
	// RemoteIP is the payload's remote_ip.
	RemoteIP string
	// ProcessedAt is when Zoho processed the email.
	ProcessedAt time.Time
	// SentViaSMTP is the payload's is_smtp_trigger: whether the email was sent through SMTP rather than the API.
	SentViaSMTP bool
	// Synced is the payload's is_synced.
	Synced bool
}

// EmailBounce holds the details of a hard or soft bounce.
type EmailBounce struct {
	// Reason is the category of the bounce, such as "relaying-issues".
	Reason string
	// DiagnosticMessage is the receiving mail server's diagnostic message.
	DiagnosticMessage string
}

// EmailDelivery holds the details of a delivery.
type EmailDelivery struct {
	// Status is the status of the delivery, such as "DELIVERED".
	Status string
}

// EmailEngagement holds the details of an open or a link click.
type EmailEngagement struct {
	// ClickedLink is the URL of a link click. It is empty for an open.
	ClickedLink string
	UserAgent   string
	// EmailClient is the email program that opened the email or followed the link.
	EmailClient     SoftwareInfo
	Browser         SoftwareInfo
	OperatingSystem SoftwareInfo
	// DeviceType is the kind of device, such as "Computer".
	DeviceType string
	// Location is the IP address of the open or click and where Zoho locates it.
	Location IPLocation
	// ModifiedAt is the payload's modified_time.
	ModifiedAt time.Time
}

// SoftwareInfo names a program and its version as an open or a link click reports them.
type SoftwareInfo struct {
	Name    string
	Version string
}

// IPLocation is an IP address and where Zoho locates it. Coordinates and time zone keep the payload's text, such as
// "0.00" and "+100".
type IPLocation struct {
	IP          string
	City        string
	Region      string
	PostalCode  string
	CountryCode string
	CountryName string
	Latitude    string
	Longitude   string
	TimeZone    string
}

// EmailSpamComplaint holds the details of a spam complaint.
type EmailSpamComplaint struct {
	// Recipients are the addresses that the complaint names as recipients of the email.
	Recipients []string
	// From is the sender of the email.
	From string
	// ReturnPath is the return path of the email.
	ReturnPath string
	// FeedbackLoopFrom is the payload's fblFrom: the sender of the feedback loop report.
	FeedbackLoopFrom string
	// IP is the payload's ip.
	IP string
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
	Subject         string           `json:"subject"`
	From            emailAddress     `json:"from"`
	To              []emailRecipient `json:"to"`
	Cc              []emailRecipient `json:"cc"`
	Bcc             []emailRecipient `json:"bcc"`
	ReplyTo         []emailAddress   `json:"reply_to"`
	BounceAddress   string           `json:"bounce_address"`
	ClientReference string           `json:"client_reference"`
	EmailReference  string           `json:"email_reference"`
	Tag             string           `json:"tag"`
	RemoteIP        string           `json:"remote_ip"`
	ProcessedTime   string           `json:"processed_time"`
	SMTPTrigger     bool             `json:"is_smtp_trigger"`
	Synced          bool             `json:"is_synced"`
}

// emailEventDetails holds the details of every email event; each event type fills some of the fields.
type emailEventDetails struct {
	Time              string `json:"time"`
	Recipient         string `json:"recipient"`
	BouncedRecipient  string `json:"bounced_recipient"`
	Reason            string `json:"reason"`
	DiagnosticMessage string `json:"diagnostic_message"`
	Status            string `json:"status"`

	ClickedLink     string       `json:"clicked_link"`
	UserAgent       string       `json:"user_agent"`
	EmailClient     softwareInfo `json:"email_client"`
	Browser         softwareInfo `json:"browser"`
	OperatingSystem softwareInfo `json:"operating_system"`
	Device          softwareInfo `json:"device"`
	Location        ipLocation   `json:"ip_location_info"`
	ModifiedTime    string       `json:"modified_time"`

	// To lists the recipients of a spam complaint.
	To         []string `json:"to"`
	From       string   `json:"from"`
	ReturnPath string   `json:"returnPath"`
	FBLFrom    string   `json:"fblFrom"`
	IP         string   `json:"ip"`
}

// softwareInfo has the fields of SoftwareInfo, so that it converts to it.
type softwareInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ipLocation has the fields of IPLocation, so that it converts to it.
type ipLocation struct {
	IP          string `json:"ip_address"`
	City        string `json:"city"`
	Region      string `json:"region"`
	PostalCode  string `json:"zipcode"`
	CountryCode string `json:"country_code"`
	CountryName string `json:"country_name"`
	Latitude    string `json:"latitude"`
	Longitude   string `json:"longitude"`
	TimeZone    string `json:"time_zone"`
}

func parseEmailEvent(eventType EventType, message json.RawMessage) (*EmailEvent, error) {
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
	info := m.EmailInfo
	processed, err := parseEventTime(info.ProcessedTime, "processed time")
	if err != nil {
		return nil, err
	}
	at, err := parseEventTime(d.Time, "event time")
	if err != nil {
		return nil, err
	}
	if at.IsZero() {
		at = processed
	}

	event := &EmailEvent{
		Recipient: d.recipient(info),
		Time:      at,
		Info: EmailInfo{
			Subject:         info.Subject,
			From:            Address(info.From),
			To:              recipientAddresses(info.To),
			Cc:              recipientAddresses(info.Cc),
			Bcc:             recipientAddresses(info.Bcc),
			ReplyTo:         addresses(info.ReplyTo),
			BounceAddress:   info.BounceAddress,
			ClientReference: info.ClientReference,
			EmailReference:  info.EmailReference,
			Tag:             info.Tag,
			RemoteIP:        info.RemoteIP,
			ProcessedAt:     processed,
			SentViaSMTP:     info.SMTPTrigger,
			Synced:          info.Synced,
		},
	}
	switch eventType {
	case EventEmailHardBounce, EventEmailSoftBounce:
		event.Bounce = &EmailBounce{Reason: d.Reason, DiagnosticMessage: d.DiagnosticMessage}
	case EventEmailDelivered:
		event.Delivery = &EmailDelivery{Status: d.Status}
	case EventEmailOpen, EventEmailLinkClick:
		modified, err := parseEventTime(d.ModifiedTime, "modified time")
		if err != nil {
			return nil, err
		}
		event.Engagement = &EmailEngagement{
			ClickedLink:     d.ClickedLink,
			UserAgent:       d.UserAgent,
			EmailClient:     SoftwareInfo(d.EmailClient),
			Browser:         SoftwareInfo(d.Browser),
			OperatingSystem: SoftwareInfo(d.OperatingSystem),
			DeviceType:      d.Device.Name,
			Location:        IPLocation(d.Location),
			ModifiedAt:      modified,
		}
	case EventEmailSpamComplaint:
		event.SpamComplaint = &EmailSpamComplaint{
			Recipients:       d.To,
			From:             d.From,
			ReturnPath:       d.ReturnPath,
			FeedbackLoopFrom: d.FBLFrom,
			IP:               d.IP,
		}
	}
	return event, nil
}

// parseEventTime parses a timestamp of the payload; an empty one is the zero value. field names it in the error.
func parseEventTime(value, field string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}, payloadError("%s is not in RFC 3339 format", field)
	}
	return t, nil
}

// addresses returns list as Address values, or nil when it is empty.
func addresses(list []emailAddress) []Address {
	if len(list) == 0 {
		return nil
	}
	out := make([]Address, len(list))
	for i, a := range list {
		out[i] = Address(a)
	}
	return out
}

// recipientAddresses returns the addresses of list, or nil when it is empty.
func recipientAddresses(list []emailRecipient) []Address {
	if len(list) == 0 {
		return nil
	}
	out := make([]Address, len(list))
	for i, r := range list {
		out[i] = Address(r.EmailAddress)
	}
	return out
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

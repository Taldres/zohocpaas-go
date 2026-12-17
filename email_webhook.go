package zohocpaas

import (
	"encoding/json"
	"slices"
	"strings"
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
	// Recipient is the address that the event is about: the address that the details of the event name or, if they
	// name none, the only recipient of the email. RecipientSource tells which. Recipient is empty when the payload does
	// not identify a single recipient, when a field that could name it cannot be read, or when its fields name
	// different addresses. Which sources suffice for an action, such as suppressing the address, is the application's
	// decision.
	Recipient string
	// RecipientSource tells where Recipient comes from. It is [RecipientSourceUnknown] when Recipient is empty.
	RecipientSource RecipientSource
	// Time is the event timestamp, falling back to the email processing time when the event names none. TimeSource
	// tells which. Time is the zero value if both timestamps are missing or the event timestamp cannot be read. Which
	// sources suffice for an action is the application's decision.
	Time time.Time
	// TimeSource tells where Time comes from. It is [TimeSourceUnknown] when Time is the zero value.
	TimeSource TimeSource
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

// RecipientSource tells where [EmailEvent.Recipient] comes from: whether the event states the address itself or the
// SDK derives it from the recipients of the email. It deliberately does not tell which field of the details states the
// address: the event type determines the field, and fields that name the same address still make one statement of the
// event.
type RecipientSource string

const (
	// RecipientSourceUnknown is the zero value. The event has no recipient.
	RecipientSourceUnknown RecipientSource = ""
	// RecipientSourceEvent reports that the details of the event name the recipient: in recipient, in
	// bounced_recipient, or in a to list of exactly one address, as a spam complaint carries it.
	RecipientSourceEvent RecipientSource = "event"
	// RecipientSourceSingleRecipient reports that the details of the event name no recipient, and that the recipient
	// is the only address in the to, cc and bcc lists of the email together.
	RecipientSourceSingleRecipient RecipientSource = "single_recipient"
)

// TimeSource tells where [EmailEvent.Time] comes from.
type TimeSource string

const (
	// TimeSourceUnknown is the zero value. The event has no time.
	TimeSourceUnknown TimeSource = ""
	// TimeSourceEvent reports that the time is the time of the event that its details name.
	TimeSourceEvent TimeSource = "event"
	// TimeSourceProcessed reports that the details of the event name no time, or an empty or zero one, and that the
	// time is when Zoho processed the email, [EmailInfo.ProcessedAt].
	TimeSourceProcessed TimeSource = "processed"
)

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
func hasEmailInfo(message map[string]json.RawMessage) bool {
	var info *struct {
		Object string `json:"object"`
	}
	if json.Unmarshal(message["email_info"], &info) != nil || info == nil {
		return false
	}
	return info.Object == "" || info.Object == "email"
}

const (
	infoPath    = "event_message.email_info"
	dataPath    = "event_message.event_data"
	detailsPath = "event_message.event_data.details"
)

// parseEmailEvent reads the email event of message field by field. It fails only when event_data or details hold
// several values, which one event cannot.
func parseEmailEvent(r *payloadReader, eventType EventType, message map[string]json.RawMessage) (*EmailEvent, error) {
	info := r.requiredObject(message["email_info"], infoPath)
	dataValue, err := single(message, "event_message", "event_data")
	if err != nil {
		return nil, err
	}
	var details map[string]json.RawMessage
	if data := r.requiredObject(dataValue, dataPath); data != nil {
		detailsValue, err := single(data, dataPath, "details")
		if err != nil {
			return nil, err
		}
		details = r.requiredObject(detailsValue, detailsPath)
	}

	emailInfo, recipientsRead := readEmailInfo(r, info)
	event := &EmailEvent{Info: emailInfo}
	event.Recipient, event.RecipientSource = readRecipient(r, details, emailInfo, recipientsRead)
	event.Time, event.TimeSource = readTime(r, details, emailInfo.ProcessedAt)

	switch eventType {
	case EventEmailHardBounce, EventEmailSoftBounce:
		event.Bounce = &EmailBounce{}
		event.Bounce.Reason, _ = field[string](r, details, detailsPath, "reason")
		event.Bounce.DiagnosticMessage, _ = field[string](r, details, detailsPath, "diagnostic_message")
	case EventEmailDelivered:
		event.Delivery = &EmailDelivery{}
		event.Delivery.Status, _ = field[string](r, details, detailsPath, "status")
	case EventEmailOpen, EventEmailLinkClick:
		event.Engagement = readEngagement(r, details)
	case EventEmailSpamComplaint:
		event.SpamComplaint = &EmailSpamComplaint{}
		c := event.SpamComplaint
		c.Recipients, _ = nonBlankList(r, details, detailsPath, "to")
		c.From, _ = field[string](r, details, detailsPath, "from")
		c.ReturnPath, _ = field[string](r, details, detailsPath, "returnPath")
		c.FeedbackLoopFrom, _ = field[string](r, details, detailsPath, "fblFrom")
		c.IP, _ = field[string](r, details, detailsPath, "ip")
	}
	return event, nil
}

// readEmailInfo reads info. It reports whether every address of the recipients could be read, which the recipient
// of an event that names none needs.
func readEmailInfo(r *payloadReader, info map[string]json.RawMessage) (EmailInfo, bool) {
	var e EmailInfo
	e.Subject, _ = field[string](r, info, infoPath, "subject")
	e.From, _ = readAddress(r, info, infoPath, "from")
	to, toRead := readAddressList(r, info, "to", "email_address")
	cc, ccRead := readAddressList(r, info, "cc", "email_address")
	bcc, bccRead := readAddressList(r, info, "bcc", "email_address")
	e.To, e.Cc, e.Bcc = to, cc, bcc
	e.ReplyTo, _ = readAddressList(r, info, "reply_to", "")
	e.BounceAddress, _ = field[string](r, info, infoPath, "bounce_address")
	e.ClientReference, _ = field[string](r, info, infoPath, "client_reference")
	e.EmailReference, _ = field[string](r, info, infoPath, "email_reference")
	e.Tag, _ = field[string](r, info, infoPath, "tag")
	e.RemoteIP, _ = field[string](r, info, infoPath, "remote_ip")
	e.ProcessedAt, _ = timeField(r, info, infoPath, "processed_time")
	e.SentViaSMTP, _ = field[bool](r, info, infoPath, "is_smtp_trigger")
	e.Synced, _ = field[bool](r, info, infoPath, "is_synced")
	return e, toRead && ccRead && bccRead
}

// readAddressList reads the list of addresses key of info address by address. In the lists of recipients each address
// is wrapped in the object wrapper. It reports false when an address, not only a name, could not be read; an entry
// that is not an object is left out.
func readAddressList(r *payloadReader, info map[string]json.RawMessage, key, wrapper string) ([]Address, bool) {
	entries, read := field[[]json.RawMessage](r, info, infoPath, key)
	at := join(infoPath, key)
	var list []Address
	for _, entry := range entries {
		var object map[string]json.RawMessage
		if json.Unmarshal(entry, &object) != nil || object == nil {
			r.mark(at)
			read = false
			continue
		}
		var a Address
		var addressRead bool
		if wrapper == "" {
			a, addressRead = addressIn(r, object, at)
		} else {
			a, addressRead = readAddress(r, object, at, wrapper)
		}
		read = read && addressRead
		list = append(list, a)
	}
	return list, read
}

// readAddress reads the address object key of fields at path, as addressIn does.
func readAddress(r *payloadReader, fields map[string]json.RawMessage, path, key string) (Address, bool) {
	object, read := field[map[string]json.RawMessage](r, fields, path, key)
	a, addressRead := addressIn(r, object, join(path, key))
	return a, read && addressRead
}

// addressIn reads the address and the name of object at path. It reports false when the address could not be read.
func addressIn(r *payloadReader, object map[string]json.RawMessage, path string) (Address, bool) {
	address, read := nonBlankField(r, object, path, "address")
	name, _ := field[string](r, object, path, "name")
	return Address{Address: address, Name: name}, read
}

func readEngagement(r *payloadReader, details map[string]json.RawMessage) *EmailEngagement {
	e := &EmailEngagement{}
	e.ClickedLink, _ = field[string](r, details, detailsPath, "clicked_link")
	e.UserAgent, _ = field[string](r, details, detailsPath, "user_agent")
	e.EmailClient = readSoftware(r, details, "email_client")
	e.Browser = readSoftware(r, details, "browser")
	e.OperatingSystem = readSoftware(r, details, "operating_system")
	e.DeviceType = readSoftware(r, details, "device").Name
	e.ModifiedAt, _ = timeField(r, details, detailsPath, "modified_time")

	location, _ := field[map[string]json.RawMessage](r, details, detailsPath, "ip_location_info")
	const at = detailsPath + ".ip_location_info"
	l := &e.Location
	l.IP, _ = field[string](r, location, at, "ip_address")
	l.City, _ = field[string](r, location, at, "city")
	l.Region, _ = field[string](r, location, at, "region")
	l.PostalCode, _ = field[string](r, location, at, "zipcode")
	l.CountryCode, _ = field[string](r, location, at, "country_code")
	l.CountryName, _ = field[string](r, location, at, "country_name")
	l.Latitude, _ = field[string](r, location, at, "latitude")
	l.Longitude, _ = field[string](r, location, at, "longitude")
	l.TimeZone, _ = field[string](r, location, at, "time_zone")
	return e
}

func readSoftware(r *payloadReader, details map[string]json.RawMessage, key string) SoftwareInfo {
	fields, _ := field[map[string]json.RawMessage](r, details, detailsPath, key)
	at := join(detailsPath, key)
	var s SoftwareInfo
	s.Name, _ = field[string](r, fields, at, "name")
	s.Version, _ = field[string](r, fields, at, "version")
	return s
}

// readRecipient returns the address that the details name, or the only recipient of the email if they name none, and
// where it comes from. It returns no address when a field that could name one cannot be read, or when the fields name
// different addresses: a guess could name the wrong one. Fields that name different addresses are recorded.
func readRecipient(
	r *payloadReader, details map[string]json.RawMessage, info EmailInfo, recipientsRead bool,
) (string, RecipientSource) {
	if details == nil {
		return "", RecipientSourceUnknown
	}
	recipient, recipientRead := nonBlankField(r, details, detailsPath, "recipient")
	bounced, bouncedRead := nonBlankField(r, details, detailsPath, "bounced_recipient")
	complained, complainedRead := nonBlankList(r, details, detailsPath, "to")
	if !recipientRead || !bouncedRead || !complainedRead || len(complained) > 1 {
		return "", RecipientSourceUnknown
	}
	type naming struct{ address, key string }
	var names []naming
	if recipient != "" {
		names = append(names, naming{recipient, "recipient"})
	}
	if bounced != "" {
		names = append(names, naming{bounced, "bounced_recipient"})
	}
	if len(complained) == 1 {
		names = append(names, naming{complained[0], "to"})
	}
	if len(names) == 0 {
		all := slices.Concat(info.To, info.Cc, info.Bcc)
		if !recipientsRead || len(all) != 1 || all[0].Address == "" {
			return "", RecipientSourceUnknown
		}
		return all[0].Address, RecipientSourceSingleRecipient
	}
	for _, n := range names[1:] {
		if !strings.EqualFold(n.address, names[0].address) {
			for _, n := range names {
				r.mark(join(detailsPath, n.key))
			}
			return "", RecipientSourceUnknown
		}
	}
	return names[0].address, RecipientSourceEvent
}

// readTime returns the time of the event that the details name, or the processing time of the email if they name
// none, and where it comes from. Only a time that is missing falls back; one that could not be read stays unknown.
func readTime(r *payloadReader, details map[string]json.RawMessage, processed time.Time) (time.Time, TimeSource) {
	at, ok := timeField(r, details, detailsPath, "time")
	source := TimeSourceEvent
	if ok && at.IsZero() && details != nil {
		at, source = processed, TimeSourceProcessed
	}
	if at.IsZero() {
		return at, TimeSourceUnknown
	}
	return at, source
}

package zohocpaastest

import _ "embed" // for the payloads

// The payloads are strings, which cannot change, so that every call can return a slice of its own.
var (
	//go:embed payloads/delivered.json
	delivered string
	//go:embed payloads/hard_bounce.json
	hardBounce string
	//go:embed payloads/soft_bounce.json
	softBounce string
	//go:embed payloads/complaint.json
	complaint string
	//go:embed payloads/open.json
	open string
	//go:embed payloads/click.json
	click string
	//go:embed payloads/unknown_event.json
	unknownEvent string
)

// EmailDelivered returns the body of a delivered event for an email to bouncerecipient@example.com and
// testrecipient@example.com, with one more address each in cc and bcc. Its details name testrecipient@example.com as
// the recipient and no event time.
func EmailDelivered() []byte { return []byte(delivered) }

// EmailHardBounce returns the body of a hard bounce of bouncerecipient@example.com, one of the four recipients of the
// email.
func EmailHardBounce() []byte { return []byte(hardBounce) }

// EmailSoftBounce returns the body of a soft bounce of bouncerecipient@example.com, one of the four recipients of the
// email.
func EmailSoftBounce() []byte { return []byte(softBounce) }

// EmailSpamComplaint returns the body of a spam complaint about an email to four recipients. Its details name
// testrecipient@example.com as the recipient and no event time. Its event name is fbl_compliant, as Zoho CPaaS spells
// it in payloads.
func EmailSpamComplaint() []byte { return []byte(complaint) }

// EmailOpen returns the body of an open of an email to four recipients. Its details do not name the recipient who
// opened the email.
func EmailOpen() []byte { return []byte(open) }

// EmailLinkClick returns the body of a click on https://example.com/orders/42 in an email to four recipients. Its
// details do not name the recipient who clicked.
func EmailLinkClick() []byte { return []byte(click) }

// UnknownEvent returns the body of an email event named unknown_event, which the zohocpaas package does not
// recognize, like an event type that Zoho CPaaS adds later. zohocpaas.ParseWebhook returns it with the channel
// ChannelEmail, the type "unknown_event", its IDs and Raw, and a nil Email.
func UnknownEvent() []byte { return []byte(unknownEvent) }

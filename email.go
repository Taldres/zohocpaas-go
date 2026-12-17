package zohocpaas

import (
	"context"
	"encoding/json"
)

const emailPath = "/v1.1/email"

// EmailService provides transactional email operations through [Client.Email].
type EmailService struct {
	client        *Client
	authorization string
}

// Address is an email address with an optional display name.
type Address struct {
	Address string
	Name    string
}

// Email represents an outgoing transactional message. Empty optional fields are omitted from the request.
type Email struct {
	// From is the sender. Its domain must be verified in the Agent.
	From Address
	// To lists the primary recipients.
	To []Address
	// ReplyTo lists the addresses for replies.
	ReplyTo []Address
	// Subject is the subject line.
	Subject string
	// Text is the plain-text body.
	Text string
	// HTML is the HTML body.
	HTML string
	// Headers specifies custom MIME headers. They cannot override reserved headers such as Content-Type, From, To,
	// Subject, and Date.
	Headers map[string]string
	// IdempotencyKey identifies a single send operation across retries. Reusing the key
	// within 24 hours results in [ErrDuplicateIdempotencyKey]. The maximum length is
	// [MaxIdempotencyKeyLength] characters.
	IdempotencyKey string
	// ClientReference is an application-defined identifier included in email logs and webhook events.
	ClientReference string
}

// Send submits a transactional email and returns the request ID when available.
//
// A 2xx response indicates acceptance for delivery. If the response lacks a
// decodable request ID, Send returns an empty ID and a nil error. An empty ID
// alone is insufficient reason to retry. Use webhooks to track delivery.
//
// On failure, Send returns a [RequestError] with [ChannelEmail]. Use errors.Is
// with [ErrValidation] or [ErrTransport] to check the cause. For non-2xx
// responses, use errors.AsType to retrieve the underlying [APIError].
//
// Use [EmailService.SendWithResponse] to also get the status, headers, and
// body of a 2xx response.
func (s *EmailService) Send(ctx context.Context, email Email) (requestID string, err error) {
	resp, err := s.SendWithResponse(ctx, email)
	if err != nil {
		return "", err
	}
	return resp.RequestID, nil
}

// SendWithResponse submits a transactional email like [EmailService.Send] and
// returns the request ID, status, headers, and body of the 2xx response.
//
// A 2xx response indicates acceptance for delivery, whatever its body holds.
// SendWithResponse returns a nil error also if the body is empty, not JSON,
// longer than 64 KiB, or could not be read in full. [SendResponse.Truncated]
// and [SendResponse.ReadErr] report the last two cases. An error would invite
// a retry that sends the email twice.
//
// On failure, SendWithResponse returns a nil [SendResponse] and the same error
// as Send. For a non-2xx response, the [APIError] in the error holds the
// status, headers, and body of the response.
func (s *EmailService) SendWithResponse(ctx context.Context, email Email) (*SendResponse, error) {
	if err := validateIdempotencyKey(email.IdempotencyKey); err != nil {
		return nil, &RequestError{Channel: ChannelEmail, Err: err}
	}
	resp, err := s.client.post(ctx, emailPath, s.authorization, newEmailRequest(email))
	if err != nil {
		return nil, &RequestError{Channel: ChannelEmail, Err: err}
	}
	var body struct {
		RequestID string `json:"request_id"`
	}
	// A body that cannot be decoded leaves the request ID empty. The API accepted the email all the same.
	_ = json.Unmarshal(resp.Raw, &body)
	resp.RequestID = body.RequestID
	return &resp, nil
}

// emailRequest is the request body of the email endpoint.
type emailRequest struct {
	From            emailAddress      `json:"from"`
	To              []emailRecipient  `json:"to"`
	ReplyTo         []emailAddress    `json:"reply_to,omitempty"`
	Subject         string            `json:"subject"`
	TextBody        string            `json:"textbody,omitempty"`
	HTMLBody        string            `json:"htmlbody,omitempty"`
	MIMEHeaders     map[string]string `json:"mime_headers,omitempty"`
	IdempotencyKey  string            `json:"idempotency_key,omitempty"`
	ClientReference string            `json:"client_reference,omitempty"`
}

// emailAddress is an address as the email API and its webhooks encode it.
type emailAddress struct {
	Address string `json:"address"`
	Name    string `json:"name,omitempty"`
}

// emailRecipient is a recipient as the email API and its webhooks encode it.
type emailRecipient struct {
	EmailAddress emailAddress `json:"email_address"`
}

func newEmailRequest(email Email) emailRequest {
	r := emailRequest{
		From:            emailAddress(email.From),
		To:              make([]emailRecipient, len(email.To)),
		Subject:         email.Subject,
		TextBody:        email.Text,
		HTMLBody:        email.HTML,
		MIMEHeaders:     email.Headers,
		IdempotencyKey:  email.IdempotencyKey,
		ClientReference: email.ClientReference,
	}
	for i, a := range email.To {
		r.To[i] = emailRecipient{EmailAddress: emailAddress(a)}
	}
	for _, a := range email.ReplyTo {
		r.ReplyTo = append(r.ReplyTo, emailAddress(a))
	}
	return r
}

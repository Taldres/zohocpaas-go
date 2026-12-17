// Package zohocpaas sends transactional email and verifies webhook events
// through the Zoho CPaaS email integration.
//
// # Sending email
//
// Create a client with [New] and call [EmailService.Send] through [Client.Email].
// Pass the API host as the Agent's SMTP/API tab shows it, such as cpaas.zoho.eu,
// or as an https URL without a path. A single trailing slash is optional. The
// client always builds the initial request with HTTPS and adds the API version
// itself. New returns an error that matches [ErrInvalidConfig] for a host or an
// API key that it cannot use. Without an HTTP client of the caller's, the client
// does not follow redirects. A caller's HTTP client is used as it is and controls
// the requests after a redirect. A client can be shared across goroutines. A
// successful send indicates API acceptance. Use webhooks to track delivery. The
// request ID may be empty even when the API accepts a message.
//
// [EmailService.SendWithResponse] sends the same request and returns a
// [SendResponse] with the status, headers, and body of the 2xx response, also
// the fields that the SDK does not decode. A body that is empty or not JSON
// never turns an accepted message into an error, and neither does one that is
// longer than the size limit or not read in full, which [SendResponse.Truncated]
// and [SendResponse.ReadErr] report.
//
// # Errors
//
// Every failed [EmailService.Send] and [EmailService.SendWithResponse] returns
// a [RequestError] with channel [ChannelEmail]. Use errors.AsType to retrieve
// it through additional wrappers.
// Use errors.Is to check for [ErrValidation], [ErrTransport], or
// [ErrDuplicateIdempotencyKey] directly on the returned error.
//
// For non-2xx responses, errors.AsType also retrieves the underlying [APIError].
// [APIError.HasDetailCode] searches all details for shared codes such as
// [DetailInvalidAPIKey] or email-specific codes such as
// [EmailDetailSenderDomainUnverified]. Unknown codes retain their original values.
//
// [APIError] also keeps the response headers, such as Retry-After, and the
// body as read in [APIError.Raw], including bodies that are not JSON and codes
// that the SDK does not know. [APIError.Truncated] and [APIError.ReadErr]
// report a body that was cut off at the size limit or could not be read in
// full. None of this changes how the error is classified.
//
// Transport errors wrap both [ErrTransport] and the original HTTP client error.
//
// Error text, Zoho's messages, raw response data, and headers may include
// recipient addresses, request URLs, or other sensitive data. [SafeError]
// describes an error with content that the SDK controls only, which suits
// logs. The SDK never logs by itself.
//
// # Webhooks
//
// [ParseWebhook] verifies the signature of the original request body before
// decoding a [WebhookEvent]. Verification uses the Agent's webhook authentication
// key and works independently of [Client]. Webhook errors are independent of
// [RequestError]. [VerifyWebhookSignature] runs the same verification without
// parsing the body, for applications that queue, forward, or parse verified
// bodies themselves. The signature covers only the body: verification does not
// show when a request was sent and does not prevent replays.
//
// Use [WebhookEvent.Channel] to route verified events. [ChannelUnknown] indicates
// that the channel could not be identified. An unfamiliar event can belong to
// [ChannelEmail] without providing typed details. Check [WebhookEvent.Email]
// before accessing it. A recognized email event carries the fields of its
// payload in [EmailEvent], except the object markers that [WebhookEvent.Channel]
// and [WebhookEvent.Type] already express. [EmailEvent.RecipientSource] and
// [EmailEvent.TimeSource] tell whether the event states the recipient and the
// time itself or the SDK derives them. Applications decide which sources suffice
// for an action, and handle deduplication and missing identifiers.
//
// The parser reads every field on its own. A field of an unexpected type or format
// leaves its typed field empty and is listed in [WebhookEvent.MalformedFields],
// while the other fields are read. [WebhookEvent.Raw] keeps a copy of the body with
// everything that Zoho sent.
//
// # Testing
//
// The package [github.com/Taldres/zohocpaas-go/zohocpaastest] signs webhook
// bodies and provides synthetic example payloads, so that applications can test
// their webhook handlers without network access or real credentials.
//
// This unofficial client is independent of Zoho. See the [API reference]
// and [webhook documentation].
//
// [API reference]: https://www.zoho.com/cpaas/help/api/api-home.html
// [webhook documentation]: https://www.zoho.com/cpaas/help/webhooks.html
package zohocpaas

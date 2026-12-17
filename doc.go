// Package zohocpaas sends transactional email and verifies webhook events
// through the Zoho CPaaS email integration.
//
// # Sending email
//
// Create a client with [New] and call [EmailService.Send] through [Client.Email].
// A client can be shared across goroutines. A successful send indicates API
// acceptance. Use webhooks to track delivery. The request ID may be empty
// even when the API accepts a message.
//
// # Errors
//
// Every failed [EmailService.Send] returns a [RequestError] with channel
// [ChannelEmail]. Use errors.AsType to retrieve it through additional wrappers.
// Use errors.Is to check for [ErrValidation], [ErrTransport], or
// [ErrDuplicateIdempotencyKey] directly on the returned error.
//
// For non-2xx responses, errors.AsType also retrieves the underlying [APIError].
// [APIError.HasDetailCode] searches all details for shared codes such as
// [DetailInvalidAPIKey] or email-specific codes such as
// [EmailDetailSenderDomainUnverified]. Unknown codes retain their original values.
//
// Transport errors wrap both [ErrTransport] and the original HTTP client error.
//
// Error text may include recipient addresses, request URLs, or other sensitive
// data. Applications should review and redact errors before logging them.
//
// # Webhooks
//
// [ParseWebhook] verifies the signature of the original request body before
// decoding a [WebhookEvent]. Verification uses the Agent's webhook authentication
// key and works independently of [Client]. Webhook errors are independent of
// [RequestError].
//
// Use [WebhookEvent.Channel] to route verified events. [ChannelUnknown] indicates
// that the channel could not be identified. An unfamiliar event can belong to
// [ChannelEmail] without providing typed details. Check [WebhookEvent.Email]
// before accessing it. A recognized email event carries the fields of its
// payload in [EmailEvent], except the object markers that [WebhookEvent.Channel]
// and [WebhookEvent.Type] already express. Applications handle deduplication and
// missing identifiers.
//
// This unofficial client is independent of Zoho. See the [API reference]
// and [webhook documentation].
//
// [API reference]: https://www.zoho.com/cpaas/help/api/api-home.html
// [webhook documentation]: https://www.zoho.com/cpaas/help/webhooks.html
package zohocpaas

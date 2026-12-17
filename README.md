# Zoho CPaaS Go Client

Send transactional email and verify incoming [Zoho CPaaS](https://www.zoho.com/cpaas/) webhooks from Go.
This unofficial client uses only the Go standard library and is independent of Zoho.

## Installation

Requires **Go 1.26 or later**.

```sh
go get github.com/Taldres/zohocpaas-go
```

The import path is `github.com/Taldres/zohocpaas-go`. The package name is `zohocpaas`.

## Send transactional email

Use the API host and email API key from your Agent's **SMTP/API** tab. Pass the host as the tab shows
it, such as `cpaas.zoho.eu` or `cpaas.zoho.com`. `https://cpaas.zoho.eu` names the same host, and a
single trailing slash is optional. The SDK always builds the initial request with HTTPS and adds the
API version itself. It accepts keys with or without the `Zoho-enczapikey` prefix.

```go
package main

import (
    "context"
    "log"
    "os"

    "github.com/Taldres/zohocpaas-go"
)

func main() {
    client, err := zohocpaas.New("cpaas.zoho.eu", os.Getenv("ZOHO_CPAAS_EMAIL_API_KEY"), nil)
    if err != nil {
        log.Fatal(err) // The error names the rule that the host or the key breaks, never the value.
    }

    requestID, err := client.Email.Send(context.Background(), zohocpaas.Email{
        From:    zohocpaas.Address{Address: "noreply@example.com", Name: "Example"},
        To:      []zohocpaas.Address{{Address: "recipient@example.com"}},
        ReplyTo: []zohocpaas.Address{{Address: "support@example.com"}},
        Subject: "Your verification code",
        Text:    "Your verification code is 123456.",
        HTML:    "<p>Your verification code is <b>123456</b>.</p>",
    })
    if err != nil {
        log.Fatal("Email submission failed")
    }
    log.Printf("Email accepted (request ID available: %t)", requestID != "")
}
```

Replace the example addresses and use a verified sender domain. Reuse the client across goroutines.
Each request honors its context.

### HTTP client

The SDK always builds the initial request with HTTPS. What happens after a 3xx response is up to the
HTTP client.

Passing `nil` selects an HTTP client with a 10-second timeout that does not follow redirects. A 3xx
response is returned as an `APIError` with its status and `Location` header, so the email never goes
to another URL unnoticed.

Pass your own `*http.Client` to configure timeouts, proxies, or a custom transport. The SDK uses it as
it is and changes none of its settings: its redirect policy, transport, timeout, and cookie jar
apply. Your client therefore controls every request after the initial one. A client without
`CheckRedirect` follows redirects, as any `http.Client` does, also to another host or to a plain
HTTP URL. To keep the behavior of the default client, set it yourself:

```go
httpClient := &http.Client{
    Timeout:       30 * time.Second,
    CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}
```

### Configuration checks

`New` checks the host and the API key before it returns a client, so that a wrong value shows at
startup rather than on the first send. It ignores whitespace around both values, as in values read
from a file or an environment variable. It neither resolves the host nor contacts the API: a host
that cannot be reached or a key that Zoho rejects shows only on the first request.

| `New` accepts | Example | Base URL |
| --- | --- | --- |
| A host name, including a custom domain | `cpaas.zoho.eu`, `mail-api.example.org` | `https://cpaas.zoho.eu` |
| An https URL without a path | `https://cpaas.zoho.eu` | `https://cpaas.zoho.eu` |
| Either form with a single trailing slash, which is optional | `cpaas.zoho.eu/`, `https://cpaas.zoho.eu/` | `https://cpaas.zoho.eu` |
| An IPv4 address or a bracketed IPv6 address | `192.0.2.10`, `[2001:db8::1]` | `https://[2001:db8::1]` |
| An explicit port from 1 to 65535 | `127.0.0.1:8443` | `https://127.0.0.1:8443` |

| `New` rejects | Example |
| --- | --- |
| An empty host name | `""`, `:443`, `https://` |
| An empty port or one outside 1 to 65535 | `example.org:`, `example.org:0`, `example.org:65536` |
| A scheme other than https | `http://cpaas.zoho.eu` |
| User information | `user:secret@cpaas.zoho.eu` |
| A path other than a single trailing slash, including the API version | `cpaas.zoho.eu/v1.1`, `cpaas.zoho.eu//` |
| A query or a fragment | `cpaas.zoho.eu?region=eu`, `cpaas.zoho.eu#top` |
| Anything else that is not a host with an optional port | `2001:db8::1` without brackets, `cpaas zoho.eu` |
| An empty API key, or one that is only the `Zoho-enczapikey` prefix | `""`, `Zoho-enczapikey` |
| An API key with control characters | A key with a line break in the middle |

The error matches `ErrInvalidConfig`. It is not a `RequestError`, because no request exists yet. Its
text names the rule that the value breaks, never the value, and wraps no parsing error that could
quote it. It can be logged as is, for example
`zohocpaas: invalid configuration: host must not include user information`.

### Acceptance and delivery

A nil error means the API accepted the email for delivery. Webhooks report the delivery outcome.
When available, store the returned request ID to correlate the send with email logs and webhook events.

**A successful send can return an empty request ID.** This happens when the response omits the ID
or the client cannot decode it. Retrying solely because the ID is empty can send a duplicate email.

### Inspect the response

`Send` returns only the request ID. `SendWithResponse` sends the same request through the same code
and returns everything the client read from the 2xx response:

```go
resp, err := client.Email.SendWithResponse(ctx, email)
if err != nil {
    return err // The same error as from Send. A failed request returns no SendResponse.
}
if resp.Truncated || resp.ReadErr != nil {
    // Zoho accepted the email. Only the response body is incomplete, so do not send it again.
}
log.Printf("email accepted with status %d", resp.StatusCode)
```

| `SendResponse` field | Meaning |
| --- | --- |
| `RequestID` | The `request_id` of the body. Empty if the body omits it or cannot be decoded. |
| `StatusCode` | The actual 2xx status, such as 201. |
| `Header` | The response headers. |
| `Raw` | The body as read, at most 64 KiB, including fields that the SDK does not decode and a body that is not JSON. |
| `Truncated` | The body is longer than 64 KiB. `Raw` holds its first 64 KiB. |
| `ReadErr` | Reading the body failed. `Raw` holds the bytes read before the failure. |

`Raw` is the complete body only if `Truncated` is false and `ReadErr` is nil. Neither turns an
accepted email into a failure: a 2xx status means acceptance, whatever the body holds, and an
error would invite a duplicate send. A failed request returns a nil `SendResponse`. The response
to a rejected request is available through the `APIError` described below.

### Optional fields

| Field | Purpose |
| --- | --- |
| `IdempotencyKey` | Identifies a single send operation across retries. Use a distinct key for each new operation. |
| `ClientReference` | Associates a message with an application record. Zoho includes this reference in email logs and webhook events. |
| `Headers` | Supplies custom MIME headers, such as `List-Unsubscribe`. Reserved headers cannot be overridden. |

The client omits empty optional fields. See the [Send Email API](https://www.zoho.com/cpaas/help/api/email-sending.html).

## Handle errors and retries

`New` reports a wrong host or API key with `ErrInvalidConfig`, as described in
[Configuration checks](#configuration-checks). Every failed `client.Email.Send` and `client.Email.SendWithResponse` returns a `*RequestError`. Its `Channel` field identifies
the originating service (`ChannelEmail`), even if validation fails before the HTTP request
starts. Its `Err` field holds the cause. Use `errors.Is` and `errors.AsType` directly on the
returned error. Both follow the error chain automatically.

The following example assumes `err` is the result of `client.Email.Send`.

```go
logger := slog.Default()
if reqErr, ok := errors.AsType[*zohocpaas.RequestError](err); ok {
    logger = logger.With("channel", reqErr.Channel)
}

switch apiErr, ok := errors.AsType[*zohocpaas.APIError](err); {
case err == nil:
    logger.Info("email accepted")
case errors.Is(err, zohocpaas.ErrValidation):
    logger.Error("request rejected locally")
case errors.Is(err, zohocpaas.ErrTransport):
    logger.Warn("send outcome unknown")
case errors.Is(err, zohocpaas.ErrDuplicateIdempotencyKey):
    logger.Warn("duplicate send request")
case ok && apiErr.Code == zohocpaas.CodeAccessDenied &&
    apiErr.HasDetailCode(zohocpaas.DetailInvalidAPIKey):
    logger.Error("Zoho rejected the API key")
case ok:
    logger.Error("email rejected", "status", apiErr.StatusCode)
default:
    logger.Error("send failed")
}
```

- **Validation failures** occur before the client sends the request. An idempotency key may contain
  at most 100 characters.
- **Transport failures** leave the outcome uncertain. If you retry the same operation within 24 hours,
  reuse the original [idempotency key](https://www.zoho.com/cpaas/help/idempotency_key.html).
  Zoho rejects duplicate requests within that window. The client does not schedule retries.
  Transport errors wrap both `ErrTransport` and the original HTTP client error. Use
  `errors.Is(err, context.DeadlineExceeded)` or `errors.Is(err, context.Canceled)` to check the cause.
  Use `errors.AsType[*url.Error](err)` to inspect the HTTP client's URL error when present.
- **Non-2xx responses** wrap an `*APIError` with the HTTP status, the headers, and the body as
  read. An empty or malformed response body can leave the decoded fields empty.

### API error details

`APIError.Error()` includes the HTTP status and, when available, the Zoho error code and message.
The enclosing `RequestError` adds the channel. For example, a duplicate request can produce
`zohocpaas: email: 409 Conflict (TM_7001): Request Denied`.
Use the structured fields for programmatic decisions. See the [email API error codes](https://www.zoho.com/cpaas/help/api/email-api-error-codes.html).

| Field | Meaning |
| --- | --- |
| `StatusCode` | HTTP response status code. |
| `Code` | Zoho error code. |
| `Message` | Error description returned by Zoho. |
| `Details` | Individual issues in response order. Each `ErrorDetail` exposes `Code`, `Message`, `Target`, and `TargetValue` when supplied. |
| `RequestID` | Request identifier for Zoho support. |
| `Header` | Response headers, such as `Retry-After`. |
| `Raw` | Response body as read, at most 64 KiB. It keeps codes and fields that the SDK does not decode, and HTML or plain text from a proxy or gateway. |
| `Truncated` | The body is longer than 64 KiB. `Raw` holds its first 64 KiB. |
| `ReadErr` | The error that ended reading the body early. `Raw` holds the bytes read before it. |

`Error()` never includes `Header`, `Raw`, `Truncated`, or `ReadErr`. `ReadErr` does not change the
classification: `errors.Is` and `errors.AsType` do not reach it through the `APIError`, so a body
that could not be read in full is still an API error, not a transport error.

```go
if apiErr, ok := errors.AsType[*zohocpaas.APIError](err); ok {
    retryAfter := apiErr.Header.Get("Retry-After") // The application decides whether and when to retry.
    if apiErr.Code == "" && len(apiErr.Raw) > 0 {
        // The body is not a Zoho error object, for example an HTML page from a proxy.
    }
    _ = retryAfter
}
```

### Shared and email-specific errors

Use [shared constants](errors.go) when Zoho documents the same code and meaning across
channels. The [email-specific constants](email_errors.go) retain the `Email` prefix where
only the email channel documents that meaning. Both groups use `ErrorCode` and `DetailCode`.

| `APIError.Code` | `ErrorDetail.Code` | Meaning |
| --- | --- | --- |
| `CodeAccessDenied` | `DetailInvalidAPIKey` | Zoho rejected the API key. |
| `CodeAccessDenied` | `EmailDetailSenderDomainUnverified` | The sender domain is unverified. |
| `CodeForbidden` | `EmailDetailDailyLimitExceeded` | The daily sending limit was reached. |
| `EmailCodeCreditsExhausted` | `DetailCreditsExhausted` | No email credits remain. |

Use `HasDetailCode` to search all details. Check `detail.Target` before attributing
`DetailInvalidValue` to a particular field. Unknown codes retain their original values.
Missing codes are empty. For duplicate submissions, use
`errors.Is(err, zohocpaas.ErrDuplicateIdempotencyKey)`.

See the [code classification](testdata/openapi/README.md#channel-scope) for the full list
of shared and email-specific codes.

### Sensitive information

Zoho may include recipient addresses or other request values in error messages and details.
Transport errors may include request URLs and network information. The client passes these
messages through without redaction. The error summary omits individual details and the request
ID, but the message itself may still contain sensitive data. The `Raw` and `Header` fields of
`APIError` and `SendResponse` hold the response as received and may contain the same data or cookies.

| Information | Logging |
| --- | --- |
| `zohocpaas.SafeError(err)` | Suitable. It contains only content that the SDK controls. |
| `StatusCode`, `Truncated`, `WebhookEvent.MalformedFields` | Suitable. The paths in `MalformedFields` contain no values of the payload. |
| `Code`, `ErrorDetail.Code`, `RequestID`, single headers such as `Retry-After` | The application's decision. They are values from Zoho or an intermediary that the SDK does not verify, usually identifiers rather than personal data. `SafeError` includes only codes that equal a constant of the SDK. |
| `err.Error()`, `APIError.Message`, `ErrorDetail.Message`, `ErrorDetail.TargetValue` | Review and redact first. They may contain addresses, URLs, and other request data. |
| `Raw`, `Header`, and `ReadErr` of `APIError` and `SendResponse`, and a `SendResponse` as a whole | Review and redact first. They hold the response as received, cookies, or network details. |
| `WebhookEvent.Raw` | Review and redact first. It holds personal data such as addresses, IP addresses, and locations. |

### Log errors without personal data

`SafeError` describes an error with content that the SDK controls and spares the application its
own redaction logic:

```go
if err != nil {
    slog.Error("email not sent", "error", zohocpaas.SafeError(err))
}
```

A rejected duplicate request reads `zohocpaas: email: 409 Conflict (TM_7001; details: SM_158)`,
even if the application wrapped the error with text that contains an address. The description can
contain the channel, the HTTP status, error and detail codes that equal a constant of the SDK, the
category of the error, and the descriptions that the SDK writes for errors it detects itself, such
as `request validation failed: idempotency key exceeds 100 characters`. A transport error names its
cause only as `context canceled`, `context deadline exceeded`, or `timeout`.

It never contains the text of the HTTP client, Zoho's messages, target values, request IDs, raw
response data, codes that are not constants of the SDK, or any text that the application or
another package wrote. Unknown errors read `unrecognized error`, and a nil error returns an empty
string. The description is not suitable for decisions: `SafeError` leaves the original error
unchanged, so keep using `errors.Is` and `errors.AsType` on it. The SDK never logs by itself.

## Verify webhooks

Configure the URL, event subscriptions, and authentication key on the Agent's **Webhooks** tab.
Use the webhook authentication key for signature verification. The email API key is a separate credential.

Incoming webhook errors are never wrapped in `RequestError`.
`ParseWebhook` verifies the HMAC-SHA256 signature against the original request bytes before decoding
the event. It works independently of the API client and HTTP framework.

```go
func webhookHandler(authenticationKey string, handle func(zohocpaas.WebhookEvent) error) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
        if err != nil {
            if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
                w.WriteHeader(http.StatusRequestEntityTooLarge)
            } else {
                w.WriteHeader(http.StatusBadRequest)
            }
            return
        }

        event, err := zohocpaas.ParseWebhook(body, r.Header.Get(zohocpaas.SignatureHeader), authenticationKey)
        if errors.Is(err, zohocpaas.ErrInvalidSignature) {
            w.WriteHeader(http.StatusUnauthorized)
            return
        }
        if err != nil {
            // ErrInvalidPayload indicates a signed body that is not one event.
            w.WriteHeader(http.StatusBadRequest)
            return
        }

        if err := handle(event); err != nil {
            w.WriteHeader(http.StatusInternalServerError)
            return
        }
        w.WriteHeader(http.StatusOK)
    }
}
```

The example limits the body to 1 MiB. The application supplies `handle` to deduplicate and process events.
Acknowledge successfully processed or intentionally ignored
events with HTTP 200. See [Zoho CPaaS webhooks](https://www.zoho.com/cpaas/help/webhooks.html).

### Verify the signature only

`VerifyWebhookSignature` runs the same check as `ParseWebhook` without parsing the body. Use it to
keep the verified body for a queue, to forward it unchanged, to read it with a parser of your own,
or to handle event types that the SDK does not read.

```go
body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
// Handle err as above.
if err := zohocpaas.VerifyWebhookSignature(body, r.Header.Get(zohocpaas.SignatureHeader), authenticationKey); err != nil {
    w.WriteHeader(http.StatusUnauthorized) // err matches ErrInvalidSignature.
    return
}
// body is verified: queue or forward the original bytes.
```

Pass the original request bytes. A body that was decoded and encoded again does not verify. The
signature proves that a holder of the authentication key sent this body unchanged. It does not prove
when: the `ts` value of the header is not signed, and the SDK neither checks it nor prevents replays.
A verified body can still be any JSON, or none at all. An empty authentication key always fails.

### Route events by channel

`WebhookEvent.Channel` and `RequestError.Channel` use the same [Channel](channel.go) type.
The parser assigns the channel after verifying the signature. A known channel can carry
an event type that the SDK has never seen.

| Verified event | `event.Channel` | `event.Email` |
| --- | --- | --- |
| Recognized email event | `ChannelEmail` | Populated |
| Unrecognized event with an `email_info` object and no conflicting object marker | `ChannelEmail` | `nil` |
| Other unrecognized events, including unsupported channels | `ChannelUnknown` (`""`) | `nil` |

The parser preserves the original type and available IDs of unrecognized events.
An event name prefix alone does not identify a channel. Check for typed details before
using them. For example, an application that handles only email can use this callback
with `webhookHandler` above.

```go
func handleEvent(event zohocpaas.WebhookEvent) error {
    if len(event.MalformedFields) > 0 {
        // The paths contain no values. Raw holds personal data and stays out of the log.
        slog.Warn("webhook fields not read", "type", event.Type, "fields", event.MalformedFields)
    }
    if event.Channel != zohocpaas.ChannelEmail || event.Email == nil {
        return nil
    }
    // Deduplicate before applying changes in the application.
    slog.Info("email event received", "channel", event.Channel, "type", event.Type)
    return nil
}
```

On verification or parsing failure, `ParseWebhook` returns the zero-value event and an error.
Check the error before routing.

### Event identifiers and deduplication

| Field | Meaning | If missing |
| --- | --- | --- |
| `WebhookEvent.RequestID` | Identifies the original send request. Multiple events can share it. | Empty string. Recognized email events list `event_message.request_id` in `MalformedFields`. |
| `WebhookEvent.WebhookRequestID` | Identifies the webhook request. | Parsing succeeds with an empty string. Never use an empty ID as a deduplication key. |
| `WebhookEvent.MailAgentKey` | Identifies the Mail Agent that the event belongs to. | Empty string. |
| `EmailInfo.ClientReference` | Carries the application-defined reference from the send request. | Empty string. |

The signature covers the body only. The client does not validate the unsigned timestamp in the
signature header. Use a nonempty `WebhookRequestID` to detect repeated requests. If it is missing,
apply your application's fallback policy before performing any action that must run only once.

### Email events

| Event type | Meaning |
| --- | --- |
| `EventEmailDelivered` | The recipient's mail server accepted the message. Inbox placement is unconfirmed. |
| `EventEmailSoftBounce` | Temporary delivery failure, such as a full mailbox. |
| `EventEmailHardBounce` | Permanent delivery failure, such as a nonexistent address. |
| `EventEmailOpen` | First recorded open by a recipient. |
| `EventEmailLinkClick` | First recorded click by a recipient on a tracked link. |
| `EventEmailSpamComplaint` | A recipient reported the message as spam. |

Recognized email events populate `WebhookEvent.Email` with the fields of the payload, except the
`object` markers that `Channel` and `Type` already express. A field that Zoho adds later is only in
the raw body until the SDK reads it.
`EmailEvent.Info` describes the email: subject, sender, recipients, references, and processing time.
The details of the event type are in one of the following fields. The others are `nil`.

| Field | Event types | Contents |
| --- | --- | --- |
| `Bounce` | Hard and soft bounce | Reason and the receiving server's diagnostic message |
| `Delivery` | Delivered | Delivery status |
| `Engagement` | Open and link click | Clicked link, user agent, email client, browser, operating system, device, IP address and location |
| `SpamComplaint` | Spam complaint | Complaining recipients, sender, return path, feedback loop sender, and IP address |

The recipient is empty if the payload does not identify a single address, if a field that could
name it cannot be read, or if its fields name different addresses. The event time falls back to the
email processing time when the event names none, and is zero if both timestamps are missing or the
event time cannot be read. A field that the payload omits is the zero value.

`RecipientSource` and `TimeSource` tell where `Recipient` and `Time` come from, so the application
does not have to read `Raw` for it:

| Source | Meaning |
| --- | --- |
| `RecipientSourceEvent` | The details of the event name the address in `recipient`, `bounced_recipient`, or a spam complaint's `to` list of exactly one address. Several of these fields that name the same address still count as one statement. |
| `RecipientSourceSingleRecipient` | The details name no address. The recipient is the only address in the `to`, `cc`, and `bcc` lists of the email together. |
| `TimeSourceEvent` | The time of the event that its details name. |
| `TimeSourceProcessed` | The details name no time. The time is when Zoho processed the email, `EmailInfo.ProcessedAt`. |
| `RecipientSourceUnknown`, `TimeSourceUnknown` | The zero values. `Recipient` is empty, or `Time` is zero. |

Which sources suffice for an action, such as suppressing an address after a hard bounce, is the
application's decision:

```go
email := event.Email
if email != nil && event.Type == zohocpaas.EventEmailHardBounce && email.RecipientSource == zohocpaas.RecipientSourceEvent {
    // This application suppresses an address only when the bounce names it itself.
}
```

### When Zoho changes the payload

The parser reads every field on its own, so a field that changed costs only itself:

| Change | Result |
| --- | --- |
| A new field | Ignored by the typed event, kept in `WebhookEvent.Raw`. |
| A new event type | `Type`, the IDs, and `Raw` are set. `Email` is `nil`. |
| A field of another type or format, an identifier or address of only white space, or a missing field that every event of its type carries | The typed field is the zero value. Its path, such as `event_message.email_info.processed_time`, is listed in `WebhookEvent.MalformedFields`. Every other field is read, and in a list of addresses every other address and name. |
| Fields that name different recipients | `EmailEvent.Recipient` is empty, and the paths of those fields are listed in `MalformedFields`. |
| A body that is not a JSON object, a missing or blank event name, or several values where the payload carries one | `ErrInvalidPayload` and the zero-value event. One event cannot hold the values, and taking one would drop the others. |

`Raw` is a copy of the verified body. It holds personal data such as addresses, IP addresses, and
locations. The paths in `MalformedFields` contain no values of the payload and can be logged.

## Test webhook handlers

The package `github.com/Taldres/zohocpaas-go/zohocpaastest` lets tests send signed webhook requests
to the application's real handler. It needs no network, no real credentials, and no test framework.

```go
func TestWebhookHandler(t *testing.T) {
    const key = "test-authentication-key" // Configure the handler under test with the same key.
    body := zohocpaastest.EmailHardBounce()
    signature := zohocpaastest.SignWebhook(body, key, time.Now())

    r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/webhooks/zoho-cpaas", bytes.NewReader(body))
    r.Header.Set(zohocpaas.SignatureHeader, signature)
    w := httptest.NewRecorder()
    webhookHandler(key, handleEvent).ServeHTTP(w, r)
    if w.Code != http.StatusOK {
        t.Errorf("status = %d, want 200", w.Code)
    }
}
```

| Function | Returns |
| --- | --- |
| `SignWebhook(body, key, timestamp)` | The `producer-signature` header value for any body and key. Pass a fixed time for a reproducible header, or an old one to test a timestamp check of your own. |
| `EmailDelivered`, `EmailHardBounce`, `EmailSoftBounce`, `EmailSpamComplaint`, `EmailOpen`, `EmailLinkClick` | Realistic payloads of the email events. |
| `UnknownEvent` | An email event that the SDK does not recognize. `ParseWebhook` returns it with `ChannelEmail` and a nil `Email`. |

The payloads are synthetic: example.com addresses, documentation IP addresses, and made-up
identifiers. Every call returns a new slice that the test may change, for example with
`bytes.Replace`. Sign the body after changing it. To test tampered requests, send a changed body
with the original signature or sign with another key. Tests can sign payloads of their own as well.

## Test code that sends email

The SDK always builds the initial request with HTTPS. To send to a test server, start it with
`httptest.NewTLSServer` and pass its URL and `srv.Client()`, which trusts the server's certificate:

```go
srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
    w.WriteHeader(http.StatusCreated)
    _, _ = io.WriteString(w, `{"request_id":"test-request"}`)
}))
defer srv.Close()

client, err := zohocpaas.New(srv.URL, "test-api-key", srv.Client())
```

A server from `httptest.NewServer` speaks plain HTTP, and `New` rejects its `http://` URL. To test
without a server, pass an `*http.Client` whose `Transport` answers the request itself. No connection
is made, so any valid host, such as `cpaas.zoho.eu`, works.

## Responsibilities

The SDK encodes requests, authenticates them, reads and decodes responses, verifies webhook
signatures, and parses events. It reports what it receives, including raw responses up to the size
limit, raw webhook bodies, fields that it could not read, and where derived values come from. It never retries,
logs, deduplicates, suppresses recipients, or acts on events by itself.

Applications manage credentials, compose messages, render templates, and generate idempotency keys.
They also control retries, rate limits, scheduling, persistence, monitoring, logging, and webhook
deduplication. Recipient suppression, the sources of a recipient or time that suffice for an action,
timestamp checks on webhook requests, channel selection, and fallback policies belong to the application.

## Maintaining the OpenAPI contract

The SDK is handwritten. Regular tests run offline and check the email request against a
[reviewed schema snapshot](testdata/openapi/email.txt). To compare the snapshot with
[Zoho's current OpenAPI document](https://www.zoho.com/sites/zweb/json/api/cpaas/oas.json),
run this command from the repository root.

```sh
go test -count=1 -v -run OpenAPI -args -zoho-openapi=live
```

The check tracks error code examples and enumerations declared on error response fields.
Zoho currently provides only one example for sending email (`TM_3004`). Offline tests
cover the separately documented constants.

The check downloads the public specification without credentials. It sends no email and
writes no files. See the [review guide](testdata/openapi/README.md) for offline comparisons,
known gaps, and instructions for reviewing changes.

## License

[MIT](LICENSE)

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

Use the API host and email API key from your Agent's **SMTP/API** tab. Choose the host for your
account's data center, such as `https://cpaas.zoho.eu` or `https://cpaas.zoho.com`. Omit the API
version from the base URL. The client accepts keys with or without the `Zoho-enczapikey` prefix.

```go
package main

import (
    "context"
    "log"
    "os"

    "github.com/Taldres/zohocpaas-go"
)

func main() {
    client := zohocpaas.New("https://cpaas.zoho.eu", os.Getenv("ZOHO_CPAAS_EMAIL_API_KEY"), nil)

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
Passing `nil` selects an HTTP client with a 10-second timeout. Supply your own `*http.Client` to
configure timeouts, proxies, or a custom transport. Each request honors its context.

### Acceptance and delivery

A nil error means the API accepted the email for delivery. Webhooks report the delivery outcome.
When available, store the returned request ID to correlate the send with email logs and webhook events.

**A successful send can return an empty request ID.** This happens when the response omits the ID
or the client cannot decode it. Retrying solely because the ID is empty can send a duplicate email.

### Optional fields

| Field | Purpose |
| --- | --- |
| `IdempotencyKey` | Identifies a single send operation across retries. Use a distinct key for each new operation. |
| `ClientReference` | Associates a message with an application record. Zoho includes this reference in email logs and webhook events. |
| `Headers` | Supplies custom MIME headers, such as `List-Unsubscribe`. Reserved headers cannot be overridden. |

The client omits empty optional fields. See the [Send Email API](https://www.zoho.com/cpaas/help/api/email-sending.html).

## Handle errors and retries

Every failed `client.Email.Send` returns a `*RequestError`. Its `Channel` field identifies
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
- **Non-2xx responses** wrap an `*APIError` with the HTTP status. An empty
  or malformed response body can leave the other fields empty.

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
ID, but the message itself may still contain sensitive data. Review and redact errors before
logging them or exposing them to users.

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
            // ErrInvalidPayload indicates a malformed signed event.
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
| `WebhookEvent.RequestID` | Identifies the original send request. Multiple events can share it. | Recognized email events return `ErrInvalidPayload`. Other events can have an empty ID. |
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

The recipient is empty if the payload does not identify a single address. The event time falls
back to the email processing time and is zero if both timestamps are missing. A field that the
payload omits is the zero value. A field of an unexpected type makes the payload invalid.

Missing or blank event names and null entries in required single-value arrays are invalid.

## Application responsibilities

Applications manage credentials, compose messages, render templates, and generate idempotency keys.
They also control retries, rate limits, scheduling, persistence, monitoring, and webhook deduplication.
Recipient suppression, channel selection, and fallback policies belong to the application.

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

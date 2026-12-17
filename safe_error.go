package zohocpaas

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// unrecognizedError describes an error that holds nothing that SafeError can show.
const unrecognizedError = "unrecognized error"

// SafeError returns a description of err that contains only content the SDK controls, for logs and metrics in which
// the text of err could disclose personal data or credentials. SafeError returns "" for a nil error.
//
// The description can contain the [Channel] of a [RequestError], the HTTP status code and status text of an
// [APIError], its error and detail codes that equal a constant of this package, the category of the error, such as
// "transport error", and the descriptions that this package writes for the errors it detects itself, such as
// "request validation failed: idempotency key exceeds 100 characters". Everything else is left out: addresses,
// names, message contents, API keys, URLs, the message, target, and target value that Zoho returns, request IDs,
// codes and channels that are not constants of this package, the text of HTTP client errors and of any other error
// that this package did not create, and the text that an application adds when it wraps err. A transport error names
// its cause only as "context canceled", "context deadline exceeded", or "timeout"; the timeout of an [http.Client]
// reads "context deadline exceeded". Examples:
//
//	zohocpaas: email: 409 Conflict (TM_7001; details: SM_158)
//	zohocpaas: email: transport error: context deadline exceeded
//	zohocpaas: invalid webhook signature: no authentication key configured
//
// For a [RequestError], SafeError describes its channel and its Err, or "unrecognized error" in place of an Err that
// is not an error of this package. Without an error of this package, SafeError returns "context canceled" or
// "context deadline exceeded" for a context error and "unrecognized error" otherwise. If err holds several errors of
// this package, as errors.Join can, SafeError describes only one. It looks for them in this order and describes the
// first that errors.As or errors.Is finds: a [RequestError], an [APIError], a transport error, an error that this
// package detects itself, such as a validation error, and a bare sentinel error such as [ErrValidation].
//
// SafeError skips a nil *RequestError or *APIError, which fmt prints as <nil>: it holds nothing to describe. An error
// that holds nothing else reads "unrecognized error".
//
// SafeError does not change err. Use errors.Is and errors.AsType on err to decide how to handle it.
func SafeError(err error) string {
	if err == nil {
		return ""
	}
	// A nil pointer holds nothing to describe, so it is skipped.
	if reqErr, ok := errors.AsType[*RequestError](err); ok && reqErr != nil {
		text := errorPrefix
		if knownChannel(reqErr.Channel) {
			text += string(reqErr.Channel) + ": "
		}
		return text + cmp.Or(describe(reqErr.Err), unrecognizedError)
	}
	if description := describe(err); description != "" {
		return errorPrefix + description
	}
	switch {
	case errors.Is(err, context.Canceled):
		return "context canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "context deadline exceeded"
	}
	return unrecognizedError
}

// describe returns the description of the first error of this package in the tree of err, without [errorPrefix],
// or "" if the tree holds none.
func describe(err error) string {
	// A nil pointer holds nothing to describe, so it is skipped.
	if apiErr, ok := errors.AsType[*APIError](err); ok && apiErr != nil {
		return describeAPIError(apiErr)
	}
	if errors.Is(err, ErrTransport) {
		return describeTransportError(err)
	}
	if local, ok := errors.AsType[*localError](err); ok {
		return withoutPrefix(local)
	}
	// ErrTransport is described above.
	for _, sentinel := range []error{ErrValidation, ErrInvalidSignature, ErrInvalidPayload, ErrInvalidConfig, ErrDuplicateIdempotencyKey} {
		if errors.Is(err, sentinel) {
			return withoutPrefix(sentinel)
		}
	}
	return ""
}

// describeAPIError describes e by its status and by the codes that are constants of this package. It leaves out the
// message, the request ID, and the other fields of the details, in which Zoho can echo request data.
func describeAPIError(e *APIError) string {
	text := strconv.Itoa(e.StatusCode)
	if status := http.StatusText(e.StatusCode); status != "" {
		text += " " + status
	}
	var parts, details []string
	if knownErrorCode(e.Code) {
		parts = append(parts, string(e.Code))
	}
	for _, d := range e.Details {
		if knownDetailCode(d.Code) && !slices.Contains(details, string(d.Code)) {
			details = append(details, string(d.Code))
		}
	}
	if len(details) > 0 {
		parts = append(parts, "details: "+strings.Join(details, ", "))
	}
	if len(parts) > 0 {
		text += " (" + strings.Join(parts, "; ") + ")"
	}
	return text
}

// describeTransportError describes a transport error by the kind of its cause. The text of the cause can contain the
// request URL, so it is never used.
func describeTransportError(err error) string {
	text := withoutPrefix(ErrTransport)
	switch {
	case errors.Is(err, context.Canceled):
		return text + ": context canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return text + ": context deadline exceeded"
	}
	if netErr, ok := errors.AsType[net.Error](err); ok && netErr.Timeout() {
		return text + ": timeout"
	}
	return text
}

// withoutPrefix returns the text of err without [errorPrefix]. Pass only an error whose text this package writes in
// full.
func withoutPrefix(err error) string {
	return strings.TrimPrefix(err.Error(), errorPrefix)
}

// knownChannel reports whether c is a Channel constant of this package. An application can set a Channel to any text,
// so SafeError shows only these. Add every new Channel constant here; TestSafeErrorShowsEveryConstant fails for one
// that is missing.
func knownChannel(c Channel) bool {
	return c == ChannelEmail
}

// knownErrorCode reports whether code is an ErrorCode constant of this package. A code of a response can hold any
// text, so SafeError shows only these. Add every new ErrorCode constant here; TestSafeErrorShowsEveryConstant fails
// for one that is missing.
func knownErrorCode(code ErrorCode) bool {
	switch code {
	case CodeMissingRequiredField, CodeInvalidFormat, CodeUnprocessableEntity, CodeForbidden, CodeAccessDenied,
		CodeRequestDenied, CodeLimitExceeded,
		EmailCodeInvalidRequest, EmailCodeCreditsExhausted:
		return true
	}
	return false
}

// knownDetailCode reports whether code is a DetailCode constant of this package. A code of a response can hold any
// text, so SafeError shows only these. Add every new DetailCode constant here; TestSafeErrorShowsEveryConstant fails
// for one that is missing.
func knownDetailCode(code DetailCode) bool {
	switch code {
	case DetailMissingRequiredField, DetailInvalidFileCacheKey, DetailInvalidValue, DetailIPNotAllowed,
		DetailInvalidAPIKey, DetailCreditsExhausted, DetailDuplicateIdempotencyKey, DetailSizeLimitExceeded,
		EmailDetailInvalidJSON, EmailDetailInvalidMIMEType, EmailDetailInvalidTemplateKey, EmailDetailCreditsExpired,
		EmailDetailTrialLimitExceeded, EmailDetailDailyLimitExceeded, EmailDetailAccountBlocked,
		EmailDetailSenderDomainUnverified, EmailDetailInvalidFieldValue, EmailDetailAccountPendingApproval,
		EmailDetailCountLimitExceeded:
		return true
	}
	return false
}

// localError is an error that this package detects itself, without a cause that it wraps. This package writes its
// reason in full, and the reason must never contain a value of a request, a response, or a payload, so that
// SafeError can show it.
type localError struct {
	// kind is the sentinel error that the error matches, such as ErrValidation.
	kind error
	// reason describes the error.
	reason string
}

// Error returns the text of kind followed by the reason.
func (e *localError) Error() string { return e.kind.Error() + ": " + e.reason }

// Unwrap returns kind, so that errors.Is matches it.
func (e *localError) Unwrap() error { return e.kind }

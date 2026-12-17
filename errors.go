package zohocpaas

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

// errorPrefix begins the text of every error that this package creates.
const errorPrefix = "zohocpaas: "

// nilErrorText is the text of a nil pointer of an error type of this package. fmt prints such a pointer the same way.
const nilErrorText = "<nil>"

// Use [errors.Is] to identify these errors.
var (
	// ErrValidation indicates that the client rejected the request before sending it.
	ErrValidation = errors.New("zohocpaas: request validation failed")
	// ErrTransport indicates that the outcome of an HTTP request is unknown.
	// The returned error also wraps the transport cause, which may contain sensitive data.
	ErrTransport = errors.New("zohocpaas: transport error")
	// ErrDuplicateIdempotencyKey matches an [APIError] indicating that Zoho rejected
	// a duplicate request within the 24-hour idempotency window.
	ErrDuplicateIdempotencyKey = errors.New("zohocpaas: duplicate idempotency key")
	// ErrInvalidSignature indicates that webhook signature verification failed.
	ErrInvalidSignature = errors.New("zohocpaas: invalid webhook signature")
	// ErrInvalidPayload indicates that a verified webhook body could not be parsed.
	ErrInvalidPayload = errors.New("zohocpaas: invalid webhook payload")
	// ErrInvalidConfig indicates that [New] rejected the host or the API key. The error names the rule that the value
	// breaks, never the value itself. It is not a [RequestError].
	ErrInvalidConfig = errors.New("zohocpaas: invalid configuration")
)

// RequestError identifies the channel of a failed outbound operation.
// Use [errors.Is] to check for [ErrValidation] or [ErrTransport] and
// [errors.AsType] to inspect an [APIError] returned for a non-2xx response.
type RequestError struct {
	// Channel identifies the service that initiated the operation.
	Channel Channel
	// Err is the underlying validation, transport, or API error.
	Err error
}

// Error includes the channel and the underlying error text, which may contain sensitive data. A nil *RequestError
// returns "<nil>", as fmt prints it.
func (e *RequestError) Error() string {
	if e == nil {
		return nilErrorText
	}
	return errorPrefix + string(e.Channel) + ": " + strings.TrimPrefix(fmt.Sprint(e.Err), errorPrefix)
}

// Unwrap returns the underlying error, or nil for a nil *RequestError.
func (e *RequestError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// ErrorCode identifies a Zoho API error category. Unrecognized codes retain
// their original string value. An empty code indicates an omitted value.
type ErrorCode string

// DetailCode identifies a specific issue within an API error. Unrecognized
// subcodes retain their original string value.
type DetailCode string

// Shared error categories documented for multiple Zoho channels.
// Use [APIError.HasDetailCode] to distinguish causes within a category.
const (
	CodeMissingRequiredField ErrorCode = "TM_3201"
	CodeInvalidFormat        ErrorCode = "TM_3301"
	CodeUnprocessableEntity  ErrorCode = "TM_3501"
	CodeForbidden            ErrorCode = "TM_3601"
	CodeAccessDenied         ErrorCode = "TM_4001"
	CodeRequestDenied        ErrorCode = "TM_7001"
	CodeLimitExceeded        ErrorCode = "TM_8001"
)

// Shared detail codes identify issues across channels. [DetailInvalidValue]
// can refer to an idempotency key or another field. Check [ErrorDetail.Target]
// when the distinction matters.
const (
	DetailMissingRequiredField    DetailCode = "GE_102"
	DetailInvalidFileCacheKey     DetailCode = "UE_106"
	DetailInvalidValue            DetailCode = "GE_122"
	DetailIPNotAllowed            DetailCode = "SERR_156"
	DetailInvalidAPIKey           DetailCode = "SERR_157"
	DetailCreditsExhausted        DetailCode = "LE_102"
	DetailDuplicateIdempotencyKey DetailCode = "SM_158"
	DetailSizeLimitExceeded       DetailCode = "SM_129"
)

// APIError represents an HTTP response outside the 2xx range.
// Use [RequestError.Channel] to identify the originating service.
//
// Code, Message, Details, and RequestID hold what could be decoded from the
// body as read. They are empty if the body is not JSON, such as an HTML page
// from a proxy, and usually also if it was cut off or could not be read in
// full. Header and Raw keep the response as read, including codes and fields
// that the SDK does not read.
//
// Message, Details, Header, Raw, and ReadErr may contain sensitive data, such
// as recipient addresses, values echoed from the request, cookies, or network
// details. Review them before logging. Error includes only the status, code,
// and message, never Header, Raw, Truncated, or ReadErr. [SafeError] returns a
// description for logs.
//
// See https://www.zoho.com/cpaas/help/api/email-api-error-codes.html.
type APIError struct {
	// StatusCode is the HTTP response status code.
	StatusCode int
	// Code identifies the error category, such as [CodeAccessDenied].
	Code ErrorCode
	// Message is the error description returned by Zoho.
	Message string
	// Details lists individual errors in response order.
	Details []ErrorDetail
	// RequestID identifies the request for Zoho support.
	RequestID string
	// Header holds a copy of the response headers, such as Retry-After, which
	// a custom HTTP transport cannot change afterwards. It may contain
	// sensitive data.
	Header http.Header
	// Raw is the response body as read, at most 64 KiB. It keeps a body that is
	// not JSON, such as an HTML or plain-text page from a proxy, and the codes
	// and fields that the SDK does not read. Raw is the complete body only if
	// Truncated is false and ReadErr is nil. It may contain sensitive data.
	Raw []byte
	// Truncated reports whether the body is longer than 64 KiB. Raw then holds
	// its first 64 KiB.
	Truncated bool
	// ReadErr is the error that ended reading the body early, or nil. Raw then
	// holds the bytes read before it. ReadErr does not change how the error is
	// classified: errors.Is and errors.As do not reach it through the APIError.
	// Its text comes from the HTTP client and may contain network details.
	ReadErr error
}

// ErrorDetail describes an individual issue reported by Zoho.
// Fields omitted from the response are empty.
type ErrorDetail struct {
	// Code identifies the issue, such as [DetailInvalidAPIKey].
	Code DetailCode `json:"code"`
	// Message describes the issue.
	Message string `json:"message"`
	// Target identifies the affected request field.
	Target string `json:"target"`
	// TargetValue is the value echoed by Zoho and may contain sensitive data.
	TargetValue string `json:"target_value"`
}

// Error summarizes the HTTP status, API code, and message.
// It omits the request ID and individual details.
// A nil *APIError returns "<nil>", as fmt prints it.
func (e *APIError) Error() string {
	if e == nil {
		return nilErrorText
	}
	text := fmt.Sprintf("zohocpaas: %d", e.StatusCode)
	if status := http.StatusText(e.StatusCode); status != "" {
		text += " " + status
	}
	if e.Code != "" {
		text += " (" + string(e.Code) + ")"
	}
	if e.Message != "" {
		text += ": " + e.Message
	}
	return text
}

// HasDetailCode reports whether any detail contains the given nonempty subcode.
// It reports false for a nil *APIError.
func (e *APIError) HasDetailCode(code DetailCode) bool {
	return e != nil && code != "" && slices.ContainsFunc(e.Details, func(d ErrorDetail) bool {
		return d.Code == code
	})
}

// Is matches [ErrDuplicateIdempotencyKey] only for TM_7001 with detail code SM_158.
// A nil *APIError matches nothing.
func (e *APIError) Is(target error) bool {
	return e != nil && target == ErrDuplicateIdempotencyKey && e.Code == CodeRequestDenied &&
		e.HasDetailCode(DetailDuplicateIdempotencyKey)
}

type errorFields struct {
	Code      ErrorCode     `json:"code"`
	Message   string        `json:"message"`
	Details   []ErrorDetail `json:"details"`
	RequestID string        `json:"request_id"`
}

func newAPIError(status int, body []byte) *APIError {
	var r struct {
		errorFields
		Error errorFields `json:"error"`
		Data  struct {
			ErrorCode ErrorCode `json:"error_code"`
			Message   string    `json:"message"`
		} `json:"data"`
	}
	// Preserve the HTTP status and any decodable fields even if a proxy
	// returns HTML or the response contains an unexpected field type.
	_ = json.Unmarshal(body, &r)

	details := r.Error.Details
	if details == nil {
		details = r.Details
	}
	return &APIError{
		StatusCode: status,
		Code:       cmp.Or(r.Error.Code, r.Data.ErrorCode, r.Code),
		Message:    cmp.Or(r.Error.Message, r.Data.Message, r.Message),
		Details:    details,
		RequestID:  cmp.Or(r.Error.RequestID, r.RequestID),
	}
}

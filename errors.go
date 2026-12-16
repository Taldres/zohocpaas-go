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

// Error includes the channel and the underlying error text, which may contain sensitive data.
func (e *RequestError) Error() string {
	const prefix = "zohocpaas: "
	return prefix + string(e.Channel) + ": " + strings.TrimPrefix(fmt.Sprint(e.Err), prefix)
}

// Unwrap returns the underlying error.
func (e *RequestError) Unwrap() error { return e.Err }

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
// Messages and details may contain request data, including recipient addresses.
// Review them before logging.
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
func (e *APIError) Error() string {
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
func (e *APIError) HasDetailCode(code DetailCode) bool {
	return code != "" && slices.ContainsFunc(e.Details, func(d ErrorDetail) bool {
		return d.Code == code
	})
}

// Is matches [ErrDuplicateIdempotencyKey] only for TM_7001 with detail code SM_158.
func (e *APIError) Is(target error) bool {
	return target == ErrDuplicateIdempotencyKey && e.Code == CodeRequestDenied &&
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

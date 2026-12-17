package zohocpaas_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/Taldres/zohocpaas-go"
)

func assertEmailRequestError(t *testing.T, err error) {
	t.Helper()
	reqErr, ok := errors.AsType[*zohocpaas.RequestError](err)
	if !ok || reqErr.Channel != zohocpaas.ChannelEmail || reqErr.Err == nil {
		t.Fatalf("error = %v, want an email RequestError with a cause", err)
	}
	if !errors.Is(errors.Unwrap(err), reqErr.Err) {
		t.Fatal("expected RequestError to unwrap to the original cause")
	}
	if _, nested := errors.AsType[*zohocpaas.RequestError](reqErr.Err); nested {
		t.Fatal("unexpected nested RequestError")
	}
	if text := err.Error(); !strings.HasPrefix(text, "zohocpaas: email: ") || strings.Count(text, "zohocpaas: ") != 1 {
		t.Errorf("unexpected request error prefix in %q", text)
	}
}

func TestAPIErrorParsesResponseFormats(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   zohocpaas.APIError
	}{
		{
			name:   "error object with details",
			status: http.StatusUnauthorized,
			body:   `{"error":{"code":"TM_4001","details":[{"code":"SERR_157","message":"Invalid API Token found"}],"message":"Access Denied","request_id":"r-1"}}`,
			want:   zohocpaas.APIError{StatusCode: 401, Code: "TM_4001", Message: "Access Denied", Details: []zohocpaas.ErrorDetail{{Code: "SERR_157", Message: "Invalid API Token found"}}, RequestID: "r-1"},
		},
		{
			name:   "data object with error code",
			status: http.StatusBadRequest,
			body:   `{"data":{"error_code":"TM_3004","message":"Invalid request"},"message":"error"}`,
			want:   zohocpaas.APIError{StatusCode: 400, Code: "TM_3004", Message: "Invalid request"},
		},
		{
			name:   "request ID at the top level",
			status: http.StatusBadRequest,
			body:   `{"data":{"error_code":"TM_3004"},"request_id":"r-2"}`,
			want:   zohocpaas.APIError{StatusCode: 400, Code: "TM_3004", RequestID: "r-2"},
		},
		{
			name:   "code and details at the top level",
			status: http.StatusConflict,
			body:   `{"code":"TM_7001","details":[{"code":"SM_158","message":"Duplicate idempotency key found."}],"message":"Request Denied"}`,
			want:   zohocpaas.APIError{StatusCode: 409, Code: "TM_7001", Message: "Request Denied", Details: []zohocpaas.ErrorDetail{{Code: "SM_158", Message: "Duplicate idempotency key found."}}},
		},
		{
			name:   "several detail codes",
			status: http.StatusBadRequest,
			body:   `{"error":{"code":"TM_8001","details":[{"code":"SM_127"},{"code":""},{"code":"SM_129"}]}}`,
			want:   zohocpaas.APIError{StatusCode: 400, Code: "TM_8001", Details: []zohocpaas.ErrorDetail{{Code: "SM_127"}, {}, {Code: "SM_129"}}},
		},
		{
			name:   "error object beside data of another type",
			status: http.StatusBadRequest,
			body:   `{"data":[],"error":{"code":"TM_3201","details":[{"code":"GE_102"}]}}`,
			want:   zohocpaas.APIError{StatusCode: 400, Code: "TM_3201", Details: []zohocpaas.ErrorDetail{{Code: "GE_102"}}},
		},
		{
			name:   "body that is not JSON",
			status: http.StatusBadGateway,
			body:   `<html>Bad Gateway</html>`,
			want:   zohocpaas.APIError{StatusCode: 502},
		},
		{
			name:   "field error with sensitive data",
			status: http.StatusBadRequest,
			body:   `{"error":{"code":"TM_4001","message":"Invalid address recipient@example.com","details":[{"code":"SM_113","message":"Invalid address","target":"to","target_value":"recipient@example.com"}]}}`,
			want:   zohocpaas.APIError{StatusCode: 400, Code: "TM_4001", Message: "Invalid address recipient@example.com", Details: []zohocpaas.ErrorDetail{{Code: "SM_113", Message: "Invalid address", Target: "to", TargetValue: "recipient@example.com"}}},
		},
		{
			name:   "empty body",
			status: http.StatusInternalServerError,
			want:   zohocpaas.APIError{StatusCode: 500},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newTestServer(t, tt.status, tt.body, nil)

			requestID, err := newTestClient(t, srv).Email.Send(t.Context(), testEmail)
			apiErr, ok := errors.AsType[*zohocpaas.APIError](err)
			if !ok {
				t.Fatalf("error = %v, want an *APIError", err)
			}
			if requestID != "" {
				t.Errorf("request ID = %q along with an error", requestID)
			}
			assertEmailRequestError(t, err)
			if apiErr.StatusCode != tt.want.StatusCode || apiErr.Code != tt.want.Code ||
				apiErr.Message != tt.want.Message || !slices.Equal(apiErr.Details, tt.want.Details) || apiErr.RequestID != tt.want.RequestID {
				t.Errorf("APIError = %+v, want %+v", *apiErr, tt.want)
			}
			if errors.Is(err, zohocpaas.ErrTransport) || errors.Is(err, zohocpaas.ErrValidation) {
				t.Errorf("API error matches another category: %v", err)
			}
		})
	}
}

func TestAPIErrorKeepsResponse(t *testing.T) {
	// Header and Raw keep what the typed fields cannot hold. Error summarizes the decoded fields only.
	tests := []struct {
		name      string
		status    int
		header    http.Header
		body      string
		wantCode  zohocpaas.ErrorCode
		wantError string
	}{
		{
			name:      "HTML page from a proxy",
			status:    http.StatusBadGateway,
			header:    http.Header{"Content-Type": {"text/html"}},
			body:      "<html><body><h1>502 Bad Gateway</h1></body></html>\n",
			wantError: "zohocpaas: email: 502 Bad Gateway",
		},
		{
			name:   "unknown codes and fields",
			status: http.StatusTooManyRequests,
			header: http.Header{"Retry-After": {"120"}},
			body: `{"error":{"code":"TM_8001","message":"Limit exceeded","request_id":"r-1",` +
				`"details":[{"code":"FUTURE_123","quota":{"window":"1m"}}]},"future_field":true}`,
			wantCode:  zohocpaas.CodeLimitExceeded,
			wantError: "zohocpaas: email: 429 Too Many Requests (TM_8001): Limit exceeded",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := newResponseServer(t, tt.status, tt.header, tt.body)

			_, err := newTestClient(t, srv).Email.Send(t.Context(), testEmail)
			apiErr, ok := errors.AsType[*zohocpaas.APIError](err)
			if !ok {
				t.Fatalf("error = %v, want an *APIError", err)
			}
			if apiErr.StatusCode != tt.status || apiErr.Code != tt.wantCode {
				t.Errorf("status = %d, code = %q, want %d and %q", apiErr.StatusCode, apiErr.Code, tt.status, tt.wantCode)
			}
			for key := range tt.header {
				if got, want := apiErr.Header.Get(key), tt.header.Get(key); got != want {
					t.Errorf("header %s = %q, want %q", key, got, want)
				}
			}
			if string(apiErr.Raw) != tt.body || apiErr.Truncated || apiErr.ReadErr != nil {
				t.Errorf("Raw = %q, Truncated = %t, ReadErr = %v, want the complete body",
					apiErr.Raw, apiErr.Truncated, apiErr.ReadErr)
			}
			if err.Error() != tt.wantError {
				t.Errorf("error = %q, want %q", err, tt.wantError)
			}
		})
	}
}

func TestAPIErrorMatchesDuplicateIdempotencyKey(t *testing.T) {
	tests := []struct {
		name string
		err  *zohocpaas.APIError
		want bool
	}{
		{"duplicate key", &zohocpaas.APIError{StatusCode: 409, Code: "TM_7001", Details: []zohocpaas.ErrorDetail{{Code: "SM_158"}}}, true},
		{"denied without detail code", &zohocpaas.APIError{StatusCode: 409, Code: "TM_7001"}, false},
		{"another detail code", &zohocpaas.APIError{StatusCode: 409, Code: "TM_7001", Details: []zohocpaas.ErrorDetail{{Code: "SM_129"}}}, false},
		{"invalid key", &zohocpaas.APIError{StatusCode: 422, Code: "TM_3501", Details: []zohocpaas.ErrorDetail{{Code: "GE_122"}}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wrapped := fmt.Errorf("sending: %w", tt.err)
			if got := errors.Is(wrapped, zohocpaas.ErrDuplicateIdempotencyKey); got != tt.want {
				t.Errorf("errors.Is(ErrDuplicateIdempotencyKey) = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestAPIErrorFromSendMatchesDuplicateIdempotencyKey(t *testing.T) {
	srv := newTestServer(t, http.StatusConflict,
		`{"code":"TM_7001","details":[{"code":"SM_158","message":"Duplicate idempotency key found."}],"message":"Request Denied"}`,
		nil)

	email := testEmail
	email.IdempotencyKey = "job-42"
	_, err := newTestClient(t, srv).Email.Send(t.Context(), email)
	assertEmailRequestError(t, err)
	if want := "zohocpaas: email: 409 Conflict (TM_7001): Request Denied"; err.Error() != want {
		t.Errorf("error = %q, want %q", err, want)
	}
	if !errors.Is(err, zohocpaas.ErrDuplicateIdempotencyKey) {
		t.Errorf("error = %v, want a match for ErrDuplicateIdempotencyKey", err)
	}
}

func TestAPIErrorSummary(t *testing.T) {
	tests := []struct {
		err  zohocpaas.APIError
		want string
	}{
		{zohocpaas.APIError{StatusCode: 409, Code: "TM_7001", Message: "Request Denied", RequestID: "r-1",
			Details: []zohocpaas.ErrorDetail{{Message: "private detail", TargetValue: "recipient@example.com"}}},
			"zohocpaas: 409 Conflict (TM_7001): Request Denied"},
		{zohocpaas.APIError{StatusCode: 401, Message: "Invalid API Token"}, "zohocpaas: 401 Unauthorized: Invalid API Token"},
		{zohocpaas.APIError{StatusCode: 400, Code: "TM_3004"}, "zohocpaas: 400 Bad Request (TM_3004)"},
		{zohocpaas.APIError{StatusCode: 502}, "zohocpaas: 502 Bad Gateway"},
		{zohocpaas.APIError{StatusCode: 599}, "zohocpaas: 599"},
	}
	for _, tt := range tests {
		if got := tt.err.Error(); got != tt.want {
			t.Errorf("Error() = %q, want %q", got, tt.want)
		}
	}
}

func TestEmailAPIErrorTypedCodes(t *testing.T) {
	srv := newTestServer(t, http.StatusUnauthorized,
		`{"channel":"sms","error":{"code":"TM_4001","details":[{},{"code":"FUTURE_123"},{"code":"SERR_157"}]}}`, nil)
	_, err := newTestClient(t, srv).Email.Send(t.Context(), testEmail)
	wrapped := fmt.Errorf("send: %w", err)
	reqErr, ok := errors.AsType[*zohocpaas.RequestError](wrapped)
	if !ok || reqErr.Channel != "email" {
		t.Fatalf("expected the originating email channel, got %v", wrapped)
	}
	apiErr, ok := errors.AsType[*zohocpaas.APIError](wrapped)
	if !ok || apiErr.Code != zohocpaas.CodeAccessDenied {
		t.Fatalf("expected access denied, got %v", err)
	}
	if !apiErr.HasDetailCode(zohocpaas.DetailInvalidAPIKey) || !apiErr.HasDetailCode("FUTURE_123") {
		t.Errorf("missing known or unknown subcode in %+v", apiErr.Details)
	}
	if apiErr.HasDetailCode("") || apiErr.HasDetailCode(zohocpaas.EmailDetailSenderDomainUnverified) {
		t.Errorf("unexpected match in %+v", apiErr.Details)
	}
}

func TestSharedErrorCodes(t *testing.T) {
	for code, want := range map[zohocpaas.ErrorCode]string{
		zohocpaas.CodeMissingRequiredField: "TM_3201",
		zohocpaas.CodeInvalidFormat:        "TM_3301",
		zohocpaas.CodeUnprocessableEntity:  "TM_3501",
		zohocpaas.CodeForbidden:            "TM_3601",
		zohocpaas.CodeAccessDenied:         "TM_4001",
		zohocpaas.CodeRequestDenied:        "TM_7001",
		zohocpaas.CodeLimitExceeded:        "TM_8001",
	} {
		if string(code) != want {
			t.Errorf("ErrorCode = %q, want %q", code, want)
		}
	}
	for code, want := range map[zohocpaas.DetailCode]string{
		zohocpaas.DetailMissingRequiredField:    "GE_102",
		zohocpaas.DetailInvalidFileCacheKey:     "UE_106",
		zohocpaas.DetailInvalidValue:            "GE_122",
		zohocpaas.DetailIPNotAllowed:            "SERR_156",
		zohocpaas.DetailInvalidAPIKey:           "SERR_157",
		zohocpaas.DetailCreditsExhausted:        "LE_102",
		zohocpaas.DetailDuplicateIdempotencyKey: "SM_158",
		zohocpaas.DetailSizeLimitExceeded:       "SM_129",
	} {
		if string(code) != want {
			t.Errorf("DetailCode = %q, want %q", code, want)
		}
	}
}

func TestEmailErrorCodes(t *testing.T) {
	for code, want := range map[zohocpaas.ErrorCode]string{
		zohocpaas.EmailCodeInvalidRequest:   "TM_3004",
		zohocpaas.EmailCodeCreditsExhausted: "TM_5001",
	} {
		if string(code) != want {
			t.Errorf("ErrorCode = %q, want %q", code, want)
		}
	}
	for code, want := range map[zohocpaas.DetailCode]string{
		zohocpaas.EmailDetailInvalidJSON:            "SM_101",
		zohocpaas.EmailDetailInvalidMIMEType:        "SM_120",
		zohocpaas.EmailDetailInvalidTemplateKey:     "MTR_101",
		zohocpaas.EmailDetailCreditsExpired:         "LE_101",
		zohocpaas.EmailDetailTrialLimitExceeded:     "SM_133",
		zohocpaas.EmailDetailDailyLimitExceeded:     "SMI_115",
		zohocpaas.EmailDetailAccountBlocked:         "AE_101",
		zohocpaas.EmailDetailSenderDomainUnverified: "SM_111",
		zohocpaas.EmailDetailInvalidFieldValue:      "SM_113",
		zohocpaas.EmailDetailAccountPendingApproval: "SM_128",
		zohocpaas.EmailDetailCountLimitExceeded:     "SM_127",
	} {
		if string(code) != want {
			t.Errorf("DetailCode = %q, want %q", code, want)
		}
	}
}

// A nil pointer of an error type in a non-nil error, as a function can return it by mistake, reads as fmt prints it
// and matches nothing; neither the methods nor errors.Is panic, also when the pointer is nested or wrapped.
func TestErrorTypesAcceptNilPointers(t *testing.T) {
	var nilRequest *zohocpaas.RequestError
	var nilAPI *zohocpaas.APIError
	if err := nilRequest.Unwrap(); err != nil {
		t.Errorf("Unwrap of a nil RequestError = %v, want nil", err)
	}
	if nilAPI.HasDetailCode(zohocpaas.DetailDuplicateIdempotencyKey) {
		t.Error("HasDetailCode of a nil APIError = true")
	}
	if nilAPI.Is(zohocpaas.ErrDuplicateIdempotencyKey) {
		t.Error("Is of a nil APIError = true")
	}

	email := zohocpaas.ChannelEmail
	tests := []struct {
		name string
		err  error
		text string
	}{
		{"nil RequestError", nilRequest, "<nil>"},
		{"nil APIError", nilAPI, "<nil>"},
		{"nil RequestError as cause", &zohocpaas.RequestError{Channel: email, Err: nilRequest}, "zohocpaas: email: <nil>"},
		{"nil APIError as cause", &zohocpaas.RequestError{Channel: email, Err: nilAPI}, "zohocpaas: email: <nil>"},
		{"nested nil APIError", &zohocpaas.RequestError{Channel: email, Err: &zohocpaas.RequestError{Channel: email, Err: nilAPI}},
			"zohocpaas: email: email: <nil>"},
		{"wrapped nil RequestError", fmt.Errorf("send: %w", nilRequest), "send: <nil>"},
		{"wrapped nil APIError", fmt.Errorf("send: %w", nilAPI), "send: <nil>"},
		{"wrapped nil cause", fmt.Errorf("send: %w", &zohocpaas.RequestError{Channel: email, Err: fmt.Errorf("retry: %w", nilRequest)}),
			"send: zohocpaas: email: retry: <nil>"},
		{"joined nil pointers", errors.Join(nilRequest, nilAPI), "<nil>\n<nil>"},
	}
	targets := []error{
		zohocpaas.ErrValidation, zohocpaas.ErrTransport, zohocpaas.ErrDuplicateIdempotencyKey,
		zohocpaas.ErrInvalidSignature, zohocpaas.ErrInvalidPayload, zohocpaas.ErrInvalidConfig, context.Canceled,
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.err.Error(); got != tt.text {
				t.Errorf("Error() = %q, want %q", got, tt.text)
			}
			if got := fmt.Sprint(tt.err); got != tt.text {
				t.Errorf("fmt.Sprint = %q, want %q", got, tt.text)
			}
			for _, target := range targets {
				if errors.Is(tt.err, target) {
					t.Errorf("errors.Is(%v) = true", target)
				}
			}
			if apiErr, ok := errors.AsType[*zohocpaas.APIError](tt.err); ok && apiErr != nil {
				t.Errorf("errors.AsType found a non-nil APIError: %v", apiErr)
			}
		})
	}
}

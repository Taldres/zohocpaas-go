package zohocpaas_test

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/Taldres/zohocpaas-go"
)

func ExampleSafeError() {
	// Send returns an error like this one when Zoho rejects a recipient address.
	var err error = &zohocpaas.RequestError{
		Channel: zohocpaas.ChannelEmail,
		Err: &zohocpaas.APIError{
			StatusCode: http.StatusBadRequest,
			Code:       zohocpaas.CodeAccessDenied,
			Message:    "Invalid address bob@example.com",
			Details: []zohocpaas.ErrorDetail{
				{Code: zohocpaas.EmailDetailInvalidFieldValue, Target: "to", TargetValue: "bob@example.com"},
			},
		},
	}
	// The application adds context that contains the address as well.
	err = fmt.Errorf("notify %s: %w", "bob@example.com", err)

	// Log the safe description instead of the error text, for example with
	// slog.Error("email not sent", "error", zohocpaas.SafeError(err)).
	fmt.Println(zohocpaas.SafeError(err))

	// Decide on the original error, which SafeError leaves unchanged.
	if apiErr, ok := errors.AsType[*zohocpaas.APIError](err); ok && apiErr.HasDetailCode(zohocpaas.EmailDetailInvalidFieldValue) {
		fmt.Println("do not retry")
	}
	// Output:
	// zohocpaas: email: 400 Bad Request (TM_4001; details: SM_113)
	// do not retry
}

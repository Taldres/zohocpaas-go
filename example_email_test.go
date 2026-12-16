package zohocpaas_test

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"github.com/Taldres/zohocpaas-go"
)

func ExampleEmailService_Send() {
	// The Agent's SMTP/API tab shows the API host of the account's data center and the API key.
	client := zohocpaas.New("https://cpaas.zoho.eu", os.Getenv("ZOHO_CPAAS_EMAIL_API_KEY"), nil)

	requestID, err := client.Email.Send(context.Background(), zohocpaas.Email{
		From:    zohocpaas.Address{Address: "noreply@example.com", Name: "Example"},
		To:      []zohocpaas.Address{{Address: "recipient@example.com"}},
		Subject: "Your verification code",
		Text:    "Your verification code is 123456.",
		HTML:    "<p>Your verification code is <b>123456</b>.</p>",
		// Reuse this job ID only for retries of the same send within 24 hours.
		IdempotencyKey: "job-42",
	})
	logger := slog.Default()
	if reqErr, ok := errors.AsType[*zohocpaas.RequestError](err); ok {
		logger = logger.With("channel", reqErr.Channel)
	}
	switch apiErr, isAPIError := errors.AsType[*zohocpaas.APIError](err); {
	case err == nil:
		// The request ID may be empty even after acceptance.
		logger.Info("email accepted", "has_request_id", requestID != "")
	case errors.Is(err, zohocpaas.ErrValidation):
		logger.Error("request rejected locally")
	case errors.Is(err, zohocpaas.ErrDuplicateIdempotencyKey):
		logger.Warn("duplicate send request")
	case errors.Is(err, zohocpaas.ErrTransport):
		// If retrying within 24 hours, reuse the same idempotency key.
		logger.Warn("email request did not complete")
	case isAPIError && apiErr.Code == zohocpaas.CodeAccessDenied && apiErr.HasDetailCode(zohocpaas.DetailInvalidAPIKey):
		logger.Error("Zoho rejected the API key")
	case isAPIError:
		logger.Error("email rejected", "status", apiErr.StatusCode)
	default:
		logger.Error("email not sent")
	}
}

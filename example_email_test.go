package zohocpaas_test

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"github.com/Taldres/zohocpaas-go"
)

func ExampleNew() {
	// Pass the host as the Agent's SMTP/API tab shows it, such as cpaas.zoho.eu, or as https://cpaas.zoho.eu. A
	// single trailing slash is optional. The email API key is on the same tab. The client sends the initial request
	// with HTTPS. A nil HTTP client sets a timeout of 10 seconds and follows no redirects. An HTTP client of your own
	// is used as it is and decides about redirects with its own policy.
	client, err := zohocpaas.New(os.Getenv("ZOHO_CPAAS_HOST"), os.Getenv("ZOHO_CPAAS_EMAIL_API_KEY"), nil)
	if err != nil {
		// The error matches ErrInvalidConfig and names the rule that the host or the key breaks, never the value.
		slog.Error("Zoho CPaaS is not configured", "error", err)
		return
	}
	// Create the client once at startup and share it across goroutines.
	_ = client
}

func ExampleEmailService_Send() {
	client, err := zohocpaas.New("cpaas.zoho.eu", os.Getenv("ZOHO_CPAAS_EMAIL_API_KEY"), nil)
	if err != nil {
		slog.Error("Zoho CPaaS is not configured", "error", err)
		return
	}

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

func ExampleEmailService_SendWithResponse() {
	client, err := zohocpaas.New("cpaas.zoho.eu", os.Getenv("ZOHO_CPAAS_EMAIL_API_KEY"), nil)
	if err != nil {
		slog.Error("Zoho CPaaS is not configured", "error", err)
		return
	}

	resp, err := client.Email.SendWithResponse(context.Background(), zohocpaas.Email{
		From:           zohocpaas.Address{Address: "noreply@example.com", Name: "Example"},
		To:             []zohocpaas.Address{{Address: "recipient@example.com"}},
		Subject:        "Your order has shipped",
		Text:           "Your order is on its way.",
		IdempotencyKey: "job-43",
	})
	if err != nil {
		// The error is the same as from Send. See the example of EmailService.Send for how to handle it.
		slog.Error("email not sent")
		return
	}
	// Header and Raw may contain personal data and stay out of the log. The request ID, the status, and a
	// chosen header can be logged.
	logger := slog.With("request_id", resp.RequestID, "status", resp.StatusCode,
		"content_type", resp.Header.Get("Content-Type"))
	if resp.Truncated || resp.ReadErr != nil {
		// Raw holds only part of the body, but Zoho accepted the email all the same. Sending it again would
		// deliver it twice.
		logger.Warn("email accepted with incomplete response body",
			"truncated", resp.Truncated, "read_failed", resp.ReadErr != nil)
		return
	}
	logger.Info("email accepted")
}

func ExampleAPIError() {
	client, err := zohocpaas.New("cpaas.zoho.eu", os.Getenv("ZOHO_CPAAS_EMAIL_API_KEY"), nil)
	if err != nil {
		slog.Error("Zoho CPaaS is not configured", "error", err)
		return
	}

	_, err = client.Email.Send(context.Background(), zohocpaas.Email{
		From:    zohocpaas.Address{Address: "noreply@example.com"},
		To:      []zohocpaas.Address{{Address: "recipient@example.com"}},
		Subject: "Your verification code",
		Text:    "Your verification code is 123456.",
	})
	apiErr, ok := errors.AsType[*zohocpaas.APIError](err)
	if !ok {
		return
	}
	// Message, Details, Header, and Raw may contain personal data, such as recipient addresses, and should not
	// be logged as they are. SafeError describes the error with the status and the known codes only. A chosen
	// header and the size of the body can be logged as well.
	// An empty code with a nonempty body can mean that a proxy answered with HTML.
	slog.Error("email rejected",
		"error", zohocpaas.SafeError(err),
		"retry_after", apiErr.Header.Get("Retry-After"),
		"body_bytes", len(apiErr.Raw),
		"body_truncated", apiErr.Truncated,
		"body_read_failed", apiErr.ReadErr != nil,
	)
}

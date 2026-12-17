package zohocpaastest

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/url"
	"strconv"
	"time"
)

// SignWebhook returns the value of the producer-signature header that Zoho CPaaS sends for body under
// authenticationKey, with timestamp as ts in Unix milliseconds:
//
//	ts=<Unix milliseconds>;s=<URL-encoded Base64 of the HMAC-SHA256 of body>;s-algorithm=HmacSHA256
//
// Pass the authentication key that the handler under test is configured with; in a test, any nonempty key works. SignWebhook
// signs body and authenticationKey as given, also a body that is not JSON and an empty key, although the zohocpaas
// package rejects every signature under an empty key.
//
// The timestamp is a parameter rather than the current time, so that a fixed time gives the same header on every
// run, and so that an application that checks ts against a tolerance, as Zoho's sample code does, can test that check
// with an old or a future time. The timestamp is not signed: it does not change the signature.
func SignWebhook(body []byte, authenticationKey string, timestamp time.Time) string {
	mac := hmac.New(sha256.New, []byte(authenticationKey))
	mac.Write(body)
	signature := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	return "ts=" + strconv.FormatInt(timestamp.UnixMilli(), 10) + ";s=" + url.QueryEscape(signature) +
		";s-algorithm=HmacSHA256"
}

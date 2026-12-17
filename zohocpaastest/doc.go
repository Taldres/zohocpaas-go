// Package zohocpaastest provides signed Zoho CPaaS webhook requests for the tests of applications that use
// [github.com/Taldres/zohocpaas-go].
//
// A test sends a payload with the signature header from [SignWebhook] to the application's own webhook handler, so
// that the handler runs as in production, signature check included, without the test implementing Zoho's signing.
// The package uses no network and no real credentials: any nonempty key works when the handler under test is configured with
// the same key.
//
// The payload functions, such as [EmailHardBounce], return bodies in the shape that Zoho CPaaS sends. Their content
// is synthetic: the addresses use example.com, the IP addresses are reserved for documentation, and the identifiers
// are made up. Every call returns the same content in a new slice, which the caller may change, for example with
// bytes.Replace or by decoding and encoding the JSON again. Sign a body after changing it: the signature of the
// original does not verify the changed body.
//
// The signature covers only the body. The timestamp in the header is not signed and does not change the signature.
package zohocpaastest

package zohocpaas

import (
	"errors"
	"math"
	"net/http"
	"strings"
	"testing"
)

// roundTripperFunc adapts a function to http.RoundTripper.
type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPostRejectsBodyThatCannotBeEncoded(t *testing.T) {
	// No request type of this package fails to encode, so the check is reached only through post itself.
	httpClient := &http.Client{Transport: roundTripperFunc(func(*http.Request) (*http.Response, error) {
		t.Error("a request was sent")
		return nil, errors.New("unexpected request")
	})}
	c := New("https://cpaas.zoho.eu", "test-api-key", httpClient)

	var out struct{}
	err := c.post(t.Context(), emailPath, c.Email.authorization, map[string]float64{"amount": math.Inf(1)}, &out)
	if !errors.Is(err, ErrValidation) {
		t.Fatalf("error = %v, want ErrValidation", err)
	}
	// The encoding error quotes the value it could not encode; the returned error must not.
	for _, leaked := range []string{"Inf", "amount", "unsupported"} {
		if strings.Contains(err.Error(), leaked) {
			t.Errorf("error %q contains %q", err, leaked)
		}
	}
}

package zohocpaastest_test

import (
	"fmt"
	"time"

	"github.com/Taldres/zohocpaas-go"
	"github.com/Taldres/zohocpaas-go/zohocpaastest"
)

func ExampleSignWebhook() {
	body := []byte(`{"event_name":["hardbounce"],"event_message":[{"request_id":"r-1"}]}`)
	fmt.Println(zohocpaastest.SignWebhook(body, "test-authentication-key", time.UnixMilli(1596109465823)))
	// Output:
	// ts=1596109465823;s=d%2B9mErGy9X%2Bk4KQbZ22FwvAXkbI%2FWlRSAgiLj0ddYTo%3D;s-algorithm=HmacSHA256
}

func ExampleUnknownEvent() {
	const authenticationKey = "test-authentication-key"
	body := zohocpaastest.UnknownEvent()
	signature := zohocpaastest.SignWebhook(body, authenticationKey, time.UnixMilli(1596109465823))

	event, err := zohocpaas.ParseWebhook(body, signature, authenticationKey)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Printf("channel %q, type %q, email details: %t\n", event.Channel, event.Type, event.Email != nil)
	// Output:
	// channel "email", type "unknown_event", email details: false
}

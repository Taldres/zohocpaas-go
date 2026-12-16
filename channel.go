package zohocpaas

// Channel identifies the communication channel of a [RequestError] or [WebhookEvent].
type Channel string

const (
	// ChannelUnknown is the zero value. It indicates an unspecified or unrecognized channel.
	ChannelUnknown Channel = ""
	// ChannelEmail identifies the transactional email channel.
	ChannelEmail Channel = "email"
)

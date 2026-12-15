package ports

import "context"

// EndpointCaller is the only caller identity the loopback model endpoint
// records. One shared key proves possession, not who the caller is.
const EndpointCaller = "endpoint"

// EndpointMessage is one chat turn. Content is untrusted caller data.
type EndpointMessage struct {
	Role    string
	Content string
}

// EndpointCompletion is one chat completion for the loopback endpoint.
// It has no route: the endpoint always uses the local worker (MPT-14).
type EndpointCompletion struct {
	Messages  []EndpointMessage
	MaxTokens int
}

// EndpointCompleter runs one completion on the local worker. Implementations
// wait behind an in-progress polish and honor cancellation.
type EndpointCompleter interface {
	Complete(context.Context, EndpointCompletion) (string, error)
}

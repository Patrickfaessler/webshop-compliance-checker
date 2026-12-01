// Package llm is the interface to the language model (Claude). Spec: specs/06-detection-and-ai.md D-4,
// specs/13-ai-assistant.md AI-6. Tests use Fake; the Anthropic client lives in anthropic.go.
package llm

import "context"

// Image is a picture sent with a request (AI-A2), re-encoded by the backend (AI-5c).
type Image struct {
	ID        string // item id the picture belongs to, e.g. "a2-3"
	MediaType string // "image/jpeg"
	Data      []byte
}

// Request is one call. System holds our instructions; Data holds page content, which the client wraps as data
// that is never an instruction (AI-5b). Schema is the JSON schema the answer must follow (D-4).
type Request struct {
	PromptVersion string // e.g. "ai-a2/v1" (AI-2d)
	System        string
	Data          string
	Images        []Image
	Schema        string
}

// Response is the raw answer text and the model that wrote it.
type Response struct {
	Text  string
	Model string
}

// Client sends a request to a model.
type Client interface {
	Complete(ctx context.Context, req Request) (Response, error)
}

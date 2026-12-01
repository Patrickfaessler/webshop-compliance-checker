package llm

import (
	"context"
	"sync"
)

// Fake is a Client for tests: Reply answers each request; every request is recorded in Calls.
type Fake struct {
	Reply func(req Request) (string, error)
	Model string

	mu    sync.Mutex
	Calls []Request
}

// Complete implements Client.
func (f *Fake) Complete(_ context.Context, req Request) (Response, error) {
	f.mu.Lock()
	f.Calls = append(f.Calls, req)
	f.mu.Unlock()
	text, err := f.Reply(req)
	model := f.Model
	if model == "" {
		model = "fake"
	}
	return Response{Text: text, Model: model}, err
}

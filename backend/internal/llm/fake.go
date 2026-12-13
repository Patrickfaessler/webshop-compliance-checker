package llm

import (
	"context"
	"sync"
)

// Fake is a Client for tests: Reply answers each request; every request is recorded in Calls. If Hang returns true
// for a request, Complete blocks until ctx ends and returns its error (a call still running at the timeout).
type Fake struct {
	Reply func(req Request) (string, error)
	Hang  func(req Request) bool
	Model string

	mu    sync.Mutex
	Calls []Request
}

// Complete implements Client.
func (f *Fake) Complete(ctx context.Context, req Request) (Response, error) {
	f.mu.Lock()
	f.Calls = append(f.Calls, req)
	f.mu.Unlock()
	if f.Hang != nil && f.Hang(req) {
		<-ctx.Done()
		return Response{}, ctx.Err()
	}
	text, err := f.Reply(req)
	model := f.Model
	if model == "" {
		model = "fake"
	}
	return Response{Text: text, Model: model}, err
}

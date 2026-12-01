package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// DefaultModel is the small, fast model for the AI assistant (AI-6); env LLM_MODEL_ASSIST overrides it.
const DefaultModel = "claude-haiku-5-5"

// Anthropic calls the Anthropic Messages API. The key comes from the environment only (D-4).
type Anthropic struct {
	Key       string
	Model     string
	BaseURL   string // "" = https://api.anthropic.com
	MaxTokens int    // 0 = 4096
	HTTP      *http.Client
}

// NewAnthropic returns a client, or nil when key is empty (feature off, AI-4b).
func NewAnthropic(key, model string) *Anthropic {
	if strings.TrimSpace(key) == "" {
		return nil
	}
	if model == "" {
		model = DefaultModel
	}
	return &Anthropic{Key: key, Model: model, HTTP: &http.Client{Timeout: 60 * time.Second}}
}

type block struct {
	Type   string       `json:"type"`
	Text   string       `json:"text,omitempty"`
	Source *imageSource `json:"source,omitempty"`
}

type imageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type"`
	Data      string `json:"data"`
}

// Body builds the request body. Page content sits inside <daten> tags after the pictures (AI-5b).
func (a *Anthropic) Body(req Request) ([]byte, error) {
	var content []block
	for _, img := range req.Images {
		content = append(content,
			block{Type: "text", Text: "Bild zu Element " + img.ID + ":"},
			block{Type: "image", Source: &imageSource{Type: "base64", MediaType: img.MediaType, Data: base64.StdEncoding.EncodeToString(img.Data)}})
	}
	content = append(content, block{Type: "text", Text: "<daten>\n" + req.Data + "\n</daten>\n\nAntwort-Schema (JSON):\n" + req.Schema})
	max := a.MaxTokens
	if max == 0 {
		max = 4096
	}
	return json.Marshal(map[string]any{
		"model":      a.Model,
		"max_tokens": max,
		"system":     req.System,
		"messages":   []map[string]any{{"role": "user", "content": content}},
	})
}

// Complete implements Client.
func (a *Anthropic) Complete(ctx context.Context, req Request) (Response, error) {
	body, err := a.Body(req)
	if err != nil {
		return Response{}, err
	}
	base := a.BaseURL
	if base == "" {
		base = "https://api.anthropic.com"
	}
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	hr.Header.Set("content-type", "application/json")
	hr.Header.Set("x-api-key", a.Key)
	hr.Header.Set("anthropic-version", "2023-06-01")
	hc := a.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	resp, err := hc.Do(hr)
	if err != nil {
		return Response{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Response{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return Response{}, fmt.Errorf("anthropic: status %d", resp.StatusCode) // body not logged: may echo content
	}
	var out struct {
		Model   string  `json:"model"`
		Content []block `json:"content"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return Response{}, fmt.Errorf("anthropic: %w", err)
	}
	var text strings.Builder
	for _, b := range out.Content {
		if b.Type == "text" {
			text.WriteString(b.Text)
		}
	}
	return Response{Text: text.String(), Model: out.Model}, nil
}

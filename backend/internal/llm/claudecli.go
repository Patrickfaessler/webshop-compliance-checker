package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ClaudeCLI sends requests through the local Claude Code program (`claude -p`), signed in with the user's own
// Claude account. Local demo only (AI-6c): never on the server.
type ClaudeCLI struct {
	Path  string // "" = "claude" from PATH
	Model string // "" = "haiku"
}

// NewClaudeCLI returns the demo client.
func NewClaudeCLI(model string) *ClaudeCLI {
	if model == "" {
		model = "haiku"
	}
	return &ClaudeCLI{Model: model}
}

// Complete implements Client. Pictures are written to a temporary folder that the program may only read;
// it runs in that folder so no project instructions are picked up.
func (c *ClaudeCLI) Complete(ctx context.Context, req Request) (Response, error) {
	dir, err := os.MkdirTemp("", "cc-claude-cli-")
	if err != nil {
		return Response{}, err
	}
	defer os.RemoveAll(dir)

	var prompt strings.Builder
	for i, img := range req.Images {
		name := fmt.Sprintf("bild-%d.jpg", i)
		if err := os.WriteFile(filepath.Join(dir, name), img.Data, 0o600); err != nil {
			return Response{}, err
		}
		fmt.Fprintf(&prompt, "Bild zu Element %s: Datei %s (mit dem Read-Werkzeug ansehen)\n", img.ID, filepath.Join(dir, name))
	}
	prompt.WriteString("<daten>\n" + req.Data + "\n</daten>\n\nAntwort-Schema (JSON):\n" + req.Schema +
		"\n\nAntworte nur mit dem JSON-Objekt.")

	args := []string{"-p", "--output-format", "json", "--model", c.Model, "--system-prompt", req.System}
	if len(req.Images) > 0 {
		args = append(args, "--add-dir", dir, "--allowedTools", "Read")
	}
	path := c.Path
	if path == "" {
		path = "claude"
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(prompt.String())
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return Response{}, fmt.Errorf("claude-cli: %w", err) // stderr not returned: may echo content
	}
	var res struct {
		Result  string `json:"result"`
		IsError bool   `json:"is_error"`
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		return Response{}, fmt.Errorf("claude-cli: unexpected output: %w", err)
	}
	if res.IsError {
		return Response{}, fmt.Errorf("claude-cli: the program reported an error")
	}
	return Response{Text: res.Result, Model: "claude-code/" + c.Model}, nil
}

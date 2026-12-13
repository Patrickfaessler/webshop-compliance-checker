package llm

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeClaude writes a script that records its arguments, working folder and input, then prints out.
func fakeClaude(t *testing.T, out string) (path, log string) {
	t.Helper()
	dir := t.TempDir()
	log = filepath.Join(dir, "log")
	path = filepath.Join(dir, "claude")
	script := "#!/bin/sh\n{ printf '%s\\n' \"$@\"; echo \"DIR=$(pwd)\"; cat; } > " + log + "\nprintf '%s' '" + out + "'\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path, log
}

// Spec: AI-6c — the demo client sends system prompt, data and schema to `claude -p` and reads the JSON result.
func TestClaudeCLI(t *testing.T) {
	path, log := fakeClaude(t, `{"type":"result","is_error":false,"result":"{\"hints\":[]}"}`)
	c := &ClaudeCLI{Path: path, Model: "haiku"}
	resp, err := c.Complete(context.Background(), Request{System: "SYS", Data: "SEITE", Schema: "SCHEMA",
		Images: []Image{{ID: "a2-1", MediaType: "image/jpeg", Data: []byte("jpg")}}})
	if err != nil || resp.Text != `{"hints":[]}` || resp.Model != "claude-code/haiku" {
		t.Fatalf("resp = %+v, err %v", resp, err)
	}
	b, _ := os.ReadFile(log)
	got := string(b)
	for _, want := range []string{"-p\n", "--system-prompt\nSYS\n", "--model\nhaiku\n", "--allowedTools\nRead\n",
		"<daten>\nSEITE\n</daten>", "SCHEMA", "Bild zu Element a2-1: Datei "} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "DIR="+filepath.Dir(path)) {
		t.Error("must run in its own temporary folder")
	}

	path, log = fakeClaude(t, `{"type":"result","is_error":false,"result":"{}"}`)
	if _, err := (&ClaudeCLI{Path: path, Model: "haiku"}).Complete(context.Background(), Request{System: "S", Data: "D"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(log); strings.Contains(string(b), "--allowedTools") {
		t.Error("no tools without pictures")
	}

	path, _ = fakeClaude(t, `{"type":"result","is_error":true,"result":"x"}`)
	if _, err := (&ClaudeCLI{Path: path}).Complete(context.Background(), Request{}); err == nil {
		t.Error("is_error must be an error")
	}
	path, _ = fakeClaude(t, `kaputt`)
	if _, err := (&ClaudeCLI{Path: path}).Complete(context.Background(), Request{}); err == nil {
		t.Error("broken output must be an error")
	}
}

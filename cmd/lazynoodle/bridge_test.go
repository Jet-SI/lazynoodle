package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBridge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n[ \"$1\" = --sandbox ] && [ \"$2\" = --model=m ] || exit 2\ncat\n"), 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{path, "--sandbox", "--input-format", "stream-json", "--output-format", "stream-json", "--print=", "--model=m"}
	input := `{"event":"user","message":{"role":"user","content":"literal $(pwd) 你好"}}`
	var out bytes.Buffer
	if err := runAdapter(args, strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	var ev struct {
		Event  string
		Result struct{ Status, Response string }
	}
	dec := json.NewDecoder(&out)
	if dec.Decode(&ev) != nil || ev.Event != "init" || dec.Decode(&ev) != nil || ev.Event != "result" || ev.Result.Status != "SUCCESS" || ev.Result.Response != "literal $(pwd) 你好" {
		t.Fatal(ev)
	}
	if runAdapter(args, strings.NewReader(input+input), &out) == nil {
		t.Fatal("multiple prompts")
	}
	args[1] = "--unsafe"
	if runAdapter(args, strings.NewReader(input), &out) == nil {
		t.Fatal("lost sandbox")
	}
}
func TestGitHubImport(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte(`#!/bin/sh
printf '{"title":"Title\\n\\u001b[2J","state":"OPEN"}'
`), 0700); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"pull", "issues"} {
		url := "https://github.com/owner/name/" + p + "/15"
		got, err := githubDraft(url, true)
		if err != nil || !strings.Contains(got, url) || strings.Contains(got, "\x1b") || strings.Count(got, "\n") != 2 {
			t.Fatal(got, err)
		}
	}
	for _, url := range []string{"https://example.org/a/b/issues/2", "https://github.com/o/../pull/2", "https://github.com/o/r/pull/2?x=1"} {
		if _, err := githubDraft(url, true); err == nil {
			t.Fatal(url)
		}
	}
}

package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadReport(t *testing.T) {
	const message = `{"type":"item.completed","item":{"type":"agent_message","text":"最终\n  两行"}}`
	const done = `{"type":"turn.completed"}`
	for _, tc := range []struct {
		name, raw, status, text string
	}{
		{"unknown", "broken\n{}", "", ""},
		{"pending", message, "", "最终\n  两行"},
		{"codex", `{"type":"item.completed","item":{"type":"agent_message","text":"first"}}
` + message + `
{"type":"item.completed","item":{"type":"command_execution","text":"ignore"}}
` + done + "\n{", "completed", "最终\n  两行"},
		{"failure", message + "\n" + `{"type":"turn.failed","error":{"message":"oops"}}`, "failed", "oops"},
		{"error", `{"type":"error","message":"offline"}
{"type":"turn.failed"}`, "failed", "offline"},
		{"new turn", message + "\n" + done + "\n" + `{"type":"turn.started"}`, "", ""},
		{"claude", `{"type":"result","result":"\u001b[31mred\u001b[0m\r\nnext\u0007\u0000","is_error":false}`, "completed", "red\nnext"},
		{"claude error", `{"type":"result","is_error":true,"result":"bad"}`, "failed", "bad"},
		{"agy", `{"event":"result","result":{"status":"ok","response":"yes"}}`, "completed", "yes"},
		{"agy error", `{"event":"result","result":{"status":"SUCCESS","finished_reason":"error","error":"bad","response":"ignore"}}`, "failed", "bad"},
		{"agy empty failure", `{"event":"result","result":{"status":"FAILED"}}`, "failed", ""},
		{"outside tail", message + "\n" + strings.Repeat("x", 256<<10) + "\n" + done, "completed", ""},
		{"long line", strings.Repeat("x", 300<<10) + "\n" + message + "\n" + done, "completed", "最终\n  两行"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "raw.ndjson"), []byte(tc.raw), 0600); err != nil {
				t.Fatal(err)
			}
			if status, text := readReport(dir); status != tc.status || text != tc.text {
				t.Fatalf("got (%q, %q), want (%q, %q)", status, text, tc.status, tc.text)
			}
		})
	}
}

package snapshot

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeSessionEventsFile(t *testing.T, root, id, content string) string {
	t.Helper()
	dir := filepath.Join(root, "sessions", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	path := filepath.Join(dir, "events.ndjson")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func TestReadSessionEventsInvalidSessionID(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	sample := `{"type":"note","timestamp":"2026-01-01T00:00:00Z","payload":{"message":"secret"}}` + "\n"
	writeSessionEventsFile(t, root, "valid", sample)
	if err := os.WriteFile(filepath.Join(root, "sessions", "events.ndjson"), []byte(sample), 0o644); err != nil {
		t.Fatalf("write sentinel sessions/events.ndjson: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, "events.ndjson"), []byte(sample), 0o644); err != nil {
		t.Fatalf("write sentinel root events.ndjson: %v", err)
	}

	tests := []struct {
		name string
		id   string
	}{
		{name: "empty", id: ""},
		{name: "dot", id: "."},
		{name: "dotdot", id: ".."},
		{name: "parent traversal", id: "../valid"},
		{name: "nested path", id: "a/b"},
		{name: "absolute path", id: "/abs"},
		{name: "trailing slash", id: "valid/"},
		{name: "root", id: "/"},
		{name: "backslash", id: `a\b`},
		{name: "windows drive", id: "C:valid"},
		{name: "blank", id: "  "},
		{name: "control", id: "valid\n"},
		{name: "nul", id: "a\x00b"},
		{name: "double slash", id: "//"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			lines, err := ReadSessionEvents(root, tt.id)
			if err == nil {
				t.Fatalf("ReadSessionEvents(root, %q) = (%v, nil), want error", tt.id, lines)
			}
			if !strings.Contains(err.Error(), "invalid session ID") {
				t.Fatalf("ReadSessionEvents(root, %q) error = %q, want invalid session ID", tt.id, err.Error())
			}
			if lines != nil {
				t.Fatalf("ReadSessionEvents(root, %q) lines = %v, want nil", tt.id, lines)
			}
		})
	}
}

func TestReadSessionEventsMissingLog(t *testing.T) {
	t.Parallel()

	t.Run("missing sessions directory", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		lines, err := ReadSessionEvents(root, "missing-session")
		if err != nil {
			t.Fatalf("ReadSessionEvents returned error: %v", err)
		}
		if lines != nil {
			t.Fatalf("ReadSessionEvents returned %v, want nil", lines)
		}
	})

	t.Run("missing events file in existing session dir", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		dir := filepath.Join(root, "sessions", "sess-empty-dir")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
		lines, err := ReadSessionEvents(root, "sess-empty-dir")
		if err != nil {
			t.Fatalf("ReadSessionEvents returned error: %v", err)
		}
		if lines != nil {
			t.Fatalf("ReadSessionEvents returned %v, want nil", lines)
		}
	})

	t.Run("empty events file", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		writeSessionEventsFile(t, root, "sess-zero", "")
		lines, err := ReadSessionEvents(root, "sess-zero")
		if err != nil {
			t.Fatalf("ReadSessionEvents returned error: %v", err)
		}
		if len(lines) != 0 {
			t.Fatalf("len(lines) = %d, want 0", len(lines))
		}
	})

	t.Run("events path is directory returns error", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		dir := filepath.Join(root, "sessions", "sess-dir", "events.ndjson")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
		_, err := ReadSessionEvents(root, "sess-dir")
		if err == nil {
			t.Fatal("ReadSessionEvents returned nil error when events.ndjson is a directory")
		}
	})
}

func TestReadSessionEventsSkipsBadLines(t *testing.T) {
	t.Parallel()

	t.Run("mixed bad and valid lines", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()

		t0 := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
		t1 := t0.Add(1 * time.Second)
		t2 := t0.Add(2 * time.Second)
		t3 := t0.Add(3 * time.Second)
		t4 := t0.Add(4 * time.Second)
		t5 := t0.Add(5 * time.Second)

		rawLines := []string{
			"",
			"   \t  ",
			"{not valid json",
			`{"type":"truncated","timestamp":"2026-06-01T10:00:00Z"`,
			`null`,
			`{}`,
			`{"payload":{"tool":"bash"}}`,
			`{"type":null}`,
			`{"type":""}`,
			`{"type":" \t "}`,
			`{"type":123}`,
			`123`,
			`"just a string"`,
			`["array"]`,
			`true`,
			`{"type":"bad-ts","timestamp":"not-a-timestamp","payload":{"message":"skip me"}}`,
			fmt.Sprintf(`{"type":"info","timestamp":"%s","payload":{"message":"first msg","summary":"ignored"}}`, t0.Format(time.RFC3339)),
			`{broken middle line`,
			fmt.Sprintf(`{"type":"action","timestamp":"%s","payload":{"tool":"bash","summary":"ran tests"}}`, t1.Format(time.RFC3339)) + "\r",
			fmt.Sprintf(`{"type":"action","timestamp":"%s","payload":{"tool":"bash","action":"prompt_injected","message":"steer"}}`, t2.Format(time.RFC3339)),
			fmt.Sprintf(`{"type":"SPAWNED","timestamp":"%s","payload":{"k":"v"}}`, t3.Format(time.RFC3339)),
			fmt.Sprintf(`{"type":"raw","timestamp":"%s","payload":"plain-payload"}`, t4.Format(time.RFC3339)),
			fmt.Sprintf(`{"type":"final","timestamp":"%s","payload":{"message":"no trailing newline"}}`, t5.Format(time.RFC3339)),
		}
		// Join without trailing newline on the final line to also cover EOF without '\n'.
		writeSessionEventsFile(t, root, "sess-mixed", strings.Join(rawLines, "\n"))

		got, err := ReadSessionEvents(root, "sess-mixed")
		if err != nil {
			t.Fatalf("ReadSessionEvents returned error: %v", err)
		}

		want := []EventLine{
			{At: t0, Label: "info", Body: "first msg"},
			{At: t1, Label: "bash", Body: "ran tests"},
			{At: t2, Label: "Prompt", Body: "steer"},
			{At: t3, Label: "Spawned", Body: `{"k":"v"}`},
			{At: t4, Label: "raw", Body: `"plain-payload"`},
			{At: t5, Label: "final", Body: "no trailing newline"},
		}
		if len(got) != len(want) {
			t.Fatalf("len(got) = %d, want %d; got=%+v", len(got), len(want), got)
		}
		for i := range want {
			if !got[i].At.Equal(want[i].At) || got[i].Label != want[i].Label || got[i].Body != want[i].Body {
				t.Fatalf("line[%d] = %+v, want %+v", i, got[i], want[i])
			}
		}
	})

	t.Run("only bad lines", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		content := strings.Join([]string{
			"",
			"{bad",
			"123",
			`["x"]`,
			`{"type":"x","timestamp":"bad"}`,
		}, "\n") + "\n"
		writeSessionEventsFile(t, root, "sess-all-bad", content)

		got, err := ReadSessionEvents(root, "sess-all-bad")
		if err != nil {
			t.Fatalf("ReadSessionEvents returned error: %v", err)
		}
		if len(got) != 0 {
			t.Fatalf("len(got) = %d, want 0; got=%+v", len(got), got)
		}
	})
}

func TestReadSessionEventsLast500Order(t *testing.T) {
	t.Parallel()

	base := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	t.Run("exact 500 events preserved in order", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		var sb strings.Builder
		for i := 0; i < 500; i++ {
			ts := base.Add(time.Duration(i) * time.Second).Format(time.RFC3339)
			fmt.Fprintf(&sb, `{"type":"step","timestamp":"%s","payload":{"message":"event-%03d"}}`+"\n", ts, i)
		}
		writeSessionEventsFile(t, root, "sess-500", sb.String())

		got, err := ReadSessionEvents(root, "sess-500")
		if err != nil {
			t.Fatalf("ReadSessionEvents returned error: %v", err)
		}
		if len(got) != 500 {
			t.Fatalf("len(got) = %d, want 500", len(got))
		}
		for i, ev := range got {
			wantAt := base.Add(time.Duration(i) * time.Second)
			wantBody := fmt.Sprintf("event-%03d", i)
			if !ev.At.Equal(wantAt) || ev.Label != "step" || ev.Body != wantBody {
				t.Fatalf("got[%d] = (%v, %q, %q), want (%v, %q, %q)", i, ev.At, ev.Label, ev.Body, wantAt, "step", wantBody)
			}
		}
	})

	t.Run("more than 500 events keeps latest 500 in chronological order", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		const total = 550
		var sb strings.Builder
		for i := 0; i < total; i++ {
			if i%25 == 0 {
				sb.WriteString("{corrupt-line\n")
			}
			ts := base.Add(time.Duration(i) * time.Second).Format(time.RFC3339)
			fmt.Fprintf(&sb, `{"type":"step","timestamp":"%s","payload":{"message":"event-%03d"}}`+"\n", ts, i)
		}
		writeSessionEventsFile(t, root, "sess-550", sb.String())

		got, err := ReadSessionEvents(root, "sess-550")
		if err != nil {
			t.Fatalf("ReadSessionEvents returned error: %v", err)
		}
		if len(got) != 500 {
			t.Fatalf("len(got) = %d, want 500", len(got))
		}
		for i, ev := range got {
			idx := total - 500 + i
			wantAt := base.Add(time.Duration(idx) * time.Second)
			wantBody := fmt.Sprintf("event-%03d", idx)
			if !ev.At.Equal(wantAt) || ev.Label != "step" || ev.Body != wantBody {
				t.Fatalf("got[%d] = (%v, %q, %q), want (%v, %q, %q)", i, ev.At, ev.Label, ev.Body, wantAt, "step", wantBody)
			}
		}
	})

	t.Run("file larger than 1MiB tail limit keeps latest 500 in order", func(t *testing.T) {
		t.Parallel()
		root := t.TempDir()
		var sb strings.Builder
		pad := strings.Repeat("p", 6000)
		for i := 0; i < 200; i++ {
			ts := base.Add(time.Duration(i) * time.Second).Format(time.RFC3339)
			fmt.Fprintf(&sb, `{"type":"old","timestamp":"%s","payload":{"message":"%s"}}`+"\n", ts, pad)
		}
		const recentCount = 520
		recentBase := base.Add(1000 * time.Second)
		for i := 0; i < recentCount; i++ {
			ts := recentBase.Add(time.Duration(i) * time.Second).Format(time.RFC3339)
			fmt.Fprintf(&sb, `{"type":"recent","timestamp":"%s","payload":{"message":"recent-%03d"}}`+"\n", ts, i)
		}
		path := writeSessionEventsFile(t, root, "sess-large", sb.String())
		st, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat %s: %v", path, err)
		}
		if st.Size() <= 1<<20 {
			t.Fatalf("fixture size = %d, want > %d", st.Size(), 1<<20)
		}

		got, err := ReadSessionEvents(root, "sess-large")
		if err != nil {
			t.Fatalf("ReadSessionEvents returned error: %v", err)
		}
		if len(got) != 500 {
			t.Fatalf("len(got) = %d, want 500", len(got))
		}
		for i, ev := range got {
			idx := recentCount - 500 + i
			wantAt := recentBase.Add(time.Duration(idx) * time.Second)
			wantBody := fmt.Sprintf("recent-%03d", idx)
			if !ev.At.Equal(wantAt) || ev.Label != "recent" || ev.Body != wantBody {
				t.Fatalf("got[%d] = (%v, %q, %q), want (%v, %q, %q)", i, ev.At, ev.Label, ev.Body, wantAt, "recent", wantBody)
			}
		}
	})
}

func TestReadSessionEventsRejectsEscapingLinks(t *testing.T) {
	t.Run("sibling session", func(t *testing.T) {
		root := t.TempDir()
		writeSessionEventsFile(t, root, "other", `{"type":"secret"}`)
		if err := os.Symlink("other", filepath.Join(root, "sessions", "session")); err != nil {
			t.Fatal(err)
		}
		if got, err := ReadSessionEvents(root, "session"); err == nil || got != nil {
			t.Fatalf("got (%v, %v), want nil and error", got, err)
		}
	})

	for _, name := range []string{"sessions", "session", "events.ndjson"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			outside := writeSessionEventsFile(t, t.TempDir(), "session", `{"type":"secret"}`)
			link := filepath.Join(root, "sessions", "session", "events.ndjson")
			for filepath.Base(link) != name {
				link, outside = filepath.Dir(link), filepath.Dir(outside)
			}
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, link); err != nil {
				t.Fatal(err)
			}
			if got, err := ReadSessionEvents(root, "session"); err == nil || got != nil {
				t.Fatalf("got (%v, %v), want nil and error", got, err)
			}
		})
	}
}

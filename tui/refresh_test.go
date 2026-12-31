package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJournalReplacedAndTruncated(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sessions", "s")
	if err := os.MkdirAll(sub, 0700); err != nil {
		t.Fatal(err)
	}
	put := func(p, body string) {
		t.Helper()
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(filepath.Join(sub, "spawn.json"), `{"title":"task"}`)
	path := filepath.Join(dir, "loop-events.ndjson")
	line := `{"type":"stage.completed","payload":{"session_id":"s","order_id":"first"}}` + "\n"
	put(path, line)
	a := loadArchive(dir, archive{}, Snapshot{})
	b := loadArchive(dir, a, Snapshot{})
	if b.Index["s"].Order != "first" || b.events.file != a.events.file {
		t.Fatal("no index reuse")
	}
	put(path+".new", strings.Replace(line, "first", "other", 1))
	stamp := a.events.file.ModTime()
	if err := os.Chtimes(path+".new", stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".new", path); err != nil {
		t.Fatal(err)
	}
	c := loadArchive(dir, b, Snapshot{})
	if c.Index["s"].Order != "other" {
		t.Fatal("missed log rotation")
	}
	put(path, line+`{"type":"stage.failed","payload":{"session_id":"s","reason":"rejected by user"}}`)
	d := loadArchive(dir, c, Snapshot{})
	if d.Index["s"].Decision != "rejected" {
		t.Fatal("missing review result")
	}
	put(path, "")
	e := loadArchive(dir, d, Snapshot{})
	if e.Index["s"].Order != "s" || e.Index["s"].Decision != "" {
		t.Fatal("stale review after truncate")
	}
}
func TestAnimationOnlyWhenVisible(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.width, w.height = 105, 32
	if w.Init() != nil {
		t.Fatal("idle timer")
	}
	w.snapshot.Active = []Session{{ID: "a", Status: "running"}}
	press12(&w, "2")
	if w.animationPending {
		t.Fatal("offscreen timer")
	}
	press12(&w, "3")
	if !w.animationPending {
		t.Fatal("graph timer not started")
	}
	press12(&w, "?")
	v, c := w.Update(shimmerMsg{})
	if v.(Workspace).animationPending || c != nil {
		t.Fatal("timer continued behind help")
	}
}
func TestLogReadingPosition(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.width, w.height = 100, 23
	w.snapshot.Active = []Session{{ID: "a", Title: "agent", Status: "running"}}
	lines := []EventLine{}
	for i := 0; i < 80; i++ {
		lines = append(lines, EventLine{At: time.Unix(10, 0), Body: fmt.Sprintf("log-row-%d", i)})
	}
	w.snapshot.EventsBySession = map[string][]EventLine{"a": lines}
	w.rebuild()
	press12(&w, "l")
	if !strings.Contains(w.screen(), "log-row-79") {
		t.Fatal("not following")
	}
	press12(&w, "f")
	s := w.snapshot
	s.EventsBySession = map[string][]EventLine{"a": {{Body: "newest"}}}
	v, _ := w.Update(snapshotMsg{snapshot: s})
	w = v.(Workspace)
	if !strings.Contains(w.screen(), "log-row-79") || strings.Contains(w.screen(), "newest") {
		t.Fatal("lost reading position")
	}
	press12(&w, "f")
	if !strings.Contains(w.screen(), "newest") {
		t.Fatal("did not resume")
	}
}

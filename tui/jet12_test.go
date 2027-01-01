package tui

import (
	"charm.land/bubbletea/v2"
	"lazynoodle/loop"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func press12(w *Workspace, s string) {
	for _, r := range s {
		v, _ := w.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		*w = v.(Workspace)
	}
}
func TestFilteredApproval(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.width, w.height = 97, 28
	a, b := loop.PendingReviewItem{OrderID: "one", Title: "first"}, loop.PendingReviewItem{OrderID: "two", Title: "第二"}
	w.snapshot.PendingReviews = []loop.PendingReviewItem{a, b}
	w.reviewsTab.SetPendingReviews(w.snapshot.PendingReviews)
	press12(&w, "5/第二")
	v, _ := w.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	w = v.(Workspace)
	if len(w.rows) != 1 || w.rows[0].review != 1 {
		t.Fatal(w.rows)
	}
	press12(&w, "m")
	if w.review.OrderID != "two" || !strings.Contains(w.screen(), "确认合并") {
		t.Fatal(w.screen())
	}
	s := w.snapshot
	s.PendingReviews = []loop.PendingReviewItem{a}
	v, _ = w.Update(snapshotMsg{snapshot: s})
	w = v.(Workspace)
	if w.review.OrderID != "two" {
		t.Fatal("target changed")
	}
	v, _ = w.Update(tea.KeyPressMsg{Code: tea.KeyEsc})
	w = v.(Workspace)
	press12(&w, "]mx")
	if w.confirm != "" {
		t.Fatal("historic action")
	}
}
func TestAgentAndViews(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.width, w.height = 97, 28
	w.snapshot.Active = []Session{{ID: "a", Title: "检测", Provider: "codex", WorktreeName: "job", CurrentAction: "go test", ContextWindowUsagePct: .31, Status: "running"}}
	w.snapshot.Trees = []gitTree{{Name: "job", Path: "/path/job"}}
	press12(&w, "2]")
	for _, want := range []string{"codex", "31%", "go test", "工作树 · job"} {
		if !strings.Contains(w.screen(), want) {
			t.Fatal(w.screen())
		}
	}
	press12(&w, "]")
	if w.rows[0].path != "/path/job" {
		t.Fatal(w.rows)
	}
	press12(&w, string(rune(96)))
	if !strings.Contains(w.screen(), "发送指令") || strings.Contains(w.View().Content, "Feed") {
		t.Fatal(w.screen())
	}
}
func TestArchiveDecisions(t *testing.T) {
	dir := t.TempDir()
	for _, id := range []string{"a", "b", "c"} {
		base := filepath.Join(dir, "sessions", id)
		if err := os.MkdirAll(base, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(base, "spawn.json"), []byte(`{"worktree_path":"/tmp/`+id+`-0-execute"}`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	raw := `{"type":"worktree.merged","payload":{"worktree_name":"a-0-execute"}}
{"type":"stage.failed","payload":{"session_id":"b","reason":"rejected by user"}}
{"type":"stage.completed","payload":{"session_id":"c","order_id":"c"}}`
	if err := os.WriteFile(filepath.Join(dir, "loop-events.ndjson"), []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	a := loadArchive(dir, archive{}, Snapshot{})
	if a.Index["a"].Decision != "merged" || a.Index["b"].Decision != "rejected" || a.Index["c"].Decision != "" {
		t.Fatal(a)
	}
}

func TestPreferences(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.Mkdir(filepath.Join(dir, "lazynoodle"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "lazynoodle", "tui.toml")
	saved, width, oldTheme, oldBlue, oldSelect := bindings, sidebarPercent, theme, blue, selectedRow
	defer func() {
		bindings, sidebarPercent, theme, blue, selectedRow = saved, width, oldTheme, oldBlue, oldSelect
	}()
	if err := os.WriteFile(file, []byte("sidebar_percent=40\n[theme]\nfocus='#bbff99'\n[keys]\nnew='a'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := LoadPreferences(); err != nil || sidebarPercent != 40 || shortcut("a") != "n" {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("[keys]\nnew='m'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if LoadPreferences() == nil {
		t.Fatal("review key overridden")
	}
}

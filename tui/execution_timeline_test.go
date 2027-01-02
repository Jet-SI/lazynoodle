package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestExecutionArchive(t *testing.T) {
	dir := t.TempDir()
	write := func(name, data string) {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("sessions/run/spawn.json", `{"provider":"codex","created_at":"2026-12-31T23:59:00Z","title":"Build","prompt":"SECRET"}`)
	w := NewWorkspace(Options{})
	w.snapshot.Active = []Session{{ID: "run", Provider: "codex", Status: "running"}}
	refresh := func() { w.snapshot.History = loadArchive(dir, w.snapshot.History, w.snapshot); w.observeActivity() }
	refresh()
	if e := w.executionEvents(); len(e) != 1 || e[0].at.Minute() != 59 || e[0].change != tr("启动 · 执行中", "Started · Active") {
		t.Fatal(e)
	}
	w.snapshot.Active = nil
	refresh()
	if e := w.executionEvents(); len(e) != 1 || e[0].change != tr("启动", "Started") {
		t.Fatal("inferred success", e)
	}
	for _, tc := range []struct{ kind, reason, at, label string }{
		{"stage.completed", "", "2027-01-01T00:00:03Z", tr("阶段完成", "Stage completed")},
		{"stage.failed", "rejected by user", "2027-01-01T00:00:03Z", tr("已拒绝", "Rejected")},
		{"stage.failed", "merge failed: SECRET", "2027-01-01T00:00:03Z", tr("合并失败", "Merge failed")},
		{"stage.failed", "changes requested: SECRET", "2027-01-01T00:00:03Z", tr("要求返工", "Changes requested")},
		{"stage.failed", "interrupted", "2027-01-01T00:00:03Z", tr("阶段失败", "Stage failed")},
		{"stage.failed", "timeout", "bad", ""},
		{"stage.completed", "", "2026-12-30T00:00:00Z", ""},
	} {
		write("loop-events.ndjson", `{"type":"`+tc.kind+`","at":"`+tc.at+`","payload":{"order_id":"one","session_id":"run","stage_index":0,"reason":"`+tc.reason+`"}}`)
		refresh()
		if w.snapshot.History.events.terminal["one"].session != "run" {
			t.Fatal("lost terminal evidence")
		}
		e := w.executionEvents()
		if tc.label == "" {
			if len(e) != 1 {
				t.Fatal(e)
			}
			continue
		}
		if len(e) != 2 || e[0].change != tc.label+" · 1m 03s" || strings.Contains(strings.Join(w.executionLines(80), ""), "SECRET") {
			t.Fatal(e)
		}
	}
}

func TestExecutionChanges(t *testing.T) {
	w := NewTeamDemo().board
	now := time.Now()
	n := len(w.execution.changes)
	w.observeExecution(now)
	if n < 2 || len(w.execution.changes) != n {
		t.Fatal("wait/review duplication", w.execution.changes)
	}
	x := &w.team.Steps[3]
	x.Work.Agent = "agy"
	w.observeExecution(now)
	if !strings.Contains(w.execution.changes[0].change, "codex → agy") {
		t.Fatal(w.execution.changes)
	}
	x.Work.ID += "-retry"
	x.Work.Sent = true
	w.observeExecution(now.Add(time.Second))
	if !strings.Contains(w.execution.changes[0].change, tr("重试", "Retry")) {
		t.Fatal(w.execution.changes)
	}
	x.Work.Sent = false
	for i := range 80 {
		w.team.Paused = !w.team.Paused
		w.observeExecution(now.Add(time.Duration(i+2) * time.Second))
	}
	if len(w.execution.changes) != 64 {
		t.Fatal(len(w.execution.changes))
	}
}

func TestExecutionNavigation(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		for _, width := range []int{28, 34, 40, 68, 120} {
			w := NewTeamDemo().board
			w.width, w.height = width, 10
			w.graphKey("a")
			tap := func() { w.activityInput(tea.MouseClickMsg{Button: tea.MouseLeft, Y: 0}) }
			tap()
			tap()
			if !w.executionOpen || w.timelineOpen {
				t.Fatal("title toggle")
			}
			for _, l := range strings.Split(w.activityScreen(), "\n") {
				if ansi.StringWidth(l) > width {
					t.Fatal(width, l)
				}
			}
			w.activityInput(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
			if w.activityOffset == 0 {
				t.Fatal("no scroll")
			}
			tap()
			if w.timelineOpen || w.executionOpen || w.activityOffset != 0 {
				t.Fatal("reset")
			}
			w.activityInput(tea.KeyPressMsg{Code: 'e', Text: "e"})
			if !w.executionOpen {
				t.Fatal("shortcut")
			}
			w.activityInput(tea.KeyPressMsg{Code: tea.KeyEsc})
			if w.showActivity {
				t.Fatal("close")
			}
		}
	}
}

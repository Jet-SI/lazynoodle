package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestIssueViewNoReplay(t *testing.T) {
	old := providers
	defer func() { providers = old }()
	providers = []string{"claude", "codex"}
	w := NewWorkspace(Options{})
	w.width, w.height = 45, 14
	w.available = map[string]bool{"codex": true, "claude": true}
	w.snapshot.History.Records = []record{{ID: "session", Order: "execute-10", State: "completed", Title: "历史任务", Agent: "claude", Body: "写入权限被拒绝\n" + strings.Repeat("secret\n", 40) + "last"}}
	w.monitor = &monitor{}
	if len(w.incidents()) != 0 {
		t.Fatal("archive became live alert")
	}
	for _, k := range []string{"h", "j", "enter", "G"} {
		if w.monitorKey(k) != nil {
			t.Fatal("unexpected dispatch")
		}
		for _, line := range strings.Split(w.screen(), "\n") {
			if ansi.StringWidth(line) > w.width {
				t.Fatalf("overflow: %q", line)
			}
		}
	}
	if w.monitor.detail == nil || !strings.Contains(w.screen(), "last") {
		t.Fatal(w.screen())
	}
	w.snapshot.History.Records = nil
	if w.monitorKey("n") != nil || w.monitor != nil || !w.taskEditor.open || w.taskEditor.prompt != "" || w.taskEditor.provider != 1 || !w.taskEditor.manual {
		t.Fatal("report must open a blank, unsent draft")
	}
}
func TestIssueViewBack(t *testing.T) {
	w := NewWorkspace(Options{})
	w.monitor = &monitor{}
	for _, k := range []string{"h", "enter", "n", "esc"} {
		w.monitorKey(k)
	}
	if w.monitor == nil || w.monitor.history || w.taskEditor.open {
		t.Fatal("empty state")
	}
	w.monitorKey("esc")
	if w.monitor != nil {
		t.Fatal("monitor remained open")
	}
}

func TestHistoricalIssuesExcludeLiveHandoff(t *testing.T) {
	s := failedFixture()
	original := record{ID: "s1", Order: "execute-42", State: "failed", Agent: "claude"}
	older := record{ID: "earlier", Order: "execute-42", State: "failed", Agent: "agy"}
	s.History.Records = []record{original, older}
	rows := historicalIssues(s)
	if len(rows) != 1 || rows[0].ID != "earlier" {
		t.Fatal("exclude only the session eligible for live takeover", rows)
	}
	s.Orders = nil
	if len(historicalIssues(s)) != 2 {
		t.Fatal("session missing after queue removal")
	}
}

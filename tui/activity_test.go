package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/snapshot"
)

func TestActivityFlow(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		d := NewTeamDemo()
		w := d.board
		w.width, w.height = 120, 35
		selected := w.rows[w.pos].key
		send := func(msg tea.Msg) { next, _ := w.Update(msg); w = next.(Workspace) }
		send(tea.KeyPressMsg{Code: 'a', Text: "a"})
		content := ansi.Strip(w.screen())
		for _, want := range []string{"api/search.go", tr("测试进度", "Tests"), "8/12", tr("等待依赖", "Waiting on") + " #1, #2, #3", tr("没有新输出", "No new output")} {
			if !strings.Contains(content, want) {
				t.Fatal(want, content)
			}
		}
		for _, sz := range [][2]int{{28, 10}, {45, 36}, {80, 22}, {130, 42}} {
			w.width, w.height = sz[0], sz[1]
			lines := strings.Split(w.screen(), "\n")
			if len(lines) != w.height {
				t.Fatal(sz, len(lines))
			}
			for _, l := range lines {
				if ansi.StringWidth(l) > w.width {
					t.Fatal(sz, l)
				}
			}
		}
		w.width, w.height = 32, 11
		send(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
		if w.activityOffset == 0 {
			t.Fatal("no scrolling")
		}
		send(tea.KeyPressMsg{Code: tea.KeyEsc})
		if w.showActivity || w.rows[w.pos].key != selected {
			t.Fatal("lost graph selection")
		}
	}
}

func TestActivityWaitAndReview(t *testing.T) {
	w := NewTeamDemo().board
	team := w.team
	last := func() string { rows := w.dependencyRows(team); return rows[len(rows)-1].why() }
	for i := range team.Steps[:3] {
		team.Steps[i].Work.Done = true
	}
	team.Steps[1].Review = job{Sent: true, ID: "rev"}
	if got := last(); !strings.Contains(got, "#2"+tr(" 审核", " review")) || strings.Contains(got, "#1") {
		t.Fatal(got)
	}
	team.Steps[1].Review.Done = true
	if got := last(); got != tr("等待调度", "Awaiting dispatch") {
		t.Fatal(got)
	}
	team.Paused = true
	if got := last(); got != tr("调度已暂停", "Scheduling paused") {
		t.Fatal(got)
	}
	for state, want := range map[string]string{"review": tr("等待审核", "Awaiting review"), "failed": tr("执行失败", "Execution failed")} {
		if got := entry(record{State: state}).why(); got != want {
			t.Fatal(got)
		}
	}
}

func TestActivityEvents(t *testing.T) {
	var s Snapshot
	now := time.Now()
	s.EventsBySession = map[string][]EventLine{"x": {{Label: "Prompt", Body: "hidden"}, {Label: "Bash", Body: "go test", At: now}, {Label: "Edit", Body: "{\"secret\":true}"}, {Label: "Think", Body: "hidden"}}}
	s.FeedEvents = []snapshot.FeedEvent{{SessionID: "x", Label: "Bash", Body: "go test", At: now}, {SessionID: "x", Label: "test_result", Body: "2 failed", At: now.Add(time.Second)}, {SessionID: "y", Label: "Read", Body: "hidden"}}
	got := recentActivity(s, "x")
	if len(got) != 3 || got[0].Body != "2 failed" || got[1].Body != "go test" || got[2].Body != "" {
		t.Fatal(got)
	}
}

func TestTeamDemoReadOnlyActivity(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("PATH", "")
	d := NewTeamDemo()
	for _, code := range []rune{'a', 'n', 'm', 'd', tea.KeyEsc, tea.KeyF8, tea.KeyEsc, '5', 'd'} {
		next, cmd := d.Update(tea.KeyPressMsg{Code: code})
		if cmd != nil {
			t.Fatal("unexpected command")
		}
		d = next.(Demo)
		if code == 'a' && !d.board.showActivity {
			t.Fatal("missing activity")
		}
	}
	if !strings.Contains(d.View().Content, "README.md") {
		t.Fatal("missing diff")
	}
	if files, _ := os.ReadDir("."); len(files) > 0 {
		t.Fatal(files)
	}
}

func TestLocalActivityTail(t *testing.T) {
	dir := t.TempDir()
	session := filepath.Join(dir, "sessions", "x")
	if err := os.MkdirAll(session, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(session, "events.ndjson"), []byte("{\"type\":\"test_progress\",\"payload\":{\"message\":\"7/9\"}}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	var s Snapshot
	s.Active = []Session{{ID: "x"}, {ID: "missing"}}
	s.supplementActivity(dir)
	if got := recentActivity(s, "x"); len(got) != 1 || got[0].Body != "7/9" || len(s.EventsBySession) > 0 {
		t.Fatal(got)
	}
}

func TestDemoRecovery(t *testing.T) {
	d := NewTeamDemo()
	for _, level := range []int{0, quiet} {
		next, cmd := d.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
		d = next.(Demo)
		if cmd != nil || d.board.rows[1].alert.level != level || d.board.rows[4].reason == "" {
			t.Fatal("wrong recovery or dispatch")
		}
	}
}

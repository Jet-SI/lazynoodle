package tui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchiveAfterRestart(t *testing.T) {
	dir := t.TempDir()
	put := func(path, data string) {
		path = filepath.Join(dir, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("sessions/a/spawn.json", `{"title":"审查 AI","provider":"codex","created_at":"2026-12-31T09:01:00Z"}`)
	put("sessions/a/raw.ndjson", `{"type":"item.completed","item":{"type":"agent_message","text":"result 53/53"}}
{"type":"turn.completed"}`)
	put("sessions/b/spawn.json", `{"title":"审查 AI","provider":"codex","created_at":"2026-12-31T09:02:00Z"}`)
	put("sessions/b/raw.ndjson", `{"type":"turn.failed","error":{"message":"bad model"}}`)
	put("loop-events.ndjson", `{"type":"stage.completed","payload":{"order_id":"job","stage_index":0,"session_id":"a","task_key":"execute"}}
{"type":"stage.completed","payload":{"order_id":"job","stage_index":1,"session_id":"b","task_key":"review"}}`)
	var s Snapshot
	s.History = loadArchive(dir, archive{}, s)
	rows := rowsFor(s, 1)
	if len(rows) != 4 || rows[1].State != "failed" || rows[2].Step != "execute" || rows[3].State != "failed" || rows[3].prefix != "   └─ " {
		t.Fatalf("%+v", rows)
	}
	if rowsFor(s, 3)[1].Body != "result 53/53" {
		t.Fatal("missing report")
	}
	w := NewWorkspace(Options{RuntimeDir: dir})
	w.snapshot = s
	w.rebuild()
	for _, width := range []int{42, 65, 84, 86, 110, 166} {
		w.width = width
		w.height = 22
		for _, key := range []rune("12345") {
			m, _ := w.Update(tea.KeyPressMsg{Code: key, Text: string(key)})
			w = m.(Workspace)
			lines := strings.Split(w.screen(), "\n")
			if len(lines) != 22 {
				t.Fatal(len(lines))
			}
			for _, line := range lines {
				if lipgloss.Width(line) != width {
					t.Fatalf("width %d %q", width, line)
				}
			}
		}
	}
	press12(&w, "3")
	if !strings.Contains(w.screen(), "bad model") {
		t.Fatal(w.screen())
	}
}
func TestBoardStagesAndReview(t *testing.T) {
	var s Snapshot
	s.Orders = []snapshot.Order{{ID: "x", Title: "one", Stages: []snapshot.Stage{{TaskKey: "plan", Status: "completed"}, {TaskKey: "execute", Provider: "codex", Status: "active"}}}}
	s.PendingReviews = []loop.PendingReviewItem{{OrderID: "x", StageIndex: 1, Title: "one", Provider: "codex"}}
	if a := rowsFor(s, 1); len(a) != 4 || a[3].State != "review" {
		t.Fatalf("%+v", a)
	}
	if len(rowsFor(s, 0)) != 1 || len(rowsFor(s, 2)) != 1 {
		t.Fatal("duplicate review")
	}
}

func TestDashboardInteraction(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.width, w.height = 97, 28
	w.snapshot.History.Records = []record{{ID: "a", Title: "first"}, {ID: "b", Title: "second", Body: strings.Repeat("中文\n", 90)}}
	w.rebuild()
	send := func(m tea.Msg) { v, _ := w.Update(m); w = v.(Workspace) }
	key := func(r rune) { send(tea.KeyPressMsg{Code: r, Text: string(r)}) }
	parts := w.panes()
	if len(parts) != 3 || parts[2].h != 3 {
		t.Fatal(parts)
	}
	key('3')
	send(tea.MouseClickMsg{X: 2, Y: w.navHeight() + 2, Button: tea.MouseLeft})
	if w.page != 3 || w.pos != 1 {
		t.Fatal("history click")
	}
	send(tea.MouseWheelMsg{X: 70, Y: 8, Button: tea.MouseWheelDown})
	if !w.focus || w.scroll != 3 {
		t.Fatal("scroll")
	}
	key('+')
	if strings.Contains(w.screen(), "项目状态") || !w.zoom {
		t.Fatal("zoom")
	}
	key('2')
	key('3')
	if w.pos != 1 || w.zoom || w.focus {
		t.Fatal("lost cursor")
	}
	key('?')
	if !strings.Contains(w.screen(), "快捷键") {
		t.Fatal("help")
	}
	send(tea.KeyPressMsg{Code: tea.KeyEsc})
	for _, h := range []int{10, 15, 16, 24, 48} {
		w.height = h
		for _, width := range []int{34, 67, 68, 97, 128} {
			w.width = width
			for _, r := range "123450" {
				key(r)
				lines := strings.Split(w.screen(), "\n")
				if len(lines) != h {
					t.Fatal(h, len(lines))
				}
				for _, s := range lines {
					if lipgloss.Width(s) != width {
						t.Fatalf("%dx%d %q", width, h, s)
					}
				}
			}
		}
	}
}

func TestNewTaskStaysOnDashboard(t *testing.T) {
	for _, size := range [][2]int{{97, 28}, {68, 16}, {64, 18}, {34, 10}} {
		w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
		w.width, w.height = size[0], size[1]
		w.switchTo(3)
		send := func(msg tea.Msg) { v, _ := w.Update(msg); w = v.(Workspace) }
		send(tea.KeyPressMsg{Code: 'n', Text: "n"})
		send(tea.KeyPressMsg{Code: tea.KeyEnter})
		check := func() {
			s := w.View().Content
			if !strings.Contains(s, "新建任务") || strings.Contains(s, "Feed") || strings.Contains(s, "Reviews") || w.width >= 68 && !strings.Contains(s, "实验室") {
				t.Fatal("editor replaced dashboard", s)
			}
			rows := strings.Split(s, "\n")
			if len(rows) != w.height {
				t.Fatal(len(rows))
			}
			for _, v := range rows {
				if lipgloss.Width(v) != w.width {
					t.Fatalf("width %d: %q", w.width, v)
				}
			}
		}
		check()
		send(tea.PasteMsg{Content: strings.Repeat("检查中文输入\n", 40) + "保留末行"})
		check()
		if !strings.Contains(w.View().Content, "保留末行") {
			t.Fatal("lost input tail")
		}
		send(tea.KeyPressMsg{Code: tea.KeyTab})
		check()
		send(tea.KeyPressMsg{Code: tea.KeyEsc})
		if w.taskEditor.open || w.page != 3 || w.focus {
			t.Fatal("wrong pane after cancel")
		}
	}
}

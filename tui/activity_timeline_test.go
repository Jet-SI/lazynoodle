package tui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/snapshot"
)

func TestActivityRefreshIntegration(t *testing.T) {
	t.Setenv("LAZYNOODLE_NOTIFY", "")
	dir := filepath.Join(t.TempDir(), ".noodle")
	if err := os.MkdirAll(filepath.Join(dir, "sessions", "api"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "noodle.lock"), []byte("41"), 0600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	responses := make(chan snapshot.Snapshot, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/api/snapshot" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(400)
			return
		}
		select {
		case s := <-responses:
			json.NewEncoder(w).Encode(s)
		default:
			w.WriteHeader(500)
		}
	}))
	defer server.Close()
	client := &Client{dir, "41", server.URL, server.Client(), jetReview}
	w := NewWorkspace(Options{Client: client, RuntimeDir: dir, Now: func() time.Time { return now }})
	w.width, w.height = 92, 28
	w.ShowWorkflow()
	send := func(msg tea.Msg) tea.Cmd { next, cmd := w.Update(msg); w = next.(Workspace); return cmd }
	key := func(r rune) { send(tea.KeyPressMsg{Code: r, Text: string(r)}) }
	key('a')
	if !w.showActivity {
		t.Fatal("no activity screen")
	}
	refresh := func(idle int64, health string) {
		now = now.Add(time.Second)
		responses <- snapshot.Snapshot{UpdatedAt: now, Active: []Session{{ID: "runner", Provider: "codex", Status: "running", Health: health, IdleSeconds: idle}, {ID: "api", Provider: "claude", Status: "running"}}, EventsBySession: map[string][]EventLine{"runner": {{Label: "Edit", Body: "client.go", At: now.Add(-10 * time.Second)}}}}
		cmd := send(tickMsg(now))
		if cmd == nil {
			t.Fatal("no refresh")
		}
		send(cmd())
		if w.err != nil {
			t.Fatal(w.err)
		}
	}
	refresh(122, "green")
	if w.newAlerts() != 0 {
		t.Fatal("alerted on attach")
	}
	data, _ := json.Marshal(map[string]any{"timestamp": now.Add(-time.Second), "type": "action", "payload": map[string]string{"tool": "Bash", "message": "go test ./api"}})
	if err := os.WriteFile(filepath.Join(dir, "sessions", "api", "events.ndjson"), data, 0600); err != nil {
		t.Fatal(err)
	}
	refresh(123, "red")
	if w.newAlerts() != 1 || w.newAlerts() != 0 {
		t.Fatal("escalation not deduplicated")
	}
	key('t')
	refresh(1, "green")
	if w.newAlerts() != 0 {
		t.Fatal("alerted on recovery")
	}
	screen := ansi.Strip(w.screen())
	previous := -1
	for _, want := range []string{tr("告警解除", "Alert cleared"), tr("健康状态为红色", "Health is red"), "go test ./api", "client.go"} {
		index := strings.Index(screen, want)
		if index <= previous {
			t.Fatal(want, screen)
		}
		previous = index
	}
	key('t')
	if strings.Contains(w.screen(), tr("健康状态为红色", "Health is red")) {
		t.Fatal("stale alert")
	}
}

func TestTimelineBoundAndDemo(t *testing.T) {
	d := NewTeamDemo()
	for range 70 {
		m, cmd := d.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
		if cmd != nil {
			t.Fatal("unexpected demo command")
		}
		d = m.(Demo)
	}
	if len(d.board.historyActivity.changes) != 64 {
		t.Fatal("unbounded history")
	}
	for _, r := range "at" {
		next, _ := d.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		d = next.(Demo)
	}
	for _, width := range []int{28, 38, 48, 92} {
		d.board.width = width
		screen := d.View().Content
		if !strings.Contains(screen, tr("时间线", "Timeline")) {
			t.Fatal(screen)
		}
		for _, line := range strings.Split(screen, "\n") {
			if ansi.StringWidth(line) > width {
				t.Fatal(width, line)
			}
		}
	}
}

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
	"lazynoodle/loop"
)

func nodePress(w *Workspace, keys ...string) tea.Cmd {
	var cmd tea.Cmd
	for _, key := range keys {
		k := tea.KeyPressMsg{Text: key, Code: []rune(key)[0]}
		switch key {
		case "enter":
			k = tea.KeyPressMsg{Code: tea.KeyEnter}
		case "esc":
			k = tea.KeyPressMsg{Code: tea.KeyEsc}
		}
		next, c := w.Update(k)
		*w = next.(Workspace)
		cmd = c
	}
	return cmd
}

func TestNodeInstruction(t *testing.T) {
	t.Setenv("LAZYNOODLE_MOTION", "off")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "noodle.lock"), []byte("41"), 0600); err != nil {
		t.Fatal(err)
	}
	submitted := make(chan loop.ControlCommand, 2)
	responses := make(chan []Session, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case "GET":
			select {
			case active := <-responses:
				json.NewEncoder(w).Encode(snapshot.Snapshot{UpdatedAt: time.Now(), Active: active, Mode: "supervised"})
			default:
				w.WriteHeader(400)
			}
		case "POST":
			var c loop.ControlCommand
			if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
				t.Error(err)
			}
			submitted <- c
			json.NewEncoder(w).Encode(loop.ControlAck{ID: c.ID, Status: "ok"})
		}
	}))
	defer srv.Close()
	w := NewTeamDemo().board
	w.client = &Client{dir, "41", srv.URL, srv.Client(), jetReview}
	for _, gone := range []bool{true, false} {
		w.choose(1)
		nodePress(&w, "i", "s")
		if w.controlNode == nil || w.controlNode.mode != "steer" {
			t.Fatal("not steering")
		}
		w.choose(2)
		next, _ := w.Update(tea.PasteMsg{Content: "@schedule 只补测试"})
		w = next.(Workspace)
		cmd := nodePress(&w, "enter")
		if cmd == nil {
			t.Fatal("no command")
		}
		if gone {
			responses <- nil
		} else {
			responses <- w.snapshot.Active
		}
		result := cmd().(controlResultMsg)
		if gone {
			if result.err == nil || len(submitted) > 0 {
				t.Fatal("stale session received command")
			}
		} else {
			if result.err != nil || len(submitted) != 1 {
				t.Fatal(result.err)
			}
			got := <-submitted
			if got.Target != "stream" || got.Prompt != "@schedule 只补测试" || got.Action != "steer" {
				t.Fatal(got)
			}
		}
	}
}

func TestNodeControlsSizeAndCancel(t *testing.T) {
	t.Setenv("LAZYNOODLE_MOTION", "off")
	defer SetEnglish(english)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		w := NewTeamDemo().board
		w.client = &Client{pid: "41", review: jetReview}
		w.team.Scheduler = "41"
		nodePress(&w, "i", "s", "q", "n", "2")
		if w.controlNode == nil || w.controlNode.input != "qn2" || w.page != 1 {
			t.Fatal("input leaked")
		}
		for _, sz := range [][2]int{{28, 10}, {45, 20}, {135, 33}} {
			w.width, w.height = sz[0], sz[1]
			lines := strings.Split(w.screen(), "\n")
			if len(lines) != w.height {
				t.Fatal(sz, len(lines))
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > w.width {
					t.Fatal(sz, line)
				}
			}
		}
		if nodePress(&w, "esc") != nil || w.controlNode != nil {
			t.Fatal("cancel")
		}
	}
}

func TestNodeTargetAmbiguity(t *testing.T) {
	t.Setenv("LAZYNOODLE_MOTION", "off")
	w := NewTeamDemo().board
	w.snapshot.Active[1].WorktreeName = "stream"
	if exactLive(w.snapshot, "stream", "codex") || exactLive(w.snapshot, "schedule", "codex") {
		t.Fatal("ambiguous")
	}
}

func TestNodePauseReassignResume(t *testing.T) {
	t.Setenv("LAZYNOODLE_MOTION", "off")
	t.Setenv("HOME", t.TempDir())
	old := providers
	providers = []string{"codex", "agy", "claude"}
	defer func() { providers = old }()
	dir := t.TempDir()
	store, err := storeFor(dir)
	if err != nil {
		t.Fatal(err)
	}
	w := NewWorkspace(Options{Client: supervisedClient(t, dir), RuntimeDir: dir})
	w.width, w.height = 91, 24
	w.available = map[string]bool{"agy": true, "claude": true, "codex": true}
	w.team = newTeam("test")
	w.team.acceptPlan(examplePlan)
	w.team.Scheduler = "41"
	w.team.Phase = executing
	w.team.Steps[0].Work.Agent = "codex"
	w.team.Steps[0].Review.Agent = "claude"
	w.team.Steps[0].WorkModel = "org/model"
	if err := os.MkdirAll(filepath.Dir(store.path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := store.save(w.team); err != nil {
		t.Fatal(err)
	}
	w.ShowWorkflow()
	w.choose(1)
	nodePress(&w, "i", "p", "esc")
	if w.team.Paused {
		t.Fatal("pause without confirmation")
	}
	nodePress(&w, "i", "p", "enter")
	if !w.team.Paused {
		t.Fatal(w.statusLine)
	}
	nodePress(&w, "i", "r", "enter")
	if !w.team.Paused || w.team.Steps[0].Work.Agent != "agy" || w.team.Steps[0].WorkModel != "" {
		t.Fatal(w.statusLine)
	}
	nodePress(&w, "i", "p", "enter")
	current, err := store.load()
	if err != nil || current.Paused || current.Steps[0].Review.Agent != "claude" || current.Steps[0].Work.Sent {
		t.Fatal(current, err)
	}
}

func TestNodeActionSummary(t *testing.T) {
	for _, raw := range []string{"Think private", "Prompt: hidden", "thinking secret"} {
		if visibleAction(raw) != "" {
			t.Fatal("exposed private action")
		}
	}
	if visibleAction("Bash go test") != "Bash go test" {
		t.Fatal("lost tool")
	}
}

package tui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"lazynoodle/loop"
)

func TestTeamCheckpoint(t *testing.T) {
	s := runStore{filepath.Join(t.TempDir(), "state.json")}
	run := newTeam("demo")
	run.Phase = planning
	if err := s.change(run, proposed); err != nil {
		t.Fatal(err)
	}
	if err := s.change(run, proposed); err == nil {
		t.Fatal("overwrote active run")
	}
	info, err := os.Stat(s.path)
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("state not private")
	}
	lease, err := s.lock(".worker")
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	if second, e := s.lock(".worker"); e == nil {
		second.Close()
		t.Fatal("second dispatcher")
	}
	run.acceptPlan(examplePlan)
	if err := s.change(run, planning); err != nil {
		t.Fatal(err)
	}
	a, err := s.load()
	if err != nil || a.Phase != preview || len(a.Steps) != 3 || a.Steps[2].After[1] != 2 || a.Steps[1].Work.Agent == "" {
		t.Fatal(a, err)
	}
	a.Phase = executing
	if err := s.change(a, preview); err != nil {
		t.Fatal(err)
	}
	if err := s.change(a, preview); err == nil {
		t.Fatal("duplicate approval")
	}
	a.Sending = a.Steps[0].Work.ID
	if err := s.save(a); err != nil {
		t.Fatal(err)
	}
	restored, err := s.load()
	if err != nil || restored.next(supervisedBoard()) != nil {
		t.Fatal("unconfirmed send replayed")
	}
}
func TestStopWhileSending(t *testing.T) {
	dir := t.TempDir()
	s := runStore{filepath.Join(dir, "run.json")}
	r := newTeam("demo")
	r.Phase = planning
	if e := s.change(r, proposed); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, "noodle.lock"), []byte("11"), 0600); e != nil {
		t.Fatal(e)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/api/snapshot" {
			fmt.Fprint(w, `{"updated_at":"2026-01-01T00:00:00Z","mode":"supervised","loop_state":"idle"}`)
			return
		}
		var cmd loop.ControlCommand
		if err := json.NewDecoder(req.Body).Decode(&cmd); err != nil {
			t.Error(err)
			return
		}
		prev, err := s.load()
		if err != nil || prev.Sending != cmd.OrderID || cmd.OrderID != r.Plan.ID {
			t.Error("no durable intent")
			return
		}
		prev.stop("operator stopped")
		if err := s.change(prev, planning); err != nil {
			t.Error(err)
		}
		json.NewEncoder(w).Encode(loop.ControlAck{ID: cmd.ID, Status: "ok"})
	}))
	defer server.Close()
	board := NewWorkspace(Options{RuntimeDir: dir, Client: &Client{dir, "11", server.URL, server.Client(), jetReview}})
	board.snapshot = supervisedBoard()
	more, err := s.advance(&board, r.Plan.ID)
	end, e := s.load()
	if more || err != nil || e != nil || end.Phase != halted || end.Problem != "operator stopped" {
		t.Fatal("late ack resumed dispatch", err, e)
	}
}
func TestDependencyView(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.width, w.height = 108, 32
	w.team = newTeam("演示")
	w.team.acceptPlan(examplePlan)
	w.team.Steps[0].Review.Sent = true
	w.snapshot = supervisedBoard()
	w.ShowWorkflow()
	if len(w.rows) != 5 || fmt.Sprint(w.rows[4].deps) != "[2 3]" {
		t.Fatal(w.rows)
	}
	w.choose(4)
	w.graphMove("left")
	if w.pos != 2 {
		t.Fatal("wrong dependency")
	}
	w.graphMove("right")
	if w.pos != 4 {
		t.Fatal("wrong successor")
	}
	for _, size := range [][2]int{{34, 10}, {69, 19}, {107, 31}, {170, 46}} {
		w.width, w.height = size[0], size[1]
		lines := strings.Split(w.screen(), "\n")
		if len(lines) != w.height {
			t.Fatal(size, len(lines))
		}
		for _, line := range lines {
			if ansi.StringWidth(line) != w.width {
				t.Fatal(size, ansi.Strip(line))
			}
		}
	}
	w.snapshot.History.Records = []record{{ID: "a", Order: w.team.Plan.ID + "-1"}, {ID: "b", Order: w.team.Plan.ID + "-2"}}
	w.switchTo(3)
	if len(w.rows) != 1 {
		t.Fatal("unfolded history")
	}
	press12(&w, " ")
	if len(w.rows) != 3 {
		t.Fatal("missing group members")
	}
}

func TestWorkerRestoresAssignmentModels(t *testing.T) {
	dir := t.TempDir()
	store := runStore{filepath.Join(dir, "state.json")}
	run := newTeam("demo")
	run.acceptPlan(examplePlan)
	run.Phase = executing
	if err := store.save(run); err != nil {
		t.Fatal(err)
	}
	old, err := store.load()
	if err != nil || old.Steps[0].model() != "default" {
		t.Fatal(old, err)
	}
	run.Steps[0].WorkModel = "bad name"
	if err := store.save(run); err != nil {
		t.Fatal(err)
	}
	if _, err := store.load(); err == nil {
		t.Fatal("invalid stored model")
	}
	run.Steps[0].WorkModel = "org/build"
	run.Steps[1].WorkModel = "ui:beta"
	if err := store.save(run); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "noodle.lock"), []byte("11"), 0600); err != nil {
		t.Fatal(err)
	}
	got := make(chan loop.ControlCommand, 3)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/api/snapshot" {
			fmt.Fprint(w, `{"updated_at":"2026-01-01T00:00:00Z","mode":"supervised","loop_state":"idle"}`)
			return
		}
		var c loop.ControlCommand
		if err := json.NewDecoder(req.Body).Decode(&c); err != nil {
			t.Error(err)
			return
		}
		got <- c
		json.NewEncoder(w).Encode(loop.ControlAck{ID: c.ID, Status: "ok"})
	}))
	defer server.Close()
	w := NewWorkspace(Options{RuntimeDir: dir, Client: &Client{dir, "11", server.URL, server.Client(), jetReview}})
	w.snapshot = supervisedBoard()
	x, y := run.Steps[0], run.Steps[1]
	for i, j := range []job{x.Work, y.Work, x.Review} {
		if i == 2 {
			w.snapshot.PendingReviews = []loop.PendingReviewItem{{OrderID: x.Work.ID, WorktreeName: "branch"}}
			w.snapshot.Trees = []gitTree{{Name: "branch", Head: "abc"}}
		}
		more, err := store.advance(&w, run.Plan.ID)
		if err != nil || !more || len(got) != 1 {
			t.Fatal(err, more, w.team)
		}
		c := <-got
		if c.Action != "enqueue" || c.OrderID != j.ID || c.Provider != j.Agent || c.Model != []string{"org/build", "ui:beta", "default"}[i] {
			t.Fatal(c)
		}
	}
}

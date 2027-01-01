package tui

import (
	"encoding/json"
	"fmt"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func failedFixture() Snapshot {
	s := supervisedBoard()
	s.UpdatedAt = time.Now()
	s.Orders = []snapshot.Order{{ID: "execute-42", Title: "test", Status: "failed", Stages: []snapshot.Stage{{TaskKey: "execute", Provider: "claude", Status: "failed", SessionID: "s1", Prompt: "do it"}}}}
	s.History.events.terminal["execute-42"] = terminalEvent{session: "s1", failed: true}
	return s
}

func TestMonitorGuards(t *testing.T) {
	for _, bad := range []string{"active", "changed", "pending", "team", "retry", "rejected", "multiple", "running", "skill"} {
		s := failedFixture()
		switch bad {
		case "active":
			s.Active = []Session{{ID: "s1", Status: "running", IdleSeconds: 180}}
		case "changed":
			s.Orders[0].Stages[0].SessionID = "s2"
		case "pending":
			s.PendingReviews = []loop.PendingReviewItem{{OrderID: "execute-42"}}
		case "team":
			s.Orders[0].ID = "ln-abc"
		case "retry":
			s.Orders = append(s.Orders, snapshot.Order{ID: "execute-42-retry"})
		case "rejected":
			s.History.events.terminal["execute-42"] = terminalEvent{failed: true, rejected: true, session: "s1"}
		case "multiple":
			s.Orders[0].Stages = append(s.Orders[0].Stages, snapshot.Stage{})
		case "running":
			s.Orders[0].Status = "running"
		case "skill":
			s.Orders[0].Stages[0].Skill = "other"
		}
		if _, ok := failedOrder(s, s.Orders[0].ID); ok {
			t.Fatal(bad)
		}
	}
	w := NewWorkspace(Options{})
	w.snapshot.Active = []Session{{ID: "s", Status: "running", IdleSeconds: 140}}
	w.monitor = &monitor{}
	if len(w.incidents()) != 1 || w.monitorKey("enter") != nil || w.monitor.confirm != nil {
		t.Fatal("quiet session became eligible")
	}
}
func TestTakeoverRechecksSnapshot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "noodle.lock"), []byte("42"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "loop-events.ndjson"), []byte(`{"type":"stage.failed","payload":{"order_id":"execute-42","session_id":"s1","reason":"failure"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	r, ok := failedOrder(failedFixture(), "execute-42")
	if !ok {
		t.Fatal("eligible")
	}
	for _, state := range []string{"running", "failed"} {
		posts := make(chan loop.ControlCommand, 2)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.Method == "GET" {
				s := failedFixture()
				s.Orders[0].Status = state
				json.NewEncoder(w).Encode(s.Snapshot)
				return
			}
			var c loop.ControlCommand
			json.NewDecoder(req.Body).Decode(&c)
			posts <- c
			json.NewEncoder(w).Encode(loop.ControlAck{ID: c.ID, Status: "ok"})
		}))
		client := &Client{dir, "42", server.URL, server.Client(), jetReview}
		msg := takeover(client, r, "codex")().(controlResultMsg)
		server.Close()
		if state == "running" {
			if msg.err == nil || len(posts) != 0 {
				t.Fatal("revived task replayed")
			}
		} else {
			if msg.err != nil || len(posts) != 1 {
				t.Fatal(fmt.Sprint(msg.err))
			}
			c := <-posts
			if c.Provider != "codex" || c.OrderID != "execute-42-retry" || c.Prompt != r.prompt || c.Action != "enqueue" {
				t.Fatal(c)
			}
		}
	}
}

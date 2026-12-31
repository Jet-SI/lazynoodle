package tui

import (
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
	"testing"
	"time"
)

func TestSingleRetry(t *testing.T) {
	old, fb := RetryOnce, Fallback
	defer func() { RetryOnce, Fallback = old, fb }()
	now := time.Now()
	c := loop.ControlCommand{Action: "enqueue", OrderID: "a", Provider: "codex", Prompt: "fix", TaskKey: "execute", At: now}
	var m Model
	RetryOnce = false
	m.track(c)
	if len(m.attempts) > 0 {
		t.Fatal("must opt in")
	}
	RetryOnce = true
	Fallback = "agy"
	m.track(c)
	var s Snapshot
	s.LoopState = "paused"
	s.Orders = []snapshot.Order{{ID: "a", Status: "failed", Stages: []snapshot.Stage{{Provider: "codex", Prompt: "fix", TaskKey: "execute", Status: "failed"}}}}
	if _, ok := m.attempts.next(s, now); ok {
		t.Fatal("paused")
	}
	s.LoopState = "idle"
	next, ok := m.attempts.next(s, now)
	if !ok || next.Provider != "agy" || next.Prompt != "fix" || next.OrderID != "a-retry" {
		t.Fatal(next)
	}
	m.track(next)
	if len(m.attempts) != 0 {
		t.Fatal("recursive retry")
	}
	Fallback = ""
	m.track(c)
	if cmd, ok := m.attempts.next(s, now); !ok || cmd.Action != "requeue" {
		t.Fatal(cmd)
	}
}

func TestNoRetryAfterReviewOrEdit(t *testing.T) {
	now := time.Now()
	for _, kind := range []string{"review", "edit"} {
		a := attempts{"a": {OrderID: "a", Provider: "codex", Prompt: "fix", TaskKey: "execute", Model: "default", At: now}}
		var s Snapshot
		s.LoopState = "running"
		s.Orders = []snapshot.Order{{ID: "a", Status: "active", Stages: []snapshot.Stage{{TaskKey: "execute", Prompt: "fix", Provider: "codex", Model: "default"}}}}
		if kind == "review" {
			s.PendingReviews = []loop.PendingReviewItem{{OrderID: "a"}}
		} else {
			s.Orders[0].Stages[0].Skill = "changed"
		}
		a.next(s, now)
		if len(a) != 0 {
			t.Fatal("still eligible after " + kind)
		}
	}
}

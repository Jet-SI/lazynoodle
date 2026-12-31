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

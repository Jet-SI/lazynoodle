package tui

import (
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
	"testing"
)

func TestCapacityAndBackpressure(t *testing.T) {
	w := teamTouchFixture(executing)
	run, s := w.team, w.snapshot
	s.MaxConcurrency = 1
	a, b := &run.Steps[0], &run.Steps[1]
	if run.nextAvailable(s, map[string]bool{"codex": false, "claude": true}) != &b.Work {
		t.Fatal("known available provider should be preferred")
	}
	if run.next(s) != &a.Work {
		t.Fatal("unstable order")
	}
	a.Work.Sent = true
	if run.next(s) != nil || run.capacity(s).used != 1 {
		t.Fatal("dispatch burst before Active catches up")
	}
	s.Active = []Session{{ID: "opaque", Provider: a.Work.Agent}}
	s.Orders = []snapshot.Order{{ID: a.Work.ID, Stages: []snapshot.Stage{{SessionID: "opaque"}}}}
	s.MaxConcurrency = 2
	if run.capacity(s).used != 1 || run.next(s) != &b.Work {
		t.Fatal("double counting live sessions")
	}
	s.Active = append(s.Active, Session{ID: "external", Provider: "agy"})
	if run.next(s) != nil {
		t.Fatal("ignored external work")
	}
	w.snapshot = s
	if w.waitReason(run, *b) != run.capacity(s).label() {
		t.Fatal("missing backpressure reason")
	}
	s.MaxConcurrency = 0
	if run.next(s) != &b.Work {
		t.Fatal("missing scheduler limit should preserve behavior")
	}
}

func TestCapacityReviewAndPause(t *testing.T) {
	w := teamTouchFixture(executing)
	run, s := w.team, w.snapshot
	s.MaxConcurrency = 1
	a := &run.Steps[0]
	a.Work.Sent = true
	s.PendingReviews = []loop.PendingReviewItem{{OrderID: a.Work.ID, WorktreeName: "branch"}}
	s.Trees = []gitTree{{Name: "branch", Head: "abc"}}
	run.Paused = true
	if run.next(s) != nil {
		t.Fatal("pause ignored")
	}
	run.Paused = false
	if run.next(s) != &a.Review {
		t.Fatal("review deadlock")
	}
	a.Review.Sent = true
	if run.next(s) != nil {
		t.Fatal("review reservation ignored")
	}
	s.History.events.terminal[a.Review.ID] = terminalEvent{failed: true}
	if run.next(s) != nil || run.Phase != halted {
		t.Fatal("failed review must halt")
	}
}

func TestCapacityPlannerRetry(t *testing.T) {
	w := recoveryFixture(t)
	w.snapshot.MaxConcurrency = 1
	w.snapshot.Active = []Session{{ID: "external", Provider: "codex"}}
	w.team.confirmRetry = true
	if !w.confirmRecovery() || w.dispatchTeam() != nil || w.team.Failure == nil {
		t.Fatal("retry should wait")
	}
	w.snapshot.Active = nil
	if w.dispatchTeam() == nil {
		t.Fatal("retry stranded")
	}
	p := newTeam("x")
	p.Phase = planning
	w.snapshot.Active = []Session{{ID: "external"}}
	if p.next(w.snapshot) != nil {
		t.Fatal("plan over limit")
	}
}

func TestCapacityNativeSessionBeforeOrderVisible(t *testing.T) {
	w := teamTouchFixture(executing)
	run, s := w.team, w.snapshot
	work := &run.Steps[0].Work
	work.Sent = true
	s.MaxConcurrency = 2
	for _, session := range []Session{
		{ID: work.ID + "-0-execute-20270102-132632-a649c3", Provider: work.Agent},
		{ID: "opaque", WorktreeName: work.ID + "-0-execute", Provider: work.Agent},
	} {
		s.Active = []Session{session}
		if c := run.capacity(s); c.used != 1 || c.load[normalizeProvider(work.Agent)] != 1 {
			t.Fatalf("double counted active session before order snapshot: %+v", c)
		}
	}
	s.Active = []Session{{ID: work.ID + "0-0-execute-20270102", Provider: work.Agent}}
	if !run.capacity(s).full() {
		t.Fatal("similar order ID consumed an unrelated reservation")
	}
}

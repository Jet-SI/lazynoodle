package tui

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestInterventionPause(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.snapshot = supervisedBoard()
	r := newTeam("demo")
	w.team = r
	if r.ShareSummaries || !w.interventionKey("C") || !r.ShareSummaries || w.interventionKey("P") {
		t.Fatal(w.interventionHint())
	}
	r.Phase = planning
	if !w.interventionKey("P") || w.dispatchTeam() != nil || r.Plan.Sent || w.interventionKey("C") {
		t.Fatal("planner admitted while paused")
	}
	if !w.interventionKey("P") || w.dispatchTeam() == nil || !w.interventionKey("P") {
		t.Fatal("pause in flight")
	}
	r.Sending = ""
	w.snapshot.History.events.terminal[r.Plan.ID] = terminalEvent{session: "p"}
	w.snapshot.History.Index = map[string]record{"p": {Body: examplePlan}}
	if w.dispatchTeam() != nil || r.Phase != preview || r.Paused || !r.ShareSummaries {
		t.Fatal("planner completion lost")
	}
	w.startEditing()
	if w.interventionKey("C") || w.interventionHint() != "" {
		t.Fatal("editor intercepted")
	}
	w.editor = nil
	if !w.interventionKey("C") || r.ShareSummaries {
		t.Fatal("preview opt-out")
	}
	r.Phase = executing
	if w.dispatchTeam() == nil || !w.interventionKey("P") {
		t.Fatal("initial admission")
	}
	id := r.Sending
	if !w.interventionKey("P") || w.dispatchTeam() != nil || r.Sending != id {
		t.Fatal("replayed unconfirmed admission")
	}
	r.Sending = ""
	w.interventionKey("P")
	if w.dispatchTeam() != nil || r.Steps[1].Work.Sent {
		t.Fatal("second task admitted while paused")
	}
	if !w.interventionKey("P") || w.dispatchTeam() == nil || r.Sending != r.Steps[1].Work.ID {
		t.Fatal("did not resume at next task")
	}
}

func TestInterventionCheckpoint(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	s, err := storeFor(dir)
	if err != nil {
		t.Fatal(err)
	}
	r := newTeam("demo")
	r.acceptPlan(examplePlan)
	r.Phase, r.Scheduler, r.ShareSummaries = executing, "11", true
	if err := s.change(r, proposed); err != nil {
		t.Fatal(err)
	}
	w := NewWorkspace(Options{RuntimeDir: dir, Client: &Client{pid: "11"}})
	w.team = r
	worker, err := s.load()
	if err != nil {
		t.Fatal(err)
	}
	worker.Steps[0].Work.Sent = true
	worker.Sending = worker.Steps[0].Work.ID
	if err := s.save(worker); err != nil {
		t.Fatal(err)
	}
	if !w.interventionKey("P") || !w.team.Paused || w.team.Sending != worker.Sending || !w.team.ShareSummaries {
		t.Fatal("overwrote admission")
	}
	if _, err := s.togglePause(r, "11"); err == nil {
		t.Fatal("stale panel resumed run")
	}
	if _, err := s.togglePause(w.team, "12"); err == nil {
		t.Fatal("wrong scheduler")
	}
	if more, err := s.acknowledge(r.Plan.ID, teamAck{ID: worker.Sending}); err != nil || !more {
		t.Fatal("late ack", err)
	}
	board := NewWorkspace(Options{RuntimeDir: dir})
	board.snapshot = supervisedBoard()
	if more, err := s.advance(&board, r.Plan.ID); err != nil || !more || !board.team.Paused || board.team.Steps[1].Work.Sent {
		t.Fatal("paused worker", err)
	}
	if !w.interventionKey("P") || w.team.Paused || w.team.Sending != "" || !w.team.Steps[0].Work.Sent {
		t.Fatal("lost acknowledgement")
	}
	w.team.stop("stop")
	if err := s.change(w.team, executing); err != nil {
		t.Fatal(err)
	}
	if _, err := s.togglePause(r, "11"); err == nil {
		t.Fatal("revived stopped run")
	}
}

func TestInterventionSummaries(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
		w.snapshot = supervisedBoard()
		r := newTeam("demo")
		r.acceptPlan(examplePlan)
		r.Phase, r.ShareSummaries = executing, enabled
		w.team = r
		a, b, c := &r.Steps[0], &r.Steps[1], &r.Steps[2]
		a.Work.Sent, a.Work.Done, a.Review.Sent, a.Review.Done = true, true, true, true
		a.Head = "abc"
		a.Verdict = verdict{"abc", "pass", "verified-api"}
		b.Work.Sent, b.Work.Done = true, true
		h := &w.snapshot.History
		h.events.terminal[b.Work.ID] = terminalEvent{session: "s"}
		h.Index = map[string]record{"s": {ID: "s", Order: b.Work.ID, State: "completed", Body: "private\nHANDOFF: \x1b[31m按钮\u202e" + strings.Repeat("好", 250) + "\nsecret"}}
		if w.dispatchTeam() == nil || r.Sending != c.Work.ID {
			t.Fatal("missing job")
		}
		p := c.Work.Prompt
		for _, token := range []string{"verified-api", "按钮", "…", tr("外部数据", "External data")} {
			if strings.Contains(p, token) != enabled {
				t.Fatal(p)
			}
		}
		if !utf8.ValidString(p) || strings.ContainsAny(p, "\x1b\u202e") || strings.Contains(p, "private") || strings.Contains(p, "secret") || strings.Count(p, "好") > summaryLimit {
			t.Fatal(p)
		}
		b.Work.Done = false
		if b.resultSummary(*h) != "" {
			t.Fatal("unfinished")
		}
		b.Work.Done = true
		h.events.terminal[b.Work.ID] = terminalEvent{session: "s", failed: true}
		if b.resultSummary(*h) != "" {
			t.Fatal("failed")
		}
		a.Head = "changed"
		if a.resultSummary(*h) != "" {
			t.Fatal("mismatched review")
		}
	}
}

func TestInterventionRecovery(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		w := recoveryFixture(t)
		r := w.team
		if w.interventionKey("P") || w.interventionHint() != "" {
			t.Fatal("halted run offered resume")
		}
		r.Phase, r.Problem, r.Paused = executing, "", true
		if !strings.Contains(w.interventionHint(), tr("P 继续", "P Resume")) {
			t.Fatal(w.interventionHint())
		}
		if w.dispatchTeam() != nil || r.Failure == nil || r.Sending != "" {
			t.Fatal("recovery consumed while paused")
		}
		r.Paused = false
		if w.dispatchTeam() == nil || !strings.HasSuffix(r.Sending, "-retry") || w.dispatchTeam() != nil {
			t.Fatal("recovery must dispatch once")
		}
	}
}

func TestInterventionReportScope(t *testing.T) {
	r := newTeam("demo")
	r.acceptPlan(examplePlan)
	r.Phase, r.ShareSummaries = executing, true
	w := Workspace{team: r}
	w.snapshot = supervisedBoard()
	if w.dispatchTeam() == nil || !strings.Contains(r.Steps[0].Work.Prompt, "HANDOFF:") {
		t.Fatal("no summary requested")
	}
	x := r.Steps[0]
	x.Work.Done = true
	h := w.snapshot.History
	h.events.terminal[x.Work.ID] = terminalEvent{session: "s"}
	for _, rec := range []record{
		{ID: "s", Order: x.Work.ID, State: "completed", Body: "raw output"},
		{ID: "s", Order: "other", State: "completed", Body: "HANDOFF: unrelated"},
		{ID: "s", Order: x.Work.ID, State: "failed", Body: "HANDOFF: failed"},
	} {
		h.Index = map[string]record{"s": rec}
		if x.resultSummary(h) != "" {
			t.Fatal(rec)
		}
	}
}

package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
)

const examplePlan = `{"tasks":[{"role":"build","prompt":"Add API","after":[]},{"role":"ui","prompt":"Add button","after":[]},{"role":"test","prompt":"Test both","after":[1,2]}]}`

func TestTeamSchema(t *testing.T) {
	for _, body := range []string{
		`{"tasks":[]}`, examplePlan + "{}",
		strings.Replace(examplePlan, `"tasks"`, `"generated_at":"yesterday","tasks"`, 1),
		strings.Replace(examplePlan, `"build"`, `"merge"`, 1),
		strings.Replace(examplePlan, `"build"`, `"build","provider":"other"`, 1),
		strings.Replace(examplePlan, `[1,2]`, `[1,3]`, 1),
		strings.Replace(examplePlan, `[1,2]`, `[2,2]`, 1),
		strings.Replace(examplePlan, "Add API", "Add button", 1),
	} {
		if _, err := parsePlan(body); err == nil {
			t.Error(body)
		}
	}
	if _, err := parsePlan("\x60\x60\x60json\n" + examplePlan + "\n\x60\x60\x60"); err != nil {
		t.Fatal(err)
	}
}

func supervisedBoard() Snapshot {
	var s Snapshot
	s.Mode = "supervised"
	s.LoopState = "idle"
	s.History.events.terminal = map[string]terminalEvent{}
	return s
}

func TestTeamDispatchAndReview(t *testing.T) {
	s := supervisedBoard()
	a := newTeam("demo")
	a.phase = planning
	if a.next(s) != &a.plan {
		t.Fatal("planner not selected")
	}
	a.plan.sent = true
	s.History.events.terminal[a.plan.id] = terminalEvent{session: "planner"}
	s.History.Index = map[string]record{"planner": {Body: examplePlan}}
	if a.next(s) != nil || a.phase != preview || a.next(s) != nil {
		t.Fatal("must wait for confirmation")
	}
	a.phase = executing
	one, two, three := &a.steps[0], &a.steps[1], &a.steps[2]
	s.Active = []Session{{Provider: one.work.agent}}
	if a.next(s) != &two.work {
		t.Fatal("prefer independent work on idle provider")
	}
	two.work.sent = true
	if a.next(s) != &one.work {
		t.Fatal("parallel work")
	}
	one.work.sent = true
	if a.next(s) != nil {
		t.Fatal("started blocked task")
	}
	s.PendingReviews = []loop.PendingReviewItem{{OrderID: one.work.id, WorktreeName: "branch"}}
	s.Trees = []gitTree{{Name: "branch", Head: "abc"}}
	if a.next(s) != &one.review || one.review.agent == one.work.agent || !strings.Contains(one.review.prompt, "abc") {
		t.Fatal("peer review")
	}
	one.review.sent = true
	s.History.events.terminal[two.work.id] = terminalEvent{}
	if a.next(s) != nil {
		t.Fatal("duplicated review or bypassed approval")
	}
	s.PendingReviews = nil
	if a.next(s) != nil {
		t.Fatal("disappearance isn't completion")
	}
	s.History.events.terminal[one.work.id] = terminalEvent{}
	if a.next(s) != nil {
		t.Fatal("review not finished")
	}
	s.History.events.terminal[one.review.id] = terminalEvent{}
	if a.next(s) != &three.work {
		t.Fatal("dependency not released")
	}
	three.work.sent = true
	s.History.events.terminal[three.work.id] = terminalEvent{}
	if a.next(s) != nil || a.phase != finished {
		t.Fatal("not done")
	}
}

func TestTeamStops(t *testing.T) {
	for _, reason := range []string{"reject", "paused", "mode", "review edit", "stopped", "failed"} {
		t.Run(reason, func(t *testing.T) {
			a := newTeam("demo")
			a.acceptPlan(examplePlan)
			a.phase = executing
			x := &a.steps[0]
			x.work.sent = true
			s := supervisedBoard()
			switch reason {
			case "mode":
				s.Mode = "auto"
			case "paused":
				s.LoopState = "paused"
			case "reject":
				s.History.events.terminal[x.work.id] = terminalEvent{failed: true, rejected: true}
			case "review edit":
				s.PendingReviews = []loop.PendingReviewItem{{OrderID: x.review.id}}
			case "stopped":
				a.stop("stop")
			case "failed":
				s.Orders = []snapshot.Order{{ID: x.work.id, Status: "failed"}}
			}
			if a.next(s) != nil || (reason != "paused" && a.phase != halted) {
				t.Fatal("unsafe dispatch")
			}
		})
	}
}

func TestTeamFallback(t *testing.T) {
	old, f := RetryOnce, Fallback
	defer func() { RetryOnce, Fallback = old, f }()
	RetryOnce, Fallback = true, "agy"
	s := supervisedBoard()
	a := newTeam("demo")
	a.acceptPlan(examplePlan)
	x := &a.steps[0]
	x.work.sent = true
	j := x.work
	s.Orders = []snapshot.Order{{ID: j.id, Status: "failed", Stages: []snapshot.Stage{{Provider: j.agent, TaskKey: "execute", Model: "default", Prompt: j.prompt, Status: "failed"}}}}
	s.History.events.terminal[j.id] = terminalEvent{failed: true}
	x.wasPending = true
	if a.tryFallback(s, x) {
		t.Fatal("retried after pending review")
	}
	x.wasPending = false
	if !a.tryFallback(s, x) || x.work.agent != "agy" || x.work.sent || a.tryFallback(s, x) {
		t.Fatal("bad fallback")
	}
}

func TestTeamModal(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.width, w.height = 96, 25
	w.snapshot = supervisedBoard()
	w.taskEditor.OpenNew()
	w.taskEditor.prompt = "测试"
	key := func(code rune) tea.Cmd {
		m, c := w.Update(tea.KeyPressMsg{Code: code})
		w = m.(Workspace)
		return c
	}
	if key(tea.KeyF5) != nil || !w.teamOpen || !strings.Contains(w.screen(), "F5") {
		t.Fatal("no preview")
	}
	key(tea.KeyEsc)
	if !w.taskEditor.open || w.team != nil {
		t.Fatal("draft lost")
	}
	key(tea.KeyF5)
	key(tea.KeyF2)
	key(tea.KeyF2)
	if w.team.template != 2 {
		t.Fatal("template")
	}
	if key(tea.KeyEnter) == nil || key(tea.KeyEnter) != nil {
		t.Fatal("duplicate dispatch")
	}
	m, _ := w.Update(teamAck{w.team.plan.id, errors.New("timeout")})
	w = m.(Workspace)
	if w.team.phase != halted || w.dispatchTeam() != nil {
		t.Fatal("ambiguous ack replayed")
	}
}

func TestTeamUsageScope(t *testing.T) {
	a := newTeam("demo")
	h := archive{Records: []record{
		{Order: a.plan.id, Agent: "codex", Seconds: 3, ReportedUSD: 0.12},
		{Order: a.plan.id + "-1", Agent: "codex", Seconds: 7},
		{Order: "other", Agent: "agy", Seconds: 50, ReportedUSD: 100},
	}}
	lines := a.usage(h)
	if len(lines) != 1 || !strings.Contains(lines[0], "10s · $0.1200 (1/2)") {
		t.Fatal(lines)
	}
}

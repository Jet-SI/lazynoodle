package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
)

const examplePlan = `{"tasks":[{"role":"build","prompt":"Add API","files":["api"],"after":[]},{"role":"ui","prompt":"Add button","files":[],"after":[]},{"role":"test","prompt":"Test both","files":[],"after":[1,2]}]}`

func TestTeamSchema(t *testing.T) {
	for _, body := range []string{
		`{"tasks":[]}`, examplePlan + "{}",
		strings.Replace(examplePlan, `"tasks"`, `"generated_at":"yesterday","tasks"`, 1),
		strings.Replace(examplePlan, `"build"`, `"merge"`, 1),
		strings.Replace(examplePlan, `"build"`, `"build","provider":"other"`, 1),
		strings.Replace(examplePlan, `"build"`, `"build","model":"custom"`, 1),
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
	a.Phase = planning
	if a.next(s) != &a.Plan {
		t.Fatal("planner not selected")
	}
	a.Plan.Sent = true
	s.History.events.terminal[a.Plan.ID] = terminalEvent{session: "planner"}
	s.History.Index = map[string]record{"planner": {Body: examplePlan}}
	if a.next(s) != nil || a.Phase != preview || a.next(s) != nil {
		t.Fatal("must wait for confirmation")
	}
	a.Phase = executing
	one, two, three := &a.Steps[0], &a.Steps[1], &a.Steps[2]
	s.Active = []Session{{Provider: one.Work.Agent}}
	if a.next(s) != &two.Work {
		t.Fatal("prefer independent work on idle provider")
	}
	two.Work.Sent = true
	if a.next(s) != &one.Work {
		t.Fatal("parallel work")
	}
	one.Work.Sent = true
	if a.next(s) != nil {
		t.Fatal("started blocked task")
	}
	s.PendingReviews = []loop.PendingReviewItem{{OrderID: one.Work.ID, WorktreeName: "branch"}}
	s.Trees = []gitTree{{Name: "branch", Head: "abc"}}
	if a.next(s) != &one.Review || one.Review.Agent == one.Work.Agent || !strings.Contains(one.Review.Prompt, "abc") {
		t.Fatal("peer review")
	}
	one.Review.Sent = true
	s.History.events.terminal[two.Work.ID] = terminalEvent{}
	if a.next(s) != nil {
		t.Fatal("duplicated review or bypassed approval")
	}
	s.PendingReviews = nil
	if a.next(s) != nil {
		t.Fatal("disappearance isn't completion")
	}
	s.History.events.terminal[one.Work.ID] = terminalEvent{}
	if a.next(s) != nil {
		t.Fatal("review not finished")
	}
	s.History.events.terminal[one.Review.ID] = terminalEvent{session: "review"}
	s.History.Index["review"] = record{Body: `{"head":"abc","verdict":"pass","summary":"checked"}`}
	if a.next(s) != &three.Work {
		t.Fatal("dependency not released")
	}
	three.Work.Sent = true
	s.History.events.terminal[three.Work.ID] = terminalEvent{}
	if a.next(s) != nil || a.Phase != finished {
		t.Fatal("not done")
	}
}

func TestTeamStops(t *testing.T) {
	for _, reason := range []string{"reject", "paused", "mode", "review edit", "stopped", "failed"} {
		t.Run(reason, func(t *testing.T) {
			a := newTeam("demo")
			a.acceptPlan(examplePlan)
			a.Phase = executing
			x := &a.Steps[0]
			x.Work.Sent = true
			s := supervisedBoard()
			switch reason {
			case "mode":
				s.Mode = "auto"
			case "paused":
				s.LoopState = "paused"
			case "reject":
				s.History.events.terminal[x.Work.ID] = terminalEvent{failed: true, rejected: true}
			case "review edit":
				s.PendingReviews = []loop.PendingReviewItem{{OrderID: x.Review.ID}}
			case "stopped":
				a.stop("stop")
			case "failed":
				s.Orders = []snapshot.Order{{ID: x.Work.ID, Status: "failed"}}
			}
			if a.next(s) != nil || (reason != "paused" && a.Phase != halted) {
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
	x := &a.Steps[0]
	x.Work.Sent = true
	j := x.Work
	s.Orders = []snapshot.Order{{ID: j.ID, Status: "failed", Stages: []snapshot.Stage{{Provider: j.Agent, TaskKey: "execute", Model: "default", Prompt: j.Prompt, Status: "failed"}}}}
	s.History.events.terminal[j.ID] = terminalEvent{failed: true}
	x.WasPending = true
	if a.tryFallback(s, x) {
		t.Fatal("retried after pending review")
	}
	x.WasPending = false
	custom := *x
	custom.WorkModel = "custom"
	if a.tryFallback(s, &custom) {
		t.Fatal("retried with mismatched model")
	}
	if !a.tryFallback(s, x) || x.Work.Agent != "agy" || x.Work.Sent || a.tryFallback(s, x) {
		t.Fatal("bad fallback")
	}
	s.Orders[0].Stages[0].Model = custom.WorkModel
	if !a.tryFallback(s, &custom) || custom.model() != "default" || custom.Work.Agent != "agy" {
		t.Fatal("fallback inherited the previous worker's model")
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
	if w.team.Template != 2 {
		t.Fatal("template")
	}
	if key(tea.KeyEnter) == nil || key(tea.KeyEnter) != nil {
		t.Fatal("duplicate dispatch")
	}
	m, _ := w.Update(teamAck{w.team.Plan.ID, errors.New("timeout")})
	w = m.(Workspace)
	if w.team.Phase != halted || w.dispatchTeam() != nil {
		t.Fatal("ambiguous ack replayed")
	}
}

func TestTeamUsageScope(t *testing.T) {
	a := newTeam("demo")
	h := archive{Records: []record{
		{Order: a.Plan.ID, Agent: "codex", Seconds: 3, ReportedUSD: 0.12},
		{Order: a.Plan.ID + "-1", Agent: "codex", Seconds: 7},
		{Order: "other", Agent: "agy", Seconds: 50, ReportedUSD: 100},
	}}
	lines := a.usage(h)
	if len(lines) != 1 || !strings.Contains(lines[0], "10s · $0.1200 (1/2)") {
		t.Fatal(lines)
	}
}

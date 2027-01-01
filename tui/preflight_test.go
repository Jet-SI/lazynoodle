package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestTaskAdviceExplicitOnly(t *testing.T) {
	old := providers
	defer func() { providers = old }()
	providers = []string{"claude", "codex", "agy"}
	w := NewWorkspace(Options{})
	w.available = map[string]bool{"codex": true, "claude": true, "agy": true}
	w.snapshot.History.Records = []record{{Agent: "claude", State: "done", Body: "创建 tui/project_picker.go 时写入权限被拒绝，没有改用其他方式重试。"}}
	w.snapshot.Active = []Session{{Provider: "codex"}}
	w.taskEditor = TaskEditor{open: true, prompt: "build feature", manual: true}
	if a := w.taskAdvice(); a.alternative != "agy" || w.taskEditor.provider != 0 {
		t.Fatal(a)
	}
	w.taskEditor.taskType = 2
	if a := w.taskAdvice(); a.reason != "" {
		t.Fatal("review blocked", a)
	}
	w.taskEditor.taskType = 0
	m, _ := w.Update(tea.KeyPressMsg{Code: tea.KeyF7})
	w = m.(Workspace)
	if w.taskEditor.provider != 2 || !w.taskEditor.manual || !w.taskEditor.open || w.taskEditor.prompt != "build feature" {
		t.Fatal(w.taskEditor)
	}
	w.available["agy"] = false
	if a := w.taskAdvice(); a.alternative != "codex" {
		t.Fatal(a)
	}
	w.available["codex"] = false
	if a := w.taskAdvice(); a.alternative != "" || a.reason == "" {
		t.Fatal(a)
	}
}

func TestReviewIndependence(t *testing.T) {
	old := providers
	defer func() { providers = old }()
	providers = []string{"claude", "codex", "agy"}
	w := NewWorkspace(Options{})
	w.available = map[string]bool{"codex": true, "claude": false, "agy": true}
	w.team = newTeam("demo")
	w.team.acceptPlan(examplePlan)
	x := &w.team.Steps[0]
	x.Work.Agent = "claude"
	x.WorkModel = "custom"
	x.Review.Agent = "codex"
	w.teamKey(tea.KeyPressMsg{Code: tea.KeyF7})
	if x.model() != "default" || x.Work.Agent != "codex" || x.Review.Agent != "agy" || w.team.Phase != preview {
		t.Fatal(x)
	}
	w.team.Phase = executing
	w.available["codex"] = false
	w.teamKey(tea.KeyPressMsg{Code: tea.KeyF7})
	if x.Work.Agent != "codex" {
		t.Fatal("rerouted after dispatch")
	}
}

func TestDispatchBudget(t *testing.T) {
	w := NewWorkspace(Options{})
	w.snapshot = supervisedBoard()
	w.team = newTeam("demo")
	a := w.team
	if a.BudgetUSD != 0 {
		t.Fatal("enabled by default")
	}
	a.acceptPlan(examplePlan)
	w.teamKey(tea.KeyPressMsg{Code: tea.KeyF4})
	if a.BudgetUSD != 1 {
		t.Fatal(a.BudgetUSD)
	}
	a.Phase = executing
	w.teamKey(tea.KeyPressMsg{Code: tea.KeyF4})
	w.snapshot.History.Records = []record{{Order: "other", ReportedUSD: 33}, {Order: a.Plan.ID, ReportedUSD: 0.4}, {Order: a.Plan.ID + "-1", ReportedUSD: 0.6}}
	if w.dispatchTeam() != nil || a.Phase != halted || a.Steps[0].Work.Sent || a.Sending != "" {
		t.Fatal(a)
	}
	a.Phase = executing
	a.BudgetUSD = 5
	if w.dispatchTeam() == nil || a.Sending == "" {
		t.Fatal("premature stop")
	}
}

func TestNoReplacementAtLimit(t *testing.T) {
	a := newTeam("demo")
	a.acceptPlan(examplePlan)
	a.Phase = executing
	a.BudgetUSD = 1
	a.Rework = true
	x := &a.Steps[0]
	x.Head = "abc"
	x.Review.Done = true
	s := supervisedBoard()
	s.History.events.terminal[x.Review.ID] = terminalEvent{session: "s"}
	s.History.Index = map[string]record{"s": {Body: `{"verdict":"changes","head":"abc","summary":"fix"}`}}
	s.History.Records = []record{{Order: x.Review.ID, ReportedUSD: 1}}
	a.assess(s, x, true)
	if a.Phase != halted || len(a.Superseded) != 0 || len(x.Rounds) != 0 {
		t.Fatal(a)
	}
}

func TestPersistedBudgetStopsWorker(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	s, err := storeFor(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := newTeam("demo")
	a.Scheduler = "42"
	a.acceptPlan(examplePlan)
	if err = s.change(a, proposed); err != nil {
		t.Fatal(err)
	}
	w := NewWorkspace(Options{RuntimeDir: dir, Client: &Client{dir: dir, pid: "42"}})
	w.snapshot = supervisedBoard()
	w.syncTeam()
	w.teamKey(tea.KeyPressMsg{Code: tea.KeyF4})
	w.team.Steps[0].Work.Agent = "agy"
	w.syncTeam()
	if w.team.BudgetUSD != 1 || w.team.Steps[0].Work.Agent != "agy" {
		t.Fatal("refresh lost local preview")
	}
	w.team.Phase = executing
	if err = s.change(w.team, preview); err != nil {
		t.Fatal(err)
	}
	w.snapshot.History.Records = []record{{Order: a.Plan.ID, ReportedUSD: 1}}
	if more, e := s.advance(&w, a.Plan.ID); more || e != nil {
		t.Fatal(more, e)
	}
	latest, err := s.load()
	if err != nil || latest.Phase != halted || latest.BudgetUSD != 1 || latest.Sending != "" {
		t.Fatal(latest, err)
	}
}

func TestPlannerSpentBudget(t *testing.T) {
	w := NewWorkspace(Options{})
	w.snapshot = supervisedBoard()
	w.team = newTeam("demo")
	w.team.acceptPlan(examplePlan)
	w.team.BudgetUSD = 1
	w.snapshot.History.Records = []record{{Order: w.team.Plan.ID, ReportedUSD: 1.2}}
	if w.teamKey(tea.KeyPressMsg{Code: tea.KeyEnter}) != nil || w.team.Phase != preview {
		t.Fatal("budget already consumed")
	}
	w.teamKey(tea.KeyPressMsg{Code: tea.KeyF4})
	if w.teamKey(tea.KeyPressMsg{Code: tea.KeyEnter}) == nil || w.team.Phase != executing {
		t.Fatal("adjustment not applied")
	}
}

package tui

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"lazynoodle/internal/snapshot"
	"lazynoodle/loop"
)

func recoveryFixture(t *testing.T) Workspace {
	t.Helper()
	w := teamTouchFixture(executing)
	w.client = &Client{pid: "17"}
	r := newTeam("keep scope")
	r.acceptPlan(`{"tasks":[{"role":"test","prompt":"read","files":[]},{"role":"build","prompt":"write","files":["src"],"after":[1]},{"role":"test","prompt":"verify","files":[],"after":[2]}]}`)
	r.Phase, r.Scheduler, r.BudgetUSD = executing, w.client.pid, 5
	r.Plan.Sent, r.Plan.Done = true, true
	w.team = r
	first := &r.Steps[0].Work
	first.Sent, first.Done = true, true
	x := &r.Steps[1]
	x.WorkModel = "org/m"
	if w.dispatchTeam() == nil || r.Sending != x.Work.ID {
		t.Fatal("expected work")
	}
	r.Sending = ""
	j := x.Work
	w.snapshot.Orders = []snapshot.Order{{ID: j.ID, Status: "failed", Stages: []snapshot.Stage{{Status: "failed", Provider: j.Agent, TaskKey: "execute", Model: x.model(), Prompt: j.Prompt, SessionID: "session"}}}}
	w.snapshot.History.events.terminal[j.ID] = terminalEvent{failed: true, session: "session"}
	if r.next(w.snapshot) != nil || r.Phase != halted || !w.canRecover() {
		t.Fatal("failure not recognized", r)
	}
	return w
}

func TestTeamRecoveryConfirmation(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		w := recoveryFixture(t)
		key := func(code rune) { w.teamKey(tea.KeyPressMsg{Code: code}) }
		key(tea.KeyEnter)
		key('r')
		if !w.team.confirmRetry || w.team.Phase != halted || !strings.Contains(w.teamScreen(), "Enter") {
			t.Fatal(w.teamScreen())
		}
		key(tea.KeyEsc)
		if w.team.confirmRetry || !w.teamOpen {
			t.Fatal("cancel")
		}
		key('r')
		w.snapshot.Orders[0].Stages[0].Prompt += " changed"
		key(tea.KeyEnter)
		if w.team.confirmRetry || w.team.Phase != halted {
			t.Fatal("stale confirmation")
		}
	}
}

func TestTeamRecoveryGuards(t *testing.T) {
	for name, mutate := range map[string]func(*Workspace){
		"scheduler":   func(w *Workspace) { w.client.pid = "18" },
		"offline":     func(w *Workspace) { w.client = nil },
		"paused":      func(w *Workspace) { w.snapshot.LoopState = "paused" },
		"auto":        func(w *Workspace) { w.snapshot.Mode = "auto" },
		"sending":     func(w *Workspace) { w.team.Sending = "unconfirmed" },
		"manual stop": func(w *Workspace) { w.team.stop("manual") },
		"budget": func(w *Workspace) {
			w.snapshot.History.Records = []record{{Order: w.team.Failure.Order, ReportedUSD: 5}}
		},
		"missing event": func(w *Workspace) { w.snapshot.History.events.terminal = nil },
		"rejected": func(w *Workspace) {
			w.snapshot.History.events.terminal[w.team.Failure.Order] = terminalEvent{session: "session", failed: true, rejected: true}
		},
		"replaced event": func(w *Workspace) {
			w.snapshot.History.events.terminal[w.team.Failure.Order] = terminalEvent{session: "other", failed: true}
			w.snapshot.Orders[0].Stages[0].SessionID = "other"
		},
		"other session":  func(w *Workspace) { w.snapshot.Orders[0].Stages[0].SessionID = "other" },
		"duplicate":      func(w *Workspace) { w.snapshot.Orders = append(w.snapshot.Orders, w.snapshot.Orders[0]) },
		"wrong model":    func(w *Workspace) { w.snapshot.Orders[0].Stages[0].Model = "wrong" },
		"wrong provider": func(w *Workspace) { w.snapshot.Orders[0].Stages[0].Provider = "wrong" },
		"running":        func(w *Workspace) { w.snapshot.Active = []Session{{ID: "session"}} },
		"active order":   func(w *Workspace) { w.snapshot.ActiveOrderIDs = []string{w.team.Failure.Order} },
		"pending": func(w *Workspace) {
			w.snapshot.PendingReviews = []loop.PendingReviewItem{{OrderID: w.team.Failure.Order}}
		},
		"reviewed": func(w *Workspace) { w.team.Steps[1].WasPending = true },
		"collision": func(w *Workspace) {
			w.snapshot.History.events.terminal[w.team.Failure.Order+"-retry"] = terminalEvent{}
		},
		"same reviewer": func(w *Workspace) { w.team.Steps[1].Review.Agent = w.team.Steps[1].Work.Agent },
	} {
		t.Run(name, func(t *testing.T) {
			w := recoveryFixture(t)
			mutate(&w)
			if w.canRecover() {
				t.Fatal("unsafe recovery")
			}
		})
	}
}

func TestTeamRecoveryWorker(t *testing.T) {
	w := recoveryFixture(t)
	store := runStore{filepath.Join(t.TempDir(), "run.json")}
	run := w.team
	run.confirmRetry = true
	if err := store.save(run); err != nil {
		t.Fatal(err)
	}
	load := func() *teamRun {
		r, err := store.load()
		if err != nil || r == nil || r.confirmRetry {
			t.Fatal("invalid checkpoint", err)
		}
		return r
	}
	r := load()
	r.Phase, r.Problem = executing, ""
	r.Steps[1].WorkModel = "changed"
	if store.change(r, halted) == nil {
		t.Fatal("accepted changed checkpoint")
	}
	r.Steps[1].WorkModel = "org/m"
	if err := store.change(r, halted); err != nil {
		t.Fatal(err)
	}
	if store.change(r, halted) == nil {
		t.Fatal("double approval")
	}
	w.team = load()
	w.snapshot.ActiveOrderIDs = []string{run.Failure.Order}
	if w.dispatchTeam() != nil || w.team.Phase != halted {
		t.Fatal("worker skipped live validation")
	}
	w.snapshot.ActiveOrderIDs = nil
	w.team = load()
	if w.dispatchTeam() == nil {
		t.Fatal("retry missing")
	}
	r = w.team
	x := &r.Steps[1]
	if r.Sending != run.Failure.Order+"-retry" || x.Work.ID != r.Sending || x.Review.ID != x.Work.ID+"-check" || x.Work.Prompt != run.Steps[1].Work.Prompt || strings.Count(x.Work.Prompt, "Upstream") != 1 || x.model() != "org/m" || !reflect.DeepEqual(r.Steps[0], run.Steps[0]) {
		t.Fatal("lost state", r)
	}
	if err := store.save(r); err != nil {
		t.Fatal(err)
	}
	w.team = load()
	if w.dispatchTeam() != nil {
		t.Fatal("replayed unacknowledged retry")
	}
	r.Sending = ""
	if r.next(w.snapshot) != nil {
		t.Fatal("dependent released early")
	}
	w.snapshot.PendingReviews = []loop.PendingReviewItem{{OrderID: x.Work.ID, WorktreeName: "branch"}}
	w.snapshot.Trees = []gitTree{{Name: "branch", Head: "abc"}}
	if r.next(w.snapshot) != &x.Review || x.Review.Agent != run.Steps[1].Review.Agent {
		t.Fatal("missing peer review")
	}
	x.Review.Sent = true
	w.snapshot.History.events.terminal[x.Review.ID] = terminalEvent{session: "review"}
	w.snapshot.History.Index = map[string]record{"review": {Body: `{"head":"abc","verdict":"pass","summary":"verified"}`}}
	if r.next(w.snapshot) != nil {
		t.Fatal("still pending merge")
	}
	w.snapshot.PendingReviews = nil
	w.snapshot.History.events.terminal[x.Work.ID] = terminalEvent{session: "retry"}
	if r.next(w.snapshot) != &r.Steps[2].Work {
		t.Fatal("dependency blocked")
	}
}

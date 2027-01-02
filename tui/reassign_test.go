package tui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"lazynoodle/loop"
)

func pausedReassignRun() *teamRun {
	r := newTeam("demo")
	r.acceptPlan(examplePlan)
	r.Phase, r.Paused, r.Scheduler = executing, true, "41"
	x := &r.Steps[0]
	x.Work.Agent, x.WorkModel, x.Review.Agent = "codex", "org/build", "claude"
	return r
}

func TestReassignResumeDispatch(t *testing.T) {
	dir := t.TempDir()
	s := runStore{filepath.Join(dir, "state.json")}
	r := pausedReassignRun()
	if err := s.save(r); err != nil {
		t.Fatal(err)
	}
	work := r.Steps[0].Work
	updated, err := s.reassign(r, "41", work.ID, "agy")
	if err != nil {
		t.Fatal(err)
	}
	if r.Steps[0].Work != work || r.Steps[0].WorkModel != "org/build" {
		t.Fatal("modified caller's snapshot")
	}
	if _, err := s.reassign(r, "41", work.ID, "codex"); err == nil {
		t.Fatal("stale view reverted reassignment")
	}
	r.Steps[0].Work.Agent, r.Steps[0].WorkModel = "agy", ""
	stored, err := s.load()
	if err != nil || !reflect.DeepEqual(updated, r) || !reflect.DeepEqual(stored, r) {
		t.Fatal("unexpected checkpoint", stored, err)
	}
	if _, err := s.togglePause(updated, "41"); err != nil {
		t.Fatal(err)
	}
	w := NewWorkspace(Options{RuntimeDir: dir, Client: supervisedClient(t, dir)})
	w.snapshot = supervisedBoard()
	if more, err := s.advance(&w, r.Plan.ID); err != nil || !more {
		t.Fatal(more, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "control.ndjson"))
	if err != nil {
		t.Fatal(err)
	}
	var cmd loop.ControlCommand
	if err := json.Unmarshal(data, &cmd); err != nil {
		t.Fatal(err)
	}
	if cmd.Action != "enqueue" || cmd.OrderID != work.ID || cmd.Provider != "agy" || cmd.Model != "default" || cmd.Prompt != work.Prompt {
		t.Fatal(cmd)
	}
}

func TestReassignRefusesUnsafeChanges(t *testing.T) {
	for _, name := range []string{
		"nil view", "scheduler", "stale model", "planning", "running", "sending", "failure",
		"ticket", "custom", "legacy", "policy", "review", "unknown order", "sent", "done",
		"round", "unknown provider", "empty provider", "same worker", "reviewer",
	} {
		t.Run(name, func(t *testing.T) {
			s := runStore{filepath.Join(t.TempDir(), "state.json")}
			r := pausedReassignRun()
			x := &r.Steps[0]
			pid, id, provider := r.Scheduler, x.Work.ID, "agy"
			switch name {
			case "scheduler":
				pid = "42"
			case "planning":
				r.Phase = planning
			case "running":
				r.Paused = false
			case "sending":
				r.Sending = r.Steps[1].Work.ID
			case "failure":
				y := &r.Steps[1]
				y.Work.Sent = true
				r.Failure = &teamFailure{2, y.Work.ID, "session"}
			case "ticket":
				r.Plan.ID = "lnw-123456789abcd"
				r.Ticket = &workSpec{}
			case "custom":
				r.Template = builtinCount
			case "legacy":
				r.Strict = false
			case "policy":
				r.PolicyHash = "bound"
			case "review":
				id = x.Review.ID
			case "unknown order":
				id = "missing"
			case "sent":
				x.Work.Sent = true
			case "done":
				x.Work.Done = true
			case "round":
				x.Rounds = []previousRound{{}}
			case "unknown provider":
				provider = "unknown"
			case "empty provider":
				provider = ""
			case "same worker":
				provider = x.Work.Agent
			case "reviewer":
				provider = x.Review.Agent
			}
			if err := s.save(r); err != nil {
				t.Fatal(err)
			}
			view, err := s.load()
			if err != nil {
				t.Fatal(err)
			}
			if name == "nil view" {
				view = nil
			} else if name == "stale model" {
				view.Steps[0].WorkModel = "other"
			}
			if _, err := s.reassign(view, pid, id, provider); err == nil {
				t.Fatal("accepted unsafe reassignment")
			}
			if got, err := s.load(); err != nil || !reflect.DeepEqual(got, r) {
				t.Fatal("checkpoint changed", got, err)
			}
		})
	}
}

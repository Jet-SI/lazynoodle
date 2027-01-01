package tui

import (
	"fmt"
	"slices"
	"strings"
)

// Only observe can record a recoverable stop. In executing phase the same
// evidence is a confirmed request awaiting revalidation by the worker.
type teamFailure struct {
	Step           int
	Order, Session string
}

func (t *teamRun) failedWork(s Snapshot, j *job) {
	t.stop(j.ID + tr(" 已失败或拒绝", " failed or rejected"))
	ev := s.History.events.terminal[j.ID]
	if !ev.failed || ev.rejected || ev.session == "" || t.Sending != "" {
		return
	}
	for i := range t.Steps {
		if j == &t.Steps[i].Work && j.ID == fmt.Sprintf("%s-%d", t.Plan.ID, i+1) {
			t.Failure = &teamFailure{i + 1, j.ID, ev.session}
			if t.failedStep() == nil {
				t.Failure = nil
			}
			return
		}
	}
}

func (t *teamRun) failedStep() *teamStep {
	f := t.Failure
	if f == nil || f.Step < 1 || f.Step > len(t.Steps) || f.Session == "" || f.Order != fmt.Sprintf("%s-%d", t.Plan.ID, f.Step) {
		return nil
	}
	x := &t.Steps[f.Step-1]
	if x.Work.ID != f.Order || !x.Work.Sent || x.Work.Done || x.WasPending || x.Head != "" || len(x.Rounds) != 0 || x.Verdict != (verdict{}) ||
		x.Review.ID != f.Order+"-check" || x.Review.Sent || x.Review.Done || x.Review.Prompt != "" ||
		x.Work.Agent == "" || x.Review.Agent == "" || x.Review.Agent == x.Work.Agent || one(x.Work.Prompt) == "" || !modelID.MatchString(x.model()) {
		return nil
	}
	for _, n := range x.After {
		d := t.Steps[n-1]
		if !d.Work.Done || d.Review.Sent && (!d.Review.Done || d.Verdict.Result != "pass" || d.Verdict.Head != d.Head) {
			return nil
		}
	}
	return x
}

func matchesFailure(s Snapshot, x *teamStep, session string) bool {
	j := x.Work
	e := s.History.events.terminal[j.ID]
	if !e.failed || e.rejected || e.session != session || s.History.events.decisions["session:"+session] != "" {
		return false
	}
	if ref, ok := s.History.events.stages[session]; ok && (ref.Order != j.ID || ref.Index != 0 || ref.Task != "" && ref.Task != "execute") {
		return false
	}
	if r, ok := s.History.Index[session]; ok && (r.Order != "" && r.Order != j.ID || r.Decision != "") {
		return false
	}
	found := false
	for _, o := range s.Orders {
		if o.ID != j.ID {
			continue
		}
		if found || o.Status != "failed" || len(o.Stages) != 1 {
			return false
		}
		a := o.Stages[0]
		if a.Status != "failed" || a.TaskKey != "execute" || a.Provider != j.Agent || a.Model != x.model() || a.Skill != "" || a.Prompt != j.Prompt || a.SessionID != "" && a.SessionID != session {
			return false
		}
		found = true
	}
	return found
}

func retryClear(s Snapshot, id, session string) bool {
	retry := id + "-retry"
	reserved := []string{id + "-check", retry, retry + "-check"}
	for _, key := range append(reserved, id) {
		if slices.Contains(s.ActiveOrderIDs, key) || slices.Contains(s.ActionNeeded, key) {
			return false
		}
		for _, p := range s.PendingReviews {
			if p.OrderID == key {
				return false
			}
		}
		if _, ok := s.History.events.terminal[key]; key != id && ok {
			return false
		}
	}
	for _, o := range s.Orders {
		if slices.Contains(reserved, o.ID) {
			return false
		}
	}
	for _, r := range s.History.Index {
		if slices.Contains(reserved, r.Order) {
			return false
		}
	}
	for _, r := range s.History.Records {
		if slices.Contains(reserved, r.Order) || r.Order == id && r.Decision != "" {
			return false
		}
	}
	for _, ref := range s.History.events.stages {
		if slices.Contains(reserved, ref.Order) {
			return false
		}
	}
	for _, a := range s.Active {
		if a.ID == session || a.ID == id || a.WorktreeName == id || strings.HasPrefix(a.ID, id+"-") || strings.HasPrefix(a.WorktreeName, id+"-") {
			return false
		}
	}
	return true
}

func (w Workspace) canRecover() bool {
	t, s := w.team, w.snapshot
	if t == nil || t.Ticket != nil || t.Failure == nil || (t.Phase != halted && t.Phase != executing) || !t.Strict || t.Sending != "" {
		return false
	}
	if w.err != nil || w.client == nil || t.Scheduler == "" || w.client.pid != t.Scheduler ||
		s.Mode != "supervised" || (s.LoopState != "running" && s.LoopState != "idle") || t.budgetReached(s.History) {
		return false
	}
	x := t.failedStep()
	return x != nil && matchesFailure(s, x, t.Failure.Session) && retryClear(s, x.Work.ID, t.Failure.Session)
}

func (w *Workspace) recoverJob() *job {
	t := w.team
	if !w.canRecover() {
		t.stop(tr("重试条件已变化，请核对订单和费用", "Retry blocked. Check order and budget."))
		return nil
	}
	x := t.failedStep()
	x.Work.ID += "-retry"
	x.Work.Sent = false
	x.Review.ID = x.Work.ID + "-check"
	t.Failure = nil
	return &x.Work
}

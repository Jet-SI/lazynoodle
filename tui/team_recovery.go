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
	if !ev.failed || ev.session == "" || s.retryBlocked(j.ID, ev.session) || t.Sending != "" {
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
	if !e.failed || e.session != session || s.retryBlocked(j.ID, session) {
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
	return x != nil && (t.Factory == nil || t.handoffHead(s) != "") && matchesFailure(s, x, t.Failure.Session) && retryClear(s, x.Work.ID, t.Failure.Session)
}

func (w *Workspace) recoverJob() *job {
	t := w.team
	if !w.canRecover() {
		t.stop(tr("重试条件已变化，请核对订单和费用", "Retry blocked. Check order and budget."))
		return nil
	}
	x := t.failedStep()
	if target := t.RetryAgent; target != "" {
		if target != w.retrySuggestion() {
			t.Phase, t.RetryAgent = halted, ""
			t.Problem = tr("替代执行者不可用，请重新确认", "Replacement unavailable. Confirm again.")
			return nil
		}
		x.setWorker(target)
		t.RetryAgent = ""
	}
	x.Work.ID += "-retry"
	x.Work.Sent = false
	x.Review.ID = x.Work.ID + "-check"
	t.Failure = nil
	return &x.Work
}

// Keep the failed job intact until the worker verifies the original stage.
// A replacement is a separate, explicit approval, never an automatic fallback.
func (t *teamRun) validReplacement(agent string) bool {
	if t.Factory != nil || agent == "" || !t.Strict || t.Ticket != nil || t.PolicyHash != "" || t.Template == builtinCount || t.Custom != (workflow{}) || !slices.Contains(agents, agent) {
		return false
	}
	x := t.failedStep()
	return x != nil && agent != x.Work.Agent && agent != x.Review.Agent
}

func (w Workspace) retrySuggestion() string {
	t := w.team
	if t == nil || !w.canRecover() || w.client.review == unknownReview {
		return ""
	}
	x := t.failedStep()
	// Workers start before the editor's Configure call. Use the supported
	// agent list in both processes. Excluding worker and reviewer leaves at
	// most one of the three providers.
	for _, p := range agents {
		if !t.validReplacement(p) || !w.canSuggest(p, x.Files == nil || len(x.Files) > 0) {
			continue
		}
		q := w.assignmentData().samples(w.snapshot, x.Role)[p]
		if q.knownResults() < 5 || q.passed*2 >= q.knownResults() {
			return p
		}
	}
	return ""
}

func (w *Workspace) confirmRecovery() bool {
	t := w.team
	defer func() { t.confirmRetry = false; t.retryChoice = "" }()
	if t.Factory != nil {
		if !t.confirmRetry || !w.canRecover() || t.retryChoice == "" || t.retryChoice != t.handoffHead(w.snapshot) {
			return false
		}
		t.Factory.ApprovedHead = t.retryChoice
		t.Phase, t.Problem = executing, ""
		return true
	}
	if !t.confirmRetry || !w.canRecover() || t.retryChoice != "" && t.retryChoice != w.retrySuggestion() {
		return false
	}
	t.Phase, t.Problem, t.RetryAgent = executing, "", t.retryChoice
	return true
}

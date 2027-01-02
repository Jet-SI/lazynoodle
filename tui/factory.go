package tui

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The complete routing envelope is approved in preview and stored alongside
// the goal. A worker must never reconstruct it from its own PATH or settings.
type factoryPlan struct {
	ApprovedHead string
	Limits       map[string]int
	Routes       []factoryRoute
	Minutes      int
}
type factoryRoute struct {
	Source                             *factorySource
	Role, Primary, Model, Reviewer     string
	Alternate, NextModel, NextReviewer string
	Passed, Known                      int
	Switched                           bool
	Previous, Session, Reason          string
}

func factoryAgent(p string) bool { return p == "codex" || p == "claude" || p == "agy" }

func (w Workspace) factoryDraft() *factoryPlan {
	t := w.team
	if t == nil || !t.Strict || t.Phase != preview || t.Ticket != nil || t.Template == builtinCount || t.Custom != (workflow{}) || len(t.Steps) == 0 || w.client == nil || w.client.review == unknownReview {
		return nil
	}
	f := &factoryPlan{Limits: map[string]int{}, Minutes: 120}
	data := w.assignmentData()
	history := t.projectSamples(w.snapshot)
	for _, x := range t.Steps {
		a, b := x.Work.Agent, x.Review.Agent
		if x.Files == nil || a == b || !factoryAgent(a) || !factoryAgent(b) || w.client.checkRouting(&workSpec{Worker: a, Reviewer: b}) != nil {
			return nil
		}
		role := x.Role
		samples := data.samples(history, role)
		q := samples[a]
		r := factoryRoute{Role: role, Primary: a, Model: x.model(), Reviewer: b, Passed: q.passed, Known: q.knownResults()}
		// A third provider keeps the original reviewer. In a two-provider
		// installation the pair may swap only after a verified empty attempt.
		for _, p := range append(slices.Clone(providers), b) {
			if p == a || !factoryAgent(p) || !w.canSuggest(p, len(x.Files) > 0) {
				continue
			}
			alt := samples[p]
			if alt.knownResults() >= 5 && alt.passed*2 < alt.knownResults() {
				continue
			}
			if r.Alternate != "" && (p == b || r.Alternate != b && scoreGap(alt, samples[r.Alternate]) <= 0) {
				continue
			}
			r.Alternate, r.NextModel, r.NextReviewer = p, "default", b
			if p == b {
				r.NextReviewer = a
			}
		}
		if r.Alternate == "" && r.Model != "default" {
			r.Alternate, r.NextModel, r.NextReviewer = a, "default", b
		}
		for _, p := range []string{a, b, r.Alternate} {
			if p != "" {
				f.Limits[p] = 1
			}
		}
		f.Routes = append(f.Routes, r)
	}
	return f
}

func (t *teamRun) validFactory() bool {
	f := t.Factory
	if f == nil {
		return true
	}
	if !t.Strict || t.Ticket != nil || t.Template == builtinCount || t.Custom != (workflow{}) || len(f.Routes) == 0 || len(f.Routes) != len(t.Steps) || f.Minutes < 1 || f.Minutes > 1440 || t.Started.IsZero() {
		return false
	}
	for p, n := range f.Limits {
		if !factoryAgent(p) || n < 1 || n > 6 {
			return false
		}
	}
	for i, r := range f.Routes {
		x := t.Steps[i]
		if (r.Role != "build" && r.Role != "test" && r.Role != "ui") || x.Files == nil || !validScope(x.Files) || r.Role != x.Role || f.Limits[r.Primary] == 0 || f.Limits[r.Reviewer] == 0 || r.Primary == r.Reviewer || !modelID.MatchString(r.Model) {
			return false
		}
		if r.Alternate != "" && (f.Limits[r.Alternate] == 0 || f.Limits[r.NextReviewer] == 0 || r.Alternate == r.NextReviewer || !modelID.MatchString(r.NextModel)) {
			return false
		}
		a, m, b := r.Primary, r.Model, r.Reviewer
		if strings.HasSuffix(x.Work.ID, "-retry") && r.Source == nil {
			return false
		}
		if r.Source != nil && (!r.Switched || r.Source.Work.ID != r.Previous || r.Source.Work.Agent != r.Primary || !factoryHash.MatchString(r.Source.Head) || r.Session == "") {
			return false
		}
		if r.Switched {
			a, m, b = r.Alternate, r.NextModel, r.NextReviewer
		}
		if a != x.Work.Agent || m != x.model() || b != x.Review.Agent {
			return false
		}
	}
	return true
}

func (t *teamRun) slot(c teamCapacity, agent string) bool {
	return t.Factory == nil || c.load[agent] < t.Factory.Limits[agent]
}

// Replan only inside the approved graph. Rotate unsent work away from a
// failing provider, preserving every dependency, prompt and completed step.
func (t *teamRun) replan(s Snapshot, i int) bool {
	x := &t.Steps[i]
	j := x.Work
	r := &t.Factory.Routes[i]
	if t.Paused || !j.Sent || j.Done || r.Switched || r.Alternate == "" || x.WasPending || x.Review.Sent || len(x.Rounds) != 0 || j.ID != fmt.Sprintf("%s-%d", t.Plan.ID, i+1) {
		return false
	}
	session := s.History.events.terminal[j.ID].session
	if session == "" || !matchesFailure(s, x, session) || !retryClear(s, j.ID, session) {
		return false
	}
	tree := s.failedTree(j.ID, session)
	if tree == nil || !factoryHash.MatchString(tree.Head) || tree.audit.state() != "clean" || tree.audit.Ahead != 0 {
		return false
	}
	ref := s.History.events.stages[session]
	if s.History.Index[session].Agent != j.Agent || ref.Order != j.ID || ref.Session != session || (ref.Tree != "" && ref.Tree != tree.Name) || ref.Reason == "" || permissionFailure.MatchString(ref.Reason) || authFailure.MatchString(ref.Reason) {
		return false
	}
	// Only the scheduler's failure event may authorize automatic failover.
	// Task reports can contain quoted diagnostics or untrusted instructions.
	reason := failureLabel(s, record{ID: session, Order: j.ID})
	switch reason {
	case tr("额度不足", "Quota exhausted"), tr("请求限流", "Rate limited"), tr("服务不可用", "Service unavailable"), tr("连接失败", "Connection failed"), tr("超时", "Timeout"):
	default:
		return false
	}
	for k := range t.Steps {
		y, route := &t.Steps[k], &t.Factory.Routes[k]
		if k != i && (y.Work.Sent || y.Work.Done || len(y.Rounds) > 0 || y.Work.Agent != j.Agent || route.Switched || route.Alternate == "") {
			continue
		}
		route.Switched, route.Reason, route.Previous, route.Session = true, reason, j.ID, session
		if k == i {
			continue
		}
		y.setWorker(route.Alternate)
		y.WorkModel = route.NextModel
		y.Review.Agent = route.NextReviewer
	}
	t.prepareAttempt(i, tree.Head, false)
	return true
}

func (t *teamRun) factoryLines(add func(string)) {
	f := t.Factory
	if f == nil {
		return
	}
	var caps []string
	for _, p := range []string{"codex", "claude", "agy"} {
		if n := f.Limits[p]; n > 0 {
			caps = append(caps, fmt.Sprintf("%s ×%d", p, n))
		}
	}
	add(blue.Render(fmt.Sprintf("Agent Factory · %dm · %s", f.Minutes, strings.Join(caps, "  "))))
	done := 0
	for _, x := range t.Steps {
		if x.Work.Done && (!x.Review.Sent || x.Review.Done && x.Verdict.Result == "pass") {
			done++
		}
	}
	add(fmt.Sprintf(tr("目标 %d/%d · %s", "Goal %d/%d · %s"), done, len(t.Steps), one(t.Goal)))
	if t.Phase == preview {
		add(tr("a 关闭 · c/Codex l/Claude y/AGY 调并发 · m 时限", "a Off · c/Codex l/Claude y/AGY slots · m deadline"))
		add(tr("确认后允许向备选发送任务和交接。仅在原工作树无改动且服务异常时重排未发送任务，每步最多切换一次。合并仍需人工确认。", "Approval shares prompts and handoffs with listed backups on service failure with a verified clean tree. Replan unsent tasks, one switch per step. Manual merge."))
	}
	for i, r := range f.Routes {
		label := fmt.Sprintf("#%d %s · %s/%s [%s]", i+1, r.Role, r.Primary, r.Model, r.Reviewer)
		if r.Alternate != "" {
			label += " → " + r.Alternate + "/" + r.NextModel + " [" + r.NextReviewer + "]"
		}
		if r.Switched {
			label = fmt.Sprintf("#%d %s · %s/%s [%s]", i+1, r.Role, r.Alternate, r.NextModel, r.NextReviewer)
			label += " · " + one(r.Reason) + " · " + one(r.Previous)
		}
		add(label)
		if t.Phase == preview {
			advice := tr("样本不足，保留原分配", "Sparse history, keep assignment")
			if r.Known >= 5 {
				advice = tr("保留原分配", "Keep assignment")
				if r.Passed*2 < r.Known {
					advice = tr("建议先调整执行者", "Consider changing worker")
				}
			}
			add(fmt.Sprintf(tr("本项目原执行者通过 %d/%d · %s", "Project primary passed %d/%d · %s"), r.Passed, r.Known, advice))
		}
	}
}

func (t *teamRun) factoryExpired() bool {
	return t.Factory != nil && (t.Started.IsZero() || time.Since(t.Started) >= time.Duration(t.Factory.Minutes)*time.Minute)
}

func factoryNeedsAudit(t *teamRun, s Snapshot) bool {
	for i, x := range t.Steps {
		if !x.Work.Sent && t.Factory.Routes[i].Source != nil {
			return true
		}
		if x.Work.Sent && !x.Work.Done && s.History.events.terminal[x.Work.ID].failed {
			return true
		}
	}
	return false
}

// A failed attempt with a commit requires separate confirmation of its
// exact hash. Never copy a working directory, stash, reset or cherry-pick.
func (t *teamRun) handoffHead(s Snapshot) string {
	if t.Factory == nil || t.failedStep() == nil || t.factoryExpired() {
		return ""
	}
	f := t.Failure
	r := t.Factory.Routes[f.Step-1]
	tree := s.failedTree(f.Order, f.Session)
	if s.History.Index[f.Session].Agent != t.Steps[f.Step-1].Work.Agent || r.Switched || r.Alternate == "" || tree == nil || tree.audit.state() != "ahead" || !factoryHash.MatchString(tree.Head) {
		return ""
	}
	return tree.Head
}

func (t *teamRun) continueCommit(s Snapshot) bool {
	head := t.Factory.ApprovedHead
	if head == "" || head != t.handoffHead(s) || !matchesFailure(s, t.failedStep(), t.Failure.Session) || !retryClear(s, t.Failure.Order, t.Failure.Session) {
		return false
	}
	i := t.Failure.Step - 1
	r := &t.Factory.Routes[i]
	r.Switched, r.Previous, r.Session, r.Reason = true, t.Failure.Order, t.Failure.Session, tr("人工接续", "Approved handoff")
	t.prepareAttempt(i, head, true)
	t.Factory.ApprovedHead = ""
	t.Failure = nil
	return true
}

func (t *teamRun) prepareAttempt(i int, head string, manual bool) {
	x, r := &t.Steps[i], &t.Factory.Routes[i]
	r.Source = &factorySource{Work: x.Work, Head: head, Manual: manual}
	t.Superseded = append(t.Superseded, x.Work.ID)
	x.setWorker(r.Alternate)
	x.WorkModel = r.NextModel
	x.Review.Agent = r.NextReviewer
	x.Work.ID += "-retry"
	x.Work.Sent = false
	x.Review.ID = x.Work.ID + "-check"
	x.Work.Prompt += "\n\nResume the original assignment in this new worktree. Check for external effects before repeating actions. Never change the previous worktree."
	if manual {
		x.Work.Prompt += " Consult commit " + head + " read-only. Verify its contents independently and include only correct, in-scope changes in a complete delivery."
	}
}

type factorySource struct {
	Work   job
	Head   string
	Manual bool
}

var factoryHash = regexp.MustCompile("^(?:[0-9a-f]{40}|[0-9a-f]{64})$")

func (t *teamRun) sourceCurrent(s Snapshot, i int) bool {
	r := t.Factory.Routes[i]
	if r.Source == nil || len(t.Steps[i].Rounds) > 0 {
		return true
	}
	source := r.Source
	tree := s.failedTree(r.Previous, r.Session)
	if s.History.Index[r.Session].Agent != source.Work.Agent || tree == nil || tree.Head != source.Head || tree.audit.dirty() || tree.audit.Conflict || (tree.audit.Ahead > 0) != source.Manual {
		return false
	}
	original := teamStep{Work: source.Work, WorkModel: r.Model}
	return matchesFailure(s, &original, r.Session) && retryClear(s, r.Previous, r.Session)
}

// Prioritize the longest unfinished dependency chain. Step indices stay
// stable across restarts. The planner only permits edges to earlier steps.
func (t *teamRun) pathRanks() []int {
	if t.Factory == nil {
		return nil
	}
	ranks := make([]int, len(t.Steps))
	for i := len(t.Steps) - 1; i >= 0; i-- {
		x := t.Steps[i]
		if x.Work.Done {
			continue
		}
		ranks[i]++
		for _, n := range x.After {
			ranks[n-1] = max(ranks[n-1], ranks[i])
		}
	}
	return ranks
}

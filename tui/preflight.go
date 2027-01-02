package tui

import (
	"fmt"
	"os/exec"
	"slices"
)

// Look only on this client's PATH. Never execute a provider or project wrapper.
// A scheduler may have a different PATH, so a missing binary is advisory.
func localProviders() map[string]bool {
	found := map[string]bool{}
	for _, name := range []string{"codex", "claude", "agy"} {
		_, err := exec.LookPath(name)
		found[name] = err == nil
	}
	return found
}

type recommendation struct{ reason, alternative string }

func (w Workspace) issue(agent string, write bool) string {
	if found, known := w.available[agent]; known && !found {
		return tr("本机未找到 CLI", "CLI not found locally")
	}
	if write && recentWriteDenial(w.snapshot.History, agent) {
		return tr("近期写入被拒", "Recent write denial")
	}
	return ""
}

func (w Workspace) recommend(agent string, write bool, exclude string) recommendation {
	r := recommendation{reason: w.issue(agent, write)}
	if r.reason == "" && write {
		if h := agentHealth(w.snapshot.History, agent); h.known() >= 5 && h.Score < 50 {
			r.reason = tr("近期成功率低于 50%", "Recent success below 50%")
		}
	}
	if r.reason == "" {
		return r
	}
	load := map[string]int{}
	for _, a := range w.snapshot.Active {
		load[a.Provider]++
	}
	for _, other := range providers {
		if other == agent || other == exclude || !w.canSuggest(other, write) {
			continue
		}
		if r.alternative == "" || load[other] < load[r.alternative] || load[other] == load[r.alternative] && betterRecord(w.snapshot.History, other, r.alternative) {
			r.alternative = other
		}
	}
	return r
}
func (r recommendation) label() string {
	if r.alternative == "" {
		return r.reason
	}
	return "F7 → " + r.alternative + " · " + r.reason
}
func (w Workspace) taskAdvice() recommendation {
	e := w.taskEditor
	if e.edit || !e.open || e.provider >= len(providers) {
		return recommendation{}
	}
	if e.plan != "" {
		return recommendation{}
	}
	role := ""
	if one(e.prompt) != "" {
		role = e.adviceRole()
	}
	return w.workerAdvice(w.assignmentData(), providers[e.provider], role, "", taskTypes[e.taskType] == "execute")
}

type taskChoice struct {
	provider, model int
	manual          bool
}

func (e TaskEditor) choice() taskChoice { return taskChoice{e.provider, e.model, e.manual} }

func (w *Workspace) applyAdvice() {
	e := &w.taskEditor
	if old := e.undoAdvice; old != nil && e.open && !e.edit && e.plan == "" {
		e.provider, e.model, e.manual = old.provider, old.model, old.manual
		e.undoAdvice = nil
		e.route()
		return
	}
	if agent := w.taskAdvice().alternative; agent != "" {
		old := e.choice()
		e.undoAdvice = &old
		e.provider = slices.Index(providers, agent)
		e.manual = true
		e.resetModel()
	}
}
func (w Workspace) stepAdvice(s teamStep, data assignmentData) (recommendation, recommendation) {
	write := s.Files == nil || len(s.Files) > 0
	writer := w.recommend(s.Work.Agent, write, "")
	if writer.reason != "" {
		// A missing worker may require moving the reviewer too. Include
		// earlier replacements from this wave when choosing between them.
		writer = w.workerAdvice(data, s.Work.Agent, s.Role, "", write)
	} else if s.model() == "default" {
		writer = w.workerAdvice(data, s.Work.Agent, s.Role, s.Review.Agent, write)
	}
	review := w.recommend(s.Review.Agent, false, s.Work.Agent)
	if writer.alternative != "" {
		// Keep the review independent, and display any reviewer change in advance.
		if writer.alternative == s.Review.Agent || review.reason != "" {
			review.alternative = ""
			for _, agent := range providers {
				if agent != writer.alternative && w.canSuggest(agent, false) {
					review.alternative = agent
					break
				}
			}
			if review.alternative == "" {
				writer.alternative = ""
			} else if review.reason == "" {
				review.reason = tr("独立审核", "Independent review")
			}
		}
	}
	return writer, review
}
func (w *Workspace) acceptAdvice() {
	t := w.team
	if t == nil || t.Phase != preview || t.Ticket != nil || t.PolicyHash != "" {
		return
	}
	if old := t.undoRoster; old != nil {
		t.undoRoster = nil
		if len(old) != len(t.Steps) {
			return
		}
		for i, x := range old {
			s := &t.Steps[i]
			s.Work.Agent, s.WorkModel, s.Review.Agent = x.Worker, x.Model, x.Reviewer
		}
		w.teamScroll = 0
		return
	}
	before := currentRoster(t.Steps)
	for i, advice := range w.planAdvice() {
		s := &w.team.Steps[i]
		writer, review := advice.worker, advice.review
		if writer.alternative != "" {
			s.setWorker(writer.alternative)
		}
		if review.alternative != "" {
			s.Review.Agent = review.alternative
		}
	}
	if !slices.Equal(before, currentRoster(t.Steps)) {
		t.undoRoster = before
	}
	w.teamScroll = 0
}

func (t *teamRun) cycleBudget() {
	levels := []int{0, 1, 5, 10, 25}
	t.BudgetUSD = levels[(slices.Index(levels, t.BudgetUSD)+1)%len(levels)]
}
func (t *teamRun) budgetLine(h archive) string {
	if t.BudgetUSD == 0 {
		return tr("F4 费用阈值 · 关闭", "F4 Spend threshold · off")
	}
	usd, n, total := teamSpend(t.Plan.ID, h)
	return fmt.Sprintf(tr("已报 $%.4f / $%d · %d/%d 会话有费用", "Reported $%.4f / $%d · %d/%d sessions priced"), usd, t.BudgetUSD, n, total)
}
func (t *teamRun) budgetReached(h archive) bool {
	if t.BudgetUSD <= 0 {
		return false
	}
	usd, _, _ := teamSpend(t.Plan.ID, h)
	return usd >= float64(t.BudgetUSD)
}

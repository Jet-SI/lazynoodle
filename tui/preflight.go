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
		if other == agent || other == exclude || !w.available[other] || w.issue(other, write) != "" {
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
	return w.recommend(providers[e.provider], taskTypes[e.taskType] == "execute", "")
}
func (w *Workspace) applyAdvice() {
	e := &w.taskEditor
	if agent := w.taskAdvice().alternative; agent != "" {
		e.provider = slices.Index(providers, agent)
		e.manual = true
		e.resetModel()
	}
}
func (w Workspace) stepAdvice(s teamStep) (recommendation, recommendation) {
	writer := w.recommend(s.Work.Agent, s.Files == nil || len(s.Files) > 0, "")
	review := w.recommend(s.Review.Agent, false, s.Work.Agent)
	if writer.alternative != "" {
		// Keep the review independent, and display any reviewer change in advance.
		if writer.alternative == s.Review.Agent || review.reason != "" {
			review.alternative = ""
			for _, agent := range providers {
				if agent != writer.alternative && w.available[agent] {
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
	for i := range w.team.Steps {
		s := &w.team.Steps[i]
		writer, review := w.stepAdvice(*s)
		if writer.alternative != "" {
			s.Work.Agent = writer.alternative
		}
		if review.alternative != "" {
			s.Review.Agent = review.alternative
		}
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

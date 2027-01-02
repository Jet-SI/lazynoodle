package tui

import (
	"fmt"
	"strings"
)

// Historical sessions may only have a title and an execute stage. Use the
// same local classification rules as the task editor, never report prose.
func archivedRole(r record) string {
	switch r.Step {
	case "review", "test", "ui", "build", "plan":
		return r.Step
	case "", "execute":
		if r.Title == "" || r.Title == r.Order || r.Title == r.ID {
			return ""
		}
		switch {
		case strings.HasPrefix(r.Title, "改进界面交互并测试："), strings.HasPrefix(r.Title, "Improve UI and verify:"):
			return "ui"
		case strings.HasPrefix(r.Title, "实现并验证："), strings.HasPrefix(r.Title, "Implement and verify:"):
			return "build"
		}
		return routeKind(r.Title, r.Step)
	}
	return ""
}

func (e TaskEditor) adviceRole() string {
	if e.preset > 0 && e.preset < len(templates) {
		return templates[e.preset]
	}
	if taskTypes[e.taskType] != "execute" {
		return taskTypes[e.taskType]
	}
	return routeKind(e.prompt, taskTypes[e.taskType])
}

type assignmentData struct {
	load    map[string]int
	records map[string]map[string]qualitySample
}

func (w Workspace) assignmentData() assignmentData {
	data := assignmentData{load: map[string]int{}, records: map[string]map[string]qualitySample{}}
	for _, a := range w.snapshot.Active {
		data.load[normalizeProvider(a.Provider)]++
	}
	return data
}

func (d assignmentData) samples(s Snapshot, role string) map[string]qualitySample {
	if result, ok := d.records[role]; ok {
		return result
	}
	result := map[string]qualitySample{}
	for _, q := range samplesForRole(s, 20, role) {
		result[q.name] = q
	}
	d.records[role] = result
	return result
}

func (q qualitySample) knownResults() int { return q.passed + q.failed + q.blocked }

// Compare only established samples. A small or missing sample is neutral.
func scoreGap(a, b qualitySample) int {
	if a.knownResults() < 5 || b.knownResults() < 5 {
		return 0
	}
	n, m := a.knownResults(), b.knownResults()
	return 100 * (a.passed*m - b.passed*n) / (n * m)
}

func (w Workspace) canSuggest(p string, write bool) bool {
	if !w.available[p] || w.issue(p, write) != "" {
		return false
	}
	if write {
		stats := agentHealth(w.snapshot.History, p)
		if stats.known() >= 5 && stats.Score < 50 {
			return false
		}
	}
	return w.client == nil || w.client.review != managedReview || p == "codex" || p == "claude"
}

func (w Workspace) workerAdvice(d assignmentData, agent, role, exclude string, write bool) recommendation {
	fallback := w.recommend(agent, write, exclude)
	if role == "" {
		return fallback
	}
	samples := d.samples(w.snapshot, role)
	best := ""
	for _, p := range providers {
		if p == agent || p == exclude || !w.canSuggest(p, write) {
			continue
		}
		q := samples[p]
		if q.knownResults() >= 5 && q.passed*2 < q.knownResults() {
			continue
		}
		if fallback.reason == "" {
			gap := scoreGap(q, samples[agent])
			if d.load[p] > d.load[agent] || gap < 0 || d.load[p] == d.load[agent] && gap < 20 {
				continue
			}
		}
		if best == "" || d.load[p] < d.load[best] || d.load[p] == d.load[best] && (scoreGap(q, samples[best]) > 0 || q.knownResults() >= 5 && samples[best].knownResults() < 5) {
			best = p
		}
	}
	if best == "" {
		return recommendation{reason: fallback.reason}
	}
	role = adviceRoleLabel(role)
	reason := fmt.Sprintf(tr("%s · 负载 %d→%d", "%s · Load %d→%d"), role, d.load[agent], d.load[best])
	if scoreGap(samples[best], samples[agent]) >= 20 {
		a, b := samples[agent], samples[best]
		reason = fmt.Sprintf(tr("%s · 同类成功 %d/%d→%d/%d", "%s · Success %d/%d→%d/%d"), role, a.passed, a.knownResults(), b.passed, b.knownResults())
	}
	if fallback.reason != "" {
		reason = fallback.reason + " · " + reason
	}
	return recommendation{alternative: best, reason: reason}
}

type stepRecommendation struct{ worker, review recommendation }

// Compute the preview and F7 changes from the same deterministic projection.
// Reserve capacity only inside a wave. A dependency is not a concurrent job.
func (w Workspace) planAdvice() []stepRecommendation {
	t := w.team
	if t == nil || t.Phase != preview || t.Ticket != nil || t.PolicyHash != "" {
		return nil
	}
	out := make([]stepRecommendation, len(t.Steps))
	data := w.assignmentData()
	for _, wave := range t.planWaves() {
		for _, n := range wave {
			s := t.Steps[n-1]
			a, b := w.stepAdvice(s, data)
			out[n-1] = stepRecommendation{a, b}
			data.load[nonEmpty(a.alternative, s.Work.Agent)]++
		}
		for _, n := range wave {
			data.load[nonEmpty(out[n-1].worker.alternative, t.Steps[n-1].Work.Agent)]--
		}
	}
	return out
}

func adviceRoleLabel(role string) string {
	switch role {
	case "ui":
		return tr("界面", "UI")
	case "build":
		return tr("开发", "Build")
	case "plan":
		return tr("规划", "Plan")
	case "review":
		return tr("审核", "Review")
	case "test":
		return tr("测试", "Test")
	}
	return role
}

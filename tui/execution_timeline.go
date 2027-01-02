package tui

import (
	"fmt"
	"slices"
	"time"

	"github.com/charmbracelet/x/ansi"
)

type stageEnd struct {
	at     time.Time
	order  string
	index  int
	failed bool
	reason string
}

type observedStep struct{ id, agent, wait string }
type executionHistory struct {
	steps   map[string]observedStep
	reviews map[string]bool
	live    map[string]time.Time
	changes []observation
}

// A snapshot only establishes when this board first saw a change. Never
// convert disappearance, a duration, or an idle timer into a completion.
func (w *Workspace) observeExecution(now time.Time) {
	old := w.execution
	next := executionHistory{steps: map[string]observedStep{}, reviews: map[string]bool{}, live: map[string]time.Time{}}
	add := func(agent, title, change string) {
		next.changes = append(next.changes, observation{now, one(agent), one(title), tr("观察 · ", "Seen · ") + change, 0})
	}
	for _, a := range w.snapshot.Active {
		if a.ID == "" || !isActiveStatus(a.Status) {
			continue
		}
		at := old.live[a.ID]
		if at.IsZero() {
			at = now
		}
		next.live[a.ID] = at
	}
	for _, p := range w.snapshot.PendingReviews {
		key := fmt.Sprintf("%s/%d/%s", p.OrderID, p.StageIndex, p.SessionID)
		if p.OrderID == "" || next.reviews[key] {
			continue
		}
		next.reviews[key] = true
		if !old.reviews[key] {
			add(p.Provider, nonEmpty(p.Title, p.OrderID), tr("等待审核", "Awaiting review"))
		}
	}
	if t := w.team; t != nil && t.Plan.ID != "" && (t.Phase == executing || t.Phase == halted) {
		for i, x := range t.Steps {
			if x.Work.ID == "" {
				continue
			}
			key := fmt.Sprintf("%s/%d", t.Plan.ID, i)
			title := fmt.Sprintf("#%d · %s", i+1, x.Work.ID)
			prev, known := old.steps[key]
			step := observedStep{id: x.Work.ID, agent: x.Work.Agent}
			if known && (step.id == prev.id || step.id == prev.id+"-retry") {
				if prev.agent != step.agent {
					add(step.agent, title, tr("改派 ", "Reassigned ")+one(prev.agent)+" → "+one(step.agent))
				} else if step.id != prev.id {
					add(step.agent, title, tr("重试", "Retry"))
				}
			}
			if !x.Work.Sent && !x.Work.Done && t.Phase == executing {
				step.wait = w.waitReason(t, x)
				if !known || step.wait != prev.wait {
					add(step.agent, title, step.wait)
				}
			}
			next.steps[key] = step
		}
	}
	next.changes = append(next.changes, old.changes...)
	next.changes = next.changes[:min(64, len(next.changes))]
	w.execution = next
}

func (w Workspace) executionEvents() []observation {
	events := slices.Clone(w.execution.changes)
	for _, a := range w.snapshot.Active {
		if at := w.execution.live[a.ID]; !at.IsZero() {
			label := tr("观察 · 执行中", "Seen · Active")
			if start := w.snapshot.History.liveStarts[a.ID]; !start.IsZero() {
				at, label = start, tr("启动 · 执行中", "Started · Active")
			}
			events = append(events, observation{at, one(a.Provider), one(nonEmpty(a.Title, a.ID)), label, 0})
		}
	}
	h := w.snapshot.History
	seen := map[string]bool{}
	for _, r := range h.Records {
		if r.ID == "" || seen[r.ID] || !w.execution.live[r.ID].IsZero() {
			continue
		}
		seen[r.ID] = true
		agent, title := one(r.Agent), one(nonEmpty(r.Title, r.ID))
		end := h.events.ends[r.ID]
		if !end.at.IsZero() && end.order == r.Order && end.index == r.Index && !end.at.Before(r.Started) {
			label, level := tr("阶段完成", "Stage completed"), 0
			outcome := deliveryReason(end.reason)
			switch {
			case end.failed && outcome == mergeFailed:
				label, level = tr("合并失败", "Merge failed"), unhealthy
			case end.failed && outcome == changesRequested:
				label, level = tr("要求返工", "Changes requested"), quiet
			case end.failed && outcome == deliveryRejected:
				label, level = tr("已拒绝", "Rejected"), quiet
			case end.failed:
				label, level = tr("阶段失败", "Stage failed"), unhealthy
			}
			if !r.Started.IsZero() {
				label += " · " + durationLabel(int64(end.at.Sub(r.Started)/time.Second))
			}
			events = append(events, observation{end.at, agent, title, label, level})
		}
		if !r.Started.IsZero() {
			events = append(events, observation{r.Started, agent, title, tr("启动", "Started"), 0})
		}
		if len(seen) >= 64 {
			break
		}
	}
	slices.SortStableFunc(events, func(a, b observation) int { return b.at.Compare(a.at) })
	return events
}

func (w Workspace) executionLines(width int) []string {
	var lines []string
	if w.err != nil {
		lines = append(lines, errorStyle.Render(fill(tr("刷新失败 · 上次快照", "Refresh failed · Last snapshot"), width)))
	}
	day := ""
	for _, e := range w.executionEvents() {
		date := e.at.Local().Format("2006-01-02")
		if date != day {
			day = date
			lines = append(lines, muted.Render(fill("─ "+day, width)))
		}
		label := blue.Render(e.change)
		if e.level == unhealthy {
			label = errorStyle.Render(e.change)
		} else if e.level == quiet {
			label = warnStyle.Render(e.change)
		}
		stamp := muted.Render(e.at.Local().Format("15:04:05"))
		lines = append(lines, ansi.Truncate(stamp+" "+label, width, "…"), ansi.Truncate("  "+titleStyle.Render(e.agent)+" · "+e.title, width, "…"))
	}
	if len(lines) == 0 {
		return []string{fill(tr("暂无执行记录", "No execution events"), width)}
	}
	return lines
}

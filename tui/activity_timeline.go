package tui

import (
	"slices"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// Keep observations in memory only. Disappearance from Active does not prove
// success, and attaching to a running project does not imply a new alert.
type observation struct {
	at                   time.Time
	agent, title, change string
	level                int
}

type activityHistory struct {
	levels  map[string]int
	changes []observation
}

func (w *Workspace) observeActivity() {
	now := w.alertTime()
	w.observeExecution(now)
	levels := make(map[string]int, len(w.snapshot.Active))
	var changes []observation
	for _, s := range w.snapshot.Active {
		if s.ID == "" || !isActiveStatus(s.Status) {
			continue
		}
		level := activity(s, now).level
		levels[s.ID] = level
		prev, known := w.historyActivity.levels[s.ID]
		if known && prev == level {
			continue
		}
		label := stallReason(s, now)
		if level == 0 {
			if !known {
				continue
			}
			label = tr("告警解除", "Alert cleared")
		} else if !known {
			label = tr("首次观察 · ", "First seen · ") + label
		}
		changes = append(changes, observation{now, one(s.Provider), one(nonEmpty(s.Title, s.ID)), label, level})
	}
	h := &w.historyActivity
	h.levels = levels
	if len(changes) > 0 {
		changes = append(changes, h.changes...)
		h.changes = changes[:min(len(changes), 64)]
	}
}

func (w Workspace) timelineLines(width int) []string {
	events := slices.Clone(w.historyActivity.changes)
	for _, a := range w.snapshot.Active {
		for _, e := range recentActivity(w.snapshot, a.ID) {
			if !e.At.IsZero() {
				events = append(events, observation{e.At, one(a.Provider), one(nonEmpty(a.Title, a.ID)), eventSummary(e), 0})
			}
		}
	}
	slices.SortStableFunc(events, func(a, b observation) int { return b.at.Compare(a.at) })
	var lines []string
	if w.err != nil {
		lines = append(lines, errorStyle.Render(fill(tr("刷新失败 · 上次快照", "Refresh failed · Last snapshot"), width)))
	}
	for _, e := range events {
		stamp := e.at.Local().Format("15:04:05")
		if width >= 48 {
			stamp = e.at.Local().Format("01-02 15:04:05")
		}
		heading := muted.Render(stamp) + " " + blue.Render(e.agent) + " · " + e.title
		body := e.change
		if e.level >= unhealthy {
			body = errorStyle.Render(body)
		} else if e.level == quiet {
			body = warnStyle.Render(body)
		}
		lines = append(lines, ansi.Truncate(heading, width, "…"), ansi.Truncate("  "+body, width, "…"))
	}
	if len(lines) == 0 {
		return []string{fill(tr("暂无带时间的事件", "No timestamped events"), width)}
	}
	return lines
}

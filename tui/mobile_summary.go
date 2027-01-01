package tui

import (
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func interrupted(text string) bool {
	return strings.EqualFold(strings.TrimSpace(text), "interrupted")
}

func sessionTiming(r record) string {
	var fields []string
	if !r.Started.IsZero() {
		fields = append(fields, r.Started.Local().Format("01-02 15:04"))
		if r.Seconds > 0 && r.Seconds < 86400 && !isActiveStatus(r.State) {
			fields = append(fields, "→", r.Started.Add(time.Duration(r.Seconds)*time.Second).Local().Format("15:04"))
		}
	}
	if r.Seconds > 0 {
		fields = append(fields, "·", durationLabel(r.Seconds))
	}
	return strings.TrimPrefix(strings.Join(fields, " "), "· ")
}

func (w Workspace) phoneSummary(r row, width int) []string {
	var lines []string
	add := func(text string) { lines = append(lines, strings.Split(ansi.Hardwrap(text, width, true), "\n")...) }
	if timing := sessionTiming(r.record); timing != "" {
		add(muted.Render(timing))
	}
	if r.State == "failed" || r.State == "error" {
		reason := failureLabel(w.snapshot, r.record)
		add(errorStyle.Render(reason) + " · " + failureAdvice(reason))
		if w.triage.marked(r.Order, r.ID) {
			add(muted.Render(w.triage[r.ID].label()))
		} else if len(w.incidents()) > 0 {
			add(blue.Render(tr("8 查看告警与处理选项", "8 Alerts and actions")))
		}
	} else if r.Order != "" {
		add(blue.Render(orderLifecycle(r.record, r.review >= 0 || r.State == "review", w.snapshot.evidence[r.Order].State)))
	}
	return lines
}

func (m triageMark) label() string {
	switch {
	case m.Resolved:
		return tr("已解决", "Resolved")
	case m.Ignored:
		return tr("已忽略", "Ignored")
	default:
		return tr("已归档", "Archived")
	}
}

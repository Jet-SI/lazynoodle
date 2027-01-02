package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/snapshot"
)

// The scheduler only releases a step when its declared predecessors finish.
// An old rejected round is not a prerequisite for its replacement.
func (w Workspace) waitReason(t *teamRun, step teamStep) string {
	reason, _ := w.waitTarget(t, step)
	return reason
}
func (w Workspace) waitTarget(t *teamRun, step teamStep) (string, string) {
	if t.Phase == preview {
		return tr("等待计划确认", "Awaiting plan approval"), ""
	}
	if t.Phase == halted || t.Failure != nil {
		return tr("团队已停止", "Team halted"), ""
	}
	if t.Paused || w.snapshot.LoopState == "paused" {
		return tr("调度已暂停", "Scheduling paused"), ""
	}
	var pending []string
	var target string
	for _, n := range step.After {
		dep := t.Steps[n-1]
		id := fmt.Sprintf("#%d", n)
		if dep.Review.Sent && !dep.Review.Done {
			if target == "" {
				target = dep.Review.ID
			}
			pending = append(pending, id+tr(" 审核", " review"))
		} else if !dep.Work.Done {
			if target == "" {
				target = dep.Work.ID
			}
			pending = append(pending, id)
		}
	}
	if len(pending) > 0 {
		return tr("等待依赖 ", "Waiting on ") + strings.Join(pending, ", "), target
	}
	if c := t.capacity(w.snapshot); c.full() {
		return c.label(), ""
	}
	return tr("等待调度", "Awaiting dispatch"), ""
}

func (r row) why() string {
	if r.alert.level != 0 {
		return ansi.Strip(r.alert.badge())
	}
	switch r.State {
	case "failed":
		return tr("执行失败", "Execution failed")
	case "review":
		return tr("等待审核", "Awaiting review")
	}
	return r.reason
}

// Only surface attributed tool and test records. JSON fallbacks can contain
// the whole invocation, including injected instructions and environment data.
func recentActivity(s Snapshot, id string) []EventLine {
	if id == "" {
		return nil
	}
	var events []EventLine
	add := func(e EventLine) {
		switch strings.ToLower(strings.TrimSpace(e.Label)) {
		case "test", "tests", "test_progress", "test_result":
		case "prompt", "think", "thinking", "cost":
			return
		default:
			if !toolEvent(e) {
				return
			}
		}
		e.Label = one(e.Label)
		e.Body = one(e.Body)
		if strings.HasPrefix(e.Body, "{") || strings.HasPrefix(e.Body, "[") {
			e.Body = ""
		}
		e.Body = ansi.Truncate(e.Body, 120, "…")
		e.Category = ""
		events = append(events, e)
	}
	for _, e := range s.activityTail[id] {
		add(e)
	}
	for _, e := range s.EventsBySession[id] {
		add(e)
	}
	for _, e := range s.FeedEvents {
		if e.SessionID == id {
			add(EventLine{At: e.At, Label: e.Label, Body: e.Body, Category: TraceFilter(e.Category)})
		}
	}
	slices.Reverse(events)
	slices.SortStableFunc(events, func(a, b EventLine) int { return b.At.Compare(a.At) })
	var out []EventLine
	for _, e := range events {
		if !slices.ContainsFunc(out, func(p EventLine) bool { return p.At.Equal(e.At) && p.Label == e.Label && p.Body == e.Body }) {
			out = append(out, e)
		}
		if len(out) == 4 {
			break
		}
	}
	return out
}

func visibleAction(raw string) string {
	text := one(raw)
	key, _, _ := strings.Cut(text, " ")
	switch strings.ToLower(strings.TrimSuffix(key, ":")) {
	case "think", "thinking", "prompt", "prompt_injected":
		return ""
	}
	return text
}

func eventSummary(e EventLine) string {
	label := e.Label
	switch strings.ToLower(label) {
	case "test_progress":
		label = tr("测试进度", "Tests")
	case "test_result":
		label = tr("测试结果", "Result")
	}
	return strings.TrimSpace(label + " " + e.Body)
}

func (w Workspace) activityLines(width int) []string {
	if w.executionOpen {
		return w.executionLines(width)
	}
	if w.timelineOpen {
		return w.timelineLines(width)
	}
	var lines []string
	push := func(text string) { lines = append(lines, ansi.Truncate(text, width, "…")) }
	if w.err != nil {
		push(errorStyle.Render(tr("刷新失败 · 上次快照", "Refresh failed · Last snapshot")))
	}
	now := w.alertTime()
	for _, a := range w.snapshot.Active {
		push(titleStyle.Render(one(a.Provider) + " · " + durationLabel(a.DurationSeconds) + " · " + one(nonEmpty(a.Title, a.ID))))
		if why := stallReason(a, now); why != "" {
			push(warnStyle.Render(why))
		}
		if action := visibleAction(a.CurrentAction); action != "" {
			push(blue.Render("› " + action))
		}
		for _, t := range w.snapshot.Trees {
			if a.WorktreeName == "" || t.Name != a.WorktreeName || !t.audit.dirty() {
				continue
			}
			d := t.audit
			push(fmt.Sprintf(tr("  工作树未提交 %d", "  Uncommitted in tree · %d"), d.Tracked+d.Untracked))
			for _, path := range d.Paths {
				if path != "" {
					push("  " + one(path))
				}
			}
			break
		}
		for _, e := range recentActivity(w.snapshot, a.ID) {
			stamp := ""
			if !e.At.IsZero() {
				stamp = e.At.Local().Format("15:04:05 ")
			}
			push(muted.Render(stamp) + eventSummary(e))
		}
		lines = append(lines, "")
	}
	for _, r := range w.rows {
		if why := r.why(); why != "" && r.alert.level == 0 {
			push(warnStyle.Render(why) + " · " + dependencyLabel(r))
		}
	}
	if len(lines) == 0 {
		push(tr("暂无活动", "No activity"))
	}
	return lines
}

func (w Workspace) activityScreen() string {
	n := w.height - 2
	lines := w.activityLines(w.width)
	off := min(w.activityOffset, max(0, len(lines)-n))
	title := tr("实时活动", "Live activity")
	if w.timelineOpen {
		title = tr("时间线", "Timeline")
	}
	if w.executionOpen {
		title = tr("执行时间线", "Execution")
	}
	out := []string{titleStyle.Render(fill(fmt.Sprintf("%s · %d/%d", title, min(off+n, len(lines)), len(lines)), w.width))}
	out = append(out, lines[off:min(off+n, len(lines))]...)
	for len(out) < n+1 {
		out = append(out, "")
	}
	return strings.Join(append(out, blue.Render(fill(w.activityHelp(), w.width))), "\n")
}

func (w Workspace) activityHelp() string {
	toggle := tr("t 时间线", "t Timeline")
	if w.timelineOpen {
		toggle = tr("t 按人", "t Agents")
	}
	if w.executionOpen {
		toggle = tr("e 按人  t 事件", "e Agents  t Events")
	} else {
		toggle += tr("  e 执行", "  e Runs")
	}
	return toggle + tr("  Esc 返回  ↑↓ 滚动  PgUp/Dn 翻页", "  Esc Back  ↑↓ Scroll  PgUp/Dn Page")
}

func (w *Workspace) activityInput(msg tea.Msg) bool {
	if !w.showActivity {
		return false
	}
	delta := 0
	switch m := msg.(type) {
	case tea.KeyPressMsg:
		switch m.String() {
		case "t":
			w.timelineOpen, w.executionOpen = !w.timelineOpen, false
			w.activityOffset = 0
			return true
		case "e":
			w.executionOpen, w.timelineOpen = !w.executionOpen, false
			w.activityOffset = 0
			return true
		case "ctrl+c":
			w.showActivity = false
			return false
		case "a", "q", "esc", "left":
			w.showActivity = false
			return true
		case "up", "k":
			delta = -1
		case "down", "j":
			delta = 1
		case "pgup":
			delta = 2 - w.height
		case "pgdown":
			delta = w.height - 2
		case "g":
			w.activityOffset = 0
			return true
		case "G":
			delta = 1 << 30
		default:
			return true
		}
	case tea.MouseWheelMsg:
		if m.Button == tea.MouseWheelUp {
			delta = -3
		} else if m.Button == tea.MouseWheelDown {
			delta = 3
		}
	case tea.MouseClickMsg:
		if m.Button == tea.MouseLeft && m.Y == 0 {
			w.timelineOpen, w.executionOpen = !w.timelineOpen && !w.executionOpen, w.timelineOpen
			w.activityOffset = 0
		}
		return true
	case tea.MouseMotionMsg, tea.MouseReleaseMsg, tea.PasteMsg:
		return true
	default:
		return false
	}
	end := max(0, len(w.activityLines(max(1, w.width)))-max(1, w.height-2))
	w.activityOffset = max(0, min(end, min(end, w.activityOffset)+delta))
	return true
}

// Supplement sparse snapshots only while the activity screen is open.
// Keep these tails separate from usage accounting and report selection.
func (s *Snapshot) supplementActivity(dir string) {
	s.activityTail = make(map[string][]EventLine)
	for _, a := range s.Active {
		if a.ID == "" || len(s.EventsBySession[a.ID]) > 0 {
			continue
		}
		if lines, err := snapshot.ReadSessionEvents(dir, a.ID); err == nil {
			s.activityTail[a.ID] = lines[max(0, len(lines)-32):]
		}
	}
}

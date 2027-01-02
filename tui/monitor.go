package tui

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/loop"
)

type incident struct{ id, session, agent, title, reason, prompt string }
type monitor struct {
	history     bool
	detail      *record
	pos, offset int
	confirm     *incident
	target      string
	notice      string
}

var singleOrder = regexp.MustCompile(`^execute-[0-9]+$`)

// Only consider an original single-task failure recorded by this scheduler.
// A quiet session is never sufficient evidence to start another worker.
func failedOrder(s Snapshot, id string) (incident, bool) {
	if s.Mode != "supervised" || (s.LoopState != "running" && s.LoopState != "idle") || !singleOrder.MatchString(id) {
		return incident{}, false
	}
	retry := id + "-retry"
	if slices.Contains(s.ActiveOrderIDs, id) || slices.Contains(s.ActiveOrderIDs, retry) {
		return incident{}, false
	}
	for _, r := range s.PendingReviews {
		if r.OrderID == id || r.OrderID == retry {
			return incident{}, false
		}
	}
	e := s.History.events.terminal[id]
	if !e.failed || e.session == "" || s.retryBlocked(id, e.session) {
		return incident{}, false
	}
	if _, ok := s.History.events.terminal[retry]; ok {
		return incident{}, false
	}
	for _, v := range s.Active {
		if v.ID == e.session || strings.HasPrefix(v.ID, id+"-") {
			return incident{}, false
		}
	}
	for _, r := range s.History.Records {
		if r.Order == retry {
			return incident{}, false
		}
	}
	var found incident
	for _, o := range s.Orders {
		if o.ID == retry {
			return incident{}, false
		}
		if o.ID != id {
			continue
		}
		if o.Status != "failed" || len(o.Stages) != 1 || found.id != "" {
			return incident{}, false
		}
		a := o.Stages[0]
		if a.Status != "failed" || a.TaskKey != "execute" || a.Skill != "" || a.SessionID != "" && a.SessionID != e.session || a.Provider == "" || one(a.Prompt) == "" || plain(a.Prompt) != a.Prompt {
			return incident{}, false
		}
		found = incident{id: id, session: e.session, agent: a.Provider, title: one(o.Title), reason: sessionFailure(s, e.session), prompt: a.Prompt}
	}
	return found, found.id != ""
}

func (w Workspace) incidents() []incident {
	var out []incident
	now := w.alertTime()
	for _, s := range w.snapshot.Active {
		if warning := stallReason(s, now); warning != "" {
			out = append(out, incident{id: s.ID, agent: s.Provider, title: one(nonEmpty(s.Title, s.CurrentAction)), reason: warning})
		}
	}
	for _, o := range w.snapshot.Orders {
		a, ok := failedStage(w.snapshot, o)
		if !ok || w.triage.marked(o.ID, a.SessionID) {
			continue
		}
		r := incident{id: o.ID, session: a.SessionID, agent: a.Provider, title: one(nonEmpty(o.Title, o.ID))}
		if !RetryOnce && w.err == nil && !w.attemptedTakeovers[o.ID] {
			if eligible, ok := failedOrder(w.snapshot, o.ID); ok {
				r = eligible
			}
		}
		r.reason = sessionFailure(w.snapshot, a.SessionID)
		out = append(out, r)
	}
	return out
}
func (w Workspace) replacements(r incident) []string {
	var choices []string
	for _, p := range providers {
		if p != r.agent && w.available[p] && w.issue(p, true) == "" {
			choices = append(choices, p)
		}
	}
	return choices
}

// Bridge only the exact failed Team session to the normal confirmation flow.
func (w Workspace) monitorSwitch(r incident) string {
	t := w.team
	if RetryOnce || t == nil || t.Phase != halted || t.Failure == nil || t.Failure.Order != r.id || t.Failure.Session != r.session || r.session == "" {
		return ""
	}
	return w.retrySuggestion()
}

func (w Workspace) liveAdvice(id string) string {
	for _, s := range w.snapshot.Active {
		if s.ID != id {
			continue
		}
		a := activity(s, w.alertTime())
		prefix := ""
		if a.level != quiet && a.idle > 0 {
			prefix = fmt.Sprintf(tr("静默 %s · ", "Idle %s · "), durationLabel(a.idle))
		}
		if s.Status == "spawning" {
			return prefix + tr("启动中，检查执行者登录和启动日志。", "Starting. Check sign-in and startup logs.")
		}
		if a.level == quiet {
			return tr("仍在运行。检查长命令或输入等待，不会重派。", "Still active. Check for long commands or input waits. No takeover.")
		}
		return prefix + tr("检查最后一条日志和进程状态，不会重派。", "Inspect the last log and process state. No takeover.")
	}
	return ""
}

func (w *Workspace) monitorKey(key string) tea.Cmd {
	m := w.monitor
	m.notice = ""
	if m.history {
		w.issueKey(key)
		return nil
	}
	if m.confirm != nil {
		r := *m.confirm
		switch key {
		case "esc", "left", "q", "f8", "ctrl+c":
			m.confirm = nil
			m.offset = 0
		case "j", "down":
			m.offset = min(m.offset+1, w.confirmLimit())
		case "k", "up":
			m.offset = max(0, min(m.offset, w.confirmLimit())-1)
		case "tab", "right":
			choices := w.replacements(r)
			if len(choices) > 0 {
				m.target = choices[(slices.Index(choices, m.target)+1)%len(choices)]
			}
		case "enter":
			w.monitor = nil
			if w.client == nil || w.err != nil || RetryOnce || !slices.Contains(w.replacements(r), m.target) {
				w.statusLine = tr("接管不可用", "Takeover unavailable")
				return nil
			}
			if w.attemptedTakeovers == nil {
				w.attemptedTakeovers = map[string]bool{}
			}
			// Suppress repeat confirmation before the scheduler snapshot catches up.
			w.attemptedTakeovers[r.id] = true
			return takeover(w.client, r, m.target)
		}
		return nil
	}
	if key == "h" {
		*m = monitor{history: true}
		return nil
	}
	rows := w.incidents()
	m.pos = min(max(0, len(rows)-1), m.pos)
	switch key {
	case "esc", "left", "q", "f8", "ctrl+c":
		w.monitor = nil
	case "j", "down":
		if m.pos+1 < len(rows) {
			m.pos++
		}
	case "k", "up":
		m.pos = max(0, m.pos-1)
	case "a", "i", "d", "s":
		if len(rows) > 0 && rows[m.pos].session != "" {
			w.triageKey(key, rows[m.pos].failureRecord())
		}
	case "enter", "right":
		if len(rows) == 0 {
			return nil
		}
		if target := w.monitorSwitch(rows[m.pos]); target != "" {
			w.monitor = nil
			w.teamOpen, w.teamScroll = true, 0
			w.team.confirmRetry, w.team.retryChoice = true, target
			return nil
		}
		if rows[m.pos].prompt != "" {
			r := rows[m.pos]
			if choices := w.replacements(r); len(choices) > 0 {
				m.confirm = &r
				m.target = choices[0]
			}
		}
	}
	return nil
}

func takeover(c *Client, r incident, target string) tea.Cmd {
	return func() tea.Msg {
		result := controlResultMsg{action: tr("接管", "Takeover")}
		s, err := c.load("")
		if err != nil {
			result.err = err
			return result
		}
		s.History = loadArchive(c.dir, archive{}, s)
		if s.History.events.file == nil {
			result.err = fmt.Errorf("%s", tr("无法确认调度记录，请刷新", "Could not verify the event log. Refresh first."))
			return result
		}
		if current, ok := failedOrder(s, r.id); !ok || current != r || target == r.agent || target == "" {
			result.err = fmt.Errorf("%s", tr("工单已变化或不符合接管条件，请刷新", "Order changed or no longer eligible. Refresh first."))
			return result
		}
		now := time.Now().UTC()
		cmd := loop.ControlCommand{ID: fmt.Sprintf("tui-%d", now.UnixNano()), At: now, Action: "enqueue", OrderID: r.id + "-retry", TaskKey: "execute", Provider: target, Model: "default", Prompt: r.prompt}
		result.err = c.post(cmd, s.Mode)
		return result
	}
}

func (w Workspace) confirmLines() []string {
	width, _ := w.issueLayout()
	r := w.monitor.confirm
	var lines []string
	add := func(s string) { lines = append(lines, strings.Split(ansi.Hardwrap(s, width-2, true), "\n")...) }
	add(warnStyle.Render(tr("向另一执行者发送原始任务，默认模型。可能重复修改或计费，先检查旧工作树。", "Resends the original prompt using the default model. Check prior work for duplicate effects and charges.")))
	if w.compactTerminal() {
		add(tr("按 Enter 确认派发 → ", "Enter to dispatch to ") + one(w.monitor.target))
	}
	add(r.id)
	add(w.snapshot.recoveryPreview(r.id, r.session))
	add(r.prompt)

	return lines
}
func (w Workspace) confirmLimit() int {
	_, h := w.issueLayout()
	return max(0, len(w.confirmLines())-h)
}

func (w Workspace) monitorScreen() string {
	m := w.monitor
	if m.history {
		return w.issueScreen()
	}
	width, h := w.issueLayout()
	inner := width - 2
	var lines []string
	add := func(s string) { lines = append(lines, strings.Split(ansi.Hardwrap(s, inner, true), "\n")...) }
	title := tr(" F8 监控与接管 ", " F8 Monitor ")
	hint := tr("h 历史问题  j/k 选择  →/Enter 预览  ←/Esc 返回", "h History  j/k Select  →/Enter Inspect  ←/Esc Back")
	if m.confirm != nil {
		r := m.confirm
		title = tr(" 接管确认 ", " Confirm takeover ") + one(r.agent) + " → " + m.target + " "
		lines = w.confirmLines()
		start := min(m.offset, max(0, len(lines)-h))
		lines = lines[start:min(len(lines), start+h)]
		hint = tr("Tab 换执行者  Enter 派发  j/k 滚动  Esc 返回", "Tab Provider  Enter Send  j/k Scroll  Esc Back")
	} else {
		rows := w.incidents()
		if len(w.triage) > 0 && m.notice == "" {
			lines = append(lines, fill(tr("h 历史 → r 恢复归档或忽略项", "h History → r Restore hidden"), inner))
		}
		if len(rows) == 0 {
			add(tr("暂无活跃度告警或失败任务。", "No activity warnings or failures."))
		}
		if RetryOnce {
			add(tr("已开启自动重试，手动接管关闭。", "Automatic retry enabled. Manual takeover disabled."))
		}
		pos := min(m.pos, len(rows)-1)
		reserve := 5
		if w.compactTerminal() && h >= 9 {
			reserve = 7
		}
		visible := max(1, h-len(lines)-reserve)
		start := max(0, min(pos-visible/2, len(rows)-visible))
		for i := start; i < min(len(rows), start+visible); i++ {
			r := rows[i]
			line := fill(" "+one(r.agent)+" · "+r.reason+" · "+r.title, inner)
			if i == pos {
				line = selectedRow.Render(line)
			}
			lines = append(lines, line)
		}
		if pos >= 0 {
			r := rows[pos]
			if target := w.monitorSwitch(r); target != "" {
				lines = append(lines, blue.Render(fill(tr("Enter 改派预览 → ", "Enter Switch → ")+target, inner)))
			}
			if r.session != "" && h >= 9 {
				rec := w.snapshot.History.Index[r.session]
				if timing := sessionTiming(rec); timing != "" {
					add(muted.Render(timing))
				}
				add(failureAdvice(r.reason))
			}
			lines = append(lines, muted.Render(fill(one(r.id), inner)))
			if r.session == "" {
				add(w.liveAdvice(r.id))
			} else {
				lines = append(lines, fill(w.triageHint(r.failureRecord()), inner))
				if r.prompt != "" && len(w.replacements(r)) == 0 {
					add(tr("暂无可用的替代执行者", "No alternative provider available"))
				}
			}
		}
	}
	if m.notice != "" {
		lines = append([]string{fill(m.notice, inner)}, lines...)
	}
	if w.compactTerminal() {
		hint = w.alertFooter()
		title = strings.Replace(title, " F8 ", " 8 ", 1)
	}
	w.monitor = nil
	return w.overlay(panelFrame(title, "", lines, width, min(h, len(lines))+2, true), width, hint)
}

func (r incident) failureRecord() record { return record{ID: r.session, Order: r.id, State: "failed"} }

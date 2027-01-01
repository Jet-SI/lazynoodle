package tui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"slices"
	"strings"
)

func views(p int) []string {
	return [5][]string{
		{tr("当前任务", "Tasks"), tr("运行中", "Running"), tr("排队", "Queued")},
		{tr("工作流", "Workflow"), tr("Agent", "Agents"), tr("工作树", "Worktrees")},
		{tr("待审核", "Pending"), tr("已合并", "Merged"), tr("已拒绝", "Rejected")},
		{tr("历史", "History"), tr("成功", "Succeeded"), tr("失败", "Failed")},
		{tr("项目状态", "Project status")},
	}[p]
}

func (w Workspace) items(p int) []row {
	s := w.snapshot
	tab := w.tabs[p]
	var items []row
	switch {
	case p == 1 && tab == 1:
		busy := map[string]bool{}
		for _, v := range s.Active {
			busy[v.Provider] = true
			title := one(nonEmpty(v.Title, nonEmpty(v.DisplayName, v.ID)))
			r := entry(record{ID: v.ID, Tree: v.WorktreeName, Title: one(v.Provider) + " · " + title, Agent: v.Provider, Model: v.Model, State: v.Status, Seconds: v.DurationSeconds, Step: v.TaskKey, Action: one(v.CurrentAction)})
			items = append(items, r)
		}
		for _, name := range providers {
			if !busy[name] {
				x := entry(record{Title: name, Agent: name, State: "idle", Body: tr("没有运行中的会话", "No active sessions")})
				x.key = "provider:" + name
				items = append(items, x)
			}
		}
	case p == 1 && tab == 2:
		for _, t := range s.Trees {
			if w.leftovers && (t.audit.Owner != "" || t.audit.Equivalent) {
				continue
			}
			x := entry(record{Title: t.Name, State: "tree", Body: fmt.Sprintf(tr("分支   %s\n提交   %.10s\n目录   %s\n\nd 查看提交、未提交变更和未跟踪文件", "Branch      %s\nCommit      %.10s\nDirectory   %s\n\nd View commits, uncommitted changes and untracked files"), one(t.Branch), t.Head, one(t.Path))})
			x.key = "tree:" + t.Name
			x.path = t.Path
			x.audit = t.audit
			items = append(items, x)
		}
	case p == 2 && tab > 0:
		for _, v := range s.History.Records {
			if v.Decision == viewsState(tab) {
				v.State = v.Decision
				items = append(items, entry(v))
			}
		}
	default:
		for _, x := range w.allItems(p) {
			if p == 0 && tab > 0 {
				if tab == 1 && (x.review >= 0 || x.queue >= 0 || len(s.Active) == 0) {
					continue
				}
				if tab == 2 && (x.queue < 0 || isActiveStatus(x.State) || x.State == "failed" || x.State == "completed") {
					continue
				}
			}
			if p == 3 && tab > 0 {
				if tab == 1 && x.State != "done" && x.State != "completed" && x.State != "merged" {
					continue
				}
				if tab == 2 && x.State != "failed" && x.State != "error" {
					continue
				}
			}
			items = append(items, x)
		}
	}
	w.applyAlerts(items, p, tab)
	if p == 0 && tab != 2 || p == 1 && tab == 1 {
		priority := func(r row) int {
			if r.State == "failed" || r.State == "error" {
				return unhealthy
			}
			return r.alert.level
		}
		slices.SortStableFunc(items, func(a, b row) int { return priority(b) - priority(a) })
	}
	var filtered []row
	latest := map[string]string{}
	for _, record := range s.History.Records {
		if _, ok := latest[record.Tree]; !ok {
			latest[record.Tree] = record.ID
		}
	}
	for _, a := range s.Active {
		if a.WorktreeName != "" {
			latest[a.WorktreeName] = a.ID
		}
	}
	q := strings.ToLower(strings.TrimSpace(w.query[p]))
	for _, x := range items {
		for _, v := range s.Active {
			if x.ID == v.ID {
				x.Tree = v.WorktreeName
				break
			}
		}
		if x.Tree != "" && (x.review >= 0 || latest[x.Tree] == "" || latest[x.Tree] == x.ID) {
			for _, t := range s.Trees {
				if x.Tree == t.Name {
					x.path = t.Path
					x.audit = t.audit
					break
				}
			}
		}
		if q == "" || strings.Contains(strings.ToLower(strings.Join([]string{x.Title, x.Agent, x.ID, x.Order, x.State, x.Tree, x.Step}, " ")), q) {
			filtered = append(filtered, x)
		}
	}
	if p == 2 && tab == 0 {
		t := w.team
		if t == nil || t.Phase == proposed {
			t = w.lastTeam
		}
		if t != nil && t.Strict {
			for i := range filtered {
				r := &filtered[i]
				if slices.Contains(t.Superseded, r.Order) {
					r.Title = tr("旧稿 · ", "Superseded · ") + r.Title
				}
				for _, x := range t.Steps {
					if r.Order == x.Work.ID {
						r.Title = x.Verdict.label() + " · " + r.Title
					}
				}
			}
		}
	}
	if p == 3 && q == "" && tab == 0 {
		return w.historyGroups(filtered)
	}
	if p == 1 && tab == 0 && q == "" && len(w.graph.folded) > 0 {
		hidden := map[string]bool{}
		out := filtered[:0]
		for _, x := range filtered {
			if hidden[x.parent] || w.graph.folded[x.parent] {
				hidden[x.key] = true
				continue
			}
			if w.graph.folded[x.key] {
				x.Title = "▸ " + x.Title
			}
			out = append(out, x)
		}
		return out
	}
	return filtered
}
func viewsState(tab int) string {
	if tab == 1 {
		return "merged"
	}
	return "rejected"
}
func (w *Workspace) cycle(delta int) {
	p := w.page
	n := len(views(p))
	w.tabs[p] = (w.tabs[p] + delta + n) % n
	w.cursors[p] = 0
	w.query[p] = ""
	w.switchTo(p)
}
func (w *Workspace) filterInput(msg tea.Msg) bool {
	if !w.searching {
		return false
	}
	p := w.page
	switch m := msg.(type) {
	case tea.PasteMsg:
		w.query[p] += one(m.Content)
	case tea.KeyPressMsg:
		switch m.Code {
		case tea.KeyEsc:
			w.query[p] = w.beforeSearch
			w.searching = false
		case tea.KeyEnter:
			w.searching = false
			return true
		case tea.KeyBackspace:
			w.query[p] = dropLastRune(w.query[p])
		case tea.KeySpace:
			w.query[p] += " "
		default:
			w.query[p] += m.Text
		}
	case tea.MouseClickMsg, tea.MouseWheelMsg:
		return true
	default:
		return false
	}
	w.rows = nil
	w.pos = 0
	w.rebuild()
	return true
}
func (w Workspace) panelViews(a part) []string {
	labels := views(a.page)
	if w.studio.on && w.compactTerminal() && a.page == 3 {
		labels = []string{tr("全部", "All"), tr("成功", "Passed"), tr("失败", "Failed")}
	}
	s := w.snapshot
	if a.page == 0 && w.tabs[0] == 0 && w.query[0] == "" && len(s.Active)+len(s.Orders)+len(s.PendingReviews) == 0 && len(a.list) > 0 {
		labels[0] = tr("最近", "Recent")
	}
	return labels
}

func (w Workspace) panelTitle(p int, width int, labels []string) string {
	current := labels[w.tabs[p]]
	if w.studio.on {
		if p == 4 {
			current = tr("项目与报告", "Project & reports")
		}
		if w.query[p] != "" {
			return current + " /" + one(w.query[p])
		}
		if len(labels) == 1 {
			return current
		}
		if w.compactTerminal() && p != 1 {
			parts := slices.Clone(labels)
			parts[w.tabs[p]] = "[" + current + "]"
			tabs := strings.Join(parts, "  ")
			if ansi.StringWidth(tabs) <= width-4 {
				return tabs
			}
		}
		return fmt.Sprintf("%s ‹%d/%d›", current, w.tabs[p]+1, len(labels))
	}
	if w.query[p] != "" {
		return fmt.Sprintf("[%d] %s /%s", (p+1)%5+1, current, one(w.query[p]))
	}
	if len(labels) == 1 {
		return "[1] " + current
	}
	parts := append([]string{}, labels...)
	parts[w.tabs[p]] = current + "•"
	title := fmt.Sprintf("[%d] %s", (p+1)%5+1, strings.Join(parts, " · "))
	if ansi.StringWidth(title) > width-4 {
		title = fmt.Sprintf("[%d] %s ‹%d/%d›", (p+1)%5+1, current, w.tabs[p]+1, len(labels))
	}
	return title
}

func (w Workspace) empty(p int) string {
	if w.query[p] != "" {
		return tr("无匹配 · Esc 清除", "No matches · Esc Clear")
	}
	if p == 1 && w.leftovers {
		if w.snapshot.AuditError != "" {
			return w.snapshot.AuditError
		}
		return tr("暂无遗留候选", "No potential leftovers")
	}
	if w.tabs[p] != 0 {
		label := views(p)[w.tabs[p]]
		messages := [4][2]string{
			{"No running tasks", "No queued tasks"},
			{"No agents", "No worktrees"},
			{"No merged orders", "No rejected orders"},
			{"No successful tasks", "No failed tasks"},
		}
		return tr("暂无"+label+"记录", messages[p][w.tabs[p]-1])
	}
	return [5]string{
		tr("空闲 · n 新建  F5 团队", "Idle · n New  F5 Team"),
		tr("暂无工单", "No orders"),
		tr("暂无待审核任务", "No tasks awaiting review"),
		tr("暂无历史记录", "No history"),
		tr("暂无状态", "No status available"),
	}[p]
}
func (w Workspace) dialog() string {
	w.focus = true
	w.zoom = false
	l, r, h := w.cols()
	title := tr("发送指令", "Send instruction")
	hint := tr("Enter 发送  Esc 取消", "Enter Send  Esc Cancel")
	lines := []string{}
	if w.steerOpen {
		lines = append(lines, blue.Render(tr(" @ 选择目标 · ↑↓ 切换 · Enter 选中", " @ Choose target · ↑↓ Navigate · Enter Select")))
		input := strings.Split(ansi.Hardwrap(plain(w.steerInput)+"▏", r, false), "\n")
		lines = append(lines, input[max(0, len(input)-h+5):]...)
		if w.steerMentionOpen {
			start := max(0, w.steerMentionIndex-2)
			for i := start; i < min(len(w.steerMentionItems), start+h-len(input)-2); i++ {
				s := " @" + one(w.steerMentionItems[i])
				if i == w.steerMentionIndex {
					s = selectedRow.Render(s)
				}
				lines = append(lines, s)
			}
		} else {
			lines = append(lines, muted.Render(tr(" 目标  @", " Targets  @")+strings.Join(w.steerTargets(), "  @")))
		}
		if w.steerFailed {
			lines = append(lines, errorStyle.Render(one(w.statusLine)))
		}
	} else {
		title = map[string]string{"merge": tr("确认合并", "Confirm merge"), "reject": tr("确认拒绝并移除工作树", "Confirm rejection and worktree removal"), "request-changes": tr("要求返工", "Request changes")}[w.confirm]
		hint = tr("Enter 确认  Esc 取消", "Enter Confirm  Esc Cancel")
		lines = append(lines, titleStyle.Render(" "+one(w.review.Title)), " "+one(w.review.OrderID), " "+one(w.review.WorktreeName), "")
		if w.confirm == "merge" {
			lines = append(lines, w.snapshot.verificationLines(w.review.OrderID)...)
			if e, ok := w.snapshot.evidence[w.review.OrderID]; ok && e.State != "passed" {
				hint = tr("验收未通过 · Esc 返回", "Checks required · Esc Back")
			}
			t := w.team
			if t == nil || t.Phase == proposed {
				t = w.lastTeam
			}
			if note, blocked := t.mergeWarning(w.review.OrderID, w.reviewTree.Head); note != "" {
				lines = append(lines, warnStyle.Render(" "+note))
				if blocked {
					hint = tr("暂不可合并 · Esc 返回 · F5 查看", "Merge blocked · Esc Back · F5 Inspect")
				}
			}
		}
		if w.confirm == "request-changes" {
			lines = append(lines, warnStyle.Render(tr(" 返工会清理工作树，Esc 保留", " Requesting changes removes the worktree. Esc keeps it.")))
			lines = append(lines, tr(" 输入修改要求", " Describe the requested changes"))
			text := strings.Split(ansi.Hardwrap(plain(w.feedback)+"▏", r, false), "\n")
			lines = append(lines, text[max(0, len(text)-h+5):]...)
		}
		if w.confirm == "merge" || w.confirm == "reject" {
			if w.reviewTree.Head != "" {
				lines[2] += fmt.Sprintf("  @ %.9s", w.reviewTree.Head)
			}
			for _, t := range w.snapshot.Trees {
				if t.Name == w.review.WorktreeName {
					if w.reviewTree.Head != "" && (t.Head != w.reviewTree.Head || t.Branch != w.reviewTree.Branch) {
						lines[3] = errorStyle.Render(tr(" 提交已变化，请返回重新审核", " Commit changed. Reopen review."))
						break
					}
					if t.audit.dirty() {
						lines[3] = warnStyle.Render(tr(" 有未提交修改，请先保存并重新审核", " Save uncommitted changes and reopen review"))
					} else if t.audit.Problem != "" {
						lines[3] = warnStyle.Render(tr(" Git 状态未核验", " Git status unverified"))
					}
				}
			}
		}
		if w.confirm == "reject" {
			lines = append(lines, errorStyle.Render(tr(" 拒绝将删除工作树，Esc 保留", " Reject removes the worktree. Esc keeps it.")))
		}
	}
	out := panelFrame("─ "+title+" ", "", lines, r+4, h+2, true)
	if l > 0 {
		for i, line := range w.sidebar(l) {
			out[i] = line + " " + out[i]
		}
	}
	return strings.Join(append(out, fill(blue.Render(hint), w.width)), "\n")
}

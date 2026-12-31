package tui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"strings"
)

var views = [5][]string{{"任务", "运行中", "排队"}, {"工作流", "Agent", "工作树"}, {"待审核", "已合并", "已拒绝"}, {"历史", "成功", "失败"}, {"项目状态"}}

func (w Workspace) items(p int) []row {
	s := w.snapshot
	tab := w.tabs[p]
	var items []row
	switch {
	case p == 1 && tab == 1:
		for _, v := range s.Active {
			title := one(nonEmpty(v.Title, nonEmpty(v.DisplayName, v.ID)))
			r := entry(record{ID: v.ID, Tree: v.WorktreeName, Title: one(v.Provider) + " · " + title, Agent: v.Provider, Model: v.Model, State: v.Status, Seconds: v.DurationSeconds, Step: v.TaskKey, Action: one(v.CurrentAction)})
			items = append(items, r)
		}
	case p == 1 && tab == 2:
		for _, t := range s.Trees {
			if w.leftovers && t.audit.Owner != "" {
				continue
			}
			x := entry(record{Title: t.Name, State: "tree", Body: fmt.Sprintf("分支   %s\n提交   %.10s\n目录   %s\n\nd 查看提交、未提交变更和未跟踪文件", one(t.Branch), t.Head, one(t.Path))})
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
	n := len(views[p])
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
func (w Workspace) panelTitle(p int, width int) string {
	labels := views[p]
	current := labels[w.tabs[p]]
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
		return "无匹配 · Esc 清除"
	}
	if p == 1 && w.leftovers {
		if w.snapshot.AuditError != "" {
			return w.snapshot.AuditError
		}
		return "暂无遗留候选"
	}
	if w.tabs[p] != 0 {
		return "暂无" + views[p][w.tabs[p]] + "记录"
	}
	return emptyPanel[p]
}
func (w Workspace) dialog() string {
	w.focus = true
	w.zoom = false
	l, r, h := w.cols()
	title := "发送指令"
	hint := "Enter 发送  Esc 取消"
	lines := []string{}
	if w.steerOpen {
		lines = append(lines, blue.Render(" @ 选择目标 · ↑↓ 切换 · Enter 选中"))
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
			lines = append(lines, muted.Render(" 目标  @"+strings.Join(w.steerTargets(), "  @")))
		}
		if strings.HasPrefix(w.statusLine, "steer failed") {
			lines = append(lines, errorStyle.Render(one(w.statusLine)))
		}
	} else {
		title = map[string]string{"merge": "确认合并", "reject": "确认拒绝并移除工作树", "request-changes": "要求返工"}[w.confirm]
		hint = "Enter 确认  Esc 取消"
		lines = append(lines, titleStyle.Render(" "+one(w.review.Title)), " "+one(w.review.OrderID), " "+one(w.review.WorktreeName), "")
		if w.confirm == "request-changes" {
			lines = append(lines, " 输入修改要求")
			text := strings.Split(ansi.Hardwrap(plain(w.feedback)+"▏", r, false), "\n")
			lines = append(lines, text[max(0, len(text)-h+5):]...)
		}
		if w.confirm == "merge" || w.confirm == "reject" {
			for _, t := range w.snapshot.Trees {
				if t.Name == w.review.WorktreeName {
					if t.audit.dirty() {
						lines[3] = warnStyle.Render(" 有未提交修改，合并不包含这些文件")
					} else if t.audit.Problem != "" {
						lines[3] = warnStyle.Render(" Git 状态未核验")
					}
				}
			}
		}
		if w.confirm == "reject" {
			lines = append(lines, errorStyle.Render(" 拒绝会删除工作树及未提交内容"))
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

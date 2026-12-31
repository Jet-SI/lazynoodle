package tui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle"

	"path/filepath"
	"strings"
)

type reportCache struct {
	body  string
	width int
	lines []string
}

var order = []int{4, 0, 1, 2, 3}

func (w Workspace) project() string { return one(filepath.Base(filepath.Dir(w.runtimeDir))) }
func (w Workspace) allItems(p int) []row {
	s := w.snapshot
	if p == 4 {
		return []row{entry(record{ID: "root", Title: w.project(), State: s.LoopState, Body: fmt.Sprintf(tr("## 调度器\n%d 运行中 · %d 工单 · %d 待审核\n\n项目目录\n%s\n\n%s\n按 w 查看遗留候选，按 n 新建任务，p 暂停或恢复调度。", "## Scheduler\nRunning: %d · Orders: %d · Pending review: %d\n\nProject directory\n%s\n\n%s\nw View potential leftovers · n New task · p Pause/resume scheduling"), len(s.Active), len(s.Orders), len(s.PendingReviews), one(filepath.Dir(w.runtimeDir)), s.auditLabel())})}
	}
	if p == 0 {
		s.History.Records = nil
		live := rowsFor(s, p)
		out := live[:0]
		for _, r := range live {
			if r.review < 0 && r.State != "completed" && r.State != "cancelled" {
				out = append(out, r)
			}
		}
		return out
	}
	if p == 1 && !w.graph.withHistory && w.query[1] == "" {
		if t := w.currentTeam(); t != nil {
			return w.dependencyRows(t)
		}
		if len(s.Active)+len(s.Orders)+len(s.PendingReviews) > 0 {
			s.History.Records = nil
		} else if len(s.History.Records) > 0 {
			var group []record
			for _, r := range s.History.Records {
				if r.Order == s.History.Records[0].Order {
					group = append(group, r)
				}
			}
			s.History.Records = group
		}
	}
	return rowsFor(s, p)
}
func (w *Workspace) switchTo(i int) {
	w.statusLine = ""
	w.leftovers = false
	w.page = i
	w.activeTab = []Tab{TabFeed, TabQueue, TabReviews, TabFeed, TabFeed}[i]
	w.focus = false
	w.logs = false
	w.zoom = false
	w.deletePending = false
	w.rows = nil
	w.pos = w.cursors[i]
	w.rebuild()
}
func (w Workspace) cols() (int, int, int) {
	width := w.width
	h := max(1, w.height-3)
	if w.zoom || (width < 68 && w.graphOpen()) {
		return 0, width - 4, h
	}
	if width < 68 {
		if w.focus {
			return 0, width - 4, h
		}
		return width, 0, h
	}
	l := min(58, max(28, width*sidebarPercent/100))
	return l, width - l - 5, h
}

type part struct {
	page, y, h, start, pos int
	list                   []row
}

func (w Workspace) panes() []part {
	h := w.height - 1
	ids := order
	if h < 15 {
		ids = []int{w.page}
	}
	parts := []part{}
	for _, p := range ids {
		list := w.rows
		if p == 1 && w.tabs[1] == 0 && w.query[1] == "" && !w.searching {
			agents := w
			agents.tabs[1] = 1
			list = agents.items(1)
		} else if p != w.page {
			list = w.items(p)
		}
		parts = append(parts, part{page: p, h: 3, list: list, pos: min(w.cursors[p], max(0, len(list)-1))})
	}
	for extra := h - 3*len(parts); extra > 0; {
		best, score := 0, -1
		for i, a := range parts {
			need := len(a.list)
			if a.page == 4 {
				need = 2
				if w.snapshot.Leftovers > 0 || w.snapshot.Unchecked > 0 || w.snapshot.AuditError != "" {
					need++
				}
			}
			priority := 0
			if a.h-2 < need {
				priority = 1000 + min(200, need-a.h)
				if a.page == w.page {
					priority += 300
				}
				if a.page == 4 {
					priority = 1600
				}
				if a.page == 2 {
					priority += 220
				}
			}
			if a.page == 3 {
				priority += 1
			}
			if priority == 0 && len(parts) > 1 {
				continue
			}
			if priority > score {
				best = i
				score = priority
			}
		}
		if score <= 1 && len(parts) > 1 {
			// Share the remaining height among task, workflow and history panes.
			weights := [5]int{3, 5, 0, 4, 0}
			for i, a := range parts {
				if weights[a.page] == 0 {
					continue
				}
				if weights[parts[best].page]*a.h < weights[a.page]*parts[best].h {
					best = i
				}
			}
		}
		parts[best].h++
		extra--
	}
	y := 0
	for i, a := range parts {
		parts[i].y = y
		y += a.h
		count := a.h - 2
		parts[i].start = max(0, min(a.pos-count/2, len(a.list)-count))
	}
	return parts
}
func (w *Workspace) point(m tea.Mouse, delta int) {
	if w.width < 34 || w.height < 10 || m.Y >= w.height-1 {
		return
	}
	l, r, _ := w.cols()
	if m.X >= l && r > 0 {
		if w.graphOpen() {
			x := m.X - 2
			if l > 0 {
				x -= l + 1
			}
			w.graphPoint(x, m.Y-1, delta)
			return
		}
		w.focus = true
		if delta != 0 {
			w.pauseLog()
			end := w.maxOffset()
			w.scroll = max(0, min(end, min(end, w.scroll)+3*delta))
		}
		return
	}
	for _, a := range w.panes() {
		if m.Y < a.y || m.Y >= a.y+a.h {
			continue
		}
		if a.page == 1 && w.tabs[1] == 0 && m.Y > a.y && w.query[1] == "" && !w.searching {
			w.tabs[1] = 1
			w.switchTo(1)
		}
		if w.page != a.page || w.focus {
			w.switchTo(a.page)
		}
		if delta == 0 && m.Y == a.y && w.query[a.page] == "" {
			labels := w.panelViews(a)
			title := w.panelTitle(a.page, l, labels)
			for i, label := range labels {
				if j := strings.Index(title, label); j >= 0 {
					start := 2 + ansi.StringWidth(title[:j])
					if m.X >= start && m.X < start+ansi.StringWidth(label) {
						w.cycle(i - w.tabs[a.page])
						return
					}
				}
			}
		}
		if delta != 0 {
			w.choose(w.pos + delta)
		} else if i := m.Y - a.y - 1; i >= 0 && i < a.h-2 && i+a.start < len(a.list) {
			w.choose(a.start + i)
		}
		return
	}
}
func (w Workspace) sidebar(width int) []string {
	var lines []string
	for _, a := range w.panes() {
		p := a.page
		active := w.page == p
		var content []string
		title := w.panelTitle(p, width, w.panelViews(a))
		agentList := p == 1 && w.tabs[1] == 0 && w.query[1] == "" && !w.searching
		if agentList {
			title = tr("[3] Agent · 工作流", "[3] Agents · Workflow")
			a.pos = 0
			a.start = 0
		}
		if p == 1 && w.leftovers {
			title = tr("[3] 遗留工作树 · w 返回", "[3] Leftover worktrees · w Back")
		}
		counter := ""
		if p == 4 {
			content = []string{" " + fill(w.project()+" → "+w.snapshot.Branch, width-12) + " " + stateBadge(w.snapshot.LoopState), blue.Render(fmt.Sprintf(tr(" %d 运行  %d 工单  %d 待审", " Running %d  Orders %d  Review %d"), len(w.snapshot.Active), len(w.snapshot.Orders), len(w.snapshot.PendingReviews)))}
			if w.snapshot.Leftovers > 0 || w.snapshot.Unchecked > 0 || w.snapshot.AuditError != "" {
				info := fmt.Sprintf(tr(" w 遗留候选 %d · 待核 %d", " w Leftovers %d · Unchecked %d"), w.snapshot.Leftovers, w.snapshot.Unchecked)
				if w.snapshot.AuditError != "" {
					info = " " + w.snapshot.AuditError
				}
				content = append(content, warnStyle.Render(info))
			}
		} else if len(a.list) == 0 {
			content = []string{muted.Render(" " + w.empty(p))}
		} else {
			counter = fmt.Sprintf(" %d/%d ", a.pos+1, len(a.list))
			if agentList {
				counter = fmt.Sprintf(" %d ", len(a.list))
			}
			for i := a.start; i < min(len(a.list), a.start+a.h-2); i++ {
				item := a.list[i]
				label := item.prefix + one(item.Title)
				if p == 1 && w.tabs[p] == 0 && !strings.HasPrefix(item.key, "dep:") && item.Step != "" && item.prefix != "" && !strings.HasPrefix(item.key, "past:") {
					label = item.prefix + one(item.Step) + " · " + one(item.Agent)
				}
				if p == 3 && !item.Started.IsZero() {
					label = item.Started.Local().Format("15:04") + " " + label
				}
				badge := item.badge()
				text := fill(" "+label, width-5-ansi.StringWidth(badge))
				if active && i == a.pos && !agentList {
					text = selectedRow.Render(text)
				}
				content = append(content, text+" "+badge)
			}
		}
		lines = append(lines, panelFrame("─"+title+" ", counter, content, width, a.h, active && !w.focus)...)
	}
	for len(lines) < w.height-1 {
		lines = append(lines, fill("", width))
	}
	return lines
}
func (w Workspace) screen() string {
	width := w.width
	if width < 34 || w.height < 10 {
		return tr("请放大终端窗口 · q 退出", "Enlarge the terminal · q Quit")
	}
	if w.monitor != nil {
		return w.monitorScreen()
	}
	if w.picker.open {
		return w.projectScreen()
	}
	if w.teamOpen {
		return w.teamScreen()
	}
	if w.steerOpen || w.confirm != "" {
		return w.dialog()
	}
	if w.help {
		return w.helpScreen()
	}
	if w.taskEditor.open {
		return w.taskScreen()
	}
	l, r, h := w.cols()
	out := make([]string, h+2)
	if l > 0 {
		out = w.sidebar(l)
	}
	if r > 0 {
		var body []string
		if w.graphOpen() {
			body = w.drawGraph(r, h)
		} else {
			body = w.text(r)
		}
		off := min(w.scroll, max(0, len(body)-h))
		if w.logs && w.follow && w.patch == "" {
			off = max(0, len(body)-h)
		}
		title := tr("─[0] 任务详情 · 报告 ", "─[0] Task details · Report ")
		if w.page == 4 {
			title = tr("─[0] 项目详情 ", "─[0] Project details ")
		}
		if w.logs {
			title = tr("─[0] 会话日志 ", "─[0] Session logs ")
			if w.follow {
				title += tr("· 跟随 ", "· Following ")
			} else {
				title += tr("· 暂停滚动 ", "· Scroll paused ")
			}
		}
		if w.patch != "" {
			title = "─[0] Diff · " + w.patchTitle + " "
		}
		counter := ""
		if w.graphOpen() {
			title = tr("─[0] 工作流拓扑 ", "─[0] Workflow graph ")
			if w.dependencyGraph() {
				title += tr("· 任务依赖 ", "· Dependencies ")
			} else if !w.graph.withHistory && len(w.snapshot.Orders)+len(w.snapshot.Active)+len(w.snapshot.PendingReviews) == 0 {
				title += tr("· 最近一次 ", "· Latest ")
			} else if !w.graph.withHistory {
				title += tr("· 当前 ", "· Current ")
			} else {
				title += tr("· 含历史 ", "· With history ")
			}
			if w.graph.compact {
				title += tr("· 紧凑 ", "· Compact ")
			}
			if len(w.rows) > 0 {
				counter = fmt.Sprintf(" %d/%d ", w.pos+1, len(w.rows))
			}
		}
		if len(body) > h {
			counter = fmt.Sprintf(" %d–%d/%d ", off+1, off+h, len(body))
		}
		lines := []string{}
		for _, s := range body[off:min(len(body), off+h)] {
			lines = append(lines, " "+s)
		}
		gap := ""
		if l > 0 {
			gap = " "
		}
		for i, line := range panelFrame(title, counter, lines, r+4, h+2, w.focus) {
			out[i] += gap + line
		}
	}
	help := tr("n 新建  Enter 阅读  l 日志  p 暂停/恢复", "n New  Enter Read  l Logs  p Pause/resume")
	if w.page == 1 {
		help = tr("e 编辑  ⌫ 移除  → 阅读  n 新建", "e Edit  ⌫ Remove  → Read  n New")
	}
	if w.page == 2 && w.tabs[2] == 0 {
		help = tr("d 差异  m 合并  x 拒绝  c 返工  → 报告", "d Diff  m Merge  x Reject  c Request changes  → Report")
	}
	if w.page == 3 {
		help = tr("Enter 阅读  l 日志  n 新建", "Enter Read  l Logs  n New")
	}
	if w.page == 1 && w.tabs[1] != 0 {
		help = tr("d 差异  → 详情  l 日志", "d Diff  → Details  l Logs")
		if w.tabs[1] == 2 {
			help = tr("d 差异  w 遗留/全部  → 详情", "d Diff  w Leftovers/all  → Details")
		}
	}
	if w.focus {
		help = tr("Esc 返回  j/k 滚动  l 日志/报告", "Esc Back  j/k Scroll  l Logs/report")
	}
	if w.logs {
		help = tr("f 跟随/暂停滚动  l 报告  j/k 滚动  Esc 返回", "f Follow/pause  l Report  j/k Scroll  Esc Back")
	}
	help += tr("  [ ] 标签  / 搜索  ? 帮助  q 退出", "  [ ] Tabs  / Search  ? Help  q Quit")
	if w.patch != "" {
		help = tr("j/k 滚动  g/G 首尾  + 放大  q / Esc 返回", "j/k Scroll  g/G Top/bottom  + Zoom  q / Esc Back")
	}
	if w.query[w.page] != "" && !w.focus {
		help = tr("Esc 清除  ", "Esc Clear  ") + help
	}
	if w.graphOpen() {
		help = tr("方向键 选择  Enter 报告  l 日志  + 全屏  z 紧凑  t 历史  [ ] 标签  ? 帮助", "Arrows Select  Enter Report  l Logs  + Fullscreen  z Compact  t History  [ ] Tabs  ? Help")
		if width < 68 {
			help = tr("方向键  Enter 报告  z 紧凑  ? 帮助", "Arrows  Enter Report  z Compact  ? Help")
		}
	}
	if w.graphOpen() && w.freshBoard() {
		help = tr("F1 入门  n 新建  ? 帮助  q 退出", "F1 Guide  n New  ? Help  q Quit")
	}
	if w.height < 16 && !(w.graphOpen() && w.freshBoard()) {
		help = tr("1–5 面板  ", "1–5 Panels  ") + help
	}
	if w.draft != nil && w.patch == "" {
		help = tr("F4 恢复草稿  ", "F4 Resume draft  ") + help
	}
	if len(w.ProjectRoots) > 1 {
		help = tr("F6 项目  ", "F6 Projects  ") + help
	}
	if w.SkippedProjects > 0 {
		help = fmt.Sprintf(tr("跳过 %d 个无法连接的项目  ", "Skipped %d unavailable project(s)  "), w.SkippedProjects) + help
	}
	if w.team != nil {
		help = blue.Render("F5 "+tr("团队", "Team")+" · "+w.team.label()) + "  " + help
	}
	if n := len(w.incidents()); n > 0 {
		help = warnStyle.Render(fmt.Sprintf(tr("F8 关注 %d  ", "F8 Alerts %d  "), n)) + help
	}
	if w.statusLine != "" && w.patch == "" {
		help = one(w.statusLine) + "  " + help
	}
	if w.err != nil {
		help = errorStyle.Render(one(w.err.Error())) + "  " + help
	}
	if w.deletePending {
		help = tr("再次退格移除 ", "Press Backspace again to remove ") + one(w.deletePendingID)
	}
	if w.quitPending {
		help = tr("再按 Ctrl+C 退出面板", "Press Ctrl+C again to exit the dashboard")
	}
	if w.confirm != "" {
		help = one(w.confirmLabel())
	}

	if w.searching {
		help = "/ " + w.query[w.page] + tr("▏  Enter 保留  Esc 取消", "▏  Enter Keep  Esc Cancel")
	}
	out = append(out, blue.Render(fill(shortcutHints(help), width-8))+muted.Render("  "+noodle.ShortVersion()))
	return strings.Join(out, "\n")
}

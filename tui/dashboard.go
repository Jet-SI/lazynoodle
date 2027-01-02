package tui

import (
	tea "charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle"
	"slices"

	"path/filepath"
	"strings"
)

type reportCache struct {
	body  string
	width int
	lines []string
}

func (w Workspace) project() string { return one(filepath.Base(filepath.Dir(w.runtimeDir))) }
func (w Workspace) allItems(p int) []row {
	s := w.snapshot
	filtered := len(w.triage) > 0 && (p == 0 || p == 1 && !w.graph.withHistory && w.query[1] == "")
	if filtered {
		s = w.visibleOrders(s)
		// Idle graphs would otherwise redisplay the archived failure as recent history.
		s.History.Records = slices.DeleteFunc(slices.Clone(s.History.Records), func(r record) bool { return w.triage.marked(r.Order, r.ID) })
	}
	list := func() []row {
		rows := rowsFor(s, p)
		if filtered {
			return w.originalQueueRows(rows)
		}
		return rows
	}
	if p == 4 {
		return w.knowledge([]row{entry(record{ID: "root", Title: w.project(), State: s.LoopState, Body: fmt.Sprintf(tr("## 调度器\n%d 运行中 · %d 工单 · %d 待审核\n\n项目目录\n%s\n\n%s\n按 w 查看遗留候选，按 n 新建任务，p 暂停或恢复调度。", "## Scheduler\nRunning: %d · Orders: %d · Pending review: %d\n\nProject directory\n%s\n\n%s\nw View potential leftovers · n New task · p Pause/resume scheduling"), len(s.Active), len(s.Orders), len(s.PendingReviews), one(filepath.Dir(w.runtimeDir)), s.auditLabel())})})
	}
	if p == 0 {
		s.History.Records = nil
		live := list()
		out := live[:0]
		for _, r := range live {
			if r.review < 0 && r.State != "completed" && r.State != "cancelled" {
				out = append(out, r)
			}
		}
		return out
	}
	if p == 1 && !w.graph.withHistory && w.query[1] == "" {
		// Use the same visible orders for graph selection and rendering.
		// Keep the original snapshot for controls and review indexes.
		graphView := w
		graphView.snapshot = s
		if t := graphView.currentTeam(); t != nil {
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
	return list()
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
	h := max(1, w.height-3-w.navHeight())
	if w.zoom || (w.compactTerminal() && w.graphOpen()) {
		return 0, width - 4, h
	}
	if w.compactTerminal() {
		if w.focus {
			return 0, width - 4, h
		}
		return width, 0, h
	}
	l := w.sidebarWidth()
	return l, width - l - 5, h
}

type part struct {
	page, y, h, start, pos int
	list                   []row
}

func (w Workspace) panes() []part {
	h := w.height - 1 - w.navHeight()
	ids := []int{w.page}
	if w.page == 0 && h >= 15 {
		ids = []int{0, 1, 2}
		if w.compactTerminal() && h >= 18 && len(w.snapshot.History.Records) > 0 {
			ids = append(ids, 3)
		}
	}
	parts := []part{}
	for _, p := range ids {
		list := w.rows
		if w.page == 0 && p == 1 && w.tabs[1] == 0 && w.query[1] == "" && !w.searching {
			agents := w
			agents.tabs[1] = 1
			list = agents.items(1)
		} else if p != w.page {
			list = w.items(p)
		}
		parts = append(parts, part{page: p, h: 3, list: list, pos: min(w.cursors[p], max(0, len(list)-1))})
	}
	// On phones, reserve space for history only after current work and reviews.
	if len(parts) == 1 {
		parts[0].h = h
	} else if w.compactTerminal() {
		extra := h - 3*len(parts)
		for _, idx := range []int{0, 2, 1} {
			more := min(extra, max(0, len(parts[idx].list)-1))
			parts[idx].h += more
			extra -= more
		}
		if len(parts) == 4 {
			parts[3].h += extra
		}
	} else {
		for extra := h - 3*len(parts); extra > 0; {
			best, score := 0, -1
			for i, a := range parts {
				need := len(a.list)
				priority := 0
				if a.h-2 < need {
					priority = 1000 + min(200, need-a.h)
					if a.page == w.page {
						priority += 300
					}
					if a.page == 2 {
						priority += 220
					}
				}
				if priority > score {
					best = i
					score = priority
				}
			}
			if score == 0 {
				// Share the remaining height among task, agent and review panes.
				weights := [3]int{5, 2, 1}
				best = 0
				for i, a := range parts {
					if weights[parts[best].page]*a.h < weights[a.page]*parts[best].h {
						best = i
					}
				}
			}
			parts[best].h++
			extra--
		}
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
	if w.tooSmall() || m.X < 0 || m.X >= w.width || m.Y < 0 || m.Y >= w.height {
		return
	}
	if m.Y == w.height-1 && delta == 0 && w.showPhoneBar() {
		for i := 0; i < 5; i++ {
			if m.X < (i+1)*w.width/5 {
				if w.focus && i < 2 {
					w.pauseLog()
					end := w.maxOffset()
					w.scroll = max(0, min(end, min(w.scroll, end)+3*(2*i-1)))
					return
				}
				switch i {
				case 0:
					w.choose(w.pos - 1)
				case 1:
					w.choose(w.pos + 1)
				case 2:
					if w.focus {
						w.leaveReading()
					} else if len(w.rows) > 0 {
						w.readSelection()
					}
				case 3:
					w.monitor = &monitor{}
				case 4:
					w.openTask()
				}
				return
			}
		}
	}
	if m.Y < w.navHeight() {
		if m.Y == 0 && delta == 0 && w.navHeight() == 2 && m.X >= w.width-ansi.StringWidth(w.alertCount()) && m.X < w.width {
			w.monitor = &monitor{}
			return
		}
		if delta == 0 && m.Y == w.navHeight()-1 {
			w.navClick(m.X)
		}
		return
	}
	if m.Y >= w.height-1 {
		return
	}
	m.Y -= w.navHeight()
	l, r, _ := w.cols()
	if m.X >= l && r > 0 {
		if w.graphOpen() {
			x := m.X - 2
			if l > 0 {
				x -= l + 1
			}
			w.graphPointer(x, m.Y-1, delta, m.Mod&tea.ModShift != 0 || m.Button == tea.MouseWheelLeft || m.Button == tea.MouseWheelRight)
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
		if w.page == 0 && a.page == 3 && w.compactTerminal() {
			idx := m.Y - a.y - 1
			w.switchTo(3)
			if delta == 0 && m.Y > a.y && m.Y < a.y+a.h-1 && idx >= 0 && idx < len(a.list) {
				w.choose(idx)
				w.readSelection()
			}
			return
		}
		if w.page == 0 && a.page == 1 && w.tabs[1] == 0 && m.Y > a.y && w.query[1] == "" && !w.searching {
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
func (r row) canPulse(badge string) bool {
	return runningState(r.State) && r.alert.level == 0 && badge == stateBadge(r.State)
}

func (a part) visibleRows(w Workspace) (int, []row) {
	start := a.start
	if w.page == 0 && ((a.page == 1 && w.tabs[1] == 0 && w.query[1] == "" && !w.searching) || (a.page == 3 && w.compactTerminal())) {
		start = 0
	}
	return start, a.list[start:min(len(a.list), start+max(0, a.h-2))]
}

func (w Workspace) sidebar(width int) []string {
	var lines []string
	for _, a := range w.panes() {
		p := a.page
		active := w.page == p
		var content []string
		title := w.panelTitle(p, width, w.panelViews(a))
		agentList := w.page == 0 && p == 1 && w.tabs[1] == 0 && w.query[1] == "" && !w.searching
		if agentList {
			title = tr("执行者", "Agents")
			a.pos = 0
		}
		if p == 1 && w.leftovers {
			title = tr("遗留工作树 · w 返回", "Leftover worktrees · w Back")
		}
		recent := w.compactTerminal() && w.page == 0 && p == 3
		if recent {
			title = tr("最近记录", "Recent runs")
		}
		counter := ""
		if len(a.list) == 0 {
			content = []string{muted.Render(" " + w.empty(p))}
		} else {
			counter = fmt.Sprintf(" %d/%d ", a.pos+1, len(a.list))
			if agentList {
				counter = fmt.Sprintf(" %d ", len(a.list))
			}
			start, rows := a.visibleRows(w)
			for offset, item := range rows {
				i := start + offset
				label := item.prefix + one(item.Title)
				if p == 1 && w.tabs[p] == 0 && !strings.HasPrefix(item.key, "dep:") && item.Step != "" && item.prefix != "" && !strings.HasPrefix(item.key, "past:") {
					label = item.prefix + one(item.Step) + " · " + one(item.Agent)
				}
				if p == 3 && !item.Started.IsZero() {
					label = item.Started.Local().Format("15:04") + " " + label
				}
				badge := item.badge()
				if p == 1 && strings.HasPrefix(item.key, "dep:") {
					label = dependencyLabel(item)
					badge = dependencyStatus(item)
				}
				if w.motion.effects.pulse && item.canPulse(badge) {
					badge = w.liveStyle().Render(ansi.Strip(badge))
				}
				// Preserve delivery and alert badges when they take precedence over completion.
				if (item.State == "completed" || item.State == "done") && item.alert.level == 0 && item.audit.Base == "" && item.Decision == "" {
					badge = stateBadge(item.State)
				}
				if p == 3 && w.triage.marked(item.Order, item.ID) {
					badge = muted.Render(w.triage[item.ID].label())
				}
				space := width - 5 - ansi.StringWidth(badge)
				var text string
				if active && i == a.pos && !agentList {
					text = selectedRow.Render(fill("›"+label, space))
				} else {
					text = fill(" "+label, space)
				}
				content = append(content, text+" "+badge)
			}
		}
		lines = append(lines, w.panel("─"+title+" ", counter, content, width, a.h, active && !w.focus)...)
	}
	for len(lines) < w.height-1-w.navHeight() {
		lines = append(lines, fill("", width))
	}
	return lines
}
func (w Workspace) screen() string {
	width := w.width
	if w.tooSmall() {
		return w.sizeNotice()
	}
	if w.controlNode != nil {
		return w.nodeScreen()
	}
	if w.showActivity {
		return w.activityScreen()
	}
	if w.pool != nil {
		return w.workScreen()
	}
	if w.checks.open {
		return w.checksScreen()
	}
	if content := w.devScreen(); content != "" {
		return content
	}
	if w.settings != nil {
		panel := *w.settings
		panel.width, panel.height = w.width, w.height
		w.settings = nil
		box, footer := panel.render()
		return w.overlay(box, panel.boxWidth(), footer)
	}
	if w.studio.menu != "" {
		return w.menuScreen()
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
		if w.page == 4 {
			title = tr("─ 知识库 · 只读 ", "─ Knowledge · Read only ")
		}
		if w.page == 3 {
			title = tr("─ 实验室 · 会话分析 ", "─ Lab · Session analysis ")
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
			} else if !w.graph.withHistory && len(w.visibleOrders(w.snapshot).Orders)+len(w.snapshot.Active)+len(w.snapshot.PendingReviews) == 0 {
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
			if w.draggingSplit {
				gap = blue.Render("┃")
			}
			hint := tr(" 拖动或 <> 调宽 ", " Drag or <> resize ")
			if ansi.StringWidth(hint+counter) <= r+2 {
				counter = hint + counter
			}
		}
		for i, line := range w.panel(title, counter, lines, r+4, h+2, w.focus) {
			if l > 0 && i == (h+2)/2 {
				out[i] += blue.Render("↔") + line
			} else {
				out[i] += gap + line
			}
		}
	}
	read := tr("→/Enter 阅读", "→/Enter Read")
	back := tr("←/Esc 返回", "←/Esc Back")
	help := read + tr("  n 新建  l 日志  p 暂停/恢复", "  n New  l Logs  p Pause/resume")
	switch w.page {
	case 1:
		help = read + tr("  d 差异  l 日志", "  d Diff  l Logs")
		if w.tabs[1] == 2 {
			help = read + tr("  d 差异  w 遗留/全部", "  d Diff  w Leftovers/all")
		}
	case 2:
		if w.tabs[2] == 0 {
			help = read + tr("  d 差异  m 合并  x 拒绝  c 返工", "  d Diff  m Merge  x Reject  c Request changes")
		}
	case 3:
		help = read + tr("  l 日志  n 新建", "  l Logs  n New")
		if len(w.rows) > 0 && w.rows[w.pos].group != "" {
			help = read + tr("  空格 展开/折叠", "  Space Expand/fold")
		}
	}
	if w.focus {
		help = back + tr("  j/k 滚动  l 日志/报告", "  j/k Scroll  l Logs/report")
	}
	if w.logs {
		help = back + tr("  f 跟随/暂停滚动  l 报告  j/k 滚动", "  f Follow/pause  l Report  j/k Scroll")
	}
	help += tr("  [ ] 标签  / 搜索  ? 帮助  q 退出", "  [ ] Tabs  / Search  ? Help  q Quit")
	if w.patch != "" {
		help = back + tr("  j/k 滚动  g/G 首尾  + 放大", "  j/k Scroll  g/G Top/bottom  + Zoom")
	}
	if w.query[w.page] != "" && !w.focus {
		help = tr("Esc 清除  ", "Esc Clear  ") + help
	}
	if w.graphOpen() {
		help = read + tr("  ↑↓ 选择  Shift+←/→ 横移  l 日志  + 全屏  z 紧凑  t 历史  [ ] 标签  ? 帮助", "  ↑↓ Select  Shift+←/→ Navigate  l Logs  + Fullscreen  z Compact  t History  [ ] Tabs  ? Help")
	}
	if w.graphOpen() && w.dependencyGraph() {
		help = read + tr("  ↑↓ 节点  Shift+←/→ 同层", "  ↑↓ Nodes  Shift+←/→ Peers")
		if _, cards := w.cardLayout(r, h); !cards {
			help = read + tr("  ↑↓ 逐项  Shift+←/→ 依赖", "  ↑↓ Rows  Shift+←/→ Dependencies")
		}
		if w.pos >= 0 && w.pos < len(w.rows) && w.rows[w.pos].graphData.blocker != "" {
			help = tr("Shift+B 阻塞源  ", "Shift+B Blocker  ") + help
		}
		if w.zoom {
			help += tr("  + 还原", "  + Restore")
		} else {
			help += tr("  PgUp/Dn 正文  + 全图", "  PgUp/Dn Text  + Graph")
		}
		help += tr("  z 紧凑  ? 帮助", "  z Compact  ? Help")
	}
	if w.graphOpen() {
		help = tr("i 操作  a 活动  ", "i Actions  a Activity  ") + help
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
		teamKey := "F5 "
		if w.compactTerminal() {
			teamKey = "6 "
		}
		help = blue.Render(teamKey+tr("团队", "Team")+" · "+w.team.label()) + "  " + help
	}
	if n := len(w.incidents()); n > 0 {
		help = warnStyle.Render(fmt.Sprintf(tr("F8 关注 %d  ", "F8 Alerts %d  "), n)) + help
	}
	if w.OwnsScheduler && w.patch == "" {
		help = tr("q 退出并停调度器  ", "q Stop & quit  ") + strings.TrimSuffix(help, tr("  q 退出", "  q Quit"))
	}
	if w.UpdateNotice != "" && w.patch == "" {
		help = w.UpdateNotice + "  " + help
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
	if w.statusLine == "" && w.err == nil && !w.searching && !w.quitPending && !w.deletePending && w.patch == "" {
		help = "^P " + tr("命令", "Menu") + "  " + help
	}
	footer := blue.Render(fill(shortcutHints(help), width-2-ansi.StringWidth(noodle.ShortVersion()))) + muted.Render("  "+noodle.ShortVersion())
	if w.showPhoneBar() {
		footer = w.phoneFooter()
	}
	out = append(w.navigation(), out...)
	out = append(out, footer)
	return strings.Join(out, "\n")
}

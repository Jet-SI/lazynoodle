package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Keep the board in place while a modal owns input. Cut in display cells,
// padding any wide glyph bisected by the border on either side.
func (w Workspace) overlay(box []string, width int, footer string) string {
	w.help = false
	w.taskEditor.open = false
	base := strings.Split(ansi.Strip(w.screen()), "\n")
	x := (w.width - width) / 2
	y := (w.height - 1 - len(box)) / 2
	shade := lipgloss.NewStyle().Foreground(lipgloss.Color("#646978"))
	for i, s := range base[:len(base)-1] {
		if i < y || i >= y+len(box) {
			base[i] = shade.Render(s)
			continue
		}
		left := ansi.Truncate(s, max(0, x-1), "")
		right := ansi.TruncateLeft(s, x+width+1, "")
		gap := max(0, w.width-x-width-ansi.StringWidth(right))
		base[i] = shade.Render(fill(left, x)) + box[i-y] + shade.Render(fill(strings.Repeat(" ", gap)+right, w.width-x-width))
	}
	base[len(base)-1] = blue.Render(fill(footer, w.width))
	return strings.Join(base, "\n")
}
func (w Workspace) modalWidth() int {
	if w.width < 68 {
		return min(78, w.width-2)
	}
	return min(78, max(32, w.width*2/3))
}

type helpSection struct {
	title string
	rows  []string
}

func (w Workspace) helpContent() ([]string, int) {
	width := w.modalWidth() - 4
	var lines []string
	sections := []helpSection{
		{tr("面板", "Panels"), []string{
			tr("F1   快速入门", "F1   Quick start"),
			tr("F10   用量趋势 · Tab 执行质量", "F10   Usage trends · Tab Agent quality"),
			tr("t   在日志中只看工具", "t   Tools only in logs"),
			tr("F9   偏好设置，窄屏按 9", "F9   Settings, 9 on narrow screens"),
			tr("1–5   工作台、工作流、实验室、知识库、审核", "1–5   Board, workflow, lab, knowledge, review"),
			tr("0   聚焦详情", "0   Focus details"),
			tr("F6   总览，Ctrl+O 轮换项目", "F6   Overview, Ctrl+O cycle projects"),
			tr("F2 / F3   切换模板 / 恢复自动分配", "F2 / F3   Templates / restore automatic routing"),
			tr("F5   新建时规划团队任务 / 查看分工", "F5   Plan a team task / view assignments"),
			tr("F3   团队规划前切换自动返工", "F3   Toggle revisions before team planning"),
			tr("F4   团队派发前设置费用阈值", "F4   Reported spend threshold in team mode"),
			tr("F7   采用或撤销建议，Enter 派发", "F7   Apply or undo before Enter"),
			tr("F8   监控与接管，按 h 查历史问题", "F8   Monitor failures, h for history"),
			tr("e    团队预览中编辑分工", "e    Edit assignments in team preview"),
			tr("F4   恢复本次连接中的新任务草稿", "F4   Resume a new task draft in this connection"),
			tr("v   验收队列与历史", "v   Verification queue and history"),
			tr("R / V   复用任务 / 交叉审核草稿", "R / V   Reuse task / draft peer review"),
			tr("f   跟随最新日志", "f   Follow live log"),
			tr("Space   折叠或展开节点、历史分组", "Space   Fold nodes or history groups"),
			tr("Tab / Shift+Tab   切换面板", "Tab / Shift+Tab   Switch panels"),
			tr("[ ]   切换标签", "[ ]   Switch tabs"),
			tr("/   搜索当前列表，Esc 清除", "/   Search list, Esc to clear"),
		}},
		{tr("工作流拓扑", "Workflow graph"), []string{
			tr("2   打开工作流拓扑", "2   Open graph"),
			tr("Shift+B   跳到首个未完成的依赖或审查", "Shift+B   Jump to first unfinished dependency or review"),
			tr("4   知识库查看团队回放", "4   Team replay in Knowledge"),
			tr("i   节点操作 · 指令、团队派发与改派", "i   Node actions · steer, pause Team or reassign"),
			tr("a   实时活动，t 事件，e 执行时间线", "a   Live activity, t events, e runs"),
			tr("↑ / ↓   父子节点，手机列表逐行选择", "↑ / ↓   Parent/child, by row on mobile"),
			tr("Shift+←/→   同层或依赖节点", "Shift+←/→   Siblings or dependencies"),
			tr("z / t   紧凑布局或显示历史", "z / t   Compact layout / show history"),
			tr("滚轮   平移画布，点击选中节点", "Wheel   Pan, click to select a node"),
			tr("Team  Shift+滚轮 横移，拖动 ↕ 调整分区", "Team  Shift+wheel pans sideways, drag ↕ to resize"),
			tr("PgUp/PgDn  详情翻页，Space  展开或收起原始需求", "PgUp/PgDn  Page details, Space  Toggle request"),
			tr("+  放大拓扑，阅读时按 + 放大报告", "+  Zoom graph, or zoom report while reading"),
			tr("→/Enter 阅读  ←/Esc 返回", "→/Enter Read  ←/Esc Back"),
		}},
		{tr("浏览", "Navigation"), []string{
			tr("j/k  ↑↓   选择或滚动", "j/k  ↑↓   Select or scroll"),
			tr("g/G  PgUp/PgDn   首尾或翻页", "g/G  PgUp/PgDn   Top / bottom or page up / down"),
			tr("→/Enter   阅读详情", "→/Enter   View details"),
			tr("l   切换报告与日志", "l   Report / log"),
			tr("+   放大或还原详情", "+   Zoom or restore details"),
			tr("←/Esc   返回列表", "←/Esc   Back to list"),
		}},
		{tr("任务", "Tasks"), []string{
			tr("n   新建任务", "n   New task"),
			tr("p   暂停或恢复调度", "p   Pause or resume scheduling"),
			tr("反引号   向 Agent 发送指令", "Backtick   Send instructions to agent"),
			tr("e / 退格两次   编辑或移除工作流中的工单", "e / Backspace ×2   Edit or remove a workflow item"),
		}},
		{tr("审核与工作树", "Review & worktrees"), []string{
			tr("w   查看遗留工作树，再按显示全部", "w   Show leftover worktrees, press again for all"),
			tr("d   查看 Git 差异，q 返回", "d   View Git diff, q to return"),
			tr("m / x / c   合并、拒绝、要求返工", "m / x / c   Merge, reject, request changes"),
			tr("Enter / Esc   确认或取消", "Enter / Esc   Confirm / cancel"),
			tr("q   退出看板，后台继续运行", "q   Quit board, keep running in background"),
		}},
	}
	if w.quickStart {
		sections = []helpSection{
			{tr("1  创建任务", "1  Start a task"), []string{
				tr("b   工单池 · 查看和派发", "b   Browse and dispatch work tickets"),
				tr("n   输入目标、范围和验收条件", "n   Describe the goal, scope and checks"),
				tr("Enter   核对执行者后提交，可能计费", "Enter   Check provider and send. Charges may apply."),
				tr("F5   在新任务中规划团队分工", "F5   Plan a team in the task editor"),
			}},
			{tr("2  跟踪执行", "2  Track progress"), []string{
				tr("2   ↑↓ 或 j/k 选择工作流节点", "2   Select workflow nodes with ↑↓ or j/k"),
				tr("→/Enter 阅读报告  l 日志", "→/Enter Read report  l Logs"),
				tr("F8   查看告警，按 h 查看历史问题", "F8   Inspect alerts, h for past issues"),
			}},
			{tr("3  检查交付", "3  Inspect changes"), []string{
				tr("5   选择待审任务", "5   Select a pending review"),
				tr("d   查看差异，再按 Esc 返回", "d   Inspect diff, Esc to return"),
				tr("m   核对提交后确认合并", "m   Verify the commit before confirming"),
				tr("q   退出看板，调度器继续运行", "q   Leave dashboard. Scheduler stays online."),
			}},
		}
	}
	if !w.quickStart {
		sections[0].rows = append(sections[0].rows, tr("b   工单池 · n 新建草稿", "b   Work pool · n Draft"), tr("Ctrl+P   模糊搜索命令", "Ctrl+P   Find commands"), tr("< / >   调整侧栏，或拖动分隔线", "< / >   Resize sidebar or drag divider"))
	}
	for _, section := range sections {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, " "+titleStyle.Render(section.title))
		for _, row := range section.rows {
			k, v, _ := strings.Cut(row, "   ")
			if k == "q" && w.OwnsScheduler {
				v = tr("退出并停止本次启动的调度器", "Quit and stop the scheduler started by up")
			}
			k = strings.TrimSuffix(shortcutHints(k+" "), " ")
			pad := min(18, width/2)
			if ansi.StringWidth(k) > pad-1 {
				lines = append(lines, " "+blue.Render(k))
				k = ""
			}
			var wrapped string
			if english {
				wrapped = ansi.Wrap(v, width-pad, "")
			} else {
				wrapped = ansi.Hardwrap(v, width-pad, false)
			}
			for _, line := range strings.Split(wrapped, "\n") {
				lines = append(lines, " "+blue.Render(fill(k, pad))+line)
				k = ""
			}
		}
	}
	return lines, min(len(lines), max(4, w.height-7))
}
func (w Workspace) helpScreen() string {
	lines, n := w.helpContent()
	width := w.modalWidth()
	start := min(w.helpScroll, len(lines)-n)
	counter := fmt.Sprintf(" %d–%d / %d ", start+1, start+n, len(lines))
	title := tr("─ 快捷键 ", "─ Shortcuts ")
	if w.quickStart {
		title = tr("─ 快速入门 ", "─ Quick start ")
	}
	box := panelFrame(title, counter, lines[start:start+n], width, n+2, true)
	return w.overlay(box, width, tr("Tab 切换  j/k 滚动  Esc 关闭", "Tab Switch  j/k Scroll  Esc Back"))
}

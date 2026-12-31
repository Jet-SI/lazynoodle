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
	return min(78, max(32, w.width*2/3))
}
func (w Workspace) helpContent() ([]string, int) {
	width := w.modalWidth() - 4
	var lines []string
	for _, section := range []struct {
		title string
		rows  []string
	}{
		{"面板", []string{"1–5   项目、任务、工作流、审核、历史", "0   聚焦详情", "Tab / Shift+Tab   切换面板", "[ ]   切换标签", "/   搜索当前列表，Esc 清除"}},
		{"工作流拓扑", []string{"3   打开工作流拓扑", "↑ / ↓   父节点或首个子节点", "← / →   同层切换节点", "z / t   紧凑布局或显示历史", "滚轮   平移画布，点击选中节点", "Enter / Esc   阅读报告或返回拓扑"}},
		{"浏览", []string{"j/k  ↑↓   选择或滚动", "g/G  PgUp/PgDn   首尾或翻页", "Enter / →   阅读详情", "l   切换报告与日志", "+   放大或还原详情", "Esc   返回列表"}},
		{"任务", []string{"n   新建任务", "p   暂停或恢复调度", "反引号   向 Agent 发送指令", "e / 退格两次   编辑或移除工作流中的工单"}},
		{"审核与工作树", []string{"w   查看遗留工作树，再按显示全部", "d   查看 Git 差异，q 返回", "m / x / c   合并、拒绝、要求返工", "Enter / Esc   确认或取消", "q   退出看板，后台继续运行"}},
	} {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, " "+titleStyle.Render(section.title))
		for _, row := range section.rows {
			k, v, _ := strings.Cut(shortcutHints(row), "   ")
			pad := min(18, width/2)
			if ansi.StringWidth(k) > pad-1 {
				lines = append(lines, " "+blue.Render(k))
				k = ""
			}
			for _, line := range strings.Split(ansi.Hardwrap(v, width-pad, false), "\n") {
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
	box := panelFrame("─ 快捷键 ", counter, lines[start:start+n], width, n+2, true)
	return w.overlay(box, width, "j/k 滚动  PgUp/PgDn 翻页  Esc 关闭")
}

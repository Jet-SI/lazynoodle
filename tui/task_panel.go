package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Use a view-local focus so cancelling restores the original panel and scroll.
func (w Workspace) taskScreen() string {
	width := w.modalWidth()
	r := width - 4
	h := min(16, w.height-3)
	if w.height >= 14 {
		h = min(h, w.height-6)
	}
	e := w.taskEditor
	title := "新建任务"
	if e.edit {
		title = "编辑任务"
	}
	cursor := successStyle.Render("▏")
	label := "  任务描述"
	prompt := plain(e.prompt)
	if e.field == fieldPrompt {
		label = successStyle.Render("▸ 任务描述")
		prompt += cursor
		if e.prompt == "" {
			prompt += muted.Render("输入任务内容，可粘贴多行文本")
		}
	}
	text := strings.Split(ansi.Hardwrap(prompt, r, false), "\n")
	slots := h - 6
	if h >= 11 {
		slots -= 2
	}
	lines := []string{label}
	for i := max(0, len(text)-slots); i < max(slots, len(text)); i++ {
		line := ""
		if i < len(text) {
			line = text[i]
		}
		lines = append(lines, " "+line)
	}
	lines = append(lines, muted.Render(" "+strings.Repeat("─", r)))
	values := []string{taskTypes[e.taskType], models[e.model], providers[e.provider], one(e.skill)}
	for i, name := range []string{"任务类型", "模型", "Agent", "技能"} {
		active := i+1 == e.field
		value := values[i]
		if i == 3 {
			if active {
				value = ansi.TruncateLeft(value, max(0, ansi.StringWidth(value)-(r-16)), "") + cursor
			} else if value == "" {
				value = "可选"
			}
		} else if active {
			value = "‹ " + value + " ›"
		}
		row := "  " + fill(name, 10) + value
		if active {
			row = selectedRow.Render(fill("▸ "+fill(name, 10)+value, r))
		}
		lines = append(lines, row)
	}
	if len(lines)+2 <= h {
		hint := "Tab 切换字段 · ← → 切换选项"
		if e.field == fieldPrompt && strings.TrimSpace(e.prompt) == "" {
			hint = "填写任务描述后按 Enter 提交"
		}
		lines = append(lines, "", muted.Render(" "+hint))
	}
	box := panelFrame("─ "+title+" ", "", lines, width, h+2, true)
	hint := "Tab 切换字段  ← → 选择  Enter 提交  Esc 取消"
	if w.width < 50 {
		hint = "Tab 切换  Enter 提交  Esc 取消"
	}
	return w.overlay(box, width, hint)
}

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
	title := tr("新建任务", "New task")
	if e.edit {
		title = tr("编辑任务", "Edit task")
	}
	if len(providers) > 0 {
		name := providers[e.provider]
		title += tr(" · 执行者 "+name, " · "+name)
	}
	cursor := successStyle.Render("▏")
	label := tr("  任务描述", "  Description")
	prompt := plain(e.prompt)
	if e.field == fieldPrompt {
		label = successStyle.Render(tr("▸ 任务描述", "▸ Description"))
		prompt += cursor
		if e.prompt == "" {
			prompt += muted.Render(tr("输入任务内容，可粘贴多行文本", "Type or paste a task"))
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
	for i, name := range []string{tr("任务类型", "Type"), tr("模型", "Model"), "Agent", tr("技能", "Skill")} {
		active := i+1 == e.field
		value := values[i]
		if i == 3 {
			if active {
				value = ansi.TruncateLeft(value, max(0, ansi.StringWidth(value)-(r-16)), "") + cursor
			} else if value == "" {
				value = tr("可选", "Optional")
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
	if len(routes) > 0 && !e.edit && len(lines)+2 <= h {
		mode := tr("自动分配", "Auto")
		if e.manual {
			mode = tr("手动 · F3 自动分配", "Manual · F3 Auto")
		}
		lines = append(lines, blue.Render(" "+mode+" · "+one(providers[e.provider])))
	}
	if len(lines)+1 <= h {
		hint := tr("Tab 切换字段 · ← → 切换选项", "Tab next field · ← → select")
		if e.field == fieldPrompt && strings.TrimSpace(e.prompt) == "" {
			hint = tr("填写任务描述后按 Enter 提交", "Describe task, Enter to send")
		}
		if len(lines)+2 <= h {
			lines = append(lines, "")
		}
		lines = append(lines, muted.Render(" "+hint))
	}
	if !e.edit {
		hintTag := tr(" F2 模板 ", " F2 Templates ")
		if width > 53 {
			title += hintTag
		}
	}
	box := panelFrame("─ "+title+" ", "", lines, width, h+2, true)
	hint := tr("Tab 切换字段  ← → 选择  Enter 提交  Esc 取消", "Tab next  ← → select  Enter submit  Esc cancel")
	if w.width < 50 {
		hint = tr("Tab 切换  Enter 提交  Esc 取消", "Tab next  Enter send  Esc cancel")
	}
	if !e.edit {
		hint = tr("F5 团队  ", "F5 Team  ") + hint
	}
	if a := w.taskAdvice(); a.reason != "" {
		hint = warnStyle.Render(a.label()) + tr("  ·  Enter 仍提交给 ", "  ·  Enter keeps ") + providers[e.provider]
	}
	return w.overlay(box, width, hint)
}

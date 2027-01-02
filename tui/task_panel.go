package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Use a view-local focus so cancelling restores the original panel and scroll.
func (w Workspace) taskScreen() string {
	layout := w.taskLayout()
	width, h, slots := layout.width, layout.height, layout.slots
	r := width - 4
	e := w.taskEditor
	var advice recommendation
	if old := e.undoAdvice; old != nil && e.plan == "" {
		target := providers[old.provider]
		if !old.manual && len(routes) > 0 {
			target = tr("自动分配", "Auto")
		}
		advice = recommendation{reason: tr("F7 撤销 → ", "F7 Undo → ") + target}
	} else {
		advice = w.taskAdvice()
	}
	title := tr("新建任务", "New task")
	if e.edit {
		title = tr("编辑任务", "Edit task")
	}
	if len(providers) > 0 {
		name := providers[e.provider]
		if width < 32 {
			title += " · " + name
		} else {
			title += tr(" · 执行者 "+name, " · "+name)
		}
	}
	cursor := successStyle.Render("▏")
	label := tr("  任务描述", "  Description")
	prompt := plain(e.prompt)
	if e.field == fieldPrompt {
		label = successStyle.Render(tr("▸ 任务描述", "▸ Description"))
		prompt += cursor
		if e.prompt == "" {
			placeholder := tr("输入任务内容，可粘贴多行文本", "Type or paste a task")
			if ansi.StringWidth(placeholder)+1 > r {
				placeholder = tr("输入或粘贴任务", "Type or paste")
			}
			prompt += muted.Render(placeholder)
		}
	}
	text := strings.Split(ansi.Hardwrap(prompt, r, false), "\n")
	if w.compactTerminal() && e.plan == "" {
		label += "  " + muted.Render(tr("Enter 提交", "Enter send"))
		if a := advice; a.reason != "" {
			label = warnStyle.Render(a.label())
		}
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
	if e.plan == "" {
		nameWidth := 10
		if r < 34 {
			nameWidth = 6
		}
		values := []string{taskTypes[e.taskType], models[e.model], providers[e.provider], one(e.skill)}
		for i, name := range []string{tr("任务类型", "Type"), tr("模型", "Model"), "Agent", tr("技能", "Skill")} {
			if i == 0 && nameWidth == 6 {
				name = tr("类型", "Type")
			}
			active := i+1 == e.field
			value := values[i]
			if i == 3 {
				if active {
					value = ansi.TruncateLeft(value, max(0, ansi.StringWidth(value)-(r-nameWidth-4)), "") + cursor
				} else if value == "" {
					value = tr("可选", "Optional")
				}
			} else if active && ansi.StringWidth(value)+4 <= r-nameWidth-2 {
				value = "‹ " + value + " ›"
			}
			row := "  " + fill(name, nameWidth) + value
			if active {
				if ansi.StringWidth(value) > r-nameWidth-2 && i != 3 {
					row = selectedRow.Render(fill("▸ "+value, r))
				} else {
					row = selectedRow.Render(fill("▸ "+fill(name, nameWidth)+value, r))
				}
			}
			lines = append(lines, row)
		}
		if len(routes) > 0 && !e.edit && len(lines)+2 <= h {
			mode := tr("自动分配", "Auto")
			if e.manual {
				mode = tr("手动 · F3 自动分配", "Manual · F3 Auto")
			}
			summary := " " + mode + " · " + one(providers[e.provider])
			if one(e.prompt) != "" {
				detail := " · " + adviceRoleLabel(e.adviceRole())
				if ansi.StringWidth(summary+detail) <= r {
					summary += detail
				}
			}
			lines = append(lines, blue.Render(summary))
		}
	}
	if len(lines)+1 <= h {
		hint := tr("Tab 切换字段 · ← → 切换选项", "Tab next field · ← → select")
		if e.field == fieldPrompt && strings.TrimSpace(e.prompt) == "" {
			hint = tr("填写任务描述后按 Enter 提交", "Describe task, Enter to send")
			if e.plan != "" {
				hint = tr("Enter 预览规划请求", "Enter to preview plan request")
			}
		}
		if w.compactTerminal() {
			hint = tr("点字段后用 ‹ › 切换", "Tap a field · ‹ › change")
			if advice.reason != "" {
				hint = tr("Enter 仍提交给 ", "Enter still sends to ") + one(providers[e.provider])
			}
		}
		if e.plan != "" {
			hint = tr("Enter 预览规划请求", "Enter to preview plan request")
		}
		if len(lines)+2 <= h {
			lines = append(lines, "")
		}
		lines = append(lines, muted.Render(" "+hint))
	}
	if !e.edit {
		hintTag := tr(" F2 模板 ", " F2 Templates ")
		if !w.compactTerminal() && width > 53 {
			title += hintTag
		}
	}
	if e.plan != "" {
		title = tr("团队目标", "Team goal")
		if e.plan == "audit" {
			title = tr("只读检查目标", "Audit goal")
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
	if a := advice; a.reason != "" {
		hint = warnStyle.Render(a.label()) + tr("  ·  Enter 仍提交给 ", "  ·  Enter keeps ") + providers[e.provider]
	}
	if e.plan != "" {
		hint = tr("Enter 查看规划请求  Esc 返回", "Enter Review plan request  Esc Back")
	}
	if w.compactTerminal() {
		hint = w.taskTouchFooter()
	}
	return w.overlay(box, width, hint)
}

package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type taskLayout struct{ width, height, slots int }

func (w Workspace) taskLayout() taskLayout {
	width, h := w.modalWidth(), min(16, w.height-3)
	if w.height >= 14 {
		h = min(h, w.height-6)
	}
	if w.width < 68 {
		width = w.width - 2
		h = min(24, w.height-3)
	}
	slots := h - 6
	if h >= 11 {
		slots -= 2
	}
	if w.taskEditor.plan != "" {
		slots = h - 2
	}
	return taskLayout{width, h, slots}
}

type taskButton struct {
	label string
	code  rune
}

func (w Workspace) taskButtons() []taskButton {
	e := w.taskEditor
	back := taskButton{tr("返回", "Back"), tea.KeyEsc}
	if e.plan != "" {
		return []taskButton{{tr("预览", "Preview"), tea.KeyF5}, back}
	}
	buttons := []taskButton{{tr("字段", "Field"), tea.KeyTab}, {"‹", tea.KeyLeft}, {"›", tea.KeyRight}}
	if !e.edit {
		switch {
		case e.field == fieldProvider && len(routes) > 0:
			buttons = append(buttons, taskButton{tr("自动", "Auto"), tea.KeyF3})
		default:
			buttons = append(buttons, taskButton{tr("模板", "Tmpl"), tea.KeyF2})
		}
		buttons = append(buttons, taskButton{tr("团队", "Team"), tea.KeyF5})
	}
	if w.width < 34 && !e.edit {
		// Fields remain directly tappable. Keep the action names readable.
		buttons = buttons[1:]
	}
	return append(buttons, back)
}

func (w Workspace) taskTouchFooter() string {
	buttons := w.taskButtons()
	var out strings.Builder
	for i, b := range buttons {
		size := (i+1)*w.width/len(buttons) - i*w.width/len(buttons)
		out.WriteString(fill(strings.Repeat(" ", max(0, (size-ansi.StringWidth(b.label))/2))+b.label, size))
	}
	return out.String()
}

// Reuse the editor's keyboard paths. No touch target maps to submit.
func (w *Workspace) taskTouchKey(m tea.Mouse) rune {
	if m.Button != tea.MouseLeft || m.X < 0 || m.X >= w.width || m.Y < 0 || m.Y >= w.height {
		return 0
	}
	e := &w.taskEditor
	if m.Y == w.height-1 {
		buttons := w.taskButtons()
		for i, b := range buttons {
			if m.X < (i+1)*w.width/len(buttons) {
				if b.code == tea.KeyF5 && strings.TrimSpace(e.prompt) == "" {
					return 0
				}
				return b.code
			}
		}
	}
	layout := w.taskLayout()
	x := m.X - (w.width-layout.width)/2
	y := m.Y - (w.height-1-layout.height-2)/2 - 1
	if x < 1 || x >= layout.width-1 || y < 0 || y >= layout.height {
		return 0
	}
	if y == 0 && e.plan == "" && (e.undoAdvice != nil || w.taskAdvice().alternative != "") {
		return tea.KeyF7
	}
	if y <= layout.slots {
		e.field = fieldPrompt
		return 0
	}
	if e.plan != "" {
		return 0
	}
	field := y - layout.slots - 1
	if field >= fieldType && field <= fieldSkill {
		e.field = field
	}
	return 0
}

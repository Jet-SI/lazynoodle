package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type teamTouchButton struct {
	label string
	code  rune
}

// Only local teamKey actions belong here. Confirmation and stopping stay on the keyboard.
func (w Workspace) teamTouchButtons() []teamTouchButton {
	if w.team == nil || w.tooSmall() || !w.compactTerminal() {
		return nil
	}
	buttons := []teamTouchButton{{tr("上", "Up"), tea.KeyUp}, {tr("下", "Down"), tea.KeyDown}}
	budget := teamTouchButton{tr("费用", "Cost"), tea.KeyF4}
	back := teamTouchButton{tr("返回", "Back"), tea.KeyEsc}
	switch {
	case w.editing() && w.editor.modelInput:
		return []teamTouchButton{{tr("退格", "Bksp"), tea.KeyBackspace}, {tr("返回分工", "Tab"), tea.KeyTab}, {tr("放弃", "Cancel"), tea.KeyEsc}}
	case w.editing():
		buttons = append(buttons, teamTouchButton{tr("执行", "Work"), tea.KeyRight},
			teamTouchButton{tr("审核", "Review"), 'r'})
		back.label = tr("放弃", "Cancel")
	case w.team.Phase == halted && w.canRecover():
		if w.team.confirmRetry {
			back.label = tr("取消", "Cancel")
			if w.team.Factory == nil && w.team.retryChoice != "" {
				buttons = append(buttons, teamTouchButton{tr("撤销", "Undo"), tea.KeyF7})
			} else if w.retrySuggestion() != "" {
				buttons = append(buttons, teamTouchButton{tr("改派", "Swap"), tea.KeyF7})
			}
		} else {
			buttons = append(buttons, teamTouchButton{tr("重试", "Retry"), 'r'})
		}
	case w.team.Phase == proposed:
		buttons = append(buttons, teamTouchButton{tr("模板", "Tmpl"), tea.KeyF2}, budget)
		if w.team.Template != 2 {
			buttons = append(buttons, teamTouchButton{tr("返工", "Redo"), tea.KeyF3})
		}
		if w.team.undoPlanner != "" {
			buttons = append(buttons, teamTouchButton{tr("撤销", "Undo"), tea.KeyF7})
		} else if w.workerAdvice(w.assignmentData(), w.team.Plan.Agent, "plan", "", false).alternative != "" {
			buttons = append(buttons, teamTouchButton{tr("建议", "Auto"), tea.KeyF7})
		}
		if w.singleSuggested() {
			buttons = append(buttons, teamTouchButton{tr("单项", "Solo"), 's'})
		}
	case w.team.Phase == preview && w.team.Factory != nil:
		buttons = append(buttons, teamTouchButton{tr("关闭", "Off"), 'a'}, teamTouchButton{tr("时限", "Time"), 'm'}, budget)
	case w.team.Phase == preview:
		if len(w.team.Steps) > 0 {
			buttons = append(buttons, teamTouchButton{tr("编辑", "Edit"), 'e'},
				teamTouchButton{tr("建议", "Auto"), tea.KeyF7})
		}
		if w.team.undoRoster != nil {
			buttons[len(buttons)-1].label = tr("撤销", "Undo")
		}
		buttons = append(buttons, budget)
		if w.factoryDraft() != nil {
			buttons = append(buttons, teamTouchButton{tr("工厂", "AF"), 'a'})
		}
	}
	if w.width < 34 && english && w.editing() {
		buttons[3].label = "Rev"
		back.label = "Back"
	}
	return append(buttons, back)
}

func (w Workspace) teamTouchFooter() string {
	buttons := w.teamTouchButtons()
	var line strings.Builder
	start, n := 0, len(buttons)
	for i, b := range buttons {
		// Cell boundaries are the inverse of the click index x * count / width.
		end := ((i+1)*w.width + n - 1) / n
		if end-start < ansi.StringWidth(b.label) {
			b.label = ansi.Truncate(b.label, end-start, "…")
		}
		space := end - start - ansi.StringWidth(b.label)
		start = end
		line.WriteString(strings.Repeat(" ", space/2))
		line.WriteString(b.label)
		line.WriteString(strings.Repeat(" ", space-space/2))
	}
	return line.String()
}

func (w *Workspace) teamTouch(msg tea.Msg) {
	if !w.teamOpen {
		return
	}
	buttons := w.teamTouchButtons()
	if len(buttons) == 0 {
		return
	}
	var code rune
	switch m := msg.(type) {
	case tea.MouseClickMsg:
		if m.Button != tea.MouseLeft || m.Y != w.height-1 || m.X < 0 || m.X >= w.width {
			return
		}
		code = buttons[m.X*len(buttons)/w.width].code
	case tea.MouseWheelMsg:
		if m.X < 0 || m.X >= w.width || m.Y < 0 || m.Y >= w.height {
			return
		}
		switch m.Button {
		case tea.MouseWheelUp:
			code = tea.KeyUp
		case tea.MouseWheelDown:
			code = tea.KeyDown
		default:
			return
		}
	default:
		return
	}
	w.teamKey(tea.KeyPressMsg{Code: code})
}

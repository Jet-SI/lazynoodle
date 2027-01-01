package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

// Keep a snapshot of the inspected report. Never use report text as a prompt.
func (w *Workspace) issueKey(key string) {
	m := w.monitor
	if key == "q" || key == "f8" || key == "ctrl+c" {
		w.monitor = nil
		return
	}
	if m.detail != nil {
		switch key {
		case "esc", "left", "h":
			m.detail = nil
			m.offset = 0
		case "down", "j":
			m.offset = min(m.offset+1, w.issueMaxScroll())
		case "up", "k":
			m.offset = max(0, min(m.offset, w.issueMaxScroll())-1)
		case "g":
			m.offset = 0
		case "G":
			m.offset = w.issueMaxScroll()
		case "a", "i", "r", "d", "s":
			w.triageKey(key, *m.detail)
		case "n":
			options := w.replacements(incident{agent: m.detail.Agent})
			if len(options) == 0 {
				return
			}
			w.taskEditor.OpenNew()
			w.taskEditor.provider = slices.Index(providers, options[0])
			w.taskEditor.manual = true
			w.taskEditor.resetModel()
			w.monitor = nil
		}
		return
	}
	rows := w.issueRows()
	m.pos = min(m.pos, max(0, len(rows)-1))
	switch key {
	case "esc", "left", "h":
		*m = monitor{}
	case "down", "j":
		m.pos = min(m.pos+1, max(0, len(rows)-1))
	case "up", "k":
		m.pos = max(0, m.pos-1)
	case "a", "i", "r", "d", "s":
		if len(rows) > 0 {
			w.triageKey(key, rows[m.pos])
		}
	case "enter", "right":
		if len(rows) > 0 {
			r := rows[m.pos]
			m.detail = &r
		}
	}
}

func (w Workspace) issueLayout() (int, int) {
	if w.compactTerminal() {
		return max(4, w.width-2), max(1, w.height-5)
	}
	return max(4, min(w.width-2, 94)), max(1, min(w.height-5, 18))
}
func (w Workspace) issueReport() []string {
	width, _ := w.issueLayout()
	r := w.monitor.detail
	when := ""
	if !r.Started.IsZero() {
		when = r.Started.Local().Format("2006-01-02 15:04") + " · "
	}
	if w.triage.marked(r.Order, r.ID) {
		mark := w.triage[r.ID]
		line := mark.label()
		if mark.At != 0 {
			line += " · " + time.Unix(mark.At, 0).Local().Format("2006-01-02 15:04")
		}
		when = line + "\n" + when
	}
	reason := failureLabel(w.snapshot, *r)
	body := r.Body
	if interrupted(body) {
		body = reason + " · " + failureAdvice(reason)
	}
	text := when + one(r.Title) + "\n" + one(r.ID) + "\n" + one(r.Tree) + "\n\n" + plain(nonEmpty(body, tr("没有报告", "No report")))
	return strings.Split(ansi.Hardwrap(text, width-2, true), "\n")
}
func (w Workspace) issueMaxScroll() int {
	_, h := w.issueLayout()
	if w.monitor.detail != nil && w.triageHint(*w.monitor.detail) != "" {
		h--
	}
	return max(0, len(w.issueReport())-max(1, h))
}
func (w Workspace) issueScreen() string {
	m := w.monitor
	width, h := w.issueLayout()
	title := tr(" F8 历史问题 ", " F8 Past issues ")
	hint := tr("→/Enter 阅读  ←/Esc 返回  j/k 选择", "→/Enter Read  ←/Esc Back  j/k Select")
	var lines []string
	count := ""
	rows := w.issueRows()
	action := m.notice
	if action == "" {
		if m.detail != nil {
			action = w.triageHint(*m.detail)
		} else if len(rows) > 0 {
			action = w.triageHint(rows[min(m.pos, len(rows)-1)])
		}
	}
	if action != "" {
		h = max(1, h-1)
	}
	if r := m.detail; r != nil {
		title += one(r.Agent) + " "
		lines = w.issueReport()
		start := min(m.offset, max(0, len(lines)-h))
		count = fmt.Sprintf("%d/%d", min(len(lines), start+h), len(lines))
		lines = lines[start:min(len(lines), start+h)]
		hint = tr("←/Esc 返回  j/k 滚动", "←/Esc Back  j/k Scroll")
		if choices := w.replacements(incident{agent: r.Agent}); len(choices) > 0 {
			hint = tr("n 空白任务 → ", "n Blank task → ") + choices[0] + "  " + hint
		} else {
			hint = tr("无替代执行者  ", "No alternative  ") + hint
		}
	} else {
		pos := min(m.pos, len(rows)-1)
		if pos < 0 {
			lines = []string{tr("暂无历史问题", "No past issues")}
		} else {
			count = fmt.Sprintf("%d/%d", pos+1, len(rows))
			start := max(0, min(pos-h/2, len(rows)-h))
			for i := start; i < min(len(rows), start+h); i++ {
				r := rows[i]
				label := errorStyle.Render(failureLabel(w.snapshot, r))
				if w.triage.marked(r.Order, r.ID) {
					label = w.triage[r.ID].label()
				}
				line := fill(" "+label+" · "+one(r.Agent)+" · "+one(nonEmpty(r.Title, r.ID)), width-2)
				if i == pos {
					line = selectedRow.Render(ansi.Strip(line))
				}
				lines = append(lines, line)
			}
		}
	}
	if action != "" {
		lines = append([]string{fill(action, width-2)}, lines...)
	}
	if w.compactTerminal() {
		hint = w.alertFooter()
		title = strings.Replace(title, " F8 ", " 8 ", 1)
	}
	w.monitor = nil
	return w.overlay(panelFrame(title, count, lines, width, len(lines)+2, true), width, hint)
}

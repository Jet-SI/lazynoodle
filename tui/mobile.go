package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// A portrait terminal has room for context below the tree, but not beside it.
// Keep the window and row pitch identical for rendering and pointer input.
func (w Workspace) portrait() bool {
	return w.compactTerminal() && w.graphOpen() && !w.dependencyGraph() && !w.freshBoard() && len(w.rows) > 0
}
func (w Workspace) phoneWindow(h int) (start, n, pitch int) {
	pitch = 2
	if w.graph.compact || h < 16 {
		pitch = 1
	}
	n = min(len(w.rows), max(1, h/2/pitch))
	start = min(max(0, w.pos-n/2), len(w.rows)-n)
	return
}
func (w Workspace) phoneGraph(width, h int) []string {
	start, n, pitch := w.phoneWindow(h)
	var lines []string
	lights := w.motion.lights()
	for i := start; i < start+n; i++ {
		r := w.rows[i]
		badge := r.badge()
		title := one(r.Title)
		if r.parent != "root" && r.Agent != "" && r.Step != "" {
			title = one(r.Agent) + " · " + one(r.Step)
		}
		cursor := " "
		if i == w.pos {
			cursor = "›"
		}
		s := fill(cursor+r.prefix+title, width-1-ansi.StringWidth(badge))
		if i == w.pos {
			s = selectedRow.Render(s)
		}
		gap := " "
		if lights[motionCell{y: i}] {
			gap = blue.Bold(true).Render("•")
		}
		lines = append(lines, fill(s+gap+badge, width))
		if pitch == 2 {
			meta := one(r.Tree)
			if r.Seconds > 0 {
				meta = durationLabel(r.Seconds) + "  " + meta
			}
			if r.queue >= 0 && r.queue < len(w.snapshot.Orders) {
				meta = fmt.Sprintf(tr("%d 个阶段", "Stages: %d"), len(w.snapshot.Orders[r.queue].Stages))
			}
			if r.ID == "root" {
				meta = one(w.project())
				if branch := one(w.snapshot.Branch); branch != "" {
					meta += " · " + branch
				}
			}
			if meta == "" {
				meta = one(r.Order)
			}
			lines = append(lines, muted.Render(fill("  "+meta, width)))
		}
	}
	lines = append(lines, muted.Render(strings.Repeat("─", width)))
	target := w.phoneTarget()
	r := w.rows[target]
	if target != w.pos {
		lines = append(lines, errorStyle.Render(fmt.Sprintf(tr("失败节点 · %d", "Failed node · %d"), target+1)))
	}
	lines = append(lines, strings.Split(ansi.Hardwrap(titleStyle.Render(one(r.Title)), width, false), "\n")...)
	summary := h-len(lines) >= 5
	if summary {
		lines = append(lines, w.phoneSummary(r, width)...)
	}
	if interrupted(r.Body) || r.Body == "" && interrupted(r.Action) {
		if !summary || (r.State != "failed" && r.State != "error") {
			lines = append(lines, tr("执行中断", "Interrupted"))
		}
	} else if r.Body != "" {
		if r.promptOnly {
			lines = append(lines, muted.Render(tr("尚无报告 · 以下为任务描述", "No report · Task description")))
		}
		body := r.Body
		if len(body) > 4096 {
			body = strings.ToValidUTF8(body[:4096], "") + "…"
		}
		lines = append(lines, reportLines(plain(body), width)...)
	} else if r.Action != "" {
		lines = append(lines, strings.Split(ansi.Hardwrap(plain(r.Action), width, false), "\n")...)
	} else if r.ID == "root" {
		lines = append(lines, fmt.Sprintf(tr("%d 运行 · %d 待审核", "Running %d · Review %d"), len(w.snapshot.Active), len(w.snapshot.PendingReviews)))
	} else {
		lines = append(lines, muted.Render(tr("暂无报告", "No report yet")))
	}
	if len(lines) > h {
		lines = lines[:h]
		lines[h-1] = blue.Render(tr("… 按 →/Enter 阅读", "… →/Enter Read"))
	}
	return lines
}
func (w Workspace) phoneBar() []string {
	label := tr("阅读", "Read")
	if w.workflow() {
		label = tr("报告", "Read")
	}
	if len(w.rows) == 0 {
		label = "—"
	}
	if w.focus {
		label = tr("返回", "Back")
	}
	count := len(w.incidents())
	alerts := fmt.Sprintf(tr("8 告警%d", "8 Alerts %d"), count)
	if w.width < 35 {
		return []string{"↑", "↓", label, fmt.Sprintf("8 !%d", count), tr("新建", "New")}
	}
	return []string{tr("↑ 上", "↑ Up"), tr("↓ 下", "↓ Dn"), label, alerts, tr("n 新建", "n New")}
}
func (w Workspace) phoneFooter() string {
	var out string
	for i, s := range w.phoneBar() {
		size := (i+1)*w.width/5 - i*w.width/5
		if i == 3 && ansi.StringWidth(s) > size {
			s = fmt.Sprintf(tr("8 警%d", "8 !%d"), len(w.incidents()))
		}
		style := blue
		if i == 3 && len(w.incidents()) > 0 {
			style = warnStyle
		}
		out += style.Render(fill(strings.Repeat(" ", max(0, (size-ansi.StringWidth(s))/2))+s, size))
	}
	return out
}

func (w Workspace) phoneTarget() int {
	target := w.pos
	if target == 0 && w.rows[0].ID == "root" {
		for i, r := range w.rows {
			if r.State == "failed" || r.State == "error" {
				if i == 0 {
					continue
				}
				target = i
				if r.ID != "" && r.Body != "" && !r.promptOnly {
					break
				}
			}
		}
	}
	return target
}

// The confirmation page never exposes a pointer action that sends work.
type alertButton struct{ label, key string }

func (w Workspace) alertButtons() []alertButton {
	m := w.monitor
	buttons := []alertButton{{"↑", "up"}, {"↓", "down"}}
	back := alertButton{tr("返回", "Back"), "esc"}
	switch {
	case m.confirm != nil:
		buttons = append(buttons, alertButton{"", ""}, alertButton{tr("换人", "Agent"), "tab"}, alertButton{tr("取消", "Cancel"), "esc"})
	case m.detail != nil:
		action := alertButton{"", ""}
		if w.triage.marked(m.detail.Order, m.detail.ID) {
			action = alertButton{tr("恢复", "Undo"), "r"}
		} else if m.detail.State == "failed" {
			action = alertButton{tr("解决", "Resolve"), "s"}
		}
		buttons = append(buttons, action, back, alertButton{tr("关闭", "Close"), "q"})
	case m.history:
		if len(w.issueRows()) > 0 {
			buttons = append(buttons, alertButton{tr("报告", "Read"), "enter"})
		}
		buttons = append(buttons, back, alertButton{tr("关闭", "Close"), "q"})
	default:
		rows := w.incidents()
		if len(rows) == 1 && rows[0].session != "" {
			buttons = []alertButton{{tr("解决", "Resolve"), "s"}, {tr("归档", "Archive"), "a"}}
		}
		if m.pos >= 0 && m.pos < len(rows) && w.monitorSwitch(rows[m.pos]) != "" {
			buttons = append(buttons, alertButton{tr("改派", "Switch"), "enter"})
		} else if m.pos >= 0 && m.pos < len(rows) && rows[m.pos].prompt != "" && len(w.replacements(rows[m.pos])) > 0 {
			buttons = append(buttons, alertButton{tr("预览", "Check"), "enter"})
		}
		buttons = append(buttons, alertButton{tr("历史", "Past"), "h"}, back)
	}
	return buttons
}

func (w Workspace) alertFooter() string {
	buttons := w.alertButtons()
	var out strings.Builder
	for i, b := range buttons {
		size := (i+1)*w.width/len(buttons) - i*w.width/len(buttons)
		out.WriteString(fill(b.label, size))
	}
	return out.String()
}

func (w *Workspace) alertPointer(msg tea.Msg) {
	if w.tooSmall() || !w.compactTerminal() {
		return
	}
	switch v := msg.(type) {
	case tea.MouseWheelMsg:
		if v.Button == tea.MouseWheelUp {
			w.monitorKey("up")
		}
		if v.Button == tea.MouseWheelDown {
			w.monitorKey("down")
		}
	case tea.MouseClickMsg:
		if v.Button != tea.MouseLeft || v.Y != w.height-1 || v.X < 0 {
			return
		}
		buttons := w.alertButtons()
		for i, b := range buttons {
			if v.X < (i+1)*w.width/len(buttons) {
				if b.key != "" {
					w.monitorKey(b.key)
				}
				return
			}
		}
	}
}

// Cell dimensions include any space lost to a soft keyboard or split pane.
const minCols, minRows = 28, 10

func (w Workspace) tooSmall() bool { return w.width < minCols || w.height < minRows }

func (w Workspace) compactTerminal() bool {
	return w.width < 68 || (w.width <= 96 && w.height <= 20)
}

func (w Workspace) sizeNotice() string {
	if w.width <= 0 || w.height <= 0 {
		return ""
	}
	msg := fmt.Sprintf(tr("需 %d×%d · 当前 %d×%d", "Need %d×%d · Now %d×%d"), minCols, minRows, w.width, w.height)
	lines := []string{fill(msg, w.width)}
	if w.height > 1 {
		lines = append(lines, fill(tr("收起键盘或缩小字号", "Hide keyboard or zoom out"), w.width))
	}
	if w.height > 2 {
		lines = append(lines, fill(tr("输入暂停 · Ctrl+C 退出", "Input paused · Ctrl+C quits"), w.width))
	}
	return strings.Join(lines, "\n")
}

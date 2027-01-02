package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"lazynoodle/internal/acceptance"
	"lazynoodle/loop"
)

type verificationPanel struct {
	open              bool
	mode, order, note string
	offset            int
	lines             []string
	confirm           acceptance.Identity
	arm               checkWatch
	seq               int
	busy              string
}

type verificationResult struct {
	seq         int
	order, mode string
	lines       []string
	id          acceptance.Identity
	err         error
}

func (w Workspace) queueItems() []loop.PendingReviewItem {
	var items []loop.PendingReviewItem
	for _, r := range w.snapshot.PendingReviews {
		if w.snapshot.evidence[r.OrderID].State != "superseded" {
			items = append(items, r)
		}
	}
	return items
}
func (w *Workspace) openChecks() {
	p := &w.checks
	*p = verificationPanel{open: true, seq: p.seq + 1, busy: p.busy}
	if w.pos >= 0 && w.pos < len(w.rows) {
		p.order = w.rows[w.pos].Order
	}
	if (p.order == "" || w.snapshot.evidence[p.order].State == "superseded") && len(w.queueItems()) > 0 {
		p.order = w.queueItems()[0].OrderID
	}
}

func (w Workspace) checkIndex() int {
	for i, r := range w.queueItems() {
		if r.OrderID == w.checks.order {
			return i
		}
	}
	return -1
}

func historyLines(list []acceptance.Evidence) []string {
	if len(list) == 0 {
		return []string{tr("还没有验收记录", "No verification attempts")}
	}
	var lines []string
	for _, e := range list {
		label := verificationLabel(e)
		if e.State == "interrupted" {
			label = tr("验收中断", "Interrupted")
		}
		lines = append(lines, titleStyle.Render(e.At.Local().Format("2006-01-02 15:04:05")+"  "+label))
		lines = append(lines, fmt.Sprintf("%.10s → %.10s", e.Base, e.Head))
		if !e.Finished.IsZero() {
			lines = append(lines, muted.Render(fmt.Sprintf("%.2fs · %s", e.Finished.Sub(e.At).Seconds(), one(e.Session))))
		}
		for _, name := range e.Passed {
			lines = append(lines, successStyle.Render("✓ ")+one(name))
		}
		if e.Problem != "" {
			lines = append(lines, errorStyle.Render(one(e.Problem)))
		}
		lines = append(lines, "")
	}
	return lines
}

func (w *Workspace) loadChecks(mode string) tea.Cmd {
	p := &w.checks
	p.seq++
	seq, order, root := p.seq, p.order, filepath.Dir(w.runtimeDir)
	p.mode = "loading"
	p.offset = 0
	p.note = ""
	return func() tea.Msg {
		m := verificationResult{seq: seq, mode: mode, order: order}
		if mode == "history" {
			path, err := ContractPath(root)
			if err != nil {
				m.err = err
				return m
			}
			list, err := acceptance.History(path, order)
			m.lines, m.err = historyLines(list), err
			return m
		}
		c, err := currentCandidate(root, order)
		if err != nil {
			m.err = err
			return m
		}
		if c.policy == nil {
			m.err = errors.New("lazynoodle verify init")
			return m
		}
		e, err := c.policy.Read(c.path, c.id)
		if err != nil {
			m.err = err
			return m
		}
		m.id = c.id
		m.lines = []string{titleStyle.Render(one(order)), verificationLabel(e), fmt.Sprintf("%s %.10s → %.10s", one(c.id.BaseRef), c.id.Base, c.id.Head)}
		if e.Problem != "" {
			m.lines = append(m.lines, errorStyle.Render(one(e.Problem)))
		}
		if mode == "preview" && e.State == "passed" {
			m.mode = "details"
			m.lines = append(m.lines, tr("已通过，返回审核页人工合并", "Passed. Return to Reviews to merge manually."))
		}
		m.lines = append(m.lines, checkCommands(c.policy)...)
		if m.mode == "preview" {
			m.lines = append(m.lines, "", warnStyle.Render(tr("将以当前用户权限执行。仅在可信项目运行。不会合并。", "Runs with your permissions. Trusted projects only. No merge.")))
		}
		return m
	}
}

func (w *Workspace) applyChecks(m verificationResult) tea.Cmd {
	p := &w.checks
	if m.mode == "run" {
		p.busy = ""
		note := tr("验收通过，等待人工合并", "Passed · awaiting manual merge")
		if m.err != nil {
			w.watch = nil
			note = one(m.err.Error())
		}
		w.statusLine = one(m.order) + " · " + note
		if p.open {
			p.note = w.statusLine
		}
		return w.refresh()
	}
	if !p.open || p.seq != m.seq || p.mode != "loading" {
		return nil
	}
	p.mode, p.lines, p.confirm = m.mode, m.lines, m.id
	if m.err != nil {
		p.mode = "details"
		p.lines = []string{errorStyle.Render(one(m.err.Error()))}
	}
	return nil
}

func (w *Workspace) checksKey(key string) tea.Cmd {
	p := &w.checks
	if key == "esc" || key == "q" || key == "left" {
		p.seq++
		if p.mode != "" {
			p.mode = ""
			p.offset = 0
		} else {
			p.open = false
		}
		return nil
	}
	delta := 0
	switch key {
	case "j", "down":
		delta = 1
	case "k", "up":
		delta = -1
	}
	if p.mode != "" {
		lines := w.checkBody(w.modalWidth() - 4)
		limit := max(0, len(lines)-w.checkHeight())
		switch key {
		case "g":
			p.offset = 0
		case "G":
			p.offset = limit
		case "pgdown":
			delta = w.checkHeight()
		case "pgup":
			delta = -w.checkHeight()
		}
		p.offset = max(0, min(limit, p.offset+delta))
		if key == "y" && p.busy == "" && p.offset == limit {
			if p.mode == "preview" {
				return w.runChecks(p.confirm, queueRun)
			}
			if p.mode == "auto" {
				now := w.checkTargets()
				p.mode = ""
				if p.arm.digest != "" && p.arm.dir == now.dir && p.arm.plan == now.plan && slices.Equal(p.arm.orders, now.orders) {
					watch := p.arm
					w.watch = &watch
					p.note = ""
					return w.refresh()
				}
				p.note = tr("团队已变化，请重新确认", "Team changed. Confirm again.")
			}
		}
		return nil
	}
	if key == "A" {
		w.previewWatch()
		return nil
	}
	idx, n := w.checkIndex(), len(w.queueItems())
	if delta != 0 && n > 0 {
		p.order = w.queueItems()[max(0, min(n-1, idx+delta))].OrderID
		p.note = ""
	}
	if p.order != "" && (key == "h" || (idx < 0 && (key == "enter" || key == "right"))) {
		return w.loadChecks("history")
	}
	if idx >= 0 && (key == "enter" || key == "right") {
		return w.loadChecks("details")
	}
	if key == "r" && p.busy == "" {
		if idx != 0 {
			p.note = tr("请先选中队首", "Select the queue head first")
			return nil
		}
		return w.loadChecks("preview")
	}
	return nil
}

func (w Workspace) checkHeight() int { return min(25, w.height-5) }
func (w Workspace) checkBody(width int) []string {
	p := w.checks
	if p.mode == "loading" {
		return []string{tr("读取中…", "Loading…")}
	}
	var lines []string
	if p.mode != "" {
		for _, line := range p.lines {
			lines = append(lines, strings.Split(ansi.Hardwrap(line, width, true), "\n")...)
		}
		return lines
	}
	if w.watch != nil {
		lines = append(lines, blue.Render(tr("自动验收开 · Shift+A 关闭", "Auto on · Shift+A off")))
	}
	if p.busy != "" {
		lines = append(lines, blue.Render(tr("验收中 ", "Checking ")+one(p.busy)))
	} else if p.note != "" {
		lines = append(lines, warnStyle.Render(p.note))
	}
	if w.checkIndex() < 0 && p.order != "" {
		lines = append(lines, titleStyle.Render(one(p.order)), tr("h 查看历史 · ↓ 进入队列", "h History · ↓ Queue"))
	}
	items := w.queueItems()
	if len(items) == 0 {
		return append(lines, muted.Render(tr("暂无待审工单", "No pending reviews")))
	}
	visible := max(1, (w.checkHeight()-len(lines))/2)
	first := max(0, w.checkIndex()-visible+1)
	for i := first; i < min(len(items), first+visible); i++ {
		r := items[i]
		label := fill(fmt.Sprintf("%d  %s", i+1, nonEmpty(one(r.Title), one(r.OrderID))), width)
		if p.order == r.OrderID {
			label = selectedRow.Render(label)
		}
		lines = append(lines, label, blue.Render("   "+orderLifecycle(record{}, true, w.snapshot.evidence[r.OrderID].State)))
	}
	return lines
}

func (w Workspace) checksScreen() string {
	p := w.checks
	width, h := w.modalWidth(), w.checkHeight()
	lines := w.checkBody(width - 4)
	total := len(lines)
	start := min(p.offset, max(0, total-h))
	lines = lines[start:min(len(lines), start+h)]
	for i := range lines {
		lines[i] = " " + lines[i]
	}
	title, hint := tr("验收队列", "Review queue"), tr("↑↓ 选  ↵ 详情  h 历史  r 验收  Esc", "↑↓ Pick  ↵ Read  h History  r Run  Esc")
	counter := fmt.Sprintf("%d/%d", w.checkIndex()+1, len(w.queueItems()))
	if w.width < 48 {
		hint = tr("↵ 读 h 历史 r 验收 Esc", "↵ Read h Past r Run Esc")
	}
	if w.watch != nil || len(w.checkTargets().orders) > 0 {
		hint = tr("Shift+A 自动  ", "Shift+A Auto  ") + hint
	}
	if p.mode != "" {
		title = tr("验收详情", "Checks")
		hint = tr("↑↓ 滚动  Esc 返回", "↑↓ Scroll  Esc Back")
		counter = ""
		if p.mode == "history" {
			title = tr("验收历史 · ", "History · ") + one(p.order)
		}
		if p.mode == "preview" || p.mode == "auto" {
			title = tr("确认验收", "Confirm checks")
			if start+len(lines) >= total {
				hint = tr("y 执行  Esc 取消", "y Run  Esc Cancel")
				if p.mode == "auto" {
					hint = tr("y 启用自动验收  Esc 取消", "y Enable auto  Esc Cancel")
				}
			} else {
				hint = tr("↓ 阅读到底  Esc 取消", "↓ Read to end  Esc Cancel")
			}
		}
	}
	w.checks.open = false
	return w.overlay(panelFrame("─ "+title+" ", counter, lines, width, h+2, true), width, hint)
}

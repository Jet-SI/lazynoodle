package tui

import (
	"charm.land/bubbletea/v2"
	"fmt"
	"github.com/charmbracelet/x/ansi"

	"path/filepath"
	"strings"
)

type workPanel struct {
	armed       bool
	editor      *workEditor
	items       []*teamRun
	pos, offset int
	detail      bool
	note        string
}

func (w *Workspace) openWork() {
	p := &workPanel{}
	w.pool = p
	s, err := storeFor(w.runtimeDir)
	if err == nil {
		p.items, err = s.tickets()
	}
	if err != nil {
		p.note = one(err.Error())
	}
}
func (w Workspace) workLabel(t *teamRun) string {
	id := t.Steps[0].Work.ID
	for _, r := range w.snapshot.History.Records {
		if r.Order == id {
			switch r.Decision {
			case "merged":
				return tr("已合并", "Merged")
			case "rejected":
				return tr("已拒绝", "Rejected")
			}
		}
	}
	return t.deliveryLabel(w.snapshot.History.events)
}
func (w Workspace) workLines() []string {
	p := w.pool
	if len(p.items) == 0 {
		return []string{tr("按 n 新建，或在项目根目录运行", "Press n or run from project root"), "lazynoodle work example > task.json", tr("编辑后导入", "Edit, then import"), "lazynoodle work add task.json"}
	}
	t := p.items[p.pos]
	if !p.detail {
		start := max(0, p.pos-w.checkHeight()+1)
		var lines []string
		for i := start; i < min(start+w.checkHeight(), len(p.items)); i++ {
			x := p.items[i]
			label := "  " + w.workLabel(x) + " · " + one(x.Goal)
			if i == p.pos {
				label = blue.Render("› " + label[2:])
			}
			lines = append(lines, label)
		}
		return lines
	}
	a := t.Ticket
	x := t.Steps[0]
	lines := []string{t.Plan.ID + " · " + w.workLabel(t), one(a.Goal), a.Worker + " → " + a.Reviewer, tr("范围", "Scope") + " · " + one(strings.Join(a.Scope, ", ")), tr("验收", "Acceptance")}
	for _, v := range a.Criteria {
		lines = append(lines, "• "+one(v))
	}
	lines = append(lines, "git diff --check", one(strings.Join(a.Checks, ", ")), fmt.Sprintf(tr("最多 %d 轮 · %d 分钟 · 已报费用上限 $%d（0 不限）", "Max %d attempts · %d min · reported USD %d (0 unlimited)"), a.Attempts, a.Minutes, a.USD))
	for _, r := range x.Rounds {
		lines = append(lines, r.Work.ID+" · "+one(r.Verdict.Summary))
	}
	if t.Phase == preview {
		lines = append(lines, tr("将派发给以上执行者和审核者，可能收费。项目检查仍需手动运行。", "Dispatch to both providers may incur charges. Project checks still run manually."))
	} else {
		if t.BudgetUSD > 0 {
			lines = append(lines, t.budgetLine(w.snapshot.History))
		}
		lines = append(lines, x.Work.ID, one(x.Verdict.Summary), one(t.Problem))
		lines = append(lines, w.snapshot.verificationLines(x.Work.ID)...)
	}
	var wrapped []string
	for _, line := range lines {
		wrapped = append(wrapped, strings.Split(ansi.Hardwrap(line, max(1, w.modalWidth()-4), true), "\n")...)
	}
	return wrapped
}
func (w *Workspace) workKey(k string) {
	p := w.pool
	p.armed = false
	if k == "esc" || k == "left" || k == "q" {
		if p.detail {
			p.detail = false
			p.offset = 0
			p.note = ""
		} else {
			w.pool = nil
		}
		return
	}
	if k == "r" {
		w.openWork()
		return
	}
	if k == "n" && !p.detail {
		p.editor = newWorkEditor()
		p.note = ""
		return
	}
	if len(p.items) == 0 {
		return
	}
	delta := 0
	switch k {
	case "j", "down":
		delta = 1
	case "k", "up":
		delta = -1
	}
	if !p.detail {
		p.pos = min(len(p.items)-1, max(0, p.pos+delta))
		p.detail = k == "enter" || k == "right"
		return
	}
	end := max(0, len(w.workLines())-w.checkHeight())
	p.offset = min(end, max(0, p.offset+delta))
	t := p.items[p.pos]
	if k != "y" || p.offset < end || t.Phase != preview {
		return
	}
	if w.client == nil || w.err != nil || w.snapshot.Mode != "supervised" || w.client.pid == "" {
		p.note = tr("需要监督模式调度器", "Supervised scheduler required")
		return
	}
	if err := w.client.checkRouting(t.Ticket); err != nil {
		p.note = one(err.Error())
		return
	}
	for _, agent := range []string{t.Ticket.Worker, t.Ticket.Reviewer} {
		if ok, known := w.available[agent]; known && !ok {
			p.note = agent + " · " + tr("找不到 CLI", "CLI unavailable")
			return
		}
	}
	path, err := ContractPath(filepath.Dir(w.runtimeDir))
	if err == nil {
		_, err = t.checkedPolicy(path)
	}
	if err != nil {
		p.note = one(err.Error())
		return
	}

	w.pool = nil
	w.team = t
	w.teamOpen = true
	t.Phase = executing
	w.teamScroll = 0
	w.persistTeam(proposed)
}
func (w Workspace) workScreen() string {
	p := w.pool
	if p.editor != nil {
		return w.editorScreen()
	}
	lines := w.workLines()
	h := w.checkHeight()
	width := w.modalWidth()
	start := min(p.offset, max(0, len(lines)-h))
	hint := tr("n 新建 ↵ 读 r 刷新 Esc", "n New ↵ Read r Reload Esc")
	if p.detail {
		hint = tr("↑↓ 滚动  Esc 返回", "↑↓ Scroll  Esc Back")
		if p.items[p.pos].Phase == preview && start+h >= len(lines) {
			hint = tr("y 派发  Esc 返回", "y Dispatch  Esc Back")
		}
	}
	if w.compactTerminal() || p.armed {
		hint = w.workBar()
	}
	if p.note != "" {
		hint = p.note
	}
	w.pool = nil
	return w.overlay(panelFrame("─ "+tr("工单池", "Work pool")+" ", fmt.Sprintf("%d/%d", min(p.pos+1, len(p.items)), len(p.items)), lines[start:min(start+h, len(lines))], width, h+2, true), width, hint)
}
func (w *Workspace) workInput(msg tea.Msg) bool {
	if v, ok := msg.(tea.MouseClickMsg); ok && (w.compactTerminal() || w.pool.armed) {
		if w.pool.note != "" {
			w.pool.note = ""
			return true
		}
		w.workTap(v)
		return true
	}
	if w.pool.editor != nil {
		return w.editWork(msg)
	}
	switch v := msg.(type) {
	case tea.KeyPressMsg:
		w.workKey(v.String())
	case tea.MouseWheelMsg:
		if v.Button == tea.MouseWheelDown {
			w.workKey("down")
		} else if v.Button == tea.MouseWheelUp {
			w.workKey("up")
		}
	case tea.PasteMsg, tea.MouseClickMsg:
	default:
		return false
	}
	return true
}

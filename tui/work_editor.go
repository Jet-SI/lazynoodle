package tui

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type workEditor struct {
	field  int
	values [9]string
}

func newWorkEditor() *workEditor {
	worker := teamAgent("build")
	return &workEditor{values: [9]string{"", "", "", "", worker, reviewer(worker), "1", "30", "0"}}
}
func (e *workEditor) spec() workSpec {
	v := e.values
	attempts, _ := strconv.Atoi(v[6])
	minutes, _ := strconv.Atoi(v[7])
	usd, err := strconv.Atoi(v[8])
	if err != nil {
		usd = -1
	}
	var checks []string
	if v[3] != "" {
		checks = strings.Split(v[3], ",")
	}
	scope := strings.Split(v[1], ",")
	for _, group := range [][]string{scope, checks} {
		for i := range group {
			group[i] = strings.TrimSpace(group[i])
		}
	}
	return workSpec{Goal: v[0], Scope: scope, Criteria: []string{v[2]}, Checks: checks, Worker: v[4], Reviewer: v[5], Attempts: attempts, Minutes: minutes, USD: usd}
}
func (w *Workspace) editWork(msg tea.Msg) bool {
	p := w.pool
	e := p.editor
	var k, text string
	switch v := msg.(type) {
	case tea.KeyPressMsg:
		k = v.String()
		text = v.Text
	case tea.PasteMsg:
		text = v.Content
	case tea.MouseClickMsg, tea.MouseWheelMsg:
		return true
	default:
		return false
	}
	p.note = ""
	val := &e.values[e.field]
	switch k {
	case "esc":
		p.editor = nil
	case "shift+tab", "up":
		e.field = max(0, e.field-1)
	case "down", "tab":
		e.field = min(len(e.values)-1, e.field+1)
	case "enter":
		if e.field < len(e.values)-1 {
			e.field++
			break
		}
		spec := e.spec()
		if w.client != nil && w.client.review == managedReview {
			if err := w.client.checkRouting(&spec); err != nil {
				p.note = one(err.Error())
				return true
			}
		}
		s, err := storeFor(w.runtimeDir)
		if err == nil {
			_, err = s.add(filepath.Dir(w.runtimeDir), spec)
		}
		if err != nil {
			p.note = one(err.Error())
			break
		}
		w.openWork()
	case "backspace":
		r := []rune(*val)
		if len(r) > 0 {
			*val = string(r[:len(r)-1])
		}
	case "ctrl+u":
		*val = ""
	default:
		text = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return ' '
			}
			return r
		}, text)
		if len(*val)+len(text) <= 3072 {
			*val += text
		} else {
			p.note = tr("内容过长", "Field too long")
		}
	}
	return true
}
func (w Workspace) editorRows() ([]string, []int) {
	var fields []int
	p := w.pool
	e := p.editor
	labels := []string{tr("目标", "Goal"), tr("范围 · 逗号分隔，目录以 / 结尾", "Paths · comma-separated, folders end in /"), tr("验收条件", "Acceptance"), tr("项目检查名 · 逗号分隔，可空", "Project checks · optional, comma-separated"), tr("执行者", "Worker"), tr("独立审核者", "Reviewer"), tr("总轮数 1–3", "Attempts 1–3"), tr("分钟 1–1440", "Minutes 1–1440"), tr("已报费用上限 USD · 0 不限", "Reported USD limit · 0 unlimited")}
	width, h := w.modalWidth(), w.checkHeight()
	lines := []string{}
	cursor := 0
	for i, v := range e.values {
		label := "  " + labels[i]
		if i == e.field {
			label = blue.Render("› " + labels[i])
			v += "▏"
		}
		lines = append(lines, label)
		if i == e.field && (i == 4 || i == 5) {
			lines = append(lines, muted.Render("codex / claude / agy"))
		}
		for _, line := range strings.Split(ansi.Hardwrap(v, width-4, true), "\n") {
			lines = append(lines, "  "+line)
		}
		for len(fields) < len(lines) {
			fields = append(fields, i)
		}
		if i == e.field {
			cursor = len(lines)
		}
	}
	start := min(max(0, cursor-h+1), max(0, len(lines)-h))
	end := min(start+h, len(lines))
	return lines[start:end], fields[start:end]
}
func (w Workspace) editorScreen() string {
	p := w.pool
	e := p.editor
	width, h := w.modalWidth(), w.checkHeight()
	lines, _ := w.editorRows()
	hint := tr("↑↓ 选  ↵ 下一项  ^U 清空  Esc", "↑↓ Pick  ↵ Next  ^U Clear  Esc")
	if e.field == len(e.values)-1 {
		hint = tr("↵ 存草稿  ↑ 返回  Esc", "↵ Save draft  ↑ Back  Esc")
	}
	if w.compactTerminal() {
		hint = w.workBar()
	}
	if p.note != "" {
		hint = p.note
	}
	w.pool = nil
	return w.overlay(panelFrame("─ "+tr("新工单", "New ticket")+" ", fmt.Sprintf("%d/9", e.field+1), lines, width, h+2, true), width, hint)
}

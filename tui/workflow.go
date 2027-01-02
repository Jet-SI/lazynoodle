package tui

import (
	"fmt"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

type workflow struct{ Name, Guide string }

var customWorkflows []workflow

const builtinCount = 5

func configuredWorkflows(config map[string]string) ([]workflow, error) {
	if len(config) > 16 {
		return nil, fmt.Errorf("too many workflows (max 16)")
	}
	var names []string
	for name, guide := range config {
		if len(name) > 64 || one(name) != name || name == "" || len(guide) > 2048 || plain(guide) != guide || one(guide) == "" {
			return nil, fmt.Errorf("invalid workflow %q", name)
		}
		names = append(names, name)
	}
	slices.Sort(names)
	var out []workflow
	for _, name := range names {
		out = append(out, workflow{name, config[name]})
	}
	return out, nil
}

func (t *teamRun) cycleWorkflow() {
	n := t.Template
	if n == builtinCount {
		for i, x := range customWorkflows {
			if x.Name == t.Custom.Name {
				n += i
				break
			}
		}
	}
	n = (n + 1) % (builtinCount + len(customWorkflows))
	t.Custom = workflow{}
	if n >= builtinCount {
		t.Custom = customWorkflows[n-builtinCount]
		n = builtinCount
	}
	t.Template = n
	if n == 2 {
		t.Rework = false
	}
}
func (t *teamRun) templateName() string {
	if t.Template == builtinCount {
		return one(t.Custom.Name)
	}
	return []string{tr("开发", "Develop"), tr("修复", "Fix"), tr("发版检查", "Release audit"), tr("测试先行", "Test first"), tr("重构", "Refactor")}[t.Template]
}
func (t *teamRun) guide() string {
	return []string{"", "Plan a bug fix with reproduction and regression checks.", "Read-only release audit only. Split checks by risk. No modifications, releases or uploads.", "Plan tests first. Assign regression tests to a test writer, then implementation depending on those tests, and a final read-only verification after implementation. Only use paths in scope.", "Preserve public behavior. Plan a baseline characterization, then isolated refactoring and dependent read-only regression checks. Avoid unrelated cleanup.", t.Custom.Guide}[t.Template]
}
func (t *teamRun) planPrompt() string {
	if t.guide() == "" {
		return t.Plan.Prompt
	}
	return t.Plan.Prompt + "\nWorkflow guidance within the original scope. Preserve the required JSON format:\n" + t.guide()
}

type assignmentEditor struct {
	id         string
	draft      teamRun
	pos        int
	notice     string
	modelInput bool
}

func (w *Workspace) startEditing() {
	t := w.team
	if t.Phase != preview || len(t.Steps) == 0 {
		return
	}
	d := *t
	d.Steps = slices.Clone(t.Steps)
	for i := range d.Steps {
		x := &d.Steps[i]
		x.After = slices.Clone(x.After)
		x.Serialized = slices.Clone(x.Serialized)
	}
	w.editor = &assignmentEditor{id: t.Plan.ID, draft: d}
}
func (w *Workspace) editing() bool {
	return w.editor != nil && w.team != nil && w.team.Plan.ID == w.editor.id && w.team.Phase == preview
}
func (w *Workspace) editAssignment(k, text string) {
	e := w.editor
	x := &e.draft.Steps[e.pos]
	e.notice = ""
	if e.modelInput && k != "esc" && k != "enter" && k != "f5" {
		switch k {
		case "tab":
			e.modelInput = false
		case "ctrl+u":
			x.WorkModel = ""
		case "backspace", "ctrl+h":
			if len(x.WorkModel) > 0 {
				x.WorkModel = x.WorkModel[:len(x.WorkModel)-1]
			}
		default:
			if text == "" && len(k) == 1 {
				text = k
			}
			if text != "" {
				if modelID.MatchString(x.WorkModel + text) {
					x.WorkModel += text
				} else {
					e.notice = tr("模型 ID 无效", "Invalid model ID")
				}
			}
		}
		return
	}
	switch k {
	case "J":
		e.move(1)
	case "K":
		e.move(-1)
	case "m":
		e.modelInput = true
	case "esc", "q", "f5":
		w.editor = nil
	case "enter":
		w.team.undoRoster = nil
		w.team.Steps = e.draft.Steps
		w.editor = nil
		w.teamScroll = 0
	case "j", "down":
		e.pos = min(e.pos+1, len(e.draft.Steps)-1)
	case "k", "up":
		e.pos = max(e.pos-1, 0)
	case "left", "h", "right", "l", "r":
		agent, other := x.Work.Agent, x.Review.Agent
		if k == "r" {
			agent, other = other, agent
		}
		dir := 1
		if k == "left" || k == "h" {
			dir = -1
		}
		i := slices.Index(providers, agent)
		for range providers {
			i = (i + dir + len(providers)) % len(providers)
			if k == "r" {
				if providers[i] == other {
					continue
				}
				x.Review.Agent = providers[i]
			} else {
				if providers[i] == other {
					x.Review.Agent = agent
				}
				x.setWorker(providers[i])
			}
			break
		}
	case "1", "2", "3", "4", "5", "6":
		if err := e.draft.togglePrerequisite(e.pos+1, int(k[0]-'0')); err != nil {
			e.notice = err.Error()
		}
	}
}

func (w Workspace) assignmentScreen() string {
	e := w.editor
	width := min(94, w.width-2)
	h := min(w.height-5, len(e.draft.Steps)+7)
	x := e.draft.Steps[e.pos]
	var lines []string
	visible := max(1, h-4)
	start := max(0, min(e.pos-visible/2, len(e.draft.Steps)-visible))
	for i := start; i < min(start+visible, len(e.draft.Steps)); i++ {
		s := e.draft.Steps[i]
		label := fill(fmt.Sprintf(" %d  %s → %s  ←%v  %s", i+1, s.Work.Agent, s.Review.Agent, s.After, one(s.Prompt)), width-2)
		if i == e.pos {
			label = selectedRow.Render(label)
		}
		lines = append(lines, label)
	}
	model := tr("m 模型 ", "m Model ") + x.model()
	if e.modelInput {
		model = tr("模型 ", "Model ") + ansi.TruncateLeft(x.WorkModel, max(0, len(x.WorkModel)-(width-9)), "") + "▏"
	}
	lines = append(lines, blue.Render(fill(model, width-2)))
	note := e.notice
	if note == "" && e.modelInput {
		note = tr("Tab 返回  ^U 清空", "Tab Back  ^U Clear")
	}
	if note == "" {
		note = tr("←/→ 执行者  r 审核者  1–6 依赖  J/K 移动", "←/→ Worker  r Reviewer  1–6 Edges  J/K Move")
	}
	lines = append(lines, warnStyle.Render(fill(note, width-2)))
	details := fmt.Sprintf(tr("依赖 %v · 强制串行 %v", "After %v · Automatic %v"), x.After, x.Serialized)
	lines = append(lines, blue.Render(fill(details, width-2)))
	for _, line := range strings.Split(ansi.Hardwrap(one(x.Prompt), width-2, true), "\n") {
		if len(lines) >= h {
			break
		}
		lines = append(lines, line)
	}
	header := tr(" 编辑分工 · 执行 → 审核 ", " Assignments · Worker → Reviewer ")
	footer := tr("j/k 选任务  Enter 应用到预览  Esc 放弃", "j/k Select  Enter Apply to preview  Esc Discard")
	if w.compactTerminal() {
		header = tr(" Enter 应用到预览 ", " Enter Apply to preview ")
		footer = w.teamTouchFooter()
	}
	w.teamOpen = false
	box := panelFrame(header, fmt.Sprintf("%d/%d", e.pos+1, len(e.draft.Steps)), lines, width, h+2, true)
	return w.overlay(box, width, footer)
}

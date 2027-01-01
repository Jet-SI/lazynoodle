package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func teamTouchFixture(phase teamPhase) Workspace {
	w := NewWorkspace(Options{})
	w.width, w.height = 34, 10
	w.snapshot = supervisedBoard()
	w.teamOpen = true
	w.team = newTeam("demo")
	if phase >= preview {
		w.team.acceptPlan(examplePlan)
	}
	w.team.Phase = phase
	return w
}

func TestTeamTouchFooter(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		scroll := tr("上 下 返回", "Up Down Back")
		for _, tc := range []struct {
			phase  teamPhase
			edit   bool
			labels string
		}{
			{proposed, false, tr("上 下 模板 费用 返工 返回", "Up Down Tmpl Cost Redo Back")},
			{preview, false, tr("上 下 编辑 建议 费用 返回", "Up Down Edit Auto Cost Back")},
			{preview, true, tr("上 下 执行 审核 放弃", "Up Down Work Review Cancel")},
			{planning, false, scroll}, {executing, false, scroll}, {finished, false, scroll}, {halted, false, scroll},
		} {
			w := teamTouchFixture(tc.phase)
			if tc.edit {
				w.startEditing()
			}
			for width := 34; width <= 67; width++ {
				w.width = width
				line := w.teamTouchFooter()
				if ansi.StringWidth(line) != width || strings.Join(strings.Fields(line), " ") != tc.labels {
					t.Fatalf("width %d want %q got %q", width, tc.labels, line)
				}
				for x := 0; x < width; x++ {
					view, run := w, *w.team
					view.team = &run
					run.Steps = append([]teamStep(nil), run.Steps...)
					if tc.edit {
						view.startEditing()
						view.editor.draft.Steps[0].Work.Prompt = "unconfirmed draft"
					}
					view.teamTouch(tea.MouseClickMsg{X: x, Y: 9, Button: tea.MouseLeft})
					if run.Phase != tc.phase || run.Sending != "" || run.Plan.Sent {
						t.Fatalf("unsafe action at %d in %q", x, line)
					}
					if tc.edit && (!view.teamOpen || run.Steps[0].Work != w.team.Steps[0].Work || run.Steps[0].Review != w.team.Steps[0].Review) {
						t.Fatalf("draft escaped at %d in %q", x, line)
					}
				}
			}
		}
	}
}

func TestTeamTouchActions(t *testing.T) {
	w := teamTouchFixture(proposed)
	tap := func(x int) { w.teamTouch(tea.MouseClickMsg{X: x, Y: 9, Button: tea.MouseLeft}) }
	down := tea.MouseWheelMsg{Button: tea.MouseWheelDown}
	up := tea.MouseWheelMsg{Button: tea.MouseWheelUp}
	tap(6)
	if w.teamScroll != 1 {
		t.Fatal("down")
	}
	tap(5)
	if w.teamScroll != 0 {
		t.Fatal("up")
	}
	w.teamTouch(down)
	if w.teamScroll != 1 {
		t.Fatal("wheel down")
	}
	w.teamTouch(up)
	if w.teamScroll != 0 {
		t.Fatal("wheel up")
	}
	tap(12)
	tap(17)
	tap(23)
	if w.team.Template != 1 || w.team.BudgetUSD != 1 || !w.team.Rework {
		t.Fatal("proposal controls")
	}
	tap(12)
	if w.team.Template != 2 || w.team.Rework || len(w.teamTouchButtons()) != 5 {
		t.Fatal("release audit allows revisions")
	}
	tap(33)
	if w.teamOpen || w.team != nil {
		t.Fatal("dismiss proposal")
	}

	old := providers
	defer func() { providers = old }()
	providers = []string{"codex", "claude", "agy"}
	w = teamTouchFixture(preview)
	tap(12)
	if !w.editing() {
		t.Fatal("open editor")
	}
	w.teamTouch(down)
	if w.editor.pos != 1 {
		t.Fatal("select task")
	}
	w.teamTouch(up)
	if w.editor.pos != 0 {
		t.Fatal("previous task")
	}
	before := w.team.Steps[0]
	tap(14)
	draft := &w.editor.draft.Steps[0]
	if draft.Work.Agent == before.Work.Agent {
		t.Fatal("worker")
	}
	review := draft.Review.Agent
	tap(21)
	if draft.Review.Agent == review || draft.Review.Agent == draft.Work.Agent {
		t.Fatal("reviewer")
	}
	tap(33)
	if w.editing() || !w.teamOpen || w.team.Steps[0].Work != before.Work || w.team.Steps[0].Review != before.Review {
		t.Fatal("cancel changed preview")
	}
	tap(33)
	if w.teamOpen || w.team == nil || w.team.Phase != preview {
		t.Fatal("back lost preview")
	}
}

func TestTeamTouchIgnoresInvalidInput(t *testing.T) {
	w := teamTouchFixture(preview)
	for _, size := range [][2]int{{27, 10}, {97, 10}, {68, 21}, {34, 9}} {
		w.width, w.height = size[0], size[1]
		w.teamTouch(tea.MouseClickMsg{X: w.width - 1, Y: w.height - 1, Button: tea.MouseLeft})
		w.teamTouch(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
		if w.teamTouchFooter() != "" || !w.teamOpen || w.teamScroll != 0 {
			t.Fatal(size)
		}
	}
	w.width, w.height = 34, 10
	for _, msg := range []tea.Msg{
		tea.KeyPressMsg{Code: tea.KeyEnter}, tea.KeyPressMsg{Code: 'X'},
		tea.MouseClickMsg{X: -1, Y: 9, Button: tea.MouseLeft},
		tea.MouseClickMsg{X: 34, Y: 9, Button: tea.MouseLeft},
		tea.MouseClickMsg{X: 33, Y: 8, Button: tea.MouseLeft},
		tea.MouseClickMsg{X: 33, Y: 9, Button: tea.MouseRight},
		tea.MouseWheelMsg{Button: tea.MouseWheelLeft},
		tea.MouseWheelMsg{Y: 10, Button: tea.MouseWheelDown},
	} {
		w.teamTouch(msg)
		if !w.teamOpen || w.team.Phase != preview || w.teamScroll != 0 {
			t.Fatal(msg)
		}
	}
	w.teamOpen = false
	w.teamTouch(tea.MouseClickMsg{X: 12, Y: 9, Button: tea.MouseLeft})
	if w.editing() {
		t.Fatal("closed panel accepted click")
	}
	w.teamOpen, w.team = true, nil
	w.teamTouch(tea.MouseWheelMsg{Button: tea.MouseWheelDown})
	if w.teamTouchFooter() != "" {
		t.Fatal("missing team")
	}
}

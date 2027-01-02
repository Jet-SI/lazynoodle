package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestTaskAdviceUndo(t *testing.T) {
	w := adviceBoard(t)
	w.width, w.height = 40, 20
	w.available["codex"] = false
	e := &w.taskEditor
	e.model = 1
	old := e.choice()
	w.applyAdvice()
	if e.undoAdvice == nil || e.provider == old.provider {
		t.Fatal("no change")
	}
	e.HandleKey(tea.KeyPressMsg{Code: '!', Text: "!"})
	layout := w.taskLayout()
	key := w.taskTouchKey(tea.Mouse{X: 4, Y: (w.height-1-layout.height-2)/2 + 1, Button: tea.MouseLeft})
	if key != tea.KeyF7 || !strings.Contains(w.taskScreen(), tr("撤销", "Undo")) {
		t.Fatal("missing touch undo")
	}
	next, cmd := w.update(tea.KeyPressMsg{Code: key})
	w = next.(Workspace)
	if cmd != nil || e.choice() != old || !strings.HasSuffix(e.prompt, "!") || e.undoAdvice != nil {
		t.Fatal(e)
	}
	w.applyAdvice()
	e.field = fieldProvider
	e.HandleKey(tea.KeyPressMsg{Code: tea.KeyRight})
	if e.undoAdvice != nil {
		t.Fatal("manual change should retire undo")
	}
}

func TestTeamAdviceUndo(t *testing.T) {
	w := adviceBoard(t)
	w.team = newTeam("undo")
	w.team.acceptPlan(examplePlan)
	w.teamOpen = true
	w.width, w.height = 28, 14
	w.available["claude"] = false
	s := &w.team.Steps[0]
	s.Work.Agent, s.Review.Agent, s.WorkModel = "claude", "codex", "custom"
	old := currentRoster(w.team.Steps)
	f7 := tea.KeyPressMsg{Code: tea.KeyF7}
	w.teamKey(f7)
	if w.team.undoRoster == nil || s.WorkModel != "" || s.Review.Agent == "codex" {
		t.Fatal(s)
	}
	if !strings.Contains(w.teamTouchFooter(), tr("撤销", "Undo")) {
		t.Fatal(w.teamTouchFooter())
	}
	w.teamKey(tea.KeyPressMsg{Code: tea.KeyF4})
	w.teamTouch(tea.MouseClickMsg{X: 15, Y: w.height - 1, Button: tea.MouseLeft})
	if !slices.Equal(old, currentRoster(w.team.Steps)) || w.team.BudgetUSD != 1 || w.team.Phase != preview || w.team.undoRoster != nil {
		t.Fatal("failed to restore just the assignments")
	}
	w.teamKey(f7)
	w.startEditing()
	w.editor.draft.Steps[0].WorkModel = "new"
	w.teamKey(tea.KeyPressMsg{Code: tea.KeyEnter})
	if w.team.undoRoster != nil || w.team.Steps[0].WorkModel != "new" {
		t.Fatal("manual edit")
	}
}

func TestPlannerAdviceUndo(t *testing.T) {
	w := adviceBoard(t)
	w.team = newTeam("planner")
	w.teamOpen = true
	w.team.Plan.Agent = "codex"
	w.available["codex"] = false
	w.width, w.height = 28, 12
	defer SetEnglish(english)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		for i := 0; i < 2; i++ {
			if ansi.StringWidth(w.teamTouchFooter()) != 28 {
				t.Fatal(w.teamTouchFooter())
			}
			w.teamTouch(tea.MouseClickMsg{X: 21, Y: 11, Button: tea.MouseLeft})
			if (w.team.Plan.Agent == "codex") != (i == 1) || w.team.Phase != proposed {
				t.Fatal("planner", i, w.team.Plan.Agent)
			}
		}
	}
}

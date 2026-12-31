package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"slices"
	"strings"
	"testing"
)

func TestReusableWorkflows(t *testing.T) {
	old := customWorkflows
	defer func() { customWorkflows = old }()
	var err error
	customWorkflows, err = configuredWorkflows(map[string]string{"Beta": "Add tests", "Alpha": "Inspect coupling"})
	if err != nil {
		t.Fatal(err)
	}
	a := newTeam("demo")
	for _, suffix := range []string{"bug fix", "Read-only release", "tests first", "Preserve public", "Inspect coupling", "Add tests"} {
		a.cycleWorkflow()
		if !strings.Contains(a.planPrompt(), suffix) {
			t.Fatal(suffix, a.templateName())
		}
	}
	b := *a
	a.cycleWorkflow()
	customWorkflows = nil
	if a.Template != 0 || a.planPrompt() != a.Plan.Prompt || b.templateName() != "Beta" || !strings.Contains(b.planPrompt(), "Add tests") {
		t.Fatal(a, b)
	}
	for _, m := range []map[string]string{{"x": ""}, {"a\n": "test"}, {"x": "\x1b[31mBad"}} {
		if _, err := configuredWorkflows(m); err == nil {
			t.Fatal(m)
		}
	}
}
func TestAssignmentEditor(t *testing.T) {
	w := NewWorkspace(Options{})
	w.team = newTeam("demo")
	w.team.acceptPlan(examplePlan)
	w.teamOpen = true
	w.snapshot = supervisedBoard()
	press := func(code rune) {
		m, c := w.Update(tea.KeyPressMsg{Code: code})
		if c != nil {
			t.Fatal("unexpected dispatch")
		}
		w = m.(Workspace)
	}
	before := w.team.Steps[1].Work.Agent
	for _, end := range []rune{tea.KeyEsc, tea.KeyEnter} {
		press('e')
		press('j')
		press('1')
		press('l')
		if !w.editing() || len(w.team.Steps[1].After) > 0 || w.editor.draft.Steps[1].Work.Agent == before {
			t.Fatal("draft isolation")
		}
		for _, size := range [][2]int{{34, 10}, {80, 24}, {122, 38}} {
			w.width, w.height = size[0], size[1]
			for _, l := range strings.Split(w.screen(), "\n") {
				if ansi.StringWidth(l) > w.width {
					t.Fatal(l)
				}
			}
		}
		press(end)
		if w.editing() || w.team.Phase != preview {
			t.Fatal("left preview")
		}
		if end == tea.KeyEsc && (len(w.team.Steps[1].After) != 0 || w.team.Steps[1].Work.Agent != before) {
			t.Fatal("cancel")
		}
	}
	x := w.team.Steps[1]
	if x.Work.Agent == before || x.Review.Agent == x.Work.Agent || !slices.Equal(x.After, []int{1}) {
		t.Fatal(x)
	}
}

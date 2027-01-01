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

func TestAssignmentModels(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		w := teamTouchFixture(preview)
		w.width = 28
		send := func(msg tea.Msg) {
			t.Helper()
			m, cmd := w.Update(msg)
			w = m.(Workspace)
			if cmd != nil || w.team.Phase != preview || w.team.Sending != "" {
				t.Fatal("unexpected dispatch")
			}
			lines := strings.Split(w.screen(), "\n")
			if len(lines) > 10 {
				t.Fatal(lines)
			}
			for _, l := range lines {
				if ansi.StringWidth(l) > 28 {
					t.Fatal(l)
				}
			}
		}
		key := func(k rune) { send(tea.KeyPressMsg{Code: k}) }
		paste := func(s string) { send(tea.PasteMsg{Content: s}) }
		key('e')
		key('m')
		paste(strings.Repeat("x", 128))
		paste("y")
		if w.editor.notice == "" || len(w.editor.draft.Steps[0].WorkModel) != 128 {
			t.Fatal("length check")
		}
		key(tea.KeyEsc)
		if w.editing() || w.team.Steps[0].model() != "default" {
			t.Fatal("discard")
		}
		key('e')
		key('m')
		paste("bad\nmodel")
		if w.editor.notice == "" {
			t.Fatal("accepted multiline ID")
		}
		paste("org/api")
		key(tea.KeyTab)
		key('r')
		key('j')
		key('m')
		for _, r := range "q1-jk" {
			send(tea.KeyPressMsg{Code: r, Text: string(r)})
		}
		if !strings.Contains(w.screen(), "q1-jk") || w.team.Steps[0].WorkModel != "" {
			t.Fatal(w.screen())
		}
		key(tea.KeyEnter)
		lines := strings.Join(w.teamLines(), "\n")
		if w.editing() || !strings.Contains(lines, "org/api") || !strings.Contains(lines, "q1-jk") || w.team.Steps[2].model() != "default" {
			t.Fatal(lines)
		}
		key('e')
		key('m')
		send(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
		key(tea.KeyTab)
		key('j')
		key(tea.KeyRight)
		key(tea.KeyEnter)
		for _, x := range w.team.Steps {
			if x.model() != "default" || x.Work.Agent == x.Review.Agent {
				t.Fatal(x)
			}
		}
		if w.teamKey(tea.KeyPressMsg{Code: tea.KeyEnter}) == nil || w.team.Phase != executing {
			t.Fatal("missing confirmation")
		}
	}
}

package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestResizeHiddenEditorDoesNotSubmit(t *testing.T) {
	w := phoneFixture(t)
	w.taskEditor.OpenNew()
	w.taskEditor.prompt = "keep draft"
	for _, size := range [][2]int{{45, 8}, {25, 32}, {0, 0}} {
		m, _ := w.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		w = m.(Workspace)
		m, cmd := w.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		w = m.(Workspace)
		if cmd != nil || !w.taskEditor.open || w.taskEditor.prompt != "keep draft" {
			t.Fatalf("%v submitted invisible editor", size)
		}
	}
	m, _ := w.Update(tea.WindowSizeMsg{Width: 45, Height: 39})
	if !strings.Contains(ansi.Strip(m.(Workspace).screen()), "keep draft") {
		t.Fatal("draft not restored")
	}
}
func TestMobileResizeSequence(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		for _, studio := range []bool{false, true} {
			w := phoneFixture(t)
			if studio {
				w.EnableStudio()
				w.ShowWorkflow()
			}
			for _, size := range [][2]int{{45, 39}, {45, 12}, {34, 10}, {28, 10}, {29, 36}, {32, 48}, {33, 11}, {39, 46}, {40, 20}, {53, 30}, {54, 42}, {67, 21}, {68, 18}, {84, 14}, {96, 20}, {120, 35}, {45, 39}} {
				m, _ := w.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
				w = m.(Workspace)
				checkTerminalSize(t, w)
				if size[0] < 100 && !w.showPhoneBar() {
					t.Fatalf("lost workflow controls %v", size)
				}
				for _, page := range studioPages {
					panel := w
					panel.switchTo(page)
					checkTerminalSize(t, panel)
				}
				for _, mode := range []string{"task", "plan", "alerts", "help", "menu", "team", "confirm"} {
					view := w
					switch mode {
					case "task", "plan":
						view.taskEditor.OpenNew()
						if mode == "plan" {
							view.taskEditor.plan = "team"
						}
						view.taskEditor.prompt = strings.Repeat("长标题 é 🎤  中文\n", 20) + "end"
					case "alerts":
						view.monitor = &monitor{}
					case "help":
						view.help = true
					case "menu":
						view.openMenu("new")
					case "team":
						view.team = newTeam("goal")
						view.teamOpen = true
					case "confirm":
						view.confirm = "reject"
					}
					checkTerminalSize(t, view)
					if (mode == "task" || mode == "plan") && !strings.Contains(ansi.Strip(view.screen()), "end") {
						t.Fatalf("lost prompt tail %s %v", mode, size)
					}
				}
			}
		}
	}
}

func TestTouchAfterRotation(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{false, true} {
		SetEnglish(en)
		w := phoneFixture(t)
		w.EnableStudio()
		w.taskEditor.OpenNew()
		for _, size := range [][2]int{{45, 39}, {84, 16}, {28, 10}, {68, 12}, {30, 48}, {96, 20}, {39, 12}} {
			next, _ := w.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			w = next.(Workspace)
			w.taskEditor.field = fieldPrompt
			rows := strings.Split(ansi.Strip(w.screen()), "\n")
			if !strings.Contains(strings.Join(rows, "\n"), "▏") {
				t.Fatal("invisible cursor", size)
			}
			found := false
			for y, line := range rows {
				if strings.Contains(line, "Agent ") {
					next, cmd := w.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: w.width / 2, Y: y})
					w = next.(Workspace)
					if cmd != nil || w.taskEditor.field != fieldProvider {
						t.Fatal("agent hit", size)
					}
					found = true
					break
				}
			}
			if !found {
				t.Fatal("missing agent", size)
			}
			if !strings.Contains(rows[w.height-1], tr("团队", "Team")) {
				t.Fatal("missing team", size)
			}
		}
	}
}
func TestTouchBarCellWidths(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		for _, phase := range []teamPhase{proposed, preview, executing, finished} {
			w := teamTouchFixture(phase)
			for width := minCols; width <= 96; width++ {
				w.width = width
				for _, s := range []string{w.teamTouchFooter(), w.taskTouchFooter(), w.phoneFooter()} {
					if ansi.StringWidth(s) != width {
						t.Fatalf("%d: %q", width, s)
					}
				}
			}
		}
	}
}

func TestCompactPanelReadingAndFilters(t *testing.T) {
	defer SetEnglish(english)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		for _, size := range [][2]int{{28, 10}, {45, 39}, {84, 16}} {
			w := phoneFixture(t)
			w.width, w.height = size[0], size[1]
			w.EnableStudio()
			tap := func(x, y int) {
				t.Helper()
				m, cmd := w.Update(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
				if cmd != nil {
					t.Fatal("unexpected command")
				}
				w = m.(Workspace)
				checkTerminalSize(t, w)
			}
			for _, p := range studioPages {
				w.switchTo(p)
				if !w.showPhoneBar() {
					t.Fatal("missing controls", p)
				}
				tap(w.width/2, w.height-1)
				if w.focus != (len(w.rows) > 0) {
					t.Fatal("read", p)
				}
				tap(w.width/2, w.height-1)
				if w.focus {
					t.Fatal("back", p)
				}
			}
			w.switchTo(3)
			for _, tab := range []int{1, 2, 0} {
				line := strings.Split(ansi.Strip(w.screen()), "\n")[w.navHeight()]
				label := w.panelViews(part{page: 3})[tab]
				j := strings.Index(line, label)
				if j < 0 {
					t.Fatal(line)
				}
				tap(ansi.StringWidth(line[:j]), w.navHeight())
				if w.tabs[3] != tab || (tab == 1) != (len(w.rows) == 0) {
					t.Fatal(line, tab, w.tabs[3], len(w.rows))
				}
			}
			w.searching = true
			if w.showPhoneBar() {
				t.Fatal("search prompt hidden")
			}
		}
	}
}

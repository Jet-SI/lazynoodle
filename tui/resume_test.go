package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResumeProjectView(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, ".noodle.toml"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err = NoteProject(root); err != nil {
		t.Fatal(err)
	}
	w := NewDemo(true).board
	w.runtimeDir = filepath.Join(root, ".noodle")
	w.switchTo(3)
	w.choose(1)
	w.splitPercent = 39
	if err = w.SaveView(); err != nil {
		t.Fatal(err)
	}
	if r, on, e := LastProject(); e != nil || r != root || !on {
		t.Fatal(r, on, e)
	}
	next := NewDemo(true).board
	next.runtimeDir = w.runtimeDir
	next.RestoreView()
	next.restoreSelection()
	if next.page != 3 || next.splitPercent != 39 || next.pos != 1 || next.rows[1].key != w.rows[1].key {
		t.Fatalf("restore %d %d %d", next.page, next.splitPercent, next.pos)
	}
	if err := os.Remove(filepath.Join(root, ".noodle.toml")); err != nil {
		t.Fatal(err)
	}
	if _, _, e := LastProject(); e == nil {
		t.Fatal("accepted missing project")
	}
}
func TestCommandPaletteLayouts(t *testing.T) {
	if !matchesCommand("工作流", "工流") || matchesCommand("workflow", "flwz") {
		t.Fatal("ordered match")
	}
	for _, studio := range []bool{true, false} {
		w := NewDemo(studio).board
		w.switchTo(0)
		m, _ := w.Update(tea.KeyPressMsg{Code: 'p', Mod: tea.ModCtrl})
		w = m.(Workspace)
		if w.studio.menu != "commands" {
			t.Fatal("no commands")
		}
		w.studio.filter = "stngs"
		if len(w.menuItems()) != 1 || w.menuItems()[0].key != "settings" {
			t.Fatal(w.menuItems())
		}
		w.studio.filter = ""
		w.studio.pos = 3
		w.menuInput(tea.KeyPressMsg{Code: tea.KeyEnter})
		if studio && w.page != 0 || !studio && w.page != 4 {
			t.Fatal(w.page)
		}
	}
}
func TestBilingualViewportMatrix(t *testing.T) {
	prev := english
	defer SetEnglish(prev)
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		for _, studio := range []bool{true, false} {
			for _, dim := range [][2]int{{28, 10}, {36, 18}, {42, 40}, {48, 56}, {68, 23}, {90, 28}, {132, 38}, {200, 58}} {
				w := NewDemo(studio).board
				w.width, w.height = dim[0], dim[1]
				for page := 0; page < 5; page++ {
					w.switchTo(page)
					for _, menu := range []string{"", "commands"} {
						w.studio.menu = menu
						lines := strings.Split(w.View().Content, "\n")
						if len(lines) > w.height {
							t.Fatalf("%v height %d", dim, len(lines))
						}
						for _, line := range lines {
							if ansi.StringWidth(line) > w.width {
								t.Fatalf("%v page %d: %s", dim, page, line)
							}
						}
					}
				}
			}
		}
	}
}

func TestArchivedFailureStaysOutOfIdleGraph(t *testing.T) {
	w := triageFixture(t)
	w.monitorKey("a")
	w.monitor = nil
	w.switchTo(1)
	if len(w.rows) != 1 || w.rows[0].ID != "root" {
		t.Fatalf("archived failure resurfaced: %#v", w.rows)
	}
	w.switchTo(0)
	if len(w.rows) != 0 {
		t.Fatal("archived order in task list")
	}
	w.switchTo(3)
	if len(w.rows) == 0 {
		t.Fatal("lost history")
	}
}

func TestBusyManagedQuit(t *testing.T) {
	w := NewDemo(true).board
	w.OwnsScheduler = true
	first, _ := w.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	w = first.(Workspace)
	if w.stopBefore.IsZero() {
		t.Fatal("no scheduler warning")
	}
	_, cmd := w.Update(tea.KeyPressMsg{Code: 'q', Text: "q"})
	if cmd == nil {
		t.Fatal("cannot confirm quit")
	}
}

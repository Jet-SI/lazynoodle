package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
)

func TestOverview(t *testing.T) {
	old := english
	defer SetEnglish(old)
	items := make([]projectSummary, 12)
	items[0].Current = true
	items[11] = projectSummary{Root: "/demo/项目甲", State: "idle", Reviews: 3}
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		for _, width := range []int{30, 54, 90} {
			lines := projectPickerLines(items, 11, width, 5)
			if len(lines) != 5 || !strings.Contains(ansi.Strip(lines[2]), "项目甲") {
				t.Fatal(lines)
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > width {
					t.Fatal(line)
				}
			}
		}
	}
}
func TestProjectPickerIsolation(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: "/a/.noodle"})
	w.ProjectRoots = []string{"/a", "/b", "/c"}
	w.width, w.height = 74, 22
	press := func(code rune) { m, _ := w.Update(tea.KeyPressMsg{Code: code}); w = m.(Workspace) }
	press(tea.KeyF6)
	if !w.picker.open || !w.picker.items[0].Current || !strings.Contains(w.screen(), "F6") {
		t.Fatal("overview")
	}
	w.projectKey("j")
	w.projectKey("enter")
	if w.NextProject {
		t.Fatal("loading target")
	}
	stale := w.picker.seq
	press(tea.KeyEsc)
	press(tea.KeyF6)
	w.applyProject(projectResult{stale, 1, projectSummary{Root: "/b"}})
	if !w.picker.items[1].Loading {
		t.Fatal("late result")
	}
	w.applyProject(projectResult{w.picker.seq, 1, projectSummary{Root: "/b", Offline: true}})
	w.projectKey("j")
	w.projectKey("enter")
	if w.NextProject {
		t.Fatal("offline target")
	}
	w.applyProject(projectResult{w.picker.seq, 2, projectSummary{Root: "/c", State: "idle"}})
	w.projectKey("j")
	if w.projectKey("enter") == nil || w.TargetProject != "/c" || !w.NextProject {
		t.Fatal("direct switch")
	}
}

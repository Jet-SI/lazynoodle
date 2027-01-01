package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"lazynoodle/internal/snapshot"
	"strings"
	"testing"
)

func TestGraphInteraction(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.width, w.height = 107, 55
	w.snapshot.Orders = []snapshot.Order{{ID: "a", Title: "测试修复", Status: "active", Stages: []snapshot.Stage{{TaskKey: "execute", Provider: "codex", Status: "active", SessionID: "s1"}, {TaskKey: "review", Provider: "claude", Status: "pending"}}}, {ID: "b", Title: "第二个工单", Stages: []snapshot.Stage{{TaskKey: "test", Provider: "agy"}}}}
	w.snapshot.History.Records = []record{{ID: "old", Order: "old", Title: "历史任务", Body: "旧报告", Step: "test"}}
	press12(&w, "2")
	if len(w.rows) != 6 {
		t.Fatal("history should be hidden during active work")
	}
	press12(&w, "t")
	key := func(k rune) { v, _ := w.Update(tea.KeyPressMsg{Code: k}); w = v.(Workspace) }
	if !w.graphOpen() || len(w.rows) != 8 {
		t.Fatal(w.rows)
	}
	l, width, h := w.cols()
	g := w.network(width, h)
	if g.nodes[3].parent != 1 || g.nodes[4].parent != 0 || len(g.nodes[0].children) != 3 {
		t.Fatal(g)
	}
	shiftRight := func() { v, _ := w.Update(tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift}); w = v.(Workspace) }
	key(tea.KeyDown)
	key(tea.KeyDown)
	if w.pos != 2 {
		t.Fatal(w.pos)
	}
	press12(&w, "l")
	if !w.logs || w.detailSession != "s1" {
		t.Fatal("logs")
	}
	key(tea.KeyEsc)
	shiftRight()
	if !w.graphOpen() || w.pos != 3 {
		t.Fatal(w.pos)
	}
	key(tea.KeyUp)
	shiftRight()
	if w.pos != 4 {
		t.Fatal(w.pos)
	}
	key(tea.KeyEnter)
	if w.graphOpen() {
		t.Fatal("report")
	}
	key(tea.KeyEsc)
	if !w.graphOpen() || w.pos != 4 {
		t.Fatal("return")
	}
	press12(&w, "t")
	if len(w.rows) != 6 {
		t.Fatal("history filter")
	}
	g = w.network(width, h)
	v := g.nodes[2]
	w.point(tea.Mouse{X: l + 3 + v.x + g.ox + 1, Y: w.navHeight() + 1 + v.y + g.oy + 1}, 0)
	if w.pos != 2 {
		t.Fatal("click", w.pos)
	}
	press12(&w, "tz+")
	if !w.graph.compact || !w.zoom || len(w.rows) != 8 {
		t.Fatal("view")
	}
	for _, size := range [][2]int{{34, 10}, {58, 22}, {68, 20}, {97, 26}, {107, 55}, {175, 45}} {
		w.width, w.height = size[0], size[1]
		for _, s := range []string{"z", "+", "z", "+"} {
			press12(&w, s)
			w.graphPoint(2, 2, 1)
			lines := strings.Split(w.screen(), "\n")
			if len(lines) != w.height {
				t.Fatal(size, len(lines))
			}
			for _, line := range lines {
				if ansi.StringWidth(line) != w.width {
					t.Fatal(size, ansi.Strip(line))
				}
			}
		}
	}
}

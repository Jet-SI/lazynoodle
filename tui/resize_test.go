package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestResizeDivider(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.width, w.height = 120, 32
	w.studio.on = true
	left, _, _ := w.cols()
	click := tea.MouseClickMsg{Button: tea.MouseLeft, X: left, Y: w.navHeight()}
	for _, m := range []tea.Msg{
		tea.MouseClickMsg{Button: tea.MouseLeft, X: left, Y: 0},
		tea.MouseClickMsg{Button: tea.MouseLeft, X: left, Y: w.height - 1},
		tea.MouseClickMsg{Button: tea.MouseRight, X: left, Y: 4},
		tea.MouseClickMsg{Button: tea.MouseLeft, X: left + 2, Y: 4},
		tea.MouseMotionMsg{Button: tea.MouseLeft, X: 60},
		tea.KeyPressMsg{Code: 'j'},
	} {
		if w.resizeInput(m) {
			t.Fatalf("unexpected capture %v", m)
		}
	}
	if !w.resizeInput(click) || !w.resizeInput(tea.MouseMotionMsg{Button: tea.MouseLeft, X: 60}) || w.sidebarWidth() != 60 {
		t.Fatal("drag", w.splitPercent)
	}
	if !w.resizeInput(tea.MouseReleaseMsg{Button: tea.MouseLeft}) || w.draggingSplit || w.resizeInput(tea.MouseMotionMsg{Button: tea.MouseLeft, X: 20}) {
		t.Fatal("release")
	}
	w.width = 160
	if w.sidebarWidth() != 80 {
		t.Fatal("lost ratio")
	}
	for _, k := range []rune{'<', '>'} {
		before := w.sidebarWidth()
		if !w.resizeInput(tea.KeyPressMsg{Code: k}) || (k == '<' && w.sidebarWidth() >= before) || (k == '>' && w.sidebarWidth() <= before) {
			t.Fatal("key", k)
		}
	}
	w.searching = true
	if w.resizeInput(tea.KeyPressMsg{Code: '<'}) {
		t.Fatal("search")
	}
	w.searching = false
	w.zoom = true
	if w.resizeInput(click) || w.resizeInput(tea.KeyPressMsg{Code: '>'}) {
		t.Fatal("zoom")
	}
}

func TestResizeScreen(t *testing.T) {
	defer SetEnglish(english)
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.page = 1
	w.rebuild()
	for _, en := range []bool{true, false} {
		SetEnglish(en)
		for _, width := range []int{34, 67, 68, 96, 140, 240} {
			w.width, w.height = width, 26
			for _, key := range []rune{'>', '<'} {
				for range 40 {
					if w.resizeInput(tea.KeyPressMsg{Code: key}) == w.compactTerminal() {
						t.Fatal(width, key)
					}
				}
				left, right, _ := w.cols()
				screen := w.screen()
				if w.compactTerminal() {
					if left != 0 || strings.Contains(screen, "↔") {
						t.Fatal("single pane")
					}
				} else if left < 24 || right < 30 || !strings.Contains(screen, tr("拖动", "Drag")) {
					t.Fatal(width, left, right, screen)
				}
				lines := strings.Split(screen, "\n")
				if len(lines) != w.height {
					t.Fatal(len(lines))
				}
				for _, line := range lines {
					if ansi.StringWidth(line) != width {
						t.Fatal(width, ansi.Strip(line))
					}
				}
			}
		}
	}
}

func TestResizeTopology(t *testing.T) {
	w := NewWorkspace(Options{RuntimeDir: t.TempDir()})
	w.page, w.width, w.height, w.splitPercent = 1, 86, 23, 50
	w.rows = []row{{key: "root"}, {key: "a", parent: "root", record: record{Title: "中英文ABCD"}}, {key: "b", parent: "root"}, {key: "c", parent: "root"}}
	_, width, h := w.cols()
	g := w.network(width, h)
	if g.span != 38 || g.high != 11 || !strings.Contains(ansi.Strip(strings.Join(w.drawGraph(width, h), "\n")), "中英文ABCD") {
		t.Fatal(g)
	}
	v := g.nodes[3]
	w.graphPoint(v.x+1, v.y+1, 0)
	if w.pos != 3 {
		t.Fatal("hit", w.pos)
	}
	g = w.network(30, 9)
	if g.high != 9 || g.nodes[3].x+g.ox+g.cardW != 30 {
		t.Fatal(g)
	}
}
